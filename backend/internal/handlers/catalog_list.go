package handlers

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

func catalogListPage(c *gin.Context, q *gorm.DB, model any) (*gorm.DB, int64, int, int, error) {
	if isPublic(c) || (c.Query("page") == "" && c.Query("size") == "") {
		return q, 0, 0, 0, nil
	}
	page, size := Page(c)
	var total int64
	if err := q.Session(&gorm.Session{}).Model(model).Count(&total).Error; err != nil {
		return nil, 0, 0, 0, err
	}
	return q.Offset((page - 1) * size).Limit(size), total, page, size, nil
}

func catalogListResponse(c *gin.Context, rows any, total int64, page, size int) {
	if page > 0 {
		OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
		return
	}
	OK(c, gin.H{"list": rows})
}

// Only known SQL expressions may be used for list ordering.
func catalogListOrder(c *gin.Context, columns map[string]string) string {
	key := c.Query("sort_by")
	column, ok := columns[key]
	if !ok {
		column = columns["id"]
	}
	direction := "DESC"
	if c.Query("sort_order") == "asc" {
		direction = "ASC"
	}
	return column + " " + direction + ", " + columns["id"] + " DESC"
}

type catalogListFieldInput struct {
	Status    *string `json:"status"`
	SortOrder *int    `json:"sort_order"`
}

func (h CatalogHandler) UpdateCategoryListField(c *gin.Context) {
	h.updateListField(c, &models.CatalogCategory{}, "category")
}

func (h CatalogHandler) UpdateProductListField(c *gin.Context) {
	h.updateListField(c, &models.CatalogProduct{}, "product")
}

func (h CatalogHandler) UpdateAttributeListField(c *gin.Context) {
	h.updateListField(c, &models.CatalogAttribute{}, "attribute")
}

func (h CatalogHandler) updateListField(c *gin.Context, model any, kind string) {
	id, err := idParam(c)
	if err != nil || id == 0 {
		BadRequest(c, "invalid id")
		return
	}
	var input catalogListFieldInput
	if err := c.ShouldBindJSON(&input); err != nil || (input.Status == nil) == (input.SortOrder == nil) {
		BadRequest(c, "provide exactly one of status or sort_order")
		return
	}
	updates := map[string]any{}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status != "active" && status != "disabled" && !(kind == "product" && status == "draft") {
			BadRequest(c, "invalid status")
			return
		}
		if kind == "product" && status == "active" {
			var product models.CatalogProduct
			if err := h.DB.WithContext(c.Request.Context()).Preload("Translations").First(&product, id).Error; err != nil {
				NotFound(c, "product not found")
				return
			}
			validSummary := false
			for _, translation := range product.Translations {
				if translation.Locale == "en" && strings.TrimSpace(translation.Summary) != "" {
					validSummary = true
				}
			}
			if !validSummary || product.PrimaryImageID == nil {
				BadRequest(c, "published products need an English summary and primary image")
				return
			}
		}
		updates["status"] = status
	} else {
		updates["sort_order"] = *input.SortOrder
	}
	result := h.DB.WithContext(c.Request.Context()).Model(model).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		Internal(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		NotFound(c, "item not found")
		return
	}
	OK(c, gin.H{"updated": true})
}
