package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

type EmailTrashHandler struct{ DB *gorm.DB }

func NewEmailTrashHandler(db *gorm.DB) *EmailTrashHandler { return &EmailTrashHandler{DB: db} }
func (h *EmailTrashHandler) List(c *gin.Context) {
	page, size := Page(c)
	var rows []models.EmailMessage
	var total int64
	tx := visibleEmailMessages(c, h.DB).Model(&models.EmailMessage{}).Where("folder = ?", models.EmailFolderTrash)
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Preload("Recipients").Order("updated_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}
func (h *EmailTrashHandler) Restore(c *gin.Context) {
	id := parseEmailID(c.Param("id"))
	var message models.EmailMessage
	if err := visibleEmailMessages(c, h.DB).Where("id = ? AND folder = ?", id, models.EmailFolderTrash).First(&message).Error; err != nil {
		NotFound(c, "trash item not found")
		return
	}
	folder := message.PreviousFolder
	if folder == "" {
		folder = models.EmailFolderDraft
	}
	if err := h.DB.Model(&message).Updates(map[string]interface{}{"folder": folder, "previous_folder": ""}).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"updated": true})
}
func (h *EmailTrashHandler) Destroy(c *gin.Context) {
	id := parseEmailID(c.Param("id"))
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		var message models.EmailMessage
		if err := visibleEmailMessages(c, tx).Where("id = ? AND folder = ?", id, models.EmailFolderTrash).First(&message).Error; err != nil {
			return err
		}
		if err := tx.Where("message_id = ?", id).Delete(&models.EmailRecipient{}).Error; err != nil {
			return err
		}
		result := tx.Where("id = ? AND folder = ?", id, models.EmailFolderTrash).Delete(&models.EmailMessage{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if err == gorm.ErrRecordNotFound {
		NotFound(c, "trash item not found")
		return
	}
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}
