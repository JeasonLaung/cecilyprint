package handlers

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

type CatalogHandler struct{ DB *gorm.DB }

var localeCode = regexp.MustCompile(`^[a-z]{2}$`)

func isPublic(c *gin.Context) bool { return strings.HasPrefix(c.FullPath(), "/api/public/") }
func idParam(c *gin.Context) (uint, error) {
	n, err := strconv.ParseUint(c.Param("id"), 10, 32)
	return uint(n), err
}
func validTranslations[T any](rows []T, locale func(T) string, name func(T) string) bool {
	seen := map[string]bool{}
	for _, row := range rows {
		l := locale(row)
		if !localeCode.MatchString(l) || seen[l] || strings.TrimSpace(name(row)) == "" {
			return false
		}
		seen[l] = true
	}
	return seen["en"]
}
func (h CatalogHandler) Categories(c *gin.Context) {
	var rows []models.CatalogCategory
	q := h.DB.WithContext(c.Request.Context()).Preload("Translations")
	if isPublic(c) {
		q = q.Where("status = ?", "active").Order("pinned DESC, sort_order ASC, id ASC")
	} else {
		if search := strings.TrimSpace(c.Query("q")); search != "" {
			like := "%" + search + "%"
			q = q.Where("slug LIKE ? OR EXISTS (SELECT 1 FROM catalog_category_translations t WHERE t.category_id = catalog_categories.id AND t.name LIKE ?)", like, like)
		}
		if status := c.Query("status"); status != "" {
			q = q.Where("catalog_categories.status = ?", status)
		}
		if pinned := c.Query("pinned"); pinned == "true" || pinned == "false" {
			q = q.Where("catalog_categories.pinned = ?", pinned == "true")
		}
		q = q.Order(catalogListOrder(c, map[string]string{
			"id": "catalog_categories.id", "image": "catalog_categories.image_url",
			"name":   "(SELECT t.name FROM catalog_category_translations t WHERE t.category_id = catalog_categories.id AND t.locale = 'en' LIMIT 1)",
			"slug":   "catalog_categories.slug",
			"parent": "(SELECT t.name FROM catalog_category_translations t WHERE t.category_id = catalog_categories.parent_id AND t.locale = 'en' LIMIT 1)",
			"pinned": "catalog_categories.pinned", "sort_order": "catalog_categories.sort_order",
			"status": "catalog_categories.status",
		}))
	}
	q, total, page, size, err := catalogListPage(c, q, &models.CatalogCategory{})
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
func (h CatalogHandler) SaveCategory(c *gin.Context) {
	var row models.CatalogCategory
	if err := c.ShouldBindJSON(&row); err != nil {
		BadRequest(c, err.Error())
		return
	}
	row.Slug = strings.TrimSpace(row.Slug)
	if row.Slug == "" || !validTranslations(row.Translations, func(t models.CatalogCategoryTranslation) string { return t.Locale }, func(t models.CatalogCategoryTranslation) string { return t.Name }) {
		BadRequest(c, "slug and English category name are required")
		return
	}
	if row.Status == "" {
		row.Status = "active"
	}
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
		if row.ParentID != nil {
			seen := map[uint]bool{}
			for parentID := row.ParentID; parentID != nil; {
				if *parentID == id || seen[*parentID] {
					return errors.New("category parent would create a cycle")
				}
				seen[*parentID] = true
				var parent models.CatalogCategory
				if err := tx.First(&parent, *parentID).Error; err != nil {
					return errors.New("parent category not found")
				}
				parentID = parent.ParentID
			}
		}
		if id != 0 {
			var old models.CatalogCategory
			if err := tx.First(&old, id).Error; err != nil {
				return err
			}
			row.ID = id
			if err := tx.Model(&old).Updates(map[string]any{"slug": row.Slug, "parent_id": row.ParentID, "image_url": row.ImageURL, "pinned": row.Pinned, "sort_order": row.SortOrder, "status": row.Status}).Error; err != nil {
				return err
			}
			if err := tx.Where("category_id = ?", id).Unscoped().Delete(&models.CatalogCategoryTranslation{}).Error; err != nil {
				return err
			}
		} else {
			translations := row.Translations
			row.Translations = nil
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			row.Translations = translations
		}
		for i := range row.Translations {
			row.Translations[i].ID = 0
			row.Translations[i].CategoryID = row.ID
			if err := tx.Create(&row.Translations[i]).Error; err != nil {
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
func (h CatalogHandler) DeleteCategory(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	var count int64
	if err = h.DB.Model(&models.CatalogProduct{}).Where("category_id = ?", id).Count(&count).Error; err != nil {
		Internal(c, err)
		return
	}
	if count > 0 {
		BadRequest(c, "category contains products")
		return
	}
	if err := h.DB.Model(&models.CatalogCategory{}).Where("parent_id = ?", id).Count(&count).Error; err != nil {
		Internal(c, err)
		return
	}
	if count > 0 {
		BadRequest(c, "category contains child categories")
		return
	}
	if err := h.DB.Model(&models.CatalogAttribute{}).Where("category_id = ?", id).Count(&count).Error; err != nil {
		Internal(c, err)
		return
	}
	if count > 0 {
		BadRequest(c, "category contains attributes")
		return
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("category_id = ?", id).Unscoped().Delete(&models.CatalogCategoryTranslation{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.CatalogCategory{}, id).Error
	})
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}
func productQuery(db *gorm.DB) *gorm.DB {
	return db.Preload("Category.Translations").Preload("Translations").Preload("Images", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order ASC, id ASC") }).Preload("Images.Translations").Preload("AttributeValues", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order ASC, id ASC") })
}
func sanitizePublicProductDescription(c *gin.Context, row *models.CatalogProduct) {
	for index := range row.Translations {
		row.Translations[index].Description = sanitizePublicHTML(c, row.Translations[index].Description)
	}
}
func (h CatalogHandler) Products(c *gin.Context) {
	var rows []models.CatalogProduct
	q := productQuery(h.DB.WithContext(c.Request.Context()))
	if isPublic(c) {
		q = q.Joins("JOIN catalog_categories ON catalog_categories.id = catalog_products.category_id").Where("catalog_products.status = ? AND catalog_categories.status = ?", "active", "active").Order("catalog_products.pinned DESC, catalog_products.sort_order ASC, catalog_products.id ASC")
	} else {
		if search := strings.TrimSpace(c.Query("q")); search != "" {
			like := "%" + search + "%"
			q = q.Where("catalog_products.sku LIKE ? OR catalog_products.slug LIKE ? OR EXISTS (SELECT 1 FROM catalog_product_translations t WHERE t.product_id = catalog_products.id AND t.name LIKE ?)", like, like, like)
		}
		if status := c.Query("status"); status != "" {
			q = q.Where("catalog_products.status = ?", status)
		}
		if pinned := c.Query("pinned"); pinned == "true" || pinned == "false" {
			q = q.Where("catalog_products.pinned = ?", pinned == "true")
		}
		q = q.Order(catalogListOrder(c, map[string]string{
			"id":       "catalog_products.id",
			"image":    "(SELECT i.url FROM catalog_product_images i WHERE i.id = catalog_products.primary_image_id LIMIT 1)",
			"name":     "(SELECT t.name FROM catalog_product_translations t WHERE t.product_id = catalog_products.id AND t.locale = 'en' LIMIT 1)",
			"sku":      "catalog_products.sku",
			"category": "(SELECT t.name FROM catalog_category_translations t WHERE t.category_id = catalog_products.category_id AND t.locale = 'en' LIMIT 1)",
			"moq":      "catalog_products.moq", "unit_price": "catalog_products.unit_price",
			"pinned": "catalog_products.pinned", "sort_order": "catalog_products.sort_order",
			"status": "catalog_products.status",
		}))
	}
	if v := c.Query("category_id"); v != "" {
		q = q.Where("catalog_products.category_id = ?", v)
	}
	q, total, page, size, err := catalogListPage(c, q, &models.CatalogProduct{})
	if err != nil {
		Internal(c, err)
		return
	}
	if err := q.Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	if isPublic(c) {
		for index := range rows {
			sanitizePublicProductDescription(c, &rows[index])
		}
	}
	catalogListResponse(c, rows, total, page, size)
}
func (h CatalogHandler) Product(c *gin.Context) {
	var row models.CatalogProduct
	q := productQuery(h.DB.WithContext(c.Request.Context()))
	if isPublic(c) {
		q = q.Where("slug = ? AND status = ?", c.Param("id"), "active")
	} else {
		q = q.Where("id = ?", c.Param("id"))
	}
	if err := q.First(&row).Error; err != nil {
		NotFound(c, "product not found")
		return
	}
	if isPublic(c) && row.Category.Status != "active" {
		NotFound(c, "product not found")
		return
	}
	if isPublic(c) {
		sanitizePublicProductDescription(c, &row)
	}
	OK(c, row)
}

type productInput struct {
	models.CatalogProduct
	PrimaryImageIndex *int `json:"primary_image_index"`
}

func (h CatalogHandler) SaveProduct(c *gin.Context) {
	var input productInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	row := input.CatalogProduct
	row.Slug = strings.TrimSpace(row.Slug)
	row.SKU = strings.TrimSpace(row.SKU)
	if row.CategoryID == 0 || row.Slug == "" || row.SKU == "" || !validTranslations(row.Translations, func(t models.CatalogProductTranslation) string { return t.Locale }, func(t models.CatalogProductTranslation) string { return t.Name }) {
		BadRequest(c, "category, slug, SKU and English product name are required")
		return
	}
	if row.MOQ != nil && *row.MOQ < 1 {
		BadRequest(c, "MOQ must be positive")
		return
	}
	if row.UnitPrice != nil && *row.UnitPrice < 0 {
		BadRequest(c, "price must be nonnegative")
		return
	}
	if row.Status == "" {
		row.Status = "draft"
	}
	if row.Status == "active" {
		for _, translation := range row.Translations {
			if translation.Locale == "en" && strings.TrimSpace(translation.Summary) == "" {
				BadRequest(c, "published products need an English summary")
				return
			}
		}
	}
	if row.Unit == "" {
		row.Unit = "piece"
	}
	if len(row.Images) > 0 && input.PrimaryImageIndex == nil {
		firstImage := 0
		input.PrimaryImageIndex = &firstImage
	}
	if input.PrimaryImageIndex != nil && (*input.PrimaryImageIndex < 0 || *input.PrimaryImageIndex >= len(row.Images)) {
		BadRequest(c, "invalid primary image")
		return
	}
	if row.Status == "active" && (len(row.Images) == 0 || input.PrimaryImageIndex == nil) {
		BadRequest(c, "published products need a primary image")
		return
	}
	id := uint(0)
	if c.Param("id") != "" {
		var err error
		id, err = idParam(c)
		if err != nil {
			BadRequest(c, "invalid id")
			return
		}
	}
	existingURLs := map[string]bool{}
	if id != 0 {
		var existing []models.CatalogProductImage
		if err := h.DB.Where("product_id = ?", id).Find(&existing).Error; err != nil {
			Internal(c, err)
			return
		}
		for _, image := range existing {
			existingURLs[image.URL] = true
		}
	}
	for _, image := range row.Images {
		if !strings.HasPrefix(image.URL, "local://") && !existingURLs[image.URL] {
			BadRequest(c, "product images must come from the file manager")
			return
		}
	}
	row.PrimaryImageID = nil
	err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var category models.CatalogCategory
		if err := tx.First(&category, row.CategoryID).Error; err != nil {
			return errors.New("category not found")
		}
		if id != 0 {
			var old models.CatalogProduct
			if err := tx.First(&old, id).Error; err != nil {
				return err
			}
			row.ID = id
			if err := tx.Model(&old).Updates(map[string]any{"category_id": row.CategoryID, "slug": row.Slug, "sku": row.SKU, "moq": row.MOQ, "unit": row.Unit, "unit_price": row.UnitPrice, "pinned": row.Pinned, "sort_order": row.SortOrder, "status": row.Status, "primary_image_id": nil}).Error; err != nil {
				return err
			}
			if err := tx.Where("product_id = ?", id).Unscoped().Delete(&models.CatalogProductTranslation{}).Error; err != nil {
				return err
			}
			if err := tx.Where("image_id IN (SELECT id FROM catalog_product_images WHERE product_id = ?)", id).Unscoped().Delete(&models.CatalogProductImageTranslation{}).Error; err != nil {
				return err
			}
			if err := tx.Where("product_id = ?", id).Unscoped().Delete(&models.CatalogProductImage{}).Error; err != nil {
				return err
			}
			if err := tx.Where("product_id = ?", id).Unscoped().Delete(&models.CatalogProductAttributeValue{}).Error; err != nil {
				return err
			}
		} else {
			row.Translations = nil
			row.Images = nil
			row.AttributeValues = nil
			row.Category = models.CatalogCategory{}
			row.PrimaryImageID = nil
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		for _, t := range input.Translations {
			t.ID = 0
			t.ProductID = row.ID
			if err := tx.Create(&t).Error; err != nil {
				return err
			}
		}
		for i, image := range input.Images {
			image.ID = 0
			image.ProductID = row.ID
			translations := image.Translations
			image.Translations = nil
			if err := tx.Create(&image).Error; err != nil {
				return err
			}
			for _, t := range translations {
				t.ID = 0
				t.ImageID = image.ID
				if !localeCode.MatchString(t.Locale) {
					return errors.New("invalid image locale")
				}
				if err := tx.Create(&t).Error; err != nil {
					return err
				}
			}
			if input.PrimaryImageIndex != nil && *input.PrimaryImageIndex == i {
				row.PrimaryImageID = &image.ID
			}
		}
		if row.PrimaryImageID != nil {
			if err := tx.Model(&models.CatalogProduct{}).Where("id = ?", row.ID).Update("primary_image_id", *row.PrimaryImageID).Error; err != nil {
				return err
			}
		}
		for _, v := range input.AttributeValues {
			var value models.CatalogAttributeValue
			if err := tx.Where("id = ? AND attribute_id = ?", v.ValueID, v.AttributeID).First(&value).Error; err != nil {
				return errors.New("attribute value does not belong to attribute")
			}
			var attribute models.CatalogAttribute
			if err := tx.First(&attribute, v.AttributeID).Error; err != nil || (attribute.CategoryID != nil && *attribute.CategoryID != row.CategoryID) {
				return errors.New("attribute does not belong to product category")
			}
			v.ID = 0
			v.ProductID = row.ID
			if err := tx.Create(&v).Error; err != nil {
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
func (h CatalogHandler) DeleteProduct(c *gin.Context) {
	id, err := idParam(c)
	if err != nil {
		BadRequest(c, "invalid id")
		return
	}
	err = h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.CatalogProduct{}).Where("id = ?", id).Update("primary_image_id", nil).Error; err != nil {
			return err
		}
		if err := tx.Where("product_id = ?", id).Unscoped().Delete(&models.CatalogProductAttributeValue{}).Error; err != nil {
			return err
		}
		if err := tx.Where("image_id IN (SELECT id FROM catalog_product_images WHERE product_id = ?)", id).Unscoped().Delete(&models.CatalogProductImageTranslation{}).Error; err != nil {
			return err
		}
		if err := tx.Where("product_id = ?", id).Unscoped().Delete(&models.CatalogProductImage{}).Error; err != nil {
			return err
		}
		if err := tx.Where("product_id = ?", id).Unscoped().Delete(&models.CatalogProductTranslation{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.CatalogProduct{}, id).Error
	})
	if err != nil {
		Internal(c, err)
		return
	}
	c.JSON(http.StatusOK, R{Code: 0, Message: "ok", Data: gin.H{"deleted": true}})
}
