package models

import (
	"time"
)

type PriceSubscriber struct {
	Base
	Email                 string     `gorm:"size:254;not null;uniqueIndex" json:"email"`
	AcquisitionType       string     `gorm:"size:32;not null;default:self_subscribed;index" json:"acquisition_type"`
	Locale                string     `gorm:"size:8;not null;default:en" json:"locale"`
	Status                string     `gorm:"size:16;not null;default:pending;index" json:"status"`
	AccessKey             string     `gorm:"size:128;not null;uniqueIndex" json:"-"`
	InventoryUpdates      bool       `gorm:"not null" json:"inventory_updates"`
	DailyPriceUpdates     bool       `gorm:"not null" json:"daily_price_updates"`
	MarketingEmails       bool       `gorm:"not null" json:"marketing_emails"`
	ConfirmationTokenHash string     `gorm:"size:64;index" json:"-"`
	ConfirmationExpiresAt *time.Time `json:"-"`
	UnsubscribeTokenHash  string     `gorm:"size:64;not null;uniqueIndex" json:"-"`
	ConfirmedAt           *time.Time `json:"confirmed_at,omitempty"`
	UnsubscribedAt        *time.Time `json:"unsubscribed_at,omitempty"`
	UnsubscribedByUser    bool       `gorm:"not null;default:false" json:"unsubscribed_by_user"`
	DisabledAt            *time.Time `json:"disabled_at,omitempty"`
	DisabledReason        string     `gorm:"size:1000" json:"disabled_reason,omitempty"`
	LastSentAt            *time.Time `json:"last_sent_at,omitempty"`
	ConsecutiveFailures   int        `gorm:"not null;default:0" json:"consecutive_failures"`
	SourceIPHash          string     `gorm:"size:64" json:"-"`
	SourceIP              string     `gorm:"size:45;not null;default:''" json:"source_ip"`
	SourceContinent       string     `gorm:"size:16;not null;default:''" json:"source_continent"`
	SourceCountry         string     `gorm:"size:16;not null;default:''" json:"source_country"`
	SourceCity            string     `gorm:"size:64;not null;default:''" json:"source_city"`
}

type PriceBroadcast struct {
	Base
	BatchID      string     `gorm:"size:36;not null;uniqueIndex" json:"batch_id"`
	Status       string     `gorm:"size:16;not null;index" json:"status"`
	RecordCount  int        `gorm:"not null;default:0" json:"record_count"`
	SuccessCount int        `gorm:"not null;default:0" json:"success_count"`
	FailureCount int        `gorm:"not null;default:0" json:"failure_count"`
	ErrorMessage string     `gorm:"size:1000" json:"error_message,omitempty"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

type PriceDelivery struct {
	Base
	BroadcastID  uint       `gorm:"not null;uniqueIndex:idx_price_delivery" json:"broadcast_id"`
	SubscriberID uint       `gorm:"not null;uniqueIndex:idx_price_delivery" json:"subscriber_id"`
	Status       string     `gorm:"size:16;not null;index" json:"status"`
	ErrorMessage string     `gorm:"size:1000" json:"error_message,omitempty"`
	SentAt       *time.Time `json:"sent_at,omitempty"`
}
