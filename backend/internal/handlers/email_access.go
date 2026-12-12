package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

func visibleEmailMessages(c *gin.Context, db *gorm.DB) *gorm.DB {
	if isAdmin(c) {
		return db
	}
	userID := middleware.FromContext(c).ID
	return db.Where(`(email_messages.direction = ? AND email_messages.created_by_user_id = ?) OR
 (email_messages.direction = ? AND email_messages.id IN (
 SELECT r.message_id FROM email_recipients r
 JOIN site_mailboxes m ON LOWER(m.email) = LOWER(r.email) AND m.deleted_at IS NULL AND m.enabled = ?
 JOIN site_mailbox_bindings b ON b.mailbox_id = m.id AND b.deleted_at IS NULL
 WHERE b.user_id = ? AND r.deleted_at IS NULL AND r.kind IN ('to','cc','bcc')
 ))`, models.EmailDirectionOutbound, userID, models.EmailDirectionInbound, true, userID)
}
