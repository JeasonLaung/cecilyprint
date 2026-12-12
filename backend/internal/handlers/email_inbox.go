package handlers

import (
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

type EmailInboxHandler struct{ DB *gorm.DB }

func NewEmailInboxHandler(db *gorm.DB) *EmailInboxHandler { return &EmailInboxHandler{DB: db} }
func (h *EmailInboxHandler) List(c *gin.Context) {
	page, size := Page(c)
	var rows []models.EmailMessage
	var total int64
	tx := visibleEmailMessages(c, h.DB).Model(&models.EmailMessage{}).Where("folder = ?", models.EmailFolderInbox)
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		tx = tx.Where("from_email LIKE ? OR from_name LIKE ? OR subject LIKE ? OR text_body LIKE ?", "%"+q+"%", "%"+q+"%", "%"+q+"%", "%"+q+"%")
	}
	if c.Query("unread") == "true" {
		tx = tx.Where("read_at IS NULL")
	}
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Preload("Recipients").Order("received_at DESC,id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}
func (h *EmailInboxHandler) Get(c *gin.Context) {
	var message models.EmailMessage
	if err := visibleEmailMessages(c, h.DB).Preload("Recipients").Where("id = ? AND folder = ?", c.Param("id"), models.EmailFolderInbox).First(&message).Error; err != nil {
		NotFound(c, "inbox message not found")
		return
	}
	if message.ReadAt == nil {
		now := time.Now()
		if err := h.DB.Model(&message).Update("read_at", now).Error; err != nil {
			Internal(c, err)
			return
		}
		message.ReadAt = &now
	}
	if message.RawFile != "" {
		if err := loadArchivedEmail(&message); err != nil {
			Internal(c, err)
			return
		}
	}
	attachments, err := inboxAttachments(message.RawFile)
	if err != nil {
		Internal(c, err)
		return
	}
	toEmail := ""
	for _, recipient := range message.Recipients {
		if recipient.Kind == "to" {
			toEmail = recipient.Email
			break
		}
	}
	OK(c, struct {
		models.EmailMessage
		ToEmail     string            `json:"to_email"`
		Attachments []inboxAttachment `json:"attachments"`
	}{EmailMessage: message, ToEmail: toEmail, Attachments: attachments})
}

func inboxAttachments(path string) ([]inboxAttachment, error) {
	if path == "" {
		return []inboxAttachment{}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return archivedAttachments(raw)
}

func (h *EmailInboxHandler) DownloadAttachment(c *gin.Context) {
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || index < 0 {
		BadRequest(c, "invalid attachment index")
		return
	}
	var message models.EmailMessage
	if err := visibleEmailMessages(c, h.DB).Where("id = ? AND folder = ?", c.Param("id"), models.EmailFolderInbox).First(&message).Error; err != nil {
		NotFound(c, "inbox message not found")
		return
	}
	attachments, err := inboxAttachments(message.RawFile)
	if err != nil {
		Internal(c, err)
		return
	}
	if index >= len(attachments) {
		NotFound(c, "attachment not found")
		return
	}
	attachment := attachments[index]
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": attachment.Name}))
	c.Data(http.StatusOK, "application/octet-stream", attachment.Data)
}
func (h *EmailInboxHandler) Delete(c *gin.Context) {
	h.moveToTrash(c, []uint{parseEmailID(c.Param("id"))})
}
func (h *EmailInboxHandler) BatchDelete(c *gin.Context) {
	var input struct {
		IDs []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || len(input.IDs) == 0 {
		BadRequest(c, "select at least one inbox message")
		return
	}
	h.moveToTrash(c, input.IDs)
}
func (h *EmailInboxHandler) moveToTrash(c *gin.Context, ids []uint) {
	result := visibleEmailMessages(c, h.DB).Model(&models.EmailMessage{}).Where("id IN ? AND folder = ?", ids, models.EmailFolderInbox).Updates(map[string]interface{}{"previous_folder": models.EmailFolderInbox, "folder": models.EmailFolderTrash})
	if result.Error != nil {
		Internal(c, result.Error)
		return
	}
	OK(c, gin.H{"deleted": result.RowsAffected})
}
