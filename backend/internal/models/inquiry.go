package models

import "time"

// Inquiry stores a public B2B contact request and its processing history summary.
type Inquiry struct {
	Base
	Attachments     []FileAsset `gorm:"-" json:"attachments,omitempty"`
	Name            string      `gorm:"size:120;not null" json:"name"`
	Email           string      `gorm:"size:190;not null;index" json:"email"`
	Phone           string      `gorm:"size:40" json:"phone"`
	WhatsApp        string      `gorm:"size:40" json:"whatsapp"`
	Message         string      `gorm:"type:text;not null" json:"message"`
	Locale          string      `gorm:"size:8;index" json:"locale"`
	InquiryType     string      `gorm:"size:16;not null;default:wholesale;index" json:"inquiry_type"`
	SourceIP        string      `gorm:"size:45;not null;default:''" json:"source_ip"`
	SourceContinent string      `gorm:"size:16;not null;default:''" json:"source_continent"`
	SourceCountry   string      `gorm:"size:16;not null;default:''" json:"source_country"`
	SourceRegion    string      `gorm:"size:64;not null;default:''" json:"source_region"`
	SourceLocation  string      `gorm:"-" json:"source_location"`
	Status          string      `gorm:"size:16;not null;default:pending;index" json:"status"`
	Note            string      `gorm:"type:text" json:"note"`
	ProcessedAt     *time.Time  `json:"processed_at,omitempty"`
	ProcessedBy     uint        `gorm:"index" json:"processed_by,omitempty"`
	Operator        string      `gorm:"size:64" json:"operator,omitempty"`
}
