package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	MarketingCampaignKindMarketing       = "marketing"
	MarketingCampaignKindInventoryPrices = "inventory_prices"
	DeliveryTypeEmailDraft               = "email_draft"
	DeliveryTypeTemplateTest             = "template_test"
	DeliveryTypeSystemEmail              = "system_email"
)

// MarketingTemplate is reusable source content. Campaigns copy its subject and
// body, so later changes to either record never modify the other one.
type MarketingTemplate struct {
	Base
	Name    string `gorm:"size:120;not null;index" json:"name"`
	Subject string `gorm:"size:255;not null" json:"subject"`
	Body    string `gorm:"type:longtext;not null" json:"body"`
}

type MarketingCampaign struct {
	Base
	Kind           string     `gorm:"size:32;not null;default:marketing;index" json:"kind"`
	Name           string     `gorm:"size:120;not null;index" json:"name"`
	TemplateID     *uint      `gorm:"index" json:"template_id,omitempty"`
	Subject        string     `gorm:"size:255;not null" json:"subject"`
	Body           string     `gorm:"type:longtext;not null" json:"body"`
	Status         string     `gorm:"size:16;not null;default:draft;index" json:"status"`
	RecipientCount int        `gorm:"not null;default:0" json:"recipient_count"`
	SuccessCount   int        `gorm:"not null;default:0" json:"success_count"`
	FailureCount   int        `gorm:"not null;default:0" json:"failure_count"`
	ErrorMessage   string     `gorm:"size:1000" json:"error_message,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

// EmailDraft is a manually addressed email prepared in the admin inbox.
// Recipients is a JSON array so a draft keeps its intended recipient list.
type EmailDraft struct {
	Base
	Recipients     string     `gorm:"type:text;not null" json:"-"`
	Subject        string     `gorm:"size:255;not null" json:"subject"`
	Body           string     `gorm:"type:longtext;not null" json:"body"`
	Status         string     `gorm:"size:16;not null;default:draft;index" json:"status"`
	RecipientCount int        `gorm:"not null;default:0" json:"recipient_count"`
	SuccessCount   int        `gorm:"not null;default:0" json:"success_count"`
	FailureCount   int        `gorm:"not null;default:0" json:"failure_count"`
	ErrorMessage   string     `gorm:"size:1000" json:"error_message,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

type MarketingDelivery struct {
	Base
	Type           string     `gorm:"size:32;not null;uniqueIndex:idx_delivery_source;index" json:"type"`
	SourceID       uint       `gorm:"not null;uniqueIndex:idx_delivery_source" json:"source_id"`
	SubscriberID   uint       `gorm:"default:null;uniqueIndex:idx_delivery_source" json:"subscriber_id,omitempty"`
	Email          string     `gorm:"size:254;not null" json:"email"`
	SubmissionID   string     `gorm:"size:128;index" json:"submission_id,omitempty"`
	Status         string     `gorm:"size:16;not null;index" json:"status"`
	Attempts       int        `gorm:"not null;default:0" json:"attempts"`
	ErrorMessage   string     `gorm:"size:1000" json:"error_message,omitempty"`
	TrackingToken  string     `gorm:"size:64;uniqueIndex" json:"-"`
	SentAt         *time.Time `json:"sent_at,omitempty"`
	FirstOpenedAt  *time.Time `json:"first_opened_at,omitempty"`
	LastOpenedAt   *time.Time `json:"last_opened_at,omitempty"`
	OpenCount      int        `gorm:"not null;default:0" json:"open_count"`
	FirstClickedAt *time.Time `json:"first_clicked_at,omitempty"`
	LastClickedAt  *time.Time `json:"last_clicked_at,omitempty"`
	ClickCount     int        `gorm:"not null;default:0" json:"click_count"`
}

// Every delivery needs a unique token because tracking_token has a unique
// database index, including messages that do not enable open tracking.
func (delivery *MarketingDelivery) BeforeCreate(_ *gorm.DB) error {
	if delivery.TrackingToken == "" {
		delivery.TrackingToken = uuid.NewString()
	}
	return nil
}

// MarketingDeliveryLink stores the server-approved redirect target for one
// rewritten email link. The public endpoint never accepts an arbitrary URL.
type MarketingDeliveryLink struct {
	Base
	DeliveryID     uint       `gorm:"not null;index" json:"delivery_id"`
	TrackingToken  string     `gorm:"size:64;not null;uniqueIndex" json:"-"`
	URL            string     `gorm:"type:text;not null" json:"url"`
	ClickCount     int        `gorm:"not null;default:0" json:"click_count"`
	FirstClickedAt *time.Time `json:"first_clicked_at,omitempty"`
	LastClickedAt  *time.Time `json:"last_clicked_at,omitempty"`
}

type MarketingEvent struct {
	Base
	DeliveryID      uint    `gorm:"not null;index" json:"delivery_id"`
	LinkID          *uint   `gorm:"index" json:"link_id,omitempty"`
	Type            string  `gorm:"size:32;not null;index" json:"type"`
	ProviderEventID *string `gorm:"size:128;uniqueIndex" json:"-"`
	IPHash          string  `gorm:"size:64" json:"-"`
	ClientIP        string  `gorm:"size:45;not null;default:''" json:"client_ip"`
	SourceContinent string  `gorm:"size:16;not null;default:''" json:"source_continent"`
	SourceCountry   string  `gorm:"size:16;not null;default:''" json:"source_country"`
	SourceCity      string  `gorm:"size:96;not null;default:''" json:"source_city"`
	UserAgent       string  `gorm:"size:500" json:"-"`
}
