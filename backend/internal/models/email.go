package models

import "time"

const (
	EmailFolderDraft       = "draft"
	EmailFolderInbox       = "inbox"
	EmailFolderSent        = "sent"
	EmailFolderTrash       = "trash"
	EmailDirectionInbound  = "inbound"
	EmailDirectionOutbound = "outbound"
)

type EmailMessage struct {
	Base
	Folder         string `gorm:"size:16;not null;index" json:"folder"`
	PreviousFolder string `gorm:"size:16;not null;default:''" json:"previous_folder"`
	Direction      string `gorm:"size:16;not null;index" json:"direction"`
	// Provider message IDs only exist for emails imported from an external provider.
	// NULL keeps multiple locally authored drafts valid under the unique index.
	ProviderMessageID *string          `gorm:"size:255;uniqueIndex" json:"provider_message_id,omitempty"`
	RawFile           string           `gorm:"size:500" json:"-"`
	FromEmail         string           `gorm:"size:254;not null" json:"from_email"`
	FromName          string           `gorm:"size:255" json:"from_name"`
	FromMailboxID     *uint            `gorm:"index" json:"from_mailbox_id,omitempty"`
	SendSeparately    bool             `gorm:"not null;default:false" json:"send_separately"`
	CreatedByUserID   uint             `gorm:"not null;index" json:"created_by_user_id"`
	Subject           string           `gorm:"size:255;not null" json:"subject"`
	TextBody          string           `gorm:"type:longtext" json:"text_body"`
	HTMLBody          string           `gorm:"type:longtext" json:"html_body"`
	Attachments       string           `gorm:"type:text" json:"-"` // JSON list of file-manager URIs.
	ThreadID          *uint            `gorm:"index" json:"thread_id,omitempty"`
	InReplyToID       *uint            `gorm:"index" json:"in_reply_to_id,omitempty"`
	ReceivedAt        *time.Time       `json:"received_at,omitempty"`
	SentAt            *time.Time       `json:"sent_at,omitempty"`
	ReadAt            *time.Time       `json:"read_at,omitempty"`
	Recipients        []EmailRecipient `gorm:"foreignKey:MessageID" json:"recipients,omitempty"`
}

// RelaymeEvent is the durable callback idempotency and delivery audit record.
type RelaymeEvent struct {
	Base
	EventID       string    `gorm:"size:128;not null;uniqueIndex" json:"event_id"`
	EventType     string    `gorm:"size:32;not null" json:"event_type"`
	Payload       string    `gorm:"type:longtext;not null" json:"-"`
	MessageID     *uint     `gorm:"index" json:"message_id,omitempty"`
	SubmissionID  string    `gorm:"size:128;index" json:"submission_id,omitempty"`
	MailFrom      string    `gorm:"size:254" json:"mail_from,omitempty"`
	SMTPMessageID string    `gorm:"size:255;index" json:"smtp_message_id,omitempty"`
	Recipient     string    `gorm:"size:254;index" json:"recipient,omitempty"`
	Status        string    `gorm:"size:16;index" json:"status,omitempty"`
	SMTPCode      *int      `json:"smtp_code,omitempty"`
	EnhancedCode  string    `gorm:"size:32" json:"enhanced_code,omitempty"`
	Diagnostic    string    `gorm:"type:text" json:"diagnostic,omitempty"`
	OccurredAt    time.Time `gorm:"index" json:"occurred_at"`
}

type EmailRecipient struct {
	Base
	MessageID uint   `gorm:"not null;index" json:"message_id"`
	Email     string `gorm:"size:254;not null" json:"email"`
	Name      string `gorm:"size:255" json:"name"`
	Kind      string `gorm:"size:8;not null" json:"kind"`
}
