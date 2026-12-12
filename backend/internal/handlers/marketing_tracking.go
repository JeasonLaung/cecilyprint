package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/geoip"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

var transparentGIF = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00,
	0x80, 0x00, 0x00, 0xff, 0xff, 0xff, 0x00, 0x00, 0x00, 0x21,
	0xf9, 0x04, 0x01, 0x00, 0x00, 0x00, 0x00, 0x2c, 0x00, 0x00,
	0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02, 0x44,
	0x01, 0x00, 0x3b,
}

type MarketingTrackingHandler struct{ DB *gorm.DB }

func NewMarketingTrackingHandler(db *gorm.DB) *MarketingTrackingHandler {
	return &MarketingTrackingHandler{DB: db}
}

func (h *MarketingTrackingHandler) Open(c *gin.Context) {
	token := strings.TrimSuffix(c.Param("token"), ".gif")
	var delivery models.MarketingDelivery
	if h.DB.Where("tracking_token = ? AND status = ?", token, "sent").First(&delivery).Error == nil {
		now := time.Now()
		event := marketingEvent(c, delivery.ID, nil, "open")
		if err := h.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&delivery).Updates(map[string]interface{}{
				"first_opened_at": gorm.Expr("COALESCE(first_opened_at, ?)", now),
				"last_opened_at":  now,
				"open_count":      gorm.Expr("open_count + 1"),
			}).Error; err != nil {
				return err
			}
			return tx.Create(event).Error
		}); err == nil {
			go h.enrichEventLocation(event.ID, event.ClientIP)
		}
	}
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Data(http.StatusOK, "image/gif", transparentGIF)
}

func (h *MarketingTrackingHandler) Click(c *gin.Context) {
	var link models.MarketingDeliveryLink
	if err := h.DB.Where("tracking_token = ?", c.Param("token")).First(&link).Error; err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	var delivery models.MarketingDelivery
	if err := h.DB.First(&delivery, link.DeliveryID).Error; err != nil || delivery.Status != "sent" {
		c.Status(http.StatusNotFound)
		return
	}
	now := time.Now()
	event := marketingEvent(c, delivery.ID, &link.ID, "click")
	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&link).Updates(map[string]interface{}{
			"first_clicked_at": gorm.Expr("COALESCE(first_clicked_at, ?)", now),
			"last_clicked_at":  now,
			"click_count":      gorm.Expr("click_count + 1"),
		}).Error; err != nil {
			return err
		}
		if err := tx.Model(&delivery).Updates(map[string]interface{}{
			"first_clicked_at": gorm.Expr("COALESCE(first_clicked_at, ?)", now),
			"last_clicked_at":  now,
			"click_count":      gorm.Expr("click_count + 1"),
		}).Error; err != nil {
			return err
		}
		return tx.Create(event).Error
	}); err == nil {
		go h.enrichEventLocation(event.ID, event.ClientIP)
	}
	c.Redirect(http.StatusFound, link.URL)
}

func marketingEvent(c *gin.Context, deliveryID uint, linkID *uint, eventType string) *models.MarketingEvent {
	clientIP := strings.TrimSpace(c.ClientIP())
	ipSum := sha256.Sum256([]byte(clientIP))
	return &models.MarketingEvent{
		DeliveryID: deliveryID,
		LinkID:     linkID,
		Type:       eventType,
		IPHash:     hex.EncodeToString(ipSum[:]),
		ClientIP:   clientIP,
		UserAgent:  truncateText(c.Request.UserAgent(), 500),
	}
}

func (h *MarketingTrackingHandler) enrichEventLocation(eventID uint, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), inquiryGeoTimeout)
	defer cancel()
	location, ok := geoip.Lookup(ctx, inquiryGeoClient, geoip.DefaultEndpoint, ip)
	if !ok {
		return
	}
	if err := h.DB.Model(&models.MarketingEvent{}).Where("id = ?", eventID).Updates(map[string]interface{}{
		"source_continent": location.Continent,
		"source_country":   location.Country,
		"source_city":      location.City,
	}).Error; err != nil {
		log.Printf("marketing event %d source enrichment save failed: %v", eventID, err)
	}
}

func truncateText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
