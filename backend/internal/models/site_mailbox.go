package models

// SiteMailbox is a reusable, administrator-managed sending identity. Secrets
// are encrypted by the mailbox handler before they are persisted.
type SiteMailbox struct {
	Base
	Name              string               `gorm:"size:100;not null" json:"name"`
	Email             string               `gorm:"size:254;not null;uniqueIndex" json:"email"`
	FromName          string               `gorm:"size:255" json:"from_name"`
	Provider          string               `gorm:"size:16;not null" json:"provider"`
	ResendAPIKey      string               `gorm:"type:text" json:"-"`
	SMTPHost          string               `gorm:"size:255" json:"smtp_host"`
	SMTPPort          int                  `json:"smtp_port"`
	SMTPUsername      string               `gorm:"size:255" json:"smtp_username"`
	SMTPPassword      string               `gorm:"type:text" json:"-"`
	SMTPEncryption    string               `gorm:"size:16" json:"smtp_encryption"`
	SMTPSkipTLSVerify bool                 `json:"smtp_skip_tls_verify"`
	IMAPHost          string               `gorm:"size:255" json:"imap_host"`
	IMAPPort          int                  `json:"imap_port"`
	IMAPUsername      string               `gorm:"size:255" json:"imap_username"`
	IMAPPassword      string               `gorm:"type:text" json:"-"`
	IMAPEncryption    string               `gorm:"size:16" json:"imap_encryption"`
	IMAPCertSHA256    string               `gorm:"size:64" json:"imap_cert_sha256"`
	RelaymeKeyID      *string              `gorm:"size:128;uniqueIndex" json:"relayme_key_id"`
	RelaymeSecret     string               `gorm:"type:text" json:"-"`
	RelaymeAPIURL     string               `gorm:"size:500" json:"relayme_api_url"`
	Enabled           bool                 `gorm:"not null;default:true" json:"enabled"`
	Bindings          []SiteMailboxBinding `gorm:"foreignKey:MailboxID" json:"-"`
}

type SiteMailboxBinding struct {
	Base
	MailboxID uint `gorm:"not null;uniqueIndex:idx_site_mailbox_user" json:"mailbox_id"`
	UserID    uint `gorm:"not null;uniqueIndex:idx_site_mailbox_user;index" json:"user_id"`
}

// EmailContact holds a manually curated address book entry. Recent contacts
// are derived from manually sent mail rather than stored here.
type EmailContact struct {
	Base
	Name  string `gorm:"size:255" json:"name"`
	Email string `gorm:"size:254;not null;uniqueIndex" json:"email"`
	Notes string `gorm:"type:text" json:"notes"`
}
