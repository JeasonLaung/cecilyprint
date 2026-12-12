package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/priceupdates"
	"gorm.io/gorm"
)

type ResendWebhookHandler struct {
	DB     *gorm.DB
	Mailer *priceupdates.EmailMailer
}

type resendWebhookPayload struct {
	Type string `json:"type"`
	Data struct {
		EmailID string            `json:"email_id"`
		Tags    map[string]string `json:"tags"`
		Bounce  struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			SubType string `json:"subType"`
		} `json:"bounce"`
	} `json:"data"`
}

func NewResendWebhookHandler(db *gorm.DB, mailer *priceupdates.EmailMailer) *ResendWebhookHandler {
	return &ResendWebhookHandler{DB: db, Mailer: mailer}
}

func (h *ResendWebhookHandler) Receive(c *gin.Context) {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	secret, err := h.Mailer.ResendWebhookSecret()
	if err != nil {
		Internal(c, err)
		return
	}
	if !verifyResendWebhook(raw, c.GetHeader("svix-id"), c.GetHeader("svix-timestamp"), c.GetHeader("svix-signature"), secret, time.Now()) {
		c.Status(http.StatusUnauthorized)
		return
	}
	var payload resendWebhookPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	token := strings.TrimSpace(payload.Data.Tags["delivery_token"])
	if token == "" {
		c.Status(http.StatusNoContent)
		return
	}
	var delivery models.MarketingDelivery
	if err := h.DB.Where("tracking_token = ?", token).First(&delivery).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.Status(http.StatusNoContent)
			return
		}
		Internal(c, err)
		return
	}
	reason := resendFailureReason(payload)
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		providerEventID := c.GetHeader("svix-id")
		event := models.MarketingEvent{DeliveryID: delivery.ID, Type: payload.Type, ProviderEventID: &providerEventID}
		result := tx.Where("provider_event_id = ?", providerEventID).FirstOrCreate(&event)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		if !isResendDeliveryFailure(payload.Type) {
			return nil
		}
		if err := tx.Model(&delivery).Updates(map[string]interface{}{
			"status": "failed", "error_message": reason, "sent_at": nil,
		}).Error; err != nil {
			return err
		}
		now := time.Now()
		return tx.Model(&models.PriceSubscriber{}).Where("id = ?", delivery.SubscriberID).Updates(map[string]interface{}{
			"status": "disabled", "disabled_at": now, "disabled_reason": reason,
			"inventory_updates": false, "daily_price_updates": false, "marketing_emails": false,
			"consecutive_failures": gorm.Expr("consecutive_failures + 1"),
		}).Error
	})
	if err != nil {
		Internal(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func isResendDeliveryFailure(eventType string) bool {
	switch eventType {
	case "email.bounced", "email.complained", "email.failed", "email.suppressed":
		return true
	default:
		return false
	}
}

func resendFailureReason(payload resendWebhookPayload) string {
	parts := []string{payload.Type, payload.Data.Bounce.Type, payload.Data.Bounce.SubType, payload.Data.Bounce.Message}
	filtered := parts[:0]
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			filtered = append(filtered, value)
		}
	}
	return truncateText(strings.Join(filtered, ": "), 1000)
}

func verifyResendWebhook(payload []byte, id, timestamp, signatures, secret string, now time.Time) bool {
	if id == "" || timestamp == "" || signatures == "" || !strings.HasPrefix(secret, "whsec_") {
		return false
	}
	unix, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || now.Sub(time.Unix(unix, 0)) > 5*time.Minute || time.Unix(unix, 0).Sub(now) > 5*time.Minute {
		return false
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "%s.%s.", id, timestamp)
	_, _ = mac.Write(payload)
	expected := mac.Sum(nil)
	for _, candidate := range strings.Fields(signatures) {
		versionAndSignature := strings.SplitN(candidate, ",", 2)
		if len(versionAndSignature) != 2 || versionAndSignature[0] != "v1" {
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(versionAndSignature[1])
		if err == nil && len(decoded) == len(expected) && subtle.ConstantTimeCompare(decoded, expected) == 1 {
			return true
		}
	}
	return false
}
