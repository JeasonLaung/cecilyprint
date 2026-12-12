package marketing

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/priceupdates"
	"github.com/jeason/starpleats/internal/siteinfo"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"gorm.io/gorm"
)

var (
	ErrCampaignNotSendable = errors.New("campaign is not ready to send")
	ErrInvalidRecipient    = errors.New("invalid recipient email")
)

type Service struct {
	DB     *gorm.DB
	Cfg    *config.Config
	Mailer priceupdates.Mailer
}

func New(db *gorm.DB, cfg *config.Config) *Service {
	return &Service{DB: db, Cfg: cfg, Mailer: priceupdates.NewEmailMailer(db, cfg)}
}

// SendTemplateTest sends one tracked preview without creating a subscriber.
func (s *Service) SendTemplateTest(ctx context.Context, templateID uint, recipient string) (*models.MarketingDelivery, error) {
	recipient = strings.TrimSpace(recipient)
	address, err := mail.ParseAddress(recipient)
	if err != nil || address.Address != recipient {
		return nil, ErrInvalidRecipient
	}
	var template models.MarketingTemplate
	if err := s.DB.WithContext(ctx).First(&template, templateID).Error; err != nil {
		return nil, err
	}
	publicURL, err := siteinfo.PublicURL(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	trackingToken, err := randomToken()
	if err != nil {
		return nil, err
	}
	delivery := models.MarketingDelivery{
		Type: models.DeliveryTypeTemplateTest, SourceID: template.ID, Email: recipient,
		Status: "sending", Attempts: 1, TrackingToken: trackingToken,
	}
	if err := s.DB.WithContext(ctx).Create(&delivery).Error; err != nil {
		return nil, err
	}
	body := strings.ReplaceAll(template.Body, "{{today_inventory_prices}}", "Wholesale prices will appear here.")
	body, sendErr := TrackedEmailBody(ctx, s.DB, delivery.ID, trackingToken, body, publicURL, publicURL, publicURL)
	if sendErr == nil {
		sendErr = s.Mailer.Send(priceupdates.Message{
			To: recipient, Subject: template.Subject, HTML: body,
			DeliveryToken: trackingToken, TrackingPixelURL: trackingPixelURL(publicURL, trackingToken), UnsubscribeLinkIncluded: true,
		})
	}
	if sendErr != nil {
		_ = s.DB.WithContext(context.WithoutCancel(ctx)).Model(&delivery).Updates(map[string]interface{}{
			"status": "failed", "error_message": truncate(sendErr.Error(), 1000), "sent_at": nil,
		}).Error
		return &delivery, sendErr
	}
	sentAt := time.Now()
	if err := s.DB.WithContext(context.WithoutCancel(ctx)).Model(&delivery).Updates(map[string]interface{}{
		"status": "sent", "error_message": "", "sent_at": sentAt,
	}).Error; err != nil {
		return &delivery, err
	}
	delivery.Status, delivery.SentAt = "sent", &sentAt
	return &delivery, nil
}

// Start atomically claims a campaign. Delivery itself can then run outside the
// request context without a double click starting a second broadcast.
func (s *Service) Start(ctx context.Context, id uint) (*models.MarketingCampaign, error) {
	var campaign models.MarketingCampaign
	if err := s.DB.WithContext(ctx).First(&campaign, id).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(campaign.Subject) == "" || strings.TrimSpace(campaign.Body) == "" {
		return nil, fmt.Errorf("%w: subject and body are required", ErrCampaignNotSendable)
	}
	if campaign.Status != "draft" && campaign.Status != "failed" && campaign.Status != "partial" {
		return nil, ErrCampaignNotSendable
	}

	now := time.Now()
	result := s.DB.WithContext(ctx).Model(&models.MarketingCampaign{}).
		Where("id = ? AND status IN ?", id, []string{"draft", "failed", "partial"}).
		Updates(map[string]interface{}{"status": "sending", "started_at": now, "finished_at": nil, "error_message": ""})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrCampaignNotSendable
	}
	campaign.Status, campaign.StartedAt, campaign.FinishedAt, campaign.ErrorMessage = "sending", &now, nil, ""
	return &campaign, nil
}

// Deliver sends the campaign to every currently active confirmed subscriber.
// Sent deliveries are skipped on a partial retry, preventing duplicates.
func (s *Service) Deliver(ctx context.Context, id uint) error {
	var campaign models.MarketingCampaign
	if err := s.DB.WithContext(ctx).First(&campaign, id).Error; err != nil {
		return err
	}
	if campaign.Status != "sending" {
		return ErrCampaignNotSendable
	}

	var subscribers []models.PriceSubscriber
	subscriberQuery := s.DB.WithContext(ctx).Where("status = ?", "active")
	if campaign.Kind == models.MarketingCampaignKindInventoryPrices {
		subscriberQuery = subscriberQuery.Where("daily_price_updates = ?", true)
	} else {
		subscriberQuery = subscriberQuery.Where("marketing_emails = ?", true)
	}
	if err := subscriberQuery.Order("id").Find(&subscribers).Error; err != nil {
		return s.finish(ctx, &campaign, err)
	}
	plannedRecipients := len(subscribers)
	publicURL, err := siteinfo.PublicURL(ctx, s.DB)
	if err != nil {
		return s.finish(ctx, &campaign, err)
	}
	if campaign.RecipientCount > plannedRecipients {
		plannedRecipients = campaign.RecipientCount
	}
	if err := s.DB.WithContext(ctx).Model(&campaign).Update("recipient_count", plannedRecipients).Error; err != nil {
		return s.finish(ctx, &campaign, err)
	}

	var processingErr error
	for i := range subscribers {
		if ctx.Err() != nil {
			break
		}
		var existing models.MarketingDelivery
		err := s.DB.WithContext(ctx).Where("type = ? AND source_id = ? AND subscriber_id = ?", campaign.Kind, id, subscribers[i].ID).First(&existing).Error
		if err == nil && existing.Status == "sent" {
			continue
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			processingErr = err
			break
		}

		delivery := existing
		if errors.Is(err, gorm.ErrRecordNotFound) {
			delivery = models.MarketingDelivery{Type: campaign.Kind, SourceID: id, SubscriberID: subscribers[i].ID, Email: subscribers[i].Email}
		}
		trackingToken, tokenErr := randomToken()
		if tokenErr != nil {
			processingErr = tokenErr
			break
		}
		delivery.Email = subscribers[i].Email
		delivery.Status = "sending"
		delivery.ErrorMessage = ""
		delivery.SentAt = nil
		delivery.TrackingToken = trackingToken
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = s.DB.WithContext(ctx).Create(&delivery).Error
		} else {
			err = s.DB.WithContext(ctx).Model(&delivery).Updates(map[string]interface{}{
				"email": delivery.Email, "status": "sending", "error_message": "", "sent_at": nil,
				"tracking_token": trackingToken,
			}).Error
		}
		if err != nil {
			processingErr = err
			break
		}

		token, tokenHash, sendErr := tokenPair()
		if sendErr == nil {
			sendErr = priceupdates.EnsureSubscriberAccessKey(ctx, s.DB, &subscribers[i])
		}
		if sendErr == nil {
			sendErr = s.DB.WithContext(ctx).Model(&subscribers[i]).Update("unsubscribe_token_hash", tokenHash).Error
		}
		unsubscribeURL := publicURL + "/api/public/price-subscriptions/unsubscribe?token=" + url.QueryEscape(token)
		settingsURL := priceupdates.SubscriptionSettingsURL(publicURL, subscribers[i].AccessKey)
		unsubscribePageURL := priceupdates.SubscriptionUnsubscribeURL(publicURL, subscribers[i].AccessKey)
		mailAttempted := false
		if sendErr == nil {
			var trackedBody string
			trackedBody, sendErr = s.trackedEmailBody(ctx, delivery.ID, delivery.TrackingToken, campaign.Body, unsubscribePageURL, settingsURL, publicURL)
			if sendErr == nil {
				mailAttempted = true
				sendErr = s.Mailer.Send(priceupdates.Message{
					To: subscribers[i].Email, Subject: campaign.Subject,
					HTML: trackedBody, UnsubscribeURL: unsubscribeURL, UnsubscribePageURL: unsubscribePageURL, SettingsURL: settingsURL, DeliveryToken: trackingToken,
					TrackingPixelURL: trackingPixelURL(publicURL, trackingToken), UnsubscribeLinkIncluded: true,
				})
			}
		}
		if sendErr != nil {
			_ = s.DB.WithContext(ctx).Model(&delivery).Updates(map[string]interface{}{
				"status": "failed", "error_message": truncate(sendErr.Error(), 1000), "sent_at": nil,
			}).Error
			if mailAttempted {
				_ = priceupdates.DisableSubscriberAfterDeliveryFailure(ctx, s.DB, subscribers[i].ID, sendErr.Error())
			} else {
				_ = s.DB.WithContext(ctx).Model(&subscribers[i]).UpdateColumn("consecutive_failures", gorm.Expr("consecutive_failures + 1")).Error
			}
			continue
		}
		sentAt := time.Now()
		_ = s.DB.WithContext(ctx).Model(&delivery).Updates(map[string]interface{}{
			"status": "sent", "error_message": "", "sent_at": sentAt,
		}).Error
		_ = s.DB.WithContext(ctx).Model(&subscribers[i]).Updates(map[string]interface{}{
			"last_sent_at": sentAt, "consecutive_failures": 0,
		}).Error
	}
	if processingErr == nil {
		processingErr = ctx.Err()
	}
	return s.finish(ctx, &campaign, processingErr)
}

func (s *Service) finish(ctx context.Context, campaign *models.MarketingCampaign, runErr error) error {
	var counts []struct {
		Status string
		Count  int
	}
	if err := s.DB.WithContext(context.WithoutCancel(ctx)).Model(&models.MarketingDelivery{}).
		Select("status, COUNT(*) AS count").Where("type = ? AND source_id = ?", campaign.Kind, campaign.ID).Group("status").Scan(&counts).Error; err != nil && runErr == nil {
		runErr = err
	}
	total, success, failed := 0, 0, 0
	for _, row := range counts {
		total += row.Count
		switch row.Status {
		case "sent":
			success += row.Count
		case "failed", "sending":
			failed += row.Count
		}
	}
	status, errorMessage := "completed", ""
	if runErr != nil {
		status, errorMessage = "failed", truncate(runErr.Error(), 1000)
	} else if failed > 0 {
		status = "partial"
	}
	now := time.Now()
	err := s.DB.WithContext(context.WithoutCancel(ctx)).Model(campaign).Updates(map[string]interface{}{
		"status": status, "recipient_count": total, "success_count": success,
		"failure_count": failed, "error_message": errorMessage, "finished_at": now,
	}).Error
	if runErr != nil {
		return runErr
	}
	return err
}

func emailBody(body, unsubscribeURL, settingsURL string) string {
	escapedURL := html.EscapeString(unsubscribeURL)
	escapedSettingsURL := html.EscapeString(settingsURL)
	replaced := false
	if strings.Contains(body, "{{unsubscribe_url}}") {
		body = strings.ReplaceAll(body, "{{unsubscribe_url}}", escapedURL)
		replaced = true
	}
	if strings.Contains(body, "{{settings_url}}") {
		body = strings.ReplaceAll(body, "{{settings_url}}", escapedSettingsURL)
		replaced = true
	}
	if replaced {
		return body
	}
	return body + `<hr style="border:0;border-top:1px solid #e5e7eb;margin:32px 0 16px"><p style="color:#64748b;font-size:12px"><a href="` + escapedURL + `">Unsubscribe</a></p>`
}

func (s *Service) trackedEmailBody(ctx context.Context, deliveryID uint, openToken, body, unsubscribeURL, settingsURL, baseURL string) (string, error) {
	return TrackedEmailBody(ctx, s.DB, deliveryID, openToken, body, unsubscribeURL, settingsURL, baseURL)
}

// TrackedEmailBody connects every broadcast source to the shared delivery,
// link and event tables.
func TrackedEmailBody(ctx context.Context, db *gorm.DB, deliveryID uint, openToken, body, unsubscribeURL, settingsURL, baseURL string) (string, error) {
	content := emailBody(body, unsubscribeURL, settingsURL)
	content = strings.ReplaceAll(content, "{{site_url}}", html.EscapeString(strings.TrimRight(baseURL, "/")))
	root := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := xhtml.ParseFragment(strings.NewReader(content), root)
	if err != nil {
		return "", fmt.Errorf("parse campaign html: %w", err)
	}
	var walk func(*xhtml.Node) error
	walk = func(node *xhtml.Node) error {
		if node.Type == xhtml.ElementNode && node.Data == "a" {
			for i := range node.Attr {
				if node.Attr[i].Key != "href" || node.Attr[i].Val == unsubscribeURL || node.Attr[i].Val == settingsURL || !isTrackableURL(node.Attr[i].Val) {
					continue
				}
				linkToken, err := randomToken()
				if err != nil {
					return err
				}
				link := models.MarketingDeliveryLink{DeliveryID: deliveryID, TrackingToken: linkToken, URL: node.Attr[i].Val}
				if err := db.WithContext(ctx).Create(&link).Error; err != nil {
					return err
				}
				node.Attr[i].Val = baseURL + "/api/public/marketing/click/" + linkToken
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	for _, node := range nodes {
		if err := walk(node); err != nil {
			return "", err
		}
	}
	var output bytes.Buffer
	for _, node := range nodes {
		if err := xhtml.Render(&output, node); err != nil {
			return "", err
		}
	}
	pixel := `<img src="` + html.EscapeString(trackingPixelURL(baseURL, openToken)) + `" width="1" height="1" alt="" style="display:block;width:1px;height:1px;border:0" />`
	if strings.Contains(output.String(), "{{tracking_pixel}}") {
		return strings.ReplaceAll(output.String(), "{{tracking_pixel}}", pixel), nil
	}
	output.WriteString(pixel)
	return output.String(), nil
}

func trackingPixelURL(baseURL, token string) string {
	return strings.TrimRight(baseURL, "/") + "/api/public/marketing/open/" + token + ".gif"
}

func isTrackableURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func tokenPair() (string, string, error) {
	token, err := randomToken()
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:]), nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
