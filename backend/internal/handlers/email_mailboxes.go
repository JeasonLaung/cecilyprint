package handlers

import (
	"encoding/hex"
	"net/http"
	"net/mail"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	appcrypto "github.com/jeason/starpleats/internal/crypto"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/priceupdates"
	"gorm.io/gorm"
)

type EmailMailboxHandler struct {
	DB     *gorm.DB
	enc    *appcrypto.Encryptor
	mailer *priceupdates.EmailMailer
}

func NewEmailMailboxHandler(db *gorm.DB, key string, mailer *priceupdates.EmailMailer) *EmailMailboxHandler {
	enc, err := appcrypto.New(key)
	if err != nil {
		panic(err)
	}
	return &EmailMailboxHandler{DB: db, enc: enc, mailer: mailer}
}

// TestSend exercises the same mailbox record and transport as a manual email.
func (h *EmailMailboxHandler) TestSend(c *gin.Context) {
	if !isAdmin(c) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var input struct {
		To string `json:"to" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "请输入测试收件邮箱")
		return
	}
	input.To = strings.TrimSpace(input.To)
	address, err := mail.ParseAddress(input.To)
	if err != nil || address.Address != input.To {
		BadRequest(c, "测试收件邮箱格式不正确")
		return
	}
	var mailbox models.SiteMailbox
	if err := h.DB.Where("id = ? AND enabled = ?", c.Param("id"), true).First(&mailbox).Error; err != nil {
		NotFound(c, "本站邮箱不可用")
		return
	}
	settings, err := h.mailer.MailboxSettings(mailbox)
	if err != nil {
		Internal(c, err)
		return
	}
	msg := priceupdates.Message{To: input.To, Subject: "本站邮箱发送测试", HTML: "<p>这是一封来自 Starpleats 本站邮箱的测试邮件。</p>"}
	submissionID, err := h.mailer.SendWithSettingsResult(settings, msg)
	if err != nil {
		Err(c, http.StatusBadGateway, 502, "本站邮箱测试失败："+err.Error())
		return
	}
	OK(c, gin.H{"accepted": true, "to": input.To, "submission_id": submissionID})
}

type mailboxInput struct {
	Name              string `json:"name"`
	Email             string `json:"email"`
	FromName          string `json:"from_name"`
	Provider          string `json:"provider"`
	ResendAPIKey      string `json:"resend_api_key"`
	SMTPHost          string `json:"smtp_host"`
	SMTPUsername      string `json:"smtp_username"`
	SMTPPassword      string `json:"smtp_password"`
	SMTPEncryption    string `json:"smtp_encryption"`
	SMTPPort          int    `json:"smtp_port"`
	SMTPSkipTLSVerify bool   `json:"smtp_skip_tls_verify"`
	IMAPHost          string `json:"imap_host"`
	IMAPPort          int    `json:"imap_port"`
	IMAPUsername      string `json:"imap_username"`
	IMAPPassword      string `json:"imap_password"`
	IMAPEncryption    string `json:"imap_encryption"`
	IMAPCertSHA256    string `json:"imap_cert_sha256"`
	RelaymeKeyID      string `json:"relayme_key_id"`
	RelaymeSecret     string `json:"relayme_secret"`
	RelaymeAPIURL     string `json:"relayme_api_url"`
	Enabled           bool   `json:"enabled"`
}
type mailboxView struct {
	models.SiteMailbox
	ResendAPIKeyConfigured  bool   `json:"resend_api_key_configured"`
	SMTPPasswordConfigured  bool   `json:"smtp_password_configured"`
	IMAPPasswordConfigured  bool   `json:"imap_password_configured"`
	RelaymeSecretConfigured bool   `json:"relayme_secret_configured"`
	UserIDs                 []uint `json:"user_ids,omitempty"`
}

func isAdmin(c *gin.Context) bool {
	for _, role := range middleware.FromContext(c).Roles {
		if role == "admin" {
			return true
		}
	}
	return false
}
func (h *EmailMailboxHandler) view(row models.SiteMailbox, users bool) mailboxView {
	v := mailboxView{SiteMailbox: row, ResendAPIKeyConfigured: row.ResendAPIKey != "", SMTPPasswordConfigured: row.SMTPPassword != "", IMAPPasswordConfigured: row.IMAPPassword != "", RelaymeSecretConfigured: row.RelaymeSecret != ""}
	v.ResendAPIKey = ""
	v.SMTPPassword = ""
	v.IMAPPassword = ""
	v.RelaymeSecret = ""
	if users {
		for _, b := range row.Bindings {
			v.UserIDs = append(v.UserIDs, b.UserID)
		}
	}
	return v
}
func (h *EmailMailboxHandler) List(c *gin.Context) {
	admin := isAdmin(c)
	var rows []models.SiteMailbox
	q := h.DB.Where("enabled = ?", true)
	if admin {
		q = h.DB
	}
	if err := q.Preload("Bindings").Order("name,id").Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	user := middleware.FromContext(c)
	out := []mailboxView{}
	for _, row := range rows {
		if admin || bound(row.Bindings, user.ID) {
			out = append(out, h.view(row, admin))
		}
	}
	OK(c, gin.H{"list": out})
}
func bound(rows []models.SiteMailboxBinding, id uint) bool {
	for _, row := range rows {
		if row.UserID == id {
			return true
		}
	}
	return false
}
func (h *EmailMailboxHandler) Save(c *gin.Context) {
	if !isAdmin(c) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var in mailboxInput
	if err := c.ShouldBindJSON(&in); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	var row models.SiteMailbox
	if id := parseEmailID(c.Param("id")); id > 0 {
		if err := h.DB.First(&row, id).Error; err != nil {
			NotFound(c, "site mailbox not found")
			return
		}
	}
	if err := applyMailbox(&row, in, h.enc); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if row.ID == 0 {
		if err := h.DB.Create(&row).Error; err != nil {
			Internal(c, err)
			return
		}
	} else if err := h.DB.Save(&row).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, h.view(row, true))
}
func applyMailbox(row *models.SiteMailbox, in mailboxInput, enc *appcrypto.Encryptor) error {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	addr, err := mail.ParseAddress(in.Email)
	if err != nil || addr.Address != in.Email {
		return errInvalid("invalid mailbox email")
	}
	row.Name = strings.TrimSpace(in.Name)
	row.Email = in.Email
	row.FromName = strings.TrimSpace(in.FromName)
	row.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	row.SMTPHost = strings.TrimSpace(in.SMTPHost)
	row.SMTPUsername = strings.TrimSpace(in.SMTPUsername)
	row.SMTPPort = in.SMTPPort
	row.SMTPEncryption = strings.ToLower(strings.TrimSpace(in.SMTPEncryption))
	row.SMTPSkipTLSVerify = in.SMTPSkipTLSVerify
	row.Enabled = in.Enabled
	row.IMAPHost = strings.TrimSpace(in.IMAPHost)
	row.IMAPPort = in.IMAPPort
	row.IMAPUsername = strings.TrimSpace(in.IMAPUsername)
	row.IMAPEncryption = strings.ToLower(strings.TrimSpace(in.IMAPEncryption))
	row.IMAPCertSHA256 = strings.ToLower(strings.TrimSpace(in.IMAPCertSHA256))
	if row.IMAPCertSHA256 != "" {
		decoded, err := hex.DecodeString(row.IMAPCertSHA256)
		if err != nil || len(decoded) != 32 {
			return errInvalid("IMAP certificate SHA-256 must be 64 hexadecimal characters")
		}
	}
	row.RelaymeAPIURL = strings.TrimRight(strings.TrimSpace(in.RelaymeAPIURL), "/")
	keyID := strings.TrimSpace(in.RelaymeKeyID)
	row.RelaymeKeyID = nil
	if keyID != "" {
		row.RelaymeKeyID = &keyID
	}
	if row.IMAPHost != "" && (row.IMAPPort < 1 || row.IMAPPort > 65535 || row.IMAPUsername == "" || (row.IMAPEncryption != "tls" && row.IMAPEncryption != "starttls")) {
		return errInvalid("complete IMAP settings with TLS or STARTTLS")
	}
	if (row.RelaymeKeyID == nil) != (row.IMAPHost == "") {
		return errInvalid("configure Relayme key ID and IMAP together")
	}
	if row.Name == "" {
		row.Name = row.Email
	}
	if row.Provider != "smtp" && row.Provider != "resend" && row.Provider != "quguo" {
		return errInvalid("provider must be smtp, resend or quguo")
	}
	if row.Provider == "smtp" && (row.SMTPHost == "" || row.SMTPPort < 1 || row.SMTPPort > 65535) {
		return errInvalid("complete SMTP settings")
	}
	if row.Provider == "smtp" && row.SMTPEncryption != "tls" && row.SMTPEncryption != "starttls" && row.SMTPEncryption != "none" {
		return errInvalid("invalid SMTP encryption")
	}
	if in.ResendAPIKey != "" {
		value, e := enc.Encrypt(strings.TrimSpace(in.ResendAPIKey))
		if e != nil {
			return e
		}
		row.ResendAPIKey = value
	}
	if in.SMTPPassword != "" {
		value, e := enc.Encrypt(in.SMTPPassword)
		if e != nil {
			return e
		}
		row.SMTPPassword = value
	}
	if in.IMAPPassword != "" {
		value, e := enc.Encrypt(in.IMAPPassword)
		if e != nil {
			return e
		}
		row.IMAPPassword = value
	}
	if in.RelaymeSecret != "" {
		value, e := enc.Encrypt(strings.TrimSpace(in.RelaymeSecret))
		if e != nil {
			return e
		}
		row.RelaymeSecret = value
	}
	if row.RelaymeKeyID != nil && (row.RelaymeSecret == "" || row.IMAPPassword == "") {
		return errInvalid("enter Relayme secret and IMAP password")
	}
	if row.Provider == "resend" && row.ResendAPIKey == "" {
		return errInvalid("enter a Resend API key")
	}
	if row.Provider == "quguo" && (row.RelaymeKeyID == nil || row.RelaymeSecret == "" || row.RelaymeAPIURL == "") {
		return errInvalid("enter Relayme API URL, key ID and client secret")
	}
	if row.Provider == "quguo" {
		parsed, err := url.Parse(row.RelaymeAPIURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
			return errInvalid("Relayme Postmaster URL must be an HTTP or HTTPS root address")
		}
	}
	return nil
}

type inputError string

func (e inputError) Error() string { return string(e) }
func errInvalid(s string) error    { return inputError(s) }
func (h *EmailMailboxHandler) Delete(c *gin.Context) {
	if !isAdmin(c) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	id := parseEmailID(c.Param("id"))
	if id == 0 {
		BadRequest(c, "invalid mailbox")
		return
	}
	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("mailbox_id = ?", id).Delete(&models.SiteMailboxBinding{}).Error; err != nil {
			return err
		}
		return tx.Unscoped().Delete(&models.SiteMailbox{}, id).Error
	}); err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}
func (h *EmailMailboxHandler) Bind(c *gin.Context) {
	if !isAdmin(c) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	id := parseEmailID(c.Param("id"))
	if id == 0 {
		BadRequest(c, "invalid mailbox")
		return
	}
	var input struct {
		UserIDs []uint `json:"user_ids"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	var mailbox models.SiteMailbox
	if err := h.DB.First(&mailbox, id).Error; err != nil {
		NotFound(c, "site mailbox not found")
		return
	}
	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("mailbox_id = ?", id).Delete(&models.SiteMailboxBinding{}).Error; err != nil {
			return err
		}
		rows := make([]models.SiteMailboxBinding, 0, len(input.UserIDs))
		for _, userID := range input.UserIDs {
			if userID > 0 {
				rows = append(rows, models.SiteMailboxBinding{MailboxID: id, UserID: userID})
			}
		}
		if len(rows) > 0 {
			return tx.Create(&rows).Error
		}
		return nil
	}); err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"updated": true})
}

type EmailContactHandler struct{ DB *gorm.DB }

func NewEmailContactHandler(db *gorm.DB) *EmailContactHandler { return &EmailContactHandler{DB: db} }
func (h *EmailContactHandler) List(c *gin.Context) {
	var rows []models.EmailContact
	q := strings.TrimSpace(c.Query("q"))
	tx := h.DB.Order("name,email")
	if q != "" {
		tx = tx.Where("name LIKE ? OR email LIKE ?", "%"+q+"%", "%"+q+"%")
	}
	if err := tx.Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"list": rows})
}
func (h *EmailContactHandler) Recent(c *gin.Context) {
	type recentContact struct {
		Email    string
		Name     string
		LastUsed string
	}
	rows := make([]recentContact, 0)
	if err := h.DB.Raw("SELECT r.email, MAX(r.name) AS name, MAX(m.sent_at) AS last_used FROM email_recipients r JOIN email_messages m ON m.id=r.message_id WHERE m.direction=? AND m.folder=? AND m.created_by_user_id=? AND m.sent_at IS NOT NULL GROUP BY r.email ORDER BY last_used DESC LIMIT 30", models.EmailDirectionOutbound, models.EmailFolderSent, middleware.FromContext(c).ID).Scan(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"list": rows})
}
func (h *EmailContactHandler) Save(c *gin.Context) {
	var input models.EmailContact
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	if a, e := mail.ParseAddress(input.Email); e != nil || a.Address != input.Email {
		BadRequest(c, "invalid contact email")
		return
	}
	var row models.EmailContact
	id := parseEmailID(c.Param("id"))
	if id > 0 {
		if err := h.DB.First(&row, id).Error; err != nil {
			NotFound(c, "contact not found")
			return
		}
	}
	row.Name = strings.TrimSpace(input.Name)
	row.Email = input.Email
	row.Notes = strings.TrimSpace(input.Notes)
	if row.ID == 0 {
		if err := h.DB.Create(&row).Error; err != nil {
			Internal(c, err)
			return
		}
	} else {
		if err := h.DB.Save(&row).Error; err != nil {
			Internal(c, err)
			return
		}
	}
	OK(c, row)
}
func (h *EmailContactHandler) Delete(c *gin.Context) {
	if err := h.DB.Unscoped().Delete(&models.EmailContact{}, parseEmailID(c.Param("id"))).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}
