package priceupdates

import (
	"context"
	"time"

	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

// DisableSubscriberAfterDeliveryFailure stops future broadcasts to an address
// rejected by the configured mail delivery path and keeps the provider reason.
func DisableSubscriberAfterDeliveryFailure(ctx context.Context, db *gorm.DB, subscriberID uint, reason string) error {
	now := time.Now()
	return db.WithContext(context.WithoutCancel(ctx)).Model(&models.PriceSubscriber{}).
		Where("id = ?", subscriberID).
		Updates(map[string]interface{}{
			"status":               "disabled",
			"disabled_at":          now,
			"disabled_reason":      truncateFailureReason(reason, 1000),
			"inventory_updates":    false,
			"daily_price_updates":  false,
			"marketing_emails":     false,
			"consecutive_failures": gorm.Expr("consecutive_failures + 1"),
		}).Error
}

func truncateFailureReason(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
