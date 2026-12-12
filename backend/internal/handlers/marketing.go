package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/marketing"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

type MarketingHandler struct {
	DB      *gorm.DB
	Service *marketing.Service
}

type marketingContentInput struct {
	Name    string `json:"name"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

type campaignInput struct {
	marketingContentInput
	TemplateID *uint `json:"template_id"`
}

type templateTestSendInput struct {
	Email string `json:"email"`
}

func NewMarketingHandler(db *gorm.DB, service *marketing.Service) *MarketingHandler {
	return &MarketingHandler{DB: db, Service: service}
}

func (h *MarketingHandler) ListTemplates(c *gin.Context) {
	page, size := Page(c)
	var rows []models.MarketingTemplate
	var total int64
	tx := h.DB.Model(&models.MarketingTemplate{})
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		tx = tx.Where("name LIKE ? OR subject LIKE ?", like, like)
	}
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Order("updated_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

func (h *MarketingHandler) GetTemplate(c *gin.Context) {
	var row models.MarketingTemplate
	if err := h.DB.First(&row, c.Param("id")).Error; err != nil {
		NotFound(c, "template not found")
		return
	}
	OK(c, row)
}

func (h *MarketingHandler) CreateTemplate(c *gin.Context) {
	var input marketingContentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	if err := normalizeMarketingContent(&input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	row := models.MarketingTemplate{Name: input.Name, Subject: input.Subject, Body: input.Body}
	if err := h.DB.Create(&row).Error; err != nil {
		Internal(c, err)
		return
	}
	Created(c, row)
}

func (h *MarketingHandler) UpdateTemplate(c *gin.Context) {
	var row models.MarketingTemplate
	if err := h.DB.First(&row, c.Param("id")).Error; err != nil {
		NotFound(c, "template not found")
		return
	}
	var input marketingContentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	if err := normalizeMarketingContent(&input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := h.DB.Model(&row).Updates(map[string]interface{}{
		"name": input.Name, "subject": input.Subject, "body": input.Body,
	}).Error; err != nil {
		Internal(c, err)
		return
	}
	row.Name, row.Subject, row.Body = input.Name, input.Subject, input.Body
	OK(c, row)
}

func (h *MarketingHandler) DeleteTemplate(c *gin.Context) {
	result := h.DB.Delete(&models.MarketingTemplate{}, c.Param("id"))
	if result.Error != nil {
		Internal(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		NotFound(c, "template not found")
		return
	}
	OK(c, gin.H{"deleted": true})
}

func (h *MarketingHandler) SendTemplateTest(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		BadRequest(c, "invalid template id")
		return
	}
	var input templateTestSendInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	delivery, err := h.Service.SendTemplateTest(c.Request.Context(), uint(id), input.Email)
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			NotFound(c, "template not found")
		case errors.Is(err, marketing.ErrInvalidRecipient):
			BadRequest(c, err.Error())
		default:
			Internal(c, err)
		}
		return
	}
	OK(c, delivery)
}

func (h *MarketingHandler) ListCampaigns(c *gin.Context) {
	h.listCampaigns(c, models.MarketingCampaignKindMarketing)
}

func (h *MarketingHandler) listCampaigns(c *gin.Context, kind string) {
	page, size := Page(c)
	var rows []models.MarketingCampaign
	var total int64
	tx := h.DB.Model(&models.MarketingCampaign{}).Where("kind = ?", kind)
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		tx = tx.Where("status = ?", status)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		tx = tx.Where("name LIKE ? OR subject LIKE ?", like, like)
	}
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

func (h *MarketingHandler) GetCampaign(c *gin.Context) {
	h.getCampaign(c, models.MarketingCampaignKindMarketing)
}

func (h *MarketingHandler) getCampaign(c *gin.Context, kind string) {
	var row models.MarketingCampaign
	if err := h.DB.Where("kind = ?", kind).First(&row, c.Param("id")).Error; err != nil {
		NotFound(c, "campaign not found")
		return
	}
	OK(c, row)
}

func (h *MarketingHandler) CreateCampaign(c *gin.Context) {
	h.createCampaign(c, models.MarketingCampaignKindMarketing)
}

func (h *MarketingHandler) createCampaign(c *gin.Context, kind string) {
	var input campaignInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	if err := h.prepareCampaignInput(&input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	row := models.MarketingCampaign{
		Kind: kind, Name: input.Name, TemplateID: input.TemplateID, Subject: input.Subject, Body: input.Body, Status: "draft",
	}
	if err := h.DB.Create(&row).Error; err != nil {
		Internal(c, err)
		return
	}
	Created(c, row)
}

func (h *MarketingHandler) UpdateCampaign(c *gin.Context) {
	h.updateCampaign(c, models.MarketingCampaignKindMarketing)
}

func (h *MarketingHandler) updateCampaign(c *gin.Context, kind string) {
	var row models.MarketingCampaign
	if err := h.DB.Where("kind = ?", kind).First(&row, c.Param("id")).Error; err != nil {
		NotFound(c, "campaign not found")
		return
	}
	if row.Status == "sending" || row.Status == "completed" || row.SuccessCount > 0 {
		Err(c, http.StatusConflict, http.StatusConflict, "a campaign that has sent email cannot be edited")
		return
	}
	var input campaignInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	if err := h.prepareCampaignInput(&input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	var templateID interface{}
	if input.TemplateID != nil {
		templateID = *input.TemplateID
	}
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("type = ? AND source_id = ?", row.Kind, row.ID).Delete(&models.MarketingDelivery{}).Error; err != nil {
			return err
		}
		return tx.Model(&row).Updates(map[string]interface{}{
			"name": input.Name, "template_id": templateID, "subject": input.Subject,
			"body": input.Body, "status": "draft", "recipient_count": 0, "success_count": 0,
			"failure_count": 0, "error_message": "", "started_at": nil, "finished_at": nil,
		}).Error
	})
	if err != nil {
		Internal(c, err)
		return
	}
	if err := h.DB.First(&row, row.ID).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, row)
}

func (h *MarketingHandler) DeleteCampaign(c *gin.Context) {
	h.deleteCampaign(c, models.MarketingCampaignKindMarketing)
}

func (h *MarketingHandler) deleteCampaign(c *gin.Context, kind string) {
	var row models.MarketingCampaign
	if err := h.DB.Where("kind = ?", kind).First(&row, c.Param("id")).Error; err != nil {
		NotFound(c, "campaign not found")
		return
	}
	if row.Status == "sending" {
		Err(c, http.StatusConflict, http.StatusConflict, "a sending campaign cannot be deleted")
		return
	}
	if err := h.DB.Delete(&row).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

func (h *MarketingHandler) SendCampaign(c *gin.Context) {
	h.sendCampaign(c, models.MarketingCampaignKindMarketing)
}

func (h *MarketingHandler) sendCampaign(c *gin.Context, kind string) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		BadRequest(c, "invalid campaign id")
		return
	}
	var existing models.MarketingCampaign
	if err := h.DB.Where("kind = ?", kind).First(&existing, uint(id)).Error; err != nil {
		NotFound(c, "campaign not found")
		return
	}
	campaign, err := h.Service.Start(c.Request.Context(), uint(id))
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			NotFound(c, "campaign not found")
		case errors.Is(err, marketing.ErrCampaignNotSendable):
			Err(c, http.StatusConflict, http.StatusConflict, err.Error())
		default:
			Internal(c, err)
		}
		return
	}
	go func(campaignID uint) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		_ = h.Service.Deliver(ctx, campaignID)
	}(campaign.ID)
	c.JSON(http.StatusAccepted, R{Code: 0, Message: "campaign sending started", Data: campaign})
}

func (h *MarketingHandler) ListDeliveries(c *gin.Context) {
	h.listDeliveries(c, models.MarketingCampaignKindMarketing)
}

func (h *MarketingHandler) listDeliveries(c *gin.Context, kind string) {
	var campaign models.MarketingCampaign
	if err := h.DB.Where("kind = ?", kind).First(&campaign, c.Param("id")).Error; err != nil {
		NotFound(c, "campaign not found")
		return
	}
	page, size := Page(c)
	var rows []models.MarketingDelivery
	var total int64
	tx := h.DB.Model(&models.MarketingDelivery{}).Where("type = ? AND source_id = ?", campaign.Kind, campaign.ID)
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		tx = tx.Where("status = ?", status)
	}
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

func (h *MarketingHandler) prepareCampaignInput(input *campaignInput) error {
	input.Name = strings.TrimSpace(input.Name)
	input.Subject = strings.TrimSpace(input.Subject)
	input.Body = strings.TrimSpace(input.Body)
	if input.TemplateID != nil {
		var template models.MarketingTemplate
		if err := h.DB.First(&template, *input.TemplateID).Error; err != nil {
			return fmt.Errorf("selected template does not exist")
		}
		if input.Subject == "" {
			input.Subject = template.Subject
		}
		if input.Body == "" {
			input.Body = template.Body
		}
	}
	return normalizeMarketingContent(&input.marketingContentInput)
}

func normalizeMarketingContent(input *marketingContentInput) error {
	input.Name = strings.TrimSpace(input.Name)
	input.Subject = strings.TrimSpace(input.Subject)
	input.Body = strings.TrimSpace(input.Body)
	if input.Name == "" || input.Subject == "" || input.Body == "" {
		return fmt.Errorf("name, subject and body are required")
	}
	if len([]rune(input.Name)) > 120 || len([]rune(input.Subject)) > 255 {
		return fmt.Errorf("name or subject is too long")
	}
	return nil
}
