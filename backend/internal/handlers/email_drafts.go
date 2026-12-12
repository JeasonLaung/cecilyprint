package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/priceupdates"
	"github.com/microcosm-cc/bluemonday"
	"gorm.io/gorm"
)

// Preserve email formatting while removing scripts and active HTML.
var emailContentPolicy = func() *bluemonday.Policy {
	policy := bluemonday.UGCPolicy()
	policy.AllowURLSchemes("local", "oss", "cdn")
	policy.AllowAttrs("width", "height").OnElements("img", "table", "td", "th")
	policy.AllowStyles("color", "background-color", "text-align", "font-size", "font-family", "font-weight", "font-style", "text-decoration", "width", "height", "max-width", "border", "border-collapse", "padding", "margin", "display", "vertical-align", "line-height").Matching(regexp.MustCompile(`^[a-zA-Z0-9#%.,() /+-]+$`)).Globally()
	return policy
}()

type emailDraftInput struct {
	Recipients     []string `json:"recipients"`
	Cc             []string `json:"cc"`
	Bcc            []string `json:"bcc"`
	FromMailboxID  uint     `json:"from_mailbox_id"`
	SendSeparately bool     `json:"send_separately"`
	Subject        string   `json:"subject"`
	Body           string   `json:"body"`
	Attachments    []string `json:"attachments"`
}
type emailDraftView struct {
	ID             uint       `json:"id"`
	Recipients     []string   `json:"recipients"`
	Cc             []string   `json:"cc"`
	Bcc            []string   `json:"bcc"`
	FromMailboxID  *uint      `json:"from_mailbox_id,omitempty"`
	SendSeparately bool       `json:"send_separately"`
	FromEmail      string     `json:"from_email"`
	FromName       string     `json:"from_name"`
	Subject        string     `json:"subject"`
	Body           string     `json:"body"`
	Attachments    []string   `json:"attachments"`
	Status         string     `json:"status"`
	DeliveryStatus string     `json:"delivery_status,omitempty"`
	SentAt         *time.Time `json:"sent_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func recipientsOf(message models.EmailMessage) []string {
	return recipientsOfKind(message, "to")
}
func recipientsOfKind(message models.EmailMessage, kind string) []string {
	result := []string{}
	for _, row := range message.Recipients {
		if row.Kind == kind {
			result = append(result, row.Email)
		}
	}
	return result
}
func draftView(message models.EmailMessage) emailDraftView {
	attachments := []string{}
	_ = json.Unmarshal([]byte(message.Attachments), &attachments)
	return emailDraftView{ID: message.ID, Recipients: recipientsOf(message), Cc: recipientsOfKind(message, "cc"), Bcc: recipientsOfKind(message, "bcc"), FromMailboxID: message.FromMailboxID, SendSeparately: message.SendSeparately, FromEmail: message.FromEmail, FromName: message.FromName, Subject: message.Subject, Body: message.HTMLBody, Attachments: attachments, Status: message.Folder, SentAt: message.SentAt, CreatedAt: message.CreatedAt, UpdatedAt: message.UpdatedAt}
}

type emailDeliveryCounts struct {
	SourceID uint  `gorm:"column:source_id"`
	Total    int64 `gorm:"column:total"`
	Sent     int64 `gorm:"column:sent"`
	Failed   int64 `gorm:"column:failed"`
}

func emailDeliveryStatus(count emailDeliveryCounts) string {
	if count.Total == 0 {
		return "unknown"
	}
	if count.Sent == count.Total {
		return "sent"
	}
	if count.Failed == count.Total {
		return "failed"
	}
	if count.Failed > 0 {
		return "partial"
	}
	return "sending"
}

func (h *MarketingHandler) emailDeliveryStatuses(ids []uint) (map[uint]string, error) {
	statuses := make(map[uint]string, len(ids))
	if len(ids) == 0 {
		return statuses, nil
	}
	var counts []emailDeliveryCounts
	err := h.DB.Model(&models.MarketingDelivery{}).
		Select("source_id, COUNT(*) AS total, SUM(CASE WHEN status = 'sent' THEN 1 ELSE 0 END) AS sent, SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) AS failed").
		Where("type = ? AND source_id IN ?", models.DeliveryTypeEmailDraft, ids).Group("source_id").Scan(&counts).Error
	if err != nil {
		return nil, err
	}
	for _, count := range counts {
		statuses[count.SourceID] = emailDeliveryStatus(count)
	}
	return statuses, nil
}

// Attachments are managed files. Resolve them before changing a draft to sent,
// so missing files never produce a sent record with no outgoing attachment.
func (h *MarketingHandler) emailAttachments(uris []string, loadContent bool) ([]priceupdates.Attachment, error) {
	if len(uris) > 10 {
		return nil, fmt.Errorf("add at most 10 attachments")
	}
	result := make([]priceupdates.Attachment, 0, len(uris))
	seen := map[string]bool{}
	var total int64
	for _, uri := range uris {
		if !strings.HasPrefix(uri, "local://") || seen[uri] {
			return nil, fmt.Errorf("invalid attachment selection")
		}
		seen[uri] = true
		path := strings.TrimPrefix(uri, "local://")
		var asset models.FileAsset
		if err := h.DB.Where("path = ?", path).First(&asset).Error; err != nil || asset.URL != uri {
			return nil, fmt.Errorf("attachment is no longer available: %s", filepath.Base(path))
		}
		if asset.Size > 10<<20 || total+asset.Size > 20<<20 {
			return nil, fmt.Errorf("attachments exceed the 10 MB per file or 20 MB total limit")
		}
		absolute, _, err := filePath(h.Service.Cfg.FilePickerRoot, path)
		if err != nil {
			return nil, fmt.Errorf("invalid attachment path")
		}
		rootAbs, err := filepath.Abs(h.Service.Cfg.FilePickerRoot)
		if err != nil {
			return nil, fmt.Errorf("file manager is unavailable")
		}
		root, err := filepath.EvalSymlinks(rootAbs)
		if err != nil {
			return nil, fmt.Errorf("file manager is unavailable")
		}
		real, err := filepath.EvalSymlinks(absolute)
		if err != nil || !isSameOrChild(root, real) {
			return nil, fmt.Errorf("attachment is no longer available: %s", asset.Name)
		}
		total += asset.Size
		if loadContent {
			data, err := os.ReadFile(real)
			if err != nil || int64(len(data)) != asset.Size {
				return nil, fmt.Errorf("attachment is no longer available: %s", asset.Name)
			}
			result = append(result, priceupdates.Attachment{Name: asset.Name, Content: data})
		}
	}
	return result, nil
}
func normalizeRecipients(input *emailDraftInput, required bool) ([]string, error) {
	input.Subject = strings.TrimSpace(input.Subject)
	input.Body = emailContentPolicy.Sanitize(strings.TrimSpace(input.Body))
	if len(input.Subject) > 255 {
		return nil, fmt.Errorf("subject is too long")
	}
	if required && (len(input.Recipients) == 0 || input.Subject == "" || input.Body == "") {
		return nil, fmt.Errorf("add recipients, a subject and message content before sending")
	}
	seen := map[string]bool{}
	result := []string{}
	for _, raw := range input.Recipients {
		email := strings.ToLower(strings.TrimSpace(raw))
		if email == "" {
			continue
		}
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email {
			return nil, fmt.Errorf("invalid recipient email")
		}
		if !seen[email] {
			seen[email] = true
			result = append(result, email)
		}
	}
	if len(result) > 200 {
		return nil, fmt.Errorf("add at most 200 recipients")
	}
	if required && len(result) == 0 {
		return nil, fmt.Errorf("add at least one valid recipient before sending")
	}
	return result, nil
}
func replaceRecipients(tx *gorm.DB, id uint, groups map[string][]string) error {
	if err := tx.Where("message_id = ?", id).Delete(&models.EmailRecipient{}).Error; err != nil {
		return err
	}
	rows := []models.EmailRecipient{}
	for kind, recipients := range groups {
		for _, email := range recipients {
			rows = append(rows, models.EmailRecipient{MessageID: id, Email: email, Kind: kind})
		}
	}
	if len(rows) > 0 {
		return tx.Create(&rows).Error
	}
	return nil
}
func recipientGroups(input *emailDraftInput, required bool) (map[string][]string, error) {
	to, err := normalizeRecipients(input, required)
	if err != nil {
		return nil, err
	}
	groups := map[string][]string{"to": to}
	for _, kind := range []string{"cc", "bcc"} {
		list := input.Cc
		if kind == "bcc" {
			list = input.Bcc
		}
		copyInput := emailDraftInput{Recipients: list}
		values, e := normalizeRecipients(&copyInput, false)
		if e != nil {
			return nil, e
		}
		groups[kind] = values
	}
	if len(to)+len(groups["cc"])+len(groups["bcc"]) > 200 {
		return nil, fmt.Errorf("add at most 200 recipients")
	}
	return groups, nil
}
func (h *MarketingHandler) allowedMailbox(c *gin.Context, id uint) (*models.SiteMailbox, error) {
	if id == 0 {
		return nil, fmt.Errorf("select a sending mailbox")
	}
	var row models.SiteMailbox
	if err := h.DB.Preload("Bindings").Where("id = ? AND enabled = ?", id, true).First(&row).Error; err != nil {
		return nil, fmt.Errorf("sending mailbox unavailable")
	}
	if !isAdmin(c) && !bound(row.Bindings, middleware.FromContext(c).ID) {
		return nil, fmt.Errorf("sending mailbox is not assigned to your account")
	}
	return &row, nil
}
func applyGroups(message *models.EmailMessage, groups map[string][]string) {
	message.Recipients = nil
	for _, kind := range []string{"to", "cc", "bcc"} {
		for _, email := range groups[kind] {
			message.Recipients = append(message.Recipients, models.EmailRecipient{Email: email, Kind: kind})
		}
	}
}
func (h *MarketingHandler) ListEmailDrafts(c *gin.Context) {
	h.listEmailFolder(c, models.EmailFolderDraft)
}
func (h *MarketingHandler) ListSentEmails(c *gin.Context) {
	h.listEmailFolder(c, models.EmailFolderSent)
}
func (h *MarketingHandler) listEmailFolder(c *gin.Context, folder string) {
	page, size := Page(c)
	var rows []models.EmailMessage
	var total int64
	tx := h.DB.Model(&models.EmailMessage{}).Where("folder = ?", folder)
	if !isAdmin(c) {
		tx = tx.Where("created_by_user_id = ?", middleware.FromContext(c).ID)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		tx = tx.Where("subject LIKE ? OR from_email LIKE ?", "%"+q+"%", "%"+q+"%")
	}
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Preload("Recipients").Order("updated_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	list := []emailDraftView{}
	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	statuses := map[uint]string{}
	if folder == models.EmailFolderSent {
		var err error
		statuses, err = h.emailDeliveryStatuses(ids)
		if err != nil {
			Internal(c, err)
			return
		}
	}
	for _, row := range rows {
		view := draftView(row)
		if folder == models.EmailFolderSent {
			view.DeliveryStatus = statuses[row.ID]
			if view.DeliveryStatus == "" {
				view.DeliveryStatus = "unknown"
			}
		}
		list = append(list, view)
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}
func (h *MarketingHandler) GetEmailDraft(c *gin.Context) {
	var message models.EmailMessage
	query := h.DB.Preload("Recipients").Where("id = ? AND folder IN ?", c.Param("id"), []string{models.EmailFolderDraft, models.EmailFolderSent})
	if !isAdmin(c) {
		query = query.Where("created_by_user_id = ?", middleware.FromContext(c).ID)
	}
	if err := query.First(&message).Error; err != nil {
		NotFound(c, "email not found")
		return
	}
	view := draftView(message)
	if message.Folder == models.EmailFolderSent {
		statuses, err := h.emailDeliveryStatuses([]uint{message.ID})
		if err != nil {
			Internal(c, err)
			return
		}
		view.DeliveryStatus = statuses[message.ID]
		if view.DeliveryStatus == "" {
			view.DeliveryStatus = "unknown"
		}
	}
	OK(c, view)
}
func (h *MarketingHandler) CreateEmailDraft(c *gin.Context) {
	var input emailDraftInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	groups, err := recipientGroups(&input, false)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if _, err := h.emailAttachments(input.Attachments, false); err != nil {
		BadRequest(c, err.Error())
		return
	}
	attachmentJSON, _ := json.Marshal(input.Attachments)
	var mailbox *models.SiteMailbox
	if input.FromMailboxID > 0 {
		mailbox, err = h.allowedMailbox(c, input.FromMailboxID)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	message := models.EmailMessage{Folder: models.EmailFolderDraft, Direction: models.EmailDirectionOutbound, Subject: input.Subject, HTMLBody: input.Body, Attachments: string(attachmentJSON), SendSeparately: input.SendSeparately, CreatedByUserID: middleware.FromContext(c).ID}
	if mailbox != nil {
		message.FromMailboxID = &mailbox.ID
		message.FromEmail = mailbox.Email
		message.FromName = mailbox.FromName
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&message).Error; err != nil {
			return err
		}
		return replaceRecipients(tx, message.ID, groups)
	})
	if err != nil {
		Internal(c, err)
		return
	}
	applyGroups(&message, groups)
	Created(c, draftView(message))
}
func (h *MarketingHandler) UpdateEmailDraft(c *gin.Context) {
	var message models.EmailMessage
	query := h.DB.Preload("Recipients").Where("id = ? AND folder = ?", c.Param("id"), models.EmailFolderDraft)
	if !isAdmin(c) {
		query = query.Where("created_by_user_id = ?", middleware.FromContext(c).ID)
	}
	if err := query.First(&message).Error; err != nil {
		NotFound(c, "email draft not found")
		return
	}
	var input emailDraftInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	groups, err := recipientGroups(&input, false)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if _, err := h.emailAttachments(input.Attachments, false); err != nil {
		BadRequest(c, err.Error())
		return
	}
	attachmentJSON, _ := json.Marshal(input.Attachments)
	var mailbox *models.SiteMailbox
	if input.FromMailboxID > 0 {
		mailbox, err = h.allowedMailbox(c, input.FromMailboxID)
		if err != nil {
			BadRequest(c, err.Error())
			return
		}
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		updates := map[string]interface{}{"subject": input.Subject, "html_body": input.Body, "attachments": string(attachmentJSON), "send_separately": input.SendSeparately, "from_mailbox_id": nil, "from_email": "", "from_name": ""}
		if mailbox != nil {
			updates["from_mailbox_id"] = mailbox.ID
			updates["from_email"] = mailbox.Email
			updates["from_name"] = mailbox.FromName
		}
		if err := tx.Model(&message).Updates(updates).Error; err != nil {
			return err
		}
		return replaceRecipients(tx, message.ID, groups)
	})
	if err != nil {
		Internal(c, err)
		return
	}
	message.Subject, message.HTMLBody, message.Attachments, message.SendSeparately = input.Subject, input.Body, string(attachmentJSON), input.SendSeparately
	message.FromMailboxID = nil
	message.FromEmail = ""
	message.FromName = ""
	if mailbox != nil {
		message.FromMailboxID = &mailbox.ID
		message.FromEmail = mailbox.Email
		message.FromName = mailbox.FromName
	}
	applyGroups(&message, groups)
	OK(c, draftView(message))
}
func parseEmailID(value string) uint { id, _ := strconv.ParseUint(value, 10, 64); return uint(id) }
func (h *MarketingHandler) DeleteEmailDraft(c *gin.Context) {
	h.moveEmailToTrash(c, []uint{parseEmailID(c.Param("id"))})
}
func (h *MarketingHandler) BatchDeleteEmailDrafts(c *gin.Context) {
	var input struct {
		IDs []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || len(input.IDs) == 0 {
		BadRequest(c, "select at least one email")
		return
	}
	h.moveEmailToTrash(c, input.IDs)
}
func (h *MarketingHandler) moveEmailToTrash(c *gin.Context, ids []uint) {
	if len(ids) == 0 {
		BadRequest(c, "invalid email")
		return
	}
	query := h.DB.Model(&models.EmailMessage{}).Where("id IN ? AND folder IN ?", ids, []string{models.EmailFolderDraft, models.EmailFolderSent})
	if !isAdmin(c) {
		query = query.Where("created_by_user_id = ?", middleware.FromContext(c).ID)
	}
	result := query.Updates(map[string]interface{}{"previous_folder": gorm.Expr("folder"), "folder": models.EmailFolderTrash})
	if result.Error != nil {
		Internal(c, result.Error)
		return
	}
	OK(c, gin.H{"deleted": result.RowsAffected})
}
func (h *MarketingHandler) SendEmailDraft(c *gin.Context) {
	id := parseEmailID(c.Param("id"))
	var message models.EmailMessage
	query := h.DB.Preload("Recipients").Where("id = ? AND folder = ?", id, models.EmailFolderDraft)
	if !isAdmin(c) {
		query = query.Where("created_by_user_id = ?", middleware.FromContext(c).ID)
	}
	if id == 0 || query.First(&message).Error != nil {
		NotFound(c, "email draft not found")
		return
	}
	input := emailDraftInput{Recipients: recipientsOf(message), Cc: recipientsOfKind(message, "cc"), Bcc: recipientsOfKind(message, "bcc"), Subject: message.Subject, Body: message.HTMLBody}
	groups, err := recipientGroups(&input, true)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if message.FromMailboxID == nil {
		BadRequest(c, "select a sending mailbox")
		return
	}
	mailbox, err := h.allowedMailbox(c, *message.FromMailboxID)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	mailer, ok := h.Service.Mailer.(*priceupdates.EmailMailer)
	if !ok {
		Internal(c, fmt.Errorf("mailbox sender unavailable"))
		return
	}
	settings, err := mailer.MailboxSettings(*mailbox)
	if err != nil {
		Internal(c, err)
		return
	}
	attachmentURIs := []string{}
	if err := json.Unmarshal([]byte(message.Attachments), &attachmentURIs); err != nil && message.Attachments != "" {
		BadRequest(c, "invalid attachments")
		return
	}
	attachments, err := h.emailAttachments(attachmentURIs, true)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	now := time.Now()
	deliveries := make([]models.MarketingDelivery, 0)
	for _, email := range append(append(append([]string{}, groups["to"]...), groups["cc"]...), groups["bcc"]...) {
		deliveries = append(deliveries, models.MarketingDelivery{
			Type: models.DeliveryTypeEmailDraft, SourceID: message.ID, Email: email,
			Status: "sending", Attempts: 1,
		})
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&message).Where("folder = ?", models.EmailFolderDraft).
			Updates(map[string]interface{}{"folder": models.EmailFolderSent, "sent_at": now, "from_email": mailbox.Email, "from_name": mailbox.FromName})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("email draft is already being sent")
		}
		return tx.Create(&deliveries).Error
	})
	if err != nil {
		Internal(c, err)
		return
	}
	go h.deliverEmail(context.Background(), deliveries, groups, message.Subject, message.HTMLBody, attachments, settings, message.SendSeparately)
	message.Folder, message.SentAt, message.FromEmail, message.FromName = models.EmailFolderSent, &now, mailbox.Email, mailbox.FromName
	OK(c, draftView(message))
}
func (h *MarketingHandler) deliverEmail(ctx context.Context, deliveries []models.MarketingDelivery, groups map[string][]string, subject, body string, attachments []priceupdates.Attachment, settings priceupdates.EmailSettings, separately bool) {
	mailer := h.Service.Mailer.(*priceupdates.EmailMailer)
	mark := func(delivery models.MarketingDelivery, submissionID string, err error) {
		updates := map[string]interface{}{}
		if err != nil {
			updates["status"] = "failed"
			updates["error_message"] = err.Error()
		} else if submissionID != "" {
			updates["status"] = "sending"
			updates["submission_id"] = submissionID
		} else {
			updates["status"] = "sent"
			updates["sent_at"] = time.Now()
		}
		if updateErr := h.DB.WithContext(ctx).Model(&delivery).Updates(updates).Error; updateErr != nil {
			log.Printf("email draft delivery %d status update failed: %v", delivery.ID, updateErr)
		} else if submissionID != "" {
			var event models.RelaymeEvent
			query := h.DB.WithContext(ctx).Where("submission_id = ? AND LOWER(recipient) = LOWER(?) AND status IN ?", submissionID, delivery.Email, []string{"success", "failed"}).Order("occurred_at DESC, id DESC").First(&event)
			if query.Error == nil {
				if err := applyRelaymeDeliveryStatus(h.DB.WithContext(ctx), submissionID, delivery.Email, event.Status, event.OccurredAt); err != nil {
					log.Printf("email draft delivery %d callback reconciliation failed: %v", delivery.ID, err)
				}
			} else if query.Error != gorm.ErrRecordNotFound {
				log.Printf("email draft delivery %d callback lookup failed: %v", delivery.ID, query.Error)
			}
		}
	}
	if separately {
		for _, delivery := range deliveries {
			pixelURL, err := mailer.TrackingPixelURL(ctx, delivery.TrackingToken)
			submissionID := ""
			if err == nil {
				submissionID, err = mailer.SendWithSettingsResult(settings, priceupdates.Message{To: delivery.Email, Subject: subject, HTML: body, Attachments: attachments, DeliveryToken: delivery.TrackingToken, TrackingPixelURL: pixelURL})
			}
			mark(delivery, submissionID, err)
		}
		return
	}
	to := groups["to"]
	if len(to) == 0 {
		return
	}
	// One message keeps To/Cc visible to recipients while Bcc stays envelope-only.
	pixelURL, err := mailer.TrackingPixelURL(ctx, deliveries[0].TrackingToken)
	submissionID := ""
	if err == nil {
		msg := priceupdates.Message{To: to[0], ToOthers: to[1:], Subject: subject, HTML: body, Attachments: attachments, Cc: groups["cc"], Bcc: groups["bcc"], DeliveryToken: deliveries[0].TrackingToken, TrackingPixelURL: pixelURL}
		submissionID, err = mailer.SendWithSettingsResult(settings, msg)
	}
	for _, delivery := range deliveries {
		mark(delivery, submissionID, err)
	}
}
func (h *MarketingHandler) ListEmailDraftDeliveries(c *gin.Context) {
	if !isAdmin(c) {
		var count int64
		if err := h.DB.Model(&models.EmailMessage{}).Where("id = ? AND created_by_user_id = ?", c.Param("id"), middleware.FromContext(c).ID).Count(&count).Error; err != nil {
			Internal(c, err)
			return
		}
		if count == 0 {
			NotFound(c, "email not found")
			return
		}
	}
	var rows []models.MarketingDelivery
	var total int64
	tx := h.DB.Model(&models.MarketingDelivery{}).Where("type = ? AND source_id = ?", models.DeliveryTypeEmailDraft, c.Param("id"))
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	page, size := Page(c)
	if err := tx.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}
