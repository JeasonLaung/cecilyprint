package priceupdates

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/siteinfo"
	"gorm.io/gorm"
)

var ErrMailUnavailable = errors.New("email delivery is not configured")
var ErrSubscriptionRateLimited = errors.New("subscription rate limited")
var ErrAlreadySubscribed = errors.New("email is already subscribed")
var ErrSubscriberNotPending = errors.New("subscriber is not pending")

const (
	confirmationTokenTTL    = 48 * time.Hour
	subscriptionEmailLimit  = 3
	subscriptionEmailWindow = 5 * time.Minute
)

type Service struct {
	DB     *gorm.DB
	Mailer Mailer
}

type SubscriptionPreferences struct {
	InventoryUpdates  bool `json:"inventory_updates"`
	DailyPriceUpdates bool `json:"daily_price_updates"`
	MarketingEmails   bool `json:"marketing_emails"`
}

type PublicSubscriptionPreferences struct {
	Email             string `json:"email"`
	Status            string `json:"status"`
	InventoryUpdates  bool   `json:"inventory_updates"`
	DailyPriceUpdates bool   `json:"daily_price_updates"`
	MarketingEmails   bool   `json:"marketing_emails"`
}

func New(db *gorm.DB, cfg *config.Config) *Service {
	return &Service{DB: db, Mailer: NewEmailMailer(db, cfg)}
}

func (s *Service) Subscribe(ctx context.Context, email, locale, ip string, preferences SubscriptionPreferences) error {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return fmt.Errorf("invalid email address")
	}
	if !preferences.InventoryUpdates && !preferences.DailyPriceUpdates && !preferences.MarketingEmails {
		return errors.New("select at least one email type")
	}
	switch locale {
	case "en", "de", "fr", "es", "nl":
	default:
		locale = "en"
	}
	var existing models.PriceSubscriber
	existingQuery := s.DB.WithContext(ctx).Unscoped().Where("email = ?", email).First(&existing)
	if existingQuery.Error != nil && !errors.Is(existingQuery.Error, gorm.ErrRecordNotFound) {
		return existingQuery.Error
	}
	if existingQuery.Error == nil && existing.DeletedAt.Time.IsZero() && existing.Status == "active" {
		return ErrAlreadySubscribed
	}
	var recentFromIP int64
	if err := s.DB.WithContext(ctx).Model(&models.PriceSubscriber{}).Where("source_ip_hash = ? AND confirmed_at >= ?", hash(ip), time.Now().Add(-subscriptionEmailWindow)).Count(&recentFromIP).Error; err != nil {
		return err
	}
	if recentFromIP >= subscriptionEmailLimit {
		return ErrSubscriptionRateLimited
	}
	unsubscribeToken, unsubscribeHash, err := tokenPair()
	if err != nil {
		return err
	}
	accessKey := existing.AccessKey
	if accessKey == "" {
		accessKey, err = newSubscriberAccessKey()
		if err != nil {
			return err
		}
	}
	createdAt := time.Now()
	sub := models.PriceSubscriber{
		Email: email, AcquisitionType: "self_subscribed", Locale: locale, Status: "active", AccessKey: accessKey,
		InventoryUpdates: preferences.InventoryUpdates, DailyPriceUpdates: preferences.DailyPriceUpdates, MarketingEmails: preferences.MarketingEmails,
		UnsubscribeTokenHash: unsubscribeHash, ConfirmedAt: &createdAt, SourceIPHash: hash(ip), SourceIP: strings.TrimSpace(ip),
	}
	sub.CreatedAt = createdAt
	sub.UpdatedAt = createdAt
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.PriceSubscriber
		q := tx.Unscoped().Where("email = ?", email).First(&existing)
		if errors.Is(q.Error, gorm.ErrRecordNotFound) {
			return tx.Create(&sub).Error
		}
		if q.Error != nil {
			return q.Error
		}
		sub.AccessKey = existing.AccessKey
		if sub.AccessKey == "" {
			sub.AccessKey = accessKey
			if err := tx.Unscoped().Model(&existing).Update("access_key", sub.AccessKey).Error; err != nil {
				return err
			}
		}
		return tx.Unscoped().Model(&existing).Updates(map[string]interface{}{
			"locale": locale, "status": "active", "acquisition_type": "self_subscribed", "confirmation_token_hash": "",
			"confirmation_expires_at": nil,
			"unsubscribe_token_hash":  unsubscribeHash, "source_ip_hash": hash(ip), "deleted_at": nil, "unsubscribed_at": nil,
			"disabled_at": nil, "disabled_reason": "",
			"unsubscribed_by_user": false,
			"confirmed_at":         createdAt, "source_ip": strings.TrimSpace(ip), "source_continent": "", "source_country": "", "source_city": "",
			"inventory_updates": preferences.InventoryUpdates, "daily_price_updates": preferences.DailyPriceUpdates, "marketing_emails": preferences.MarketingEmails,
		}).Error
	})
	if err != nil {
		return err
	}
	// 邮件服务短暂不可用时也保留已生效的订阅，避免因 SMTP
	// 配置问题丢失用户选择。
	if !s.Mailer.Ready() {
		log.Printf("price subscription success email unavailable")
		return ErrMailUnavailable
	}
	publicURL, err := siteinfo.PublicURL(ctx, s.DB)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrMailUnavailable, err)
	}
	unsubscribeURL := publicURL + "/api/public/price-subscriptions/unsubscribe?token=" + url.QueryEscape(unsubscribeToken)
	settingsURL := SubscriptionSettingsURL(publicURL, sub.AccessKey)
	subject, body, fromName, err := s.subscriptionSuccessMessage(ctx, locale, publicURL)
	if err == nil {
		err = s.Mailer.Send(Message{To: email, Subject: subject, HTML: body, FromName: fromName, UnsubscribeURL: unsubscribeURL, UnsubscribePageURL: SubscriptionUnsubscribeURL(publicURL, sub.AccessKey), SettingsURL: settingsURL})
	}
	if err != nil {
		log.Printf("price subscription success email failed: %v", err)
		return fmt.Errorf("%w: %v", ErrMailUnavailable, err)
	}
	return nil
}

// ResendConfirmation activates a legacy pending subscriber and sends the
// current subscription-success email.
func (s *Service) ResendConfirmation(ctx context.Context, id uint) error {
	var subscriber models.PriceSubscriber
	if err := s.DB.WithContext(ctx).First(&subscriber, id).Error; err != nil {
		return err
	}
	if subscriber.Status != "pending" {
		return ErrSubscriberNotPending
	}
	if !s.Mailer.Ready() {
		return ErrMailUnavailable
	}

	unsubscribeToken, unsubscribeHash, err := tokenPair()
	if err != nil {
		return err
	}
	if subscriber.AccessKey == "" {
		subscriber.AccessKey, err = newSubscriberAccessKey()
		if err != nil {
			return err
		}
	}
	now := time.Now()
	result := s.DB.WithContext(ctx).Model(&models.PriceSubscriber{}).
		Where("id = ? AND status = ?", subscriber.ID, "pending").
		Updates(map[string]interface{}{
			"status":                  "active",
			"confirmed_at":            now,
			"confirmation_token_hash": "",
			"confirmation_expires_at": nil,
			"unsubscribe_token_hash":  unsubscribeHash,
			"access_key":              subscriber.AccessKey,
			"updated_at":              now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSubscriberNotPending
	}

	publicURL, err := siteinfo.PublicURL(ctx, s.DB)
	if err != nil {
		return err
	}
	unsubscribeURL := publicURL + "/api/public/price-subscriptions/unsubscribe?token=" + url.QueryEscape(unsubscribeToken)
	settingsURL := SubscriptionSettingsURL(publicURL, subscriber.AccessKey)
	subject, body, fromName, err := s.subscriptionSuccessMessage(ctx, subscriber.Locale, publicURL)
	if err != nil {
		return err
	}
	if err := s.Mailer.Send(Message{To: subscriber.Email, Subject: subject, HTML: body, FromName: fromName, UnsubscribeURL: unsubscribeURL, UnsubscribePageURL: SubscriptionUnsubscribeURL(publicURL, subscriber.AccessKey), SettingsURL: settingsURL}); err != nil {
		return fmt.Errorf("%w: %v", ErrMailUnavailable, err)
	}
	return nil
}

func (s *Service) Confirm(ctx context.Context, token, ip string) (string, bool, error) {
	if token == "" {
		return "", false, nil
	}
	now := time.Now()
	tokenHash := hash(token)
	var subscriber models.PriceSubscriber
	err := s.DB.WithContext(ctx).Where("confirmation_token_hash = ? AND status = ? AND confirmation_expires_at >= ?", tokenHash, "pending", now).First(&subscriber).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	accessKey := subscriber.AccessKey
	if accessKey == "" {
		accessKey, err = newSubscriberAccessKey()
		if err != nil {
			return "", false, err
		}
	}
	r := s.DB.WithContext(ctx).Model(&models.PriceSubscriber{}).
		Where("id = ? AND confirmation_token_hash = ? AND status = ? AND confirmation_expires_at >= ?", subscriber.ID, tokenHash, "pending", now).
		Updates(map[string]interface{}{
			"status": "active", "confirmed_at": now, "confirmation_token_hash": "", "confirmation_expires_at": nil, "access_key": accessKey, "source_ip": strings.TrimSpace(ip),
		})
	if r.Error != nil || r.RowsAffected == 0 {
		return "", false, r.Error
	}
	return accessKey, true, nil
}

func (s *Service) Unsubscribe(ctx context.Context, token string) (bool, error) {
	if token == "" {
		return false, nil
	}
	now := time.Now()
	r := s.DB.WithContext(ctx).Model(&models.PriceSubscriber{}).Where("unsubscribe_token_hash = ? AND status IN ?", hash(token), []string{"active", "pending"}).Updates(map[string]interface{}{
		"status": "unsubscribed", "unsubscribed_at": now, "unsubscribed_by_user": true, "inventory_updates": false, "daily_price_updates": false, "marketing_emails": false,
	})
	return r.RowsAffected > 0, r.Error
}

// UnsubscribeAllByAccessKey records a deliberate choice from the email settings page.
func (s *Service) UnsubscribeAllByAccessKey(ctx context.Context, accessKey string) (PublicSubscriptionPreferences, error) {
	if !validAccessKey(accessKey) {
		return PublicSubscriptionPreferences{}, gorm.ErrRecordNotFound
	}
	var subscriber models.PriceSubscriber
	if err := s.DB.WithContext(ctx).Where("access_key = ?", strings.ToLower(accessKey)).First(&subscriber).Error; err != nil {
		return PublicSubscriptionPreferences{}, err
	}
	now := time.Now()
	if err := s.DB.WithContext(ctx).Model(&subscriber).Updates(map[string]interface{}{
		"status": "unsubscribed", "unsubscribed_at": now, "unsubscribed_by_user": true,
		"inventory_updates": false, "daily_price_updates": false, "marketing_emails": false,
	}).Error; err != nil {
		return PublicSubscriptionPreferences{}, err
	}
	if err := s.DB.WithContext(ctx).First(&subscriber, subscriber.ID).Error; err != nil {
		return PublicSubscriptionPreferences{}, err
	}
	return publicPreferences(subscriber), nil
}

func (s *Service) GetPreferences(ctx context.Context, accessKey string) (PublicSubscriptionPreferences, error) {
	var subscriber models.PriceSubscriber
	if !validAccessKey(accessKey) {
		return PublicSubscriptionPreferences{}, gorm.ErrRecordNotFound
	}
	if err := s.DB.WithContext(ctx).Where("access_key = ?", strings.ToLower(accessKey)).First(&subscriber).Error; err != nil {
		return PublicSubscriptionPreferences{}, err
	}
	return publicPreferences(subscriber), nil
}

func (s *Service) UpdatePreferences(ctx context.Context, accessKey string, preferences SubscriptionPreferences) (PublicSubscriptionPreferences, error) {
	if !validAccessKey(accessKey) {
		return PublicSubscriptionPreferences{}, gorm.ErrRecordNotFound
	}
	var subscriber models.PriceSubscriber
	if err := s.DB.WithContext(ctx).Where("access_key = ?", strings.ToLower(accessKey)).First(&subscriber).Error; err != nil {
		return PublicSubscriptionPreferences{}, err
	}
	updates := map[string]interface{}{
		"inventory_updates":   preferences.InventoryUpdates,
		"daily_price_updates": preferences.DailyPriceUpdates,
		"marketing_emails":    preferences.MarketingEmails,
	}
	if !preferences.InventoryUpdates && !preferences.DailyPriceUpdates && !preferences.MarketingEmails {
		now := time.Now()
		updates["status"] = "unsubscribed"
		updates["unsubscribed_at"] = now
	} else if subscriber.ConfirmedAt != nil {
		updates["status"] = "active"
		updates["unsubscribed_at"] = nil
		updates["unsubscribed_by_user"] = false
		updates["disabled_at"] = nil
		updates["disabled_reason"] = ""
	}
	if err := s.DB.WithContext(ctx).Model(&subscriber).Updates(updates).Error; err != nil {
		return PublicSubscriptionPreferences{}, err
	}
	if err := s.DB.WithContext(ctx).First(&subscriber, subscriber.ID).Error; err != nil {
		return PublicSubscriptionPreferences{}, err
	}
	return publicPreferences(subscriber), nil
}

func publicPreferences(subscriber models.PriceSubscriber) PublicSubscriptionPreferences {
	email := subscriber.Email
	if at := strings.IndexByte(email, '@'); at > 0 {
		if at == 1 {
			email = "*" + email[at:]
		} else {
			email = email[:1] + strings.Repeat("*", at-1) + email[at:]
		}
	}
	return PublicSubscriptionPreferences{
		Email: email, Status: subscriber.Status, InventoryUpdates: subscriber.InventoryUpdates,
		DailyPriceUpdates: subscriber.DailyPriceUpdates, MarketingEmails: subscriber.MarketingEmails,
	}
}

func newSubscriberAccessKey() (string, error) {
	b := make([]byte, 64)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// EnsureSubscriberAccessKey lazily backfills subscribers that predate settings links.
func EnsureSubscriberAccessKey(ctx context.Context, db *gorm.DB, subscriber *models.PriceSubscriber) error {
	if subscriber.AccessKey != "" {
		return nil
	}
	accessKey, err := newSubscriberAccessKey()
	if err != nil {
		return err
	}
	subscriber.AccessKey = accessKey
	result := db.WithContext(ctx).Model(subscriber).Where("access_key IS NULL OR access_key = ''").Update("access_key", subscriber.AccessKey)
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}
	var current models.PriceSubscriber
	if err := db.WithContext(ctx).Select("access_key").First(&current, subscriber.ID).Error; err != nil {
		return err
	}
	subscriber.AccessKey = current.AccessKey
	return nil
}

func validAccessKey(value string) bool {
	if len(value) != 32 && len(value) != 128 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func SubscriptionSettingsURL(publicURL, accessKey string) string {
	return strings.TrimRight(publicURL, "/") + "/en/email-settings/?key=" + url.QueryEscape(accessKey)
}

func SubscriptionUnsubscribeURL(publicURL, accessKey string) string {
	return SubscriptionSettingsURL(publicURL, accessKey) + "&unsubscribe=all"
}

func tokenPair() (string, string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw := hex.EncodeToString(b)
	return raw, hash(raw), nil
}
func hash(v string) string { sum := sha256.Sum256([]byte(v)); return hex.EncodeToString(sum[:]) }
