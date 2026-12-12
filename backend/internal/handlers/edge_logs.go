package handlers

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/seomonitor"
	"gorm.io/gorm"
)

// EdgeLogReceiver is a machine-only endpoint. It is deliberately outside the
// Pages public API proxy and disabled until a strong shared secret is configured.
func EdgeLogReceiver(db *gorm.DB, token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(token) < 32 {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		supplied := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
		expectedHash, actualHash := sha256.Sum256([]byte(token)), sha256.Sum256([]byte(supplied))
		if !strings.HasPrefix(c.GetHeader("Authorization"), "Bearer ") || subtle.ConstantTimeCompare(expectedHash[:], actualHash[:]) != 1 {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		var input struct {
			SourceID   uint                     `json:"source_id"`
			SourceName string                   `json:"source_name"`
			Events     []seomonitor.AccessEvent `json:"events"`
		}
		if err := c.ShouldBindJSON(&input); err != nil {
			BadRequest(c, "invalid or oversized log batch")
			return
		}
		input.SourceName = strings.TrimSpace(input.SourceName)
		if input.SourceName != "" {
			if input.SourceID != 0 || len(input.SourceName) > 64 {
				BadRequest(c, "provide either source_name (maximum 64 bytes) or source_id")
				return
			}
			var sources []models.SEOCrawlerSource
			if err := db.Where("source_name = ? AND source_type = ?", input.SourceName, "cloudflare_queue").Limit(2).Find(&sources).Error; err != nil {
				Internal(c, err)
				return
			}
			if len(sources) != 1 {
				c.JSON(http.StatusConflict, R{Code: 409, Message: "source_name must match exactly one Cloudflare source"})
				return
			}
			input.SourceID = sources[0].ID
		}
		if input.SourceID == 0 {
			BadRequest(c, "source_name or source_id is required")
			return
		}
		result, err := seomonitor.IngestEdgeEvents(c.Request.Context(), db, input.SourceID, input.Events)
		if err != nil {
			var invalid *seomonitor.InvalidEdgeEvent
			// Surface authenticated delivery problems in the source dialog.
			message := "Edge batch ingestion failed"
			if errors.As(err, &invalid) {
				message = invalid.Error()
			}
			db.Model(&models.SEOCrawlerSource{}).Where("id = ? AND source_type = ?", input.SourceID, "cloudflare_queue").Updates(map[string]interface{}{"last_error": message, "updated_at": time.Now()})
			switch {
			case errors.Is(err, seomonitor.ErrEdgeSourceUnavailable):
				c.JSON(http.StatusConflict, R{Code: 409, Message: err.Error()})
			case errors.As(err, &invalid):
				BadRequest(c, invalid.Error())
			default:
				Internal(c, err)
			}
			return
		}
		OK(c, result)
	}
}
