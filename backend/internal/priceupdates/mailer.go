package priceupdates

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jeason/starpleats/internal/config"
	appcrypto "github.com/jeason/starpleats/internal/crypto"
	"github.com/jeason/starpleats/internal/fileurl"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/siteinfo"
	"gorm.io/gorm"
)

const (
	emailSettingsGroup = "email"
	defaultResendURL   = "https://api.resend.com/emails"
)

var ErrInvalidEmailSettings = errors.New("invalid email settings")

type Message struct {
	To, Subject, HTML, FromName, UnsubscribeURL, UnsubscribePageURL, SettingsURL, DeliveryToken, TrackingPixelURL string
	ToOthers, Cc, Bcc                                                                                             []string
	Attachments                                                                                                   []Attachment
	UnsubscribeLinkIncluded                                                                                       bool
}

type Attachment struct {
	Name    string
	Content []byte
}

type Mailer interface {
	Ready() bool
	Send(Message) error
}

// EmailSettings is both the admin API payload and the redacted settings view.
// Secret values are accepted on save but are always blank when settings are read.
type EmailSettings struct {
	Provider                string `json:"provider"`
	MailboxID               uint   `json:"mailbox_id"`
	FromEmail               string `json:"from_email"`
	FromName                string `json:"from_name"`
	ResendAPIKey            string `json:"resend_api_key,omitempty"`
	ResendAPIKeyConfigured  bool   `json:"resend_api_key_configured"`
	ResendWebhookSecret     string `json:"resend_webhook_secret,omitempty"`
	ResendWebhookConfigured bool   `json:"resend_webhook_configured"`
	SMTPHost                string `json:"smtp_host"`
	SMTPPort                int    `json:"smtp_port"`
	SMTPUsername            string `json:"smtp_username"`
	SMTPPassword            string `json:"smtp_password,omitempty"`
	SMTPPasswordConfigured  bool   `json:"smtp_password_configured"`
	SMTPEncryption          string `json:"smtp_encryption"`
	SMTPSkipTLSVerify       bool   `json:"smtp_skip_tls_verify"`
	RelaymeAPIURL           string `json:"relayme_api_url,omitempty"`
	RelaymeKeyID            string `json:"relayme_key_id,omitempty"`
	RelaymeSecret           string `json:"relayme_secret,omitempty"`
	RelaymeSecretConfigured bool   `json:"relayme_secret_configured"`
}

// EmailMailer loads admin_settings for every send, so changes take effect without
// restarting the server. Environment variables remain a backwards-compatible fallback.
type EmailMailer struct {
	db        *gorm.DB
	cfg       *config.Config
	enc       *appcrypto.Encryptor
	http      *http.Client
	resendURL string
}

func NewEmailMailer(db *gorm.DB, cfg *config.Config) *EmailMailer {
	enc, err := appcrypto.New(cfg.AppEncryptionKey)
	if err != nil {
		panic("crypto.New: " + err.Error())
	}
	return &EmailMailer{
		db:        db,
		cfg:       cfg,
		enc:       enc,
		http:      &http.Client{Timeout: 20 * time.Second},
		resendURL: defaultResendURL,
	}
}

func (m *EmailMailer) Ready() bool {
	settings, err := m.load()
	if err != nil {
		log.Printf("email configuration load failed: %v", err)
		return false
	}
	if err := validateEmailSettings(settings); err != nil {
		log.Printf("email configuration is invalid: %v", err)
		return false
	}
	return true
}

// Settings returns a redacted configuration suitable for the admin UI.
func (m *EmailMailer) Settings() (EmailSettings, error) {
	settings, err := m.loadStored()
	if err != nil {
		return EmailSettings{}, err
	}
	settings.ResendAPIKeyConfigured = settings.ResendAPIKey != ""
	settings.ResendWebhookConfigured = settings.ResendWebhookSecret != ""
	settings.SMTPPasswordConfigured = settings.SMTPPassword != ""
	settings.RelaymeSecretConfigured = settings.RelaymeSecret != ""
	settings.ResendAPIKey = ""
	settings.ResendWebhookSecret = ""
	settings.SMTPPassword = ""
	settings.RelaymeSecret = ""
	return settings, nil
}

// Save validates and persists settings. Blank secret inputs preserve existing secrets.
func (m *EmailMailer) Save(input EmailSettings) (EmailSettings, error) {
	current, err := m.loadStored()
	if err != nil {
		return EmailSettings{}, err
	}
	input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
	input.FromEmail = strings.TrimSpace(input.FromEmail)
	input.FromName = strings.TrimSpace(input.FromName)
	input.ResendAPIKey = strings.TrimSpace(input.ResendAPIKey)
	input.ResendWebhookSecret = strings.TrimSpace(input.ResendWebhookSecret)
	input.SMTPHost = strings.TrimSpace(input.SMTPHost)
	input.SMTPUsername = strings.TrimSpace(input.SMTPUsername)
	input.SMTPEncryption = strings.ToLower(strings.TrimSpace(input.SMTPEncryption))
	input.RelaymeAPIURL = strings.TrimSpace(input.RelaymeAPIURL)
	input.RelaymeKeyID = strings.TrimSpace(input.RelaymeKeyID)
	input.RelaymeSecret = strings.TrimSpace(input.RelaymeSecret)
	if input.SMTPPort == 0 {
		input.SMTPPort = 587
	}
	if input.SMTPEncryption == "" {
		input.SMTPEncryption = "starttls"
	}
	if input.ResendAPIKey == "" {
		input.ResendAPIKey = current.ResendAPIKey
	}
	if input.ResendWebhookSecret == "" {
		input.ResendWebhookSecret = current.ResendWebhookSecret
	}
	if input.SMTPPassword == "" {
		input.SMTPPassword = current.SMTPPassword
	}
	if input.RelaymeSecret == "" {
		input.RelaymeSecret = current.RelaymeSecret
	}
	effective, err := m.resolveMailbox(input)
	if err != nil {
		return EmailSettings{}, fmt.Errorf("%w: %v", ErrInvalidEmailSettings, err)
	}
	if err := validateEmailSettings(effective); err != nil {
		return EmailSettings{}, fmt.Errorf("%w: %v", ErrInvalidEmailSettings, err)
	}

	err = m.db.Transaction(func(tx *gorm.DB) error {
		plain := map[string]string{
			"email.mailbox_id":           strconv.FormatUint(uint64(input.MailboxID), 10),
			"email.relayme_api_url":      input.RelaymeAPIURL,
			"email.relayme_key_id":       input.RelaymeKeyID,
			"email.provider":             input.Provider,
			"email.from_email":           input.FromEmail,
			"email.from_name":            input.FromName,
			"email.smtp_host":            input.SMTPHost,
			"email.smtp_port":            strconv.Itoa(input.SMTPPort),
			"email.smtp_username":        input.SMTPUsername,
			"email.smtp_encryption":      input.SMTPEncryption,
			"email.smtp_skip_tls_verify": strconv.FormatBool(input.SMTPSkipTLSVerify),
		}
		for key, value := range plain {
			if err := m.upsert(tx, key, value, false); err != nil {
				return err
			}
		}
		if strings.TrimSpace(input.ResendAPIKey) != "" {
			if err := m.upsert(tx, "email.resend_api_key", input.ResendAPIKey, true); err != nil {
				return err
			}
		}
		if strings.TrimSpace(input.ResendWebhookSecret) != "" {
			if err := m.upsert(tx, "email.resend_webhook_secret", input.ResendWebhookSecret, true); err != nil {
				return err
			}
		}
		if input.SMTPPassword != "" {
			if err := m.upsert(tx, "email.smtp_password", input.SMTPPassword, true); err != nil {
				return err
			}
		}
		if input.RelaymeSecret != "" {
			if err := m.upsert(tx, "email.relayme_secret", input.RelaymeSecret, true); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return EmailSettings{}, err
	}
	return m.Settings()
}

func (m *EmailMailer) Send(msg Message) error {
	settings, err := m.load()
	if err != nil {
		return err
	}
	return m.SendWithSettings(settings, msg)
}

// SendWithSettings sends with an authorised mailbox configuration without
// changing the system-wide email settings.
func (m *EmailMailer) SendWithSettings(settings EmailSettings, msg Message) error {
	_, err := m.SendWithSettingsResult(settings, msg)
	return err
}

// SendWithSettingsResult returns the Relayme submission ID when the API accepts a message.
func (m *EmailMailer) SendWithSettingsResult(settings EmailSettings, msg Message) (string, error) {
	if err := validateEmailSettings(settings); err != nil {
		return "", fmt.Errorf("email is not configured: %w", err)
	}
	if _, err := parseEmail(msg.To); err != nil {
		return "", err
	}
	if fromName := strings.TrimSpace(msg.FromName); fromName != "" {
		settings.FromName = fromName
	}
	msg, err := m.resolveMessageResources(msg)
	if err != nil {
		return "", err
	}
	var automaticDelivery *models.MarketingDelivery
	if strings.TrimSpace(msg.TrackingPixelURL) == "" && m.db != nil {
		// Senders with an existing delivery pass its pixel URL. Other callers get
		// one delivery record here so the shared mail path remains trackable.
		baseURL, err := siteinfo.PublicURL(context.Background(), m.db)
		if err != nil {
			return "", fmt.Errorf("email open tracking requires the public site URL: %w", err)
		}
		delivery := models.MarketingDelivery{Type: models.DeliveryTypeSystemEmail, Email: msg.To, Status: "sending", Attempts: 1}
		if err := m.db.Create(&delivery).Error; err != nil {
			return "", fmt.Errorf("create email tracking record: %w", err)
		}
		msg.DeliveryToken = delivery.TrackingToken
		msg.TrackingPixelURL = trackingPixelURL(baseURL, delivery.TrackingToken)
		automaticDelivery = &delivery
	}
	msg = withUnsubscribeLink(msg)
	msg = withTrackingPixel(msg)
	var sendErr error
	var submissionID string
	if settings.Provider == "resend" {
		sendErr = m.sendResend(settings, msg)
	} else if settings.Provider == "quguo" {
		submissionID, sendErr = m.sendRelayme(settings, msg)
	} else {
		sendErr = sendSMTP(settings, msg)
	}
	if automaticDelivery != nil {
		updates := map[string]interface{}{"status": "sent", "sent_at": time.Now()}
		if submissionID != "" {
			updates = map[string]interface{}{"status": "sending", "submission_id": submissionID}
		}
		if sendErr != nil {
			updates = map[string]interface{}{"status": "failed", "error_message": sendErr.Error()}
		}
		if err := m.db.Model(automaticDelivery).Updates(updates).Error; err != nil {
			log.Printf("email tracking delivery %d status update failed: %v", automaticDelivery.ID, err)
		}
	}
	return submissionID, sendErr
}

func trackingPixelURL(baseURL, token string) string {
	return strings.TrimRight(baseURL, "/") + "/api/public/marketing/open/" + token + ".gif"
}

// TrackingPixelURL returns the shared GIF endpoint for an existing delivery.
func (m *EmailMailer) TrackingPixelURL(ctx context.Context, token string) (string, error) {
	if m.db == nil {
		return "", errors.New("email database is unavailable")
	}
	baseURL, err := siteinfo.PublicURL(ctx, m.db)
	if err != nil {
		return "", err
	}
	return trackingPixelURL(baseURL, token), nil
}

func (m *EmailMailer) MailboxSettings(row models.SiteMailbox) (EmailSettings, error) {
	password, err := m.enc.Decrypt(row.SMTPPassword)
	if err != nil {
		return EmailSettings{}, err
	}
	apiKey, err := m.enc.Decrypt(row.ResendAPIKey)
	if err != nil {
		return EmailSettings{}, err
	}
	secret, err := m.enc.Decrypt(row.RelaymeSecret)
	if err != nil {
		return EmailSettings{}, err
	}
	keyID := ""
	if row.RelaymeKeyID != nil {
		keyID = *row.RelaymeKeyID
	}
	return EmailSettings{Provider: row.Provider, FromEmail: row.Email, FromName: row.FromName, ResendAPIKey: apiKey, SMTPHost: row.SMTPHost, SMTPPort: row.SMTPPort, SMTPUsername: row.SMTPUsername, SMTPPassword: password, SMTPEncryption: row.SMTPEncryption, SMTPSkipTLSVerify: row.SMTPSkipTLSVerify, RelaymeAPIURL: row.RelaymeAPIURL, RelaymeKeyID: keyID, RelaymeSecret: secret}, nil
}

// resolveMessageResources converts persistent file URIs in an email body to
// public URLs before any delivery provider receives the message. This keeps
// emails portable: recipients cannot resolve local://, oss:// or cdn:// URIs.
// A nil DB is used by lightweight callers and tests that only use environment
// configuration, so there are no persisted file-host settings to apply there.
func (m *EmailMailer) resolveMessageResources(msg Message) (Message, error) {
	if m.db == nil || strings.TrimSpace(msg.HTML) == "" {
		return msg, nil
	}
	settings, err := fileurl.LoadSettings(context.Background(), m.db)
	if err != nil {
		return msg, fmt.Errorf("load public file URL settings: %w", err)
	}
	// The admin editor can preview local files through a relative path, but
	// email recipients need a complete URL. Use the public site URL when the
	// file manager has no dedicated local-file host.
	if settings.PublicURL == "" && fileurl.HasLocalReferences(msg.HTML) {
		publicURL, err := siteinfo.PublicURL(context.Background(), m.db)
		if err != nil {
			return msg, fmt.Errorf("local email resources require a public file or site URL: %w", err)
		}
		settings.PublicURL = strings.TrimRight(publicURL, "/") + settings.PublicPath
	}
	msg.HTML = settings.Resolver().ResolveText(msg.HTML)
	if unresolved := fileurl.LogicalURLs(msg.HTML); len(unresolved) > 0 {
		return msg, fmt.Errorf("email resource has no public URL configured: %s", unresolved[0])
	}
	return msg, nil
}

// withTrackingPixel is the final shared envelope guard. Tracked delivery
// services prepare links first; this ensures a template cannot omit its pixel.
func withTrackingPixel(msg Message) Message {
	trackingURL := strings.TrimSpace(msg.TrackingPixelURL)
	if trackingURL == "" {
		return msg
	}
	escapedURL := html.EscapeString(trackingURL)
	pixel := `<img src="` + escapedURL + `" width="1" height="1" alt="" style="display:block;width:1px;height:1px;border:0" />`
	if strings.Contains(msg.HTML, "{{tracking_pixel}}") {
		msg.HTML = strings.ReplaceAll(msg.HTML, "{{tracking_pixel}}", pixel)
		return msg
	}
	if strings.Contains(msg.HTML, trackingURL) || strings.Contains(msg.HTML, escapedURL) {
		return msg
	}
	msg.HTML += pixel
	return msg
}

func (m *EmailMailer) ResendWebhookSecret() (string, error) {
	settings, err := m.load()
	return settings.ResendWebhookSecret, err
}

// withUnsubscribeLink is the shared envelope step for every delivery channel.
// Business templates may position both management links themselves; otherwise
// a consistent footer is appended before either Resend or SMTP receives the mail.
func withUnsubscribeLink(msg Message) Message {
	managementURL := strings.TrimSpace(msg.SettingsURL)
	if managementURL == "" {
		managementURL = strings.TrimSpace(msg.UnsubscribeURL)
	}
	if managementURL == "" || msg.UnsubscribeLinkIncluded {
		return msg
	}
	unsubscribePageURL := strings.TrimSpace(msg.UnsubscribePageURL)
	if unsubscribePageURL == "" {
		unsubscribePageURL = managementURL
	}
	escapedURL := html.EscapeString(managementURL)
	escapedUnsubscribeURL := html.EscapeString(unsubscribePageURL)
	replacedPlaceholder := false
	if strings.Contains(msg.HTML, "{{unsubscribe_url}}") {
		msg.HTML = strings.ReplaceAll(msg.HTML, "{{unsubscribe_url}}", escapedUnsubscribeURL)
		replacedPlaceholder = true
	}
	if strings.Contains(msg.HTML, "{{settings_url}}") {
		msg.HTML = strings.ReplaceAll(msg.HTML, "{{settings_url}}", escapedURL)
		replacedPlaceholder = true
	}
	if replacedPlaceholder {
		return msg
	}
	if strings.Contains(msg.HTML, managementURL) || strings.Contains(msg.HTML, escapedURL) {
		return msg
	}
	msg.HTML += `<hr style="border:0;border-top:1px solid #e5e7eb;margin:32px 0 16px">` +
		`<p style="color:#64748b;font-size:12px"><a href="` + escapedUnsubscribeURL + `">Unsubscribe</a>` +
		`<span style="color:#cbd5e1"> &nbsp;·&nbsp; </span><a href="` + escapedURL + `">Email settings</a></p>`
	return msg
}

func (m *EmailMailer) load() (EmailSettings, error) {
	settings, err := m.loadStored()
	if err != nil {
		return EmailSettings{}, err
	}
	return m.resolveMailbox(settings)
}

func (m *EmailMailer) resolveMailbox(settings EmailSettings) (EmailSettings, error) {
	if settings.MailboxID == 0 {
		return settings, nil
	}
	if m.db == nil {
		return EmailSettings{}, errors.New("本站邮箱数据库不可用")
	}
	var row models.SiteMailbox
	if err := m.db.Where("id = ? AND enabled = ?", settings.MailboxID, true).First(&row).Error; err != nil {
		return EmailSettings{}, errors.New("选定的本站邮箱已删除、停用或无法读取，请重新选择")
	}
	if row.Provider != settings.Provider {
		return EmailSettings{}, errors.New("本站邮箱的发送方式已变更，请重新选择发送方式和邮箱")
	}
	resolved, err := m.MailboxSettings(row)
	if err != nil {
		return EmailSettings{}, err
	}
	resolved.MailboxID = row.ID
	resolved.ResendWebhookSecret = settings.ResendWebhookSecret
	return resolved, nil
}

func (m *EmailMailer) loadStored() (EmailSettings, error) {
	provider := strings.ToLower(strings.TrimSpace(m.cfg.EmailProvider))
	if provider == "" {
		if m.cfg.ResendAPIKey != "" {
			provider = "resend"
		} else {
			provider = "smtp"
		}
	}
	settings := EmailSettings{
		Provider:            provider,
		FromEmail:           m.cfg.SMTPFrom,
		FromName:            m.cfg.SMTPFromName,
		ResendAPIKey:        m.cfg.ResendAPIKey,
		ResendWebhookSecret: m.cfg.ResendWebhookSecret,
		SMTPHost:            m.cfg.SMTPHost,
		SMTPPort:            m.cfg.SMTPPort,
		SMTPUsername:        m.cfg.SMTPUsername,
		SMTPPassword:        m.cfg.SMTPPassword,
		SMTPEncryption:      "starttls",
	}
	if settings.SMTPPort == 465 {
		settings.SMTPEncryption = "tls"
	}
	if settings.SMTPPort == 0 {
		settings.SMTPPort = 587
	}
	if m.db == nil {
		return settings, nil
	}
	var rows []models.SEOSetting
	if err := m.db.Where("group_name = ?", emailSettingsGroup).Find(&rows).Error; err != nil {
		return EmailSettings{}, fmt.Errorf("load email settings: %w", err)
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		value := row.Value
		if row.IsSecret && row.Encrypted != "" {
			decrypted, err := m.enc.Decrypt(row.Encrypted)
			if err != nil {
				// A secret encrypted with a previous APP_ENCRYPTION_KEY cannot be
				// recovered here, but it must not prevent the admin from replacing it.
				// Keep the value unavailable and let Save overwrite it when a new
				// secret is supplied.
				log.Printf("email secret unavailable for %s: %v", row.Key, err)
				value = ""
			} else {
				value = decrypted
			}
		}
		values[row.Key] = value
	}
	assign := func(key string, target *string) {
		if value, ok := values[key]; ok {
			*target = value
		}
	}
	assignSecret := func(key string, target *string) {
		if value := values[key]; value != "" {
			*target = value
		}
	}
	assign("email.provider", &settings.Provider)
	if value := values["email.mailbox_id"]; value != "" {
		id, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			return EmailSettings{}, fmt.Errorf("invalid saved mailbox ID: %w", err)
		}
		settings.MailboxID = uint(id)
	}
	assign("email.relayme_api_url", &settings.RelaymeAPIURL)
	assign("email.relayme_key_id", &settings.RelaymeKeyID)
	assignSecret("email.relayme_secret", &settings.RelaymeSecret)
	assign("email.from_email", &settings.FromEmail)
	assign("email.from_name", &settings.FromName)
	assignSecret("email.resend_api_key", &settings.ResendAPIKey)
	assignSecret("email.resend_webhook_secret", &settings.ResendWebhookSecret)
	assign("email.smtp_host", &settings.SMTPHost)
	assign("email.smtp_username", &settings.SMTPUsername)
	assignSecret("email.smtp_password", &settings.SMTPPassword)
	assign("email.smtp_encryption", &settings.SMTPEncryption)
	if value, ok := values["email.smtp_port"]; ok {
		port, err := strconv.Atoi(value)
		if err != nil {
			return EmailSettings{}, fmt.Errorf("invalid saved SMTP port: %w", err)
		}
		settings.SMTPPort = port
	}
	if value, ok := values["email.smtp_skip_tls_verify"]; ok {
		if skip, err := strconv.ParseBool(value); err == nil {
			settings.SMTPSkipTLSVerify = skip
		}
	}
	return settings, nil
}

func (m *EmailMailer) upsert(tx *gorm.DB, key, value string, secret bool) error {
	var row models.SEOSetting
	result := tx.Unscoped().Where("`key` = ?", key).First(&row)
	if result.Error != nil && !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return result.Error
	}
	updates := map[string]interface{}{
		"group_name": emailSettingsGroup,
		"is_secret":  secret,
		"deleted_at": nil,
	}
	if secret {
		encrypted, err := m.enc.Encrypt(value)
		if err != nil {
			return err
		}
		updates["value"] = ""
		updates["encrypted"] = encrypted
	} else {
		updates["value"] = value
		updates["encrypted"] = ""
	}
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		row = models.SEOSetting{Key: key, Group: emailSettingsGroup, IsSecret: secret}
		if secret {
			row.Encrypted = updates["encrypted"].(string)
		} else {
			row.Value = value
		}
		return tx.Create(&row).Error
	}
	return tx.Unscoped().Model(&row).Updates(updates).Error
}

func validateEmailSettings(settings EmailSettings) error {
	if settings.Provider != "resend" && settings.Provider != "smtp" && settings.Provider != "quguo" {
		return errors.New("发送方式必须是 Resend、SMTP 或趣果邮箱")
	}
	if _, err := parseEmail(settings.FromEmail); err != nil {
		return fmt.Errorf("发件邮箱无效: %w", err)
	}
	if settings.Provider == "resend" {
		if strings.TrimSpace(settings.ResendAPIKey) == "" {
			return errors.New("Resend API Key 不能为空")
		}
		if settings.ResendWebhookSecret != "" && !strings.HasPrefix(settings.ResendWebhookSecret, "whsec_") {
			return errors.New("Resend Webhook Signing Secret 必须以 whsec_ 开头")
		}
		return nil
	}
	if settings.Provider == "quguo" {
		parsed, err := url.Parse(settings.RelaymeAPIURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
			return errors.New("Relayme Postmaster 地址必须是 HTTP 或 HTTPS 根地址")
		}
		if strings.TrimSpace(settings.RelaymeKeyID) == "" || strings.TrimSpace(settings.RelaymeSecret) == "" {
			return errors.New("Relayme Key ID 和客户端密钥不能为空")
		}
		return nil
	}
	if strings.TrimSpace(settings.SMTPHost) == "" {
		return errors.New("SMTP 服务器不能为空")
	}
	if settings.SMTPPort < 1 || settings.SMTPPort > 65535 {
		return errors.New("SMTP 端口必须在 1-65535 之间")
	}
	switch settings.SMTPEncryption {
	case "tls", "starttls", "none":
	default:
		return errors.New("SMTP 加密方式无效")
	}
	return nil
}

func parseEmail(value string) (*mail.Address, error) {
	value = strings.TrimSpace(value)
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return nil, errors.New("邮箱地址格式不正确")
	}
	return address, nil
}

func (m *EmailMailer) sendResend(settings EmailSettings, msg Message) error {
	fromAddress := mail.Address{Name: settings.FromName, Address: settings.FromEmail}
	from := fromAddress.String()
	payload := struct {
		From        string              `json:"from"`
		To          []string            `json:"to"`
		Cc          []string            `json:"cc,omitempty"`
		Bcc         []string            `json:"bcc,omitempty"`
		Subject     string              `json:"subject"`
		HTML        string              `json:"html"`
		Headers     map[string]string   `json:"headers,omitempty"`
		Tags        []map[string]string `json:"tags,omitempty"`
		Attachments []struct {
			Filename string `json:"filename"`
			Content  string `json:"content"`
		} `json:"attachments,omitempty"`
	}{From: from, To: append([]string{msg.To}, msg.ToOthers...), Cc: msg.Cc, Bcc: msg.Bcc, Subject: msg.Subject, HTML: msg.HTML}
	for _, attachment := range msg.Attachments {
		payload.Attachments = append(payload.Attachments, struct {
			Filename string `json:"filename"`
			Content  string `json:"content"`
		}{Filename: attachment.Name, Content: base64.StdEncoding.EncodeToString(attachment.Content)})
	}
	if msg.DeliveryToken != "" {
		payload.Tags = []map[string]string{{"name": "delivery_token", "value": msg.DeliveryToken}}
	}
	if msg.UnsubscribeURL != "" {
		payload.Headers = map[string]string{
			"List-Unsubscribe":      "<" + msg.UnsubscribeURL + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, m.resendURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+settings.ResendAPIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.http.Do(req)
	if err != nil {
		return fmt.Errorf("Resend request failed: %w", err)
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(string(responseBody))
		if message == "" {
			message = resp.Status
		}
		return fmt.Errorf("Resend returned %s: %s", resp.Status, message)
	}
	return nil
}

func (m *EmailMailer) sendRelayme(settings EmailSettings, msg Message) (string, error) {
	payload := struct {
		From        string            `json:"from"`
		To          []string          `json:"to"`
		Cc          []string          `json:"cc,omitempty"`
		Bcc         []string          `json:"bcc,omitempty"`
		Subject     string            `json:"subject"`
		HTML        string            `json:"html,omitempty"`
		Headers     map[string]string `json:"headers,omitempty"`
		Attachments []struct {
			Filename string `json:"filename"`
			Content  string `json:"content"`
		} `json:"attachments,omitempty"`
	}{From: (&mail.Address{Name: settings.FromName, Address: settings.FromEmail}).String(), To: append([]string{msg.To}, msg.ToOthers...), Cc: msg.Cc, Bcc: msg.Bcc, Subject: msg.Subject, HTML: msg.HTML}
	if msg.UnsubscribeURL != "" {
		payload.Headers = map[string]string{"List-Unsubscribe": "<" + msg.UnsubscribeURL + ">", "List-Unsubscribe-Post": "List-Unsubscribe=One-Click"}
	}
	for _, attachment := range msg.Attachments {
		payload.Attachments = append(payload.Attachments, struct {
			Filename string `json:"filename"`
			Content  string `json:"content"`
		}{Filename: attachment.Name, Content: base64.StdEncoding.EncodeToString(attachment.Content)})
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(settings.RelaymeAPIURL, "/")+"/api/external/v1/emails", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+settings.RelaymeKeyID+"."+settings.RelaymeSecret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("Relayme request failed: %w", err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", fmt.Errorf("read Relayme response: %w", err)
	}
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("Relayme returned %s: %s", resp.Status, strings.TrimSpace(string(responseBody)))
	}
	var accepted struct {
		ID             string `json:"id"`
		Object         string `json:"object"`
		Status         string `json:"status"`
		DeliveryStatus string `json:"delivery_status"`
	}
	if err := json.Unmarshal(responseBody, &accepted); err != nil || accepted.ID == "" || accepted.Object != "email" || accepted.Status != "accepted" {
		return "", errors.New("Relayme returned an invalid acceptance response")
	}
	return accepted.ID, nil
}

func sendSMTP(settings EmailSettings, msg Message) error {
	addr := net.JoinHostPort(settings.SMTPHost, strconv.Itoa(settings.SMTPPort))
	dialer := &net.Dialer{Timeout: 20 * time.Second}
	tlsCfg := &tls.Config{ServerName: settings.SMTPHost, MinVersion: tls.VersionTLS12}
	// Allow skipping certificate verification for SMTP hosts that use IP
	// addresses (cert SANs are domain-bound) or self-signed certificates.
	// Defaults to false — opt-in via admin email settings.
	if settings.SMTPSkipTLSVerify {
		tlsCfg.InsecureSkipVerify = true
	}
	var (
		conn net.Conn
		err  error
	)
	if settings.SMTPEncryption == "tls" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connect SMTP server: %w", err)
	}
	// smtp.NewClient detects implicit TLS via a concrete *tls.Conn. Wrapping
	// that connection makes PlainAuth reject an actually encrypted session.
	// Keep the TLS connection intact and bound the overall SMTP exchange.
	if settings.SMTPEncryption == "tls" {
		if err := conn.SetDeadline(time.Now().Add(3 * time.Minute)); err != nil {
			_ = conn.Close()
			return fmt.Errorf("set SMTP deadline: %w", err)
		}
	} else {
		// For STARTTLS and plain SMTP, refresh the idle deadline on each I/O.
		conn = &smtpTimeoutConn{Conn: conn, idle: 60 * time.Second, expires: time.Now().Add(3 * time.Minute)}
	}
	client, err := smtp.NewClient(conn, settings.SMTPHost)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("SMTP greeting: %w", err)
	}
	defer client.Close()
	if err := client.Hello("localhost"); err != nil {
		return fmt.Errorf("SMTP EHLO/HELO: %w", err)
	}
	if settings.SMTPEncryption == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP server does not support STARTTLS")
		}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("SMTP STARTTLS negotiation: %w", err)
		}
	}
	if settings.SMTPUsername != "" {
		auth := smtp.PlainAuth("", settings.SMTPUsername, settings.SMTPPassword, settings.SMTPHost)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP authentication: %w", err)
		}
	}
	body := smtpMessage(settings, msg)
	if err := client.Mail(settings.FromEmail); err != nil {
		return fmt.Errorf("SMTP MAIL FROM: %w", err)
	}
	for _, recipient := range append(append(append([]string{msg.To}, msg.ToOthers...), msg.Cc...), msg.Bcc...) {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("SMTP RCPT TO: %w", err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA command: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		_ = w.Close()
		return fmt.Errorf("SMTP DATA write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("SMTP DATA acceptance: %w", err)
	}
	// DATA Close has already read the server's 250 acceptance. Some SMTP
	// servers close the connection before replying to QUIT; that cannot undo
	// the accepted message and must not be reported as a delivery failure.
	if err := client.Quit(); err != nil {
		log.Printf("SMTP message accepted but QUIT failed: %v", err)
	}
	return nil
}

type smtpTimeoutConn struct {
	net.Conn
	idle    time.Duration
	expires time.Time
}

func (c *smtpTimeoutConn) deadline() time.Time {
	deadline := time.Now().Add(c.idle)
	if deadline.After(c.expires) {
		return c.expires
	}
	return deadline
}

func (c *smtpTimeoutConn) Read(data []byte) (int, error) {
	if err := c.Conn.SetReadDeadline(c.deadline()); err != nil {
		return 0, err
	}
	return c.Conn.Read(data)
}

func (c *smtpTimeoutConn) Write(data []byte) (int, error) {
	if err := c.Conn.SetWriteDeadline(c.deadline()); err != nil {
		return 0, err
	}
	return c.Conn.Write(data)
}

func smtpMessage(settings EmailSettings, msg Message) []byte {
	from := mail.Address{Name: settings.FromName, Address: settings.FromEmail}
	subject := strings.NewReplacer("\r", "", "\n", "").Replace(msg.Subject)
	headers := []string{
		"From: " + from.String(), "To: " + strings.Join(append([]string{msg.To}, msg.ToOthers...), ", "),
		"Subject: " + mime.QEncoding.Encode("UTF-8", subject),
		"MIME-Version: 1.0",
		"Date: " + time.Now().Format(time.RFC1123Z),
	}
	if len(msg.Cc) > 0 {
		headers = append(headers, "Cc: "+strings.Join(msg.Cc, ", "))
	}
	if msg.UnsubscribeURL != "" {
		headers = append(headers, "List-Unsubscribe: <"+msg.UnsubscribeURL+">", "List-Unsubscribe-Post: List-Unsubscribe=One-Click")
	}
	if len(msg.Attachments) == 0 {
		return []byte(strings.Join(append(headers, "Content-Type: text/html; charset=UTF-8"), "\r\n") + "\r\n\r\n" + msg.HTML)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_, _ = body.WriteString("\r\n")
	htmlPart, _ := writer.CreatePart(map[string][]string{"Content-Type": {"text/html; charset=UTF-8"}})
	_, _ = htmlPart.Write([]byte(msg.HTML))
	for _, attachment := range msg.Attachments {
		name := strings.NewReplacer("\r", "", "\n", "", "\"", "").Replace(attachment.Name)
		contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		part, _ := writer.CreatePart(map[string][]string{
			"Content-Type":              {contentType},
			"Content-Disposition":       {"attachment; filename*=UTF-8''" + url.PathEscape(name)},
			"Content-Transfer-Encoding": {"base64"},
		})
		encoded := base64.StdEncoding.EncodeToString(attachment.Content)
		for len(encoded) > 76 {
			_, _ = io.WriteString(part, encoded[:76]+"\r\n")
			encoded = encoded[76:]
		}
		_, _ = io.WriteString(part, encoded)
	}
	_ = writer.Close()
	headers = append(headers, "Content-Type: multipart/mixed; boundary="+strconv.Quote(writer.Boundary()))
	return append([]byte(strings.Join(headers, "\r\n")+"\r\n"), body.Bytes()...)
}

// SMTPMailer preserves the former environment-only constructor for integrations
// that instantiate it directly. New application code uses EmailMailer.
type SMTPMailer struct{ cfg *config.Config }

func NewSMTPMailer(cfg *config.Config) *SMTPMailer { return &SMTPMailer{cfg: cfg} }
func (m *SMTPMailer) Ready() bool                  { return m.cfg.SMTPHost != "" && m.cfg.SMTPFrom != "" }
func (m *SMTPMailer) Send(msg Message) error {
	settings := EmailSettings{
		Provider: "smtp", FromEmail: m.cfg.SMTPFrom, FromName: m.cfg.SMTPFromName,
		SMTPHost: m.cfg.SMTPHost, SMTPPort: m.cfg.SMTPPort, SMTPUsername: m.cfg.SMTPUsername,
		SMTPPassword: m.cfg.SMTPPassword, SMTPEncryption: "starttls",
	}
	if settings.SMTPPort == 465 {
		settings.SMTPEncryption = "tls"
	}
	if err := validateEmailSettings(settings); err != nil {
		return err
	}
	if _, err := parseEmail(msg.To); err != nil {
		return err
	}
	if fromName := strings.TrimSpace(msg.FromName); fromName != "" {
		settings.FromName = fromName
	}
	msg = withUnsubscribeLink(msg)
	msg = withTrackingPixel(msg)
	return sendSMTP(settings, msg)
}
