package handlers

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

func (h CatalogHandler) Attributes(c *gin.Context) {
	var rows []models.CatalogAttribute
	q := h.DB.WithContext(c.Request.Context()).Preload("Translations").Preload("Values", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order ASC, id ASC") }).Preload("Values.Translations")
	if isPublic(c) {
		q = q.Where("status = ?", "active").Order("sort_order ASC, id ASC")
	} else {
		if search := strings.TrimSpace(c.Query("q")); search != "" {
			like := "%" + search + "%"
			q = q.Where("catalog_attributes.code LIKE ? OR EXISTS (SELECT 1 FROM catalog_attribute_translations t WHERE t.attribute_id = catalog_attributes.id AND t.name LIKE ?)", like, like)
		}
		if status := c.Query("status"); status != "" {
			q = q.Where("catalog_attributes.status = ?", status)
		}
		if categoryID := c.Query("category_id"); categoryID != "" {
			if categoryID == "global" {
				q = q.Where("catalog_attributes.category_id IS NULL")
			} else {
				q = q.Where("catalog_attributes.category_id = ?", categoryID)
			}
		}
		q = q.Order(catalogListOrder(c, map[string]string{
			"id":          "catalog_attributes.id",
			"name":        "(SELECT t.name FROM catalog_attribute_translations t WHERE t.attribute_id = catalog_attributes.id AND t.locale = 'en' LIMIT 1)",
			"code":        "catalog_attributes.code",
			"category":    "catalog_attributes.category_id",
			"value_count": "(SELECT COUNT(*) FROM catalog_attribute_values v WHERE v.attribute_id = catalog_attributes.id AND v.deleted_at IS NULL)",
			"sort_order":  "catalog_attributes.sort_order", "status": "catalog_attributes.status",
		}))
	}
	q, total, page, size, err := catalogListPage(c, q, &models.CatalogAttribute{})
	if err != nil {
		Internal(c, err)
		return
	}
	if err := q.Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	catalogListResponse(c, rows, total, page, size)
}
func (h CatalogHandler) SaveAttribute(c *gin.Context) {
	var row models.CatalogAttribute
	if err := c.ShouldBindJSON(&row); err != nil {
		BadRequest(c, err.Error())
		return
	}
	row.Code = strings.TrimSpace(row.Code)
	if row.Code == "" || !validTranslations(row.Translations, func(t models.CatalogAttributeTranslation) string { return t.Locale }, func(t models.CatalogAttributeTranslation) string { return t.Name }) {
		BadRequest(c, "code and English attribute name are required")
		return
	}
	seen := map[string]bool{}
	for _, v := range row.Values {
		if strings.TrimSpace(v.Code) == "" || seen[v.Code] || !validTranslations(v.Translations, func(t models.CatalogAttributeValueTranslation) string { return t.Locale }, func(t models.CatalogAttributeValueTranslation) string { return t.Label }) {
			BadRequest(c, "each value requires a unique code and English label")
			return
		}
		seen[v.Code] = true
	}
	if row.Status == "" {
		row.Status = "active"
	}
	translations, values := row.Translations, row.Values
	id := uint(0)
	if c.Param("id") != "" {
		var err error
		id, err = idParam(c)
		if err != nil {
			BadRequest(c, "invalid id")
			return
		}
	}
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		existingValues := map[uint]bool{}
		if row.CategoryID != nil {
			var category models.CatalogCategory
			if err := tx.First(&category, *row.CategoryID).Error; err != nil {
				return errors.New("category not found")
			}
		}
		duplicate := tx.Model(&models.CatalogAttribute{}).Where("code = ? AND id <> ?", row.Code, id)
		if row.CategoryID == nil {
			duplicate = duplicate.Where("category_id IS NULL")
		} else {
			duplicate = duplicate.Where("category_id = ?", *row.CategoryID)
		}
		var duplicateCount int64
		if err := duplicate.Count(&duplicateCount).Error; err != nil {
			return err
		}
		if duplicateCount > 0 {
			return errors.New("attribute code already exists in this scope")
		}
		if id != 0 {
			var old models.CatalogAttribute
			if err := tx.First(&old, id).Error; err != nil {
				return err
			}
			row.ID = id
			if row.CategoryID != nil {
				var incompatible int64
				if err := tx.Table("catalog_product_attribute_values AS pav").
					Joins("JOIN catalog_products AS p ON p.id = pav.product_id").
					Where("pav.attribute_id = ? AND p.category_id <> ?", id, *row.CategoryID).Count(&incompatible).Error; err != nil {
					return err
				}
				if incompatible > 0 {
					return errors.New("attribute is used by products in another category")
				}
			}
			var stored []models.CatalogAttributeValue
			if err := tx.Where("attribute_id = ?", id).Find(&stored).Error; err != nil {
				return err
			}
			for _, value := range stored {
				existingValues[value.ID] = true
			}
			if err := tx.Model(&old).Updates(map[string]any{"category_id": row.CategoryID, "code": row.Code, "sort_order": row.SortOrder, "status": row.Status}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Where("attribute_id = ?", id).Delete(&models.CatalogAttributeTranslation{}).Error; err != nil {
				return err
			}
		} else {
			row.Translations = nil
			row.Values = nil
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		for _, t := range translations {
			t.ID = 0
			t.AttributeID = row.ID
			if err := tx.Create(&t).Error; err != nil {
				return err
			}
		}
		for _, v := range values {
			labels := v.Translations
			v.AttributeID = row.ID
			v.Translations = nil
			if v.ID == 0 {
				if err := tx.Create(&v).Error; err != nil {
					return err
				}
			} else {
				if !existingValues[v.ID] {
					return errors.New("attribute value does not belong to this attribute")
				}
				delete(existingValues, v.ID)
				if err := tx.Model(&models.CatalogAttributeValue{}).Where("id = ? AND attribute_id = ?", v.ID, row.ID).Updates(map[string]any{"code": v.Code, "sort_order": v.SortOrder}).Error; err != nil {
					return err
				}
				if err := tx.Unscoped().Where("value_id = ?", v.ID).Delete(&models.CatalogAttributeValueTranslation{}).Error; err != nil {
					return err
				}
			}
			for _, t := range labels {
				t.ID = 0
				t.ValueID = v.ID
				if err := tx.Create(&t).Error; err != nil {
					return err
				}
			}
		}
		for valueID := range existingValues {
			var used int64
			if err := tx.Model(&models.CatalogProductAttributeValue{}).Where("value_id = ?", valueID).Count(&used).Error; err != nil {
				return err
			}
			if used > 0 {
				return errors.New("remove this value from products before deleting it")
			}
			if err := tx.Unscoped().Where("value_id = ?", valueID).Delete(&models.CatalogAttributeValueTranslation{}).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Delete(&models.CatalogAttributeValue{}, valueID).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	if id == 0 {
		Created(c, row)
	} else {
		OK(c, row)
	}
}

func (h CatalogHandler) DeleteAttribute(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var used int64
	if err := h.DB.Model(&models.CatalogProductAttributeValue{}).Where("attribute_id = ?", id).Count(&used).Error; err != nil {
		Internal(c, err)
		return
	}
	if used > 0 {
		BadRequest(c, "attribute is used by products")
		return
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("value_id IN (SELECT id FROM catalog_attribute_values WHERE attribute_id = ?)", id).Delete(&models.CatalogAttributeValueTranslation{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("attribute_id = ?", id).Delete(&models.CatalogAttributeValue{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("attribute_id = ?", id).Delete(&models.CatalogAttributeTranslation{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.CatalogAttribute{}, id).Error
	})
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}
