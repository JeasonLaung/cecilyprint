package models

import "time"

// EmailInboxMessage stores one inbound email for the admin inbox.
type EmailInboxMessage struct {
	Base
	ProviderMessageID *string    `gorm:"size:255;uniqueIndex" json:"provider_message_id,omitempty"`
	FromEmail         string     `gorm:"size:254;not null;index" json:"from_email"`
	FromName          string     `gorm:"size:255" json:"from_name"`
	ToEmail           string     `gorm:"size:254;not null;index" json:"to_email"`
	Subject           string     `gorm:"size:255;not null" json:"subject"`
	TextBody          string     `gorm:"type:longtext" json:"text_body"`
	HTMLBody          string     `gorm:"type:longtext" json:"html_body"`
	ReceivedAt        time.Time  `gorm:"not null;index" json:"received_at"`
	ReadAt            *time.Time `json:"read_at,omitempty"`
}
