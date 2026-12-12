package handlers

import (
	"net/mail"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

// GetDefaultSalesperson returns the salesperson marked as the site default.
func (h *SystemHandler) GetDefaultSalesperson(c *gin.Context) {
	var salesperson models.Salesperson
	if err := h.DB.Where("is_default = ? AND enabled = ?", true, true).Order("sort_order asc, id asc").First(&salesperson).Error; err != nil && err != gorm.ErrRecordNotFound {
		Internal(c, err)
		return
	}
	if salesperson.ID == 0 {
		if err := h.DB.Where("enabled = ?", true).Order("sort_order asc, id asc").First(&salesperson).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				NotFound(c, "no enabled salesperson")
			} else {
				Internal(c, err)
			}
			return
		}
	}
	OK(c, salesperson)
}

// SetDefaultSalesperson persists exactly one enabled salesperson as the site default.
func (h *SystemHandler) SetDefaultSalesperson(c *gin.Context) {
	var body struct {
		SalespersonID uint `json:"salesperson_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.SalespersonID == 0 {
		BadRequest(c, "salesperson_id is required")
		return
	}
	var salesperson models.Salesperson
	if err := h.DB.Where("id = ? AND enabled = ?", body.SalespersonID, true).First(&salesperson).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			BadRequest(c, "default salesperson must be enabled")
		} else {
			Internal(c, err)
		}
		return
	}
	if err := h.setDefaultSalesperson(salesperson.ID); err != nil {
		Internal(c, err)
		return
	}
	salesperson.IsDefault = true
	OK(c, salesperson)
}

type salespersonDTO struct {
	Name      string   `json:"name"`
	Position  string   `json:"position"`
	Phone     string   `json:"phone"`
	WhatsApp  string   `json:"whatsapp"`
	Email     string   `json:"email"`
	Address   string   `json:"address"`
	Avatar    string   `json:"avatar"`
	Languages []string `json:"languages"`
	Enabled   *bool    `json:"enabled"`
	IsDefault *bool    `json:"is_default"`
	SortOrder int      `json:"sort_order"`
	Remark    string   `json:"remark"`
}

func (h *SystemHandler) ListSalespeople(c *gin.Context) {
	page, size := Page(c)
	var list []models.Salesperson
	var total int64
	tx := h.DB.Model(&models.Salesperson{})
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		tx = tx.Where("name LIKE ? OR position LIKE ? OR phone LIKE ? OR whats_app LIKE ? OR email LIKE ? OR address LIKE ?", like, like, like, like, like, like)
	}
	if raw := c.Query("enabled"); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			BadRequest(c, "enabled must be true or false")
			return
		}
		tx = tx.Where("enabled = ?", enabled)
	}
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Order("sort_order asc, id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

func (h *SystemHandler) GetSalesperson(c *gin.Context) {
	var salesperson models.Salesperson
	if err := h.DB.First(&salesperson, c.Param("id")).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			NotFound(c, "salesperson not found")
			return
		}
		Internal(c, err)
		return
	}
	OK(c, salesperson)
}

func (h *SystemHandler) CreateSalesperson(c *gin.Context) {
	var dto salespersonDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if validationError := validateSalesperson(&dto); validationError != "" {
		BadRequest(c, validationError)
		return
	}
	enabled := true
	if dto.Enabled != nil {
		enabled = *dto.Enabled
	}
	salesperson := models.Salesperson{
		Name: dto.Name, Position: dto.Position, Phone: dto.Phone, WhatsApp: dto.WhatsApp,
		Email: dto.Email, Address: dto.Address, Avatar: dto.Avatar, Languages: dto.Languages,
		Enabled: enabled, SortOrder: dto.SortOrder, Remark: dto.Remark,
	}
	if err := h.DB.Create(&salesperson).Error; err != nil {
		Internal(c, err)
		return
	}
	Created(c, salesperson)
}

func (h *SystemHandler) UpdateSalesperson(c *gin.Context) {
	var salesperson models.Salesperson
	if err := h.DB.First(&salesperson, c.Param("id")).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			NotFound(c, "salesperson not found")
			return
		}
		Internal(c, err)
		return
	}
	var dto salespersonDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if validationError := validateSalesperson(&dto); validationError != "" {
		BadRequest(c, validationError)
		return
	}
	if dto.Enabled != nil && !*dto.Enabled && h.isDefaultSalesperson(salesperson.ID) {
		BadRequest(c, "请先切换默认销售人员后再禁用此人员")
		return
	}
	salesperson.Name = dto.Name
	salesperson.Position = dto.Position
	salesperson.Phone = dto.Phone
	salesperson.WhatsApp = dto.WhatsApp
	salesperson.Email = dto.Email
	salesperson.Address = dto.Address
	salesperson.Avatar = dto.Avatar
	salesperson.Languages = dto.Languages
	salesperson.SortOrder = dto.SortOrder
	salesperson.Remark = dto.Remark
	if dto.Enabled != nil {
		salesperson.Enabled = *dto.Enabled
	}
	// Save keeps the field serializer active so the language slice is persisted as JSON.
	if err := h.DB.Save(&salesperson).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, salesperson)
}

func (h *SystemHandler) DeleteSalesperson(c *gin.Context) {
	var salesperson models.Salesperson
	if err := h.DB.First(&salesperson, c.Param("id")).Error; err == nil && h.isDefaultSalesperson(salesperson.ID) {
		BadRequest(c, "请先切换默认销售人员后再删除此人员")
		return
	}
	result := h.DB.Delete(&models.Salesperson{}, c.Param("id"))
	if result.Error != nil {
		Internal(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		NotFound(c, "salesperson not found")
		return
	}
	OK(c, gin.H{"deleted": true})
}

func (h *SystemHandler) isDefaultSalesperson(id uint) bool {
	var salesperson models.Salesperson
	return h.DB.Where("id = ? AND is_default = ?", id, true).First(&salesperson).Error == nil
}

func (h *SystemHandler) setDefaultSalesperson(id uint) error {
	return h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Salesperson{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&models.Salesperson{}).Where("id = ?", id).Update("is_default", true).Error
	})
}

func validateSalesperson(dto *salespersonDTO) string {
	dto.Name = strings.TrimSpace(dto.Name)
	dto.Position = strings.TrimSpace(dto.Position)
	dto.Phone = strings.TrimSpace(dto.Phone)
	dto.WhatsApp = strings.TrimSpace(dto.WhatsApp)
	dto.Email = strings.TrimSpace(dto.Email)
	dto.Avatar = strings.TrimSpace(dto.Avatar)
	dto.Remark = strings.TrimSpace(dto.Remark)
	dto.Languages = normalizeLanguageCodes(dto.Languages)
	if dto.Name == "" {
		return "name is required"
	}
	if len([]rune(dto.Name)) > 100 {
		return "name is too long"
	}
	if dto.Email != "" {
		address, err := mail.ParseAddress(dto.Email)
		if err != nil || address.Address != dto.Email {
			return "invalid email"
		}
	}
	return ""
}

func normalizeLanguageCodes(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		code := strings.ToLower(strings.TrimSpace(value))
		if code == "" || len(code) > 10 || seen[code] {
			continue
		}
		seen[code] = true
		result = append(result, code)
	}
	return result
}
