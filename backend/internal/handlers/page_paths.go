package handlers

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

type PagePathHandler struct{ DB *gorm.DB }

type pagePathInput struct {
	Kind     string `json:"kind"`
	EntityID uint   `json:"entity_id"`
	Locale   string `json:"locale"`
	Path     string `json:"path"`
}

type pagePathItem struct {
	Kind        string `json:"kind"`
	EntityID    uint   `json:"entity_id"`
	Locale      string `json:"locale"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	DefaultPath string `json:"default_path"`
	Path        string `json:"path"`
}

var customPagePathPattern = regexp.MustCompile(`^/(?:[a-z0-9]+(?:-[a-z0-9]+)*/)+$`)

func defaultPagePath(kind, locale, slug string) string {
	return fmt.Sprintf("/%s/%s/%s/", locale, kind, slug)
}

func pagePathEntity(db *gorm.DB, kind string, id uint) (string, string, error) {
	switch kind {
	case "product":
		var row models.CatalogProduct
		if err := db.First(&row, id).Error; err != nil {
			return "", "", err
		}
		return row.Slug, row.Status, nil
	case "category":
		var row models.CatalogCategory
		if err := db.First(&row, id).Error; err != nil {
			return "", "", err
		}
		return row.Slug, row.Status, nil
	case "blog", "knowledge":
		var row models.ContentEntry
		if err := db.Where("id = ? AND type = ?", id, kind).First(&row).Error; err != nil {
			return "", "", err
		}
		return row.Slug, row.Status, nil
	}
	return "", "", fmt.Errorf("unsupported page kind")
}

func (h PagePathHandler) PublicList(c *gin.Context) {
	result := []models.PagePathOverride{}
	queries := []struct {
		join      string
		predicate string
		args      []any
	}{
		{"JOIN catalog_products entity ON entity.id = p.entity_id JOIN catalog_categories parent ON parent.id = entity.category_id", "p.kind = ? AND entity.status = ? AND entity.deleted_at IS NULL AND parent.status = ? AND parent.deleted_at IS NULL", []any{"product", "active", "active"}},
		{"JOIN catalog_categories entity ON entity.id = p.entity_id", "p.kind = ? AND entity.status = ? AND entity.deleted_at IS NULL", []any{"category", "active"}},
		{"JOIN content_entries entity ON entity.id = p.entity_id AND entity.locale = p.locale AND entity.type = p.kind", "p.kind IN ? AND entity.status = ? AND entity.deleted_at IS NULL AND (entity.published_at IS NULL OR entity.published_at <= ?)", []any{[]string{"blog", "knowledge"}, "published", time.Now()}},
	}
	for _, query := range queries {
		var rows []models.PagePathOverride
		if err := h.DB.Table("page_path_overrides AS p").Select("p.*").Joins(query.join).Where("p.deleted_at IS NULL AND "+query.predicate, query.args...).Scan(&rows).Error; err != nil {
			Internal(c, err)
			return
		}
		result = append(result, rows...)
	}
	OK(c, gin.H{"list": result})
}

func (h PagePathHandler) AdminList(c *gin.Context) {
	var overrides []models.PagePathOverride
	if err := h.DB.Find(&overrides).Error; err != nil {
		Internal(c, err)
		return
	}
	paths := map[string]string{}
	for _, row := range overrides {
		paths[fmt.Sprintf("%s:%d:%s", row.Kind, row.EntityID, row.Locale)] = row.Path
	}
	items := []pagePathItem{}
	for _, locale := range []string{"en", "es"} {
		var products []models.CatalogProduct
		if err := h.DB.Preload("Translations").Find(&products).Error; err != nil {
			Internal(c, err)
			return
		}
		for _, row := range products {
			title := row.SKU
			for _, tr := range row.Translations {
				if tr.Locale == locale && tr.Name != "" {
					title = tr.Name
					break
				}
			}
			items = append(items, pagePathItem{"product", row.ID, locale, title, row.Status, defaultPagePath("product", locale, row.Slug), paths[fmt.Sprintf("product:%d:%s", row.ID, locale)]})
		}
		var categories []models.CatalogCategory
		if err := h.DB.Preload("Translations").Find(&categories).Error; err != nil {
			Internal(c, err)
			return
		}
		for _, row := range categories {
			title := row.Slug
			for _, tr := range row.Translations {
				if tr.Locale == locale && tr.Name != "" {
					title = tr.Name
					break
				}
			}
			items = append(items, pagePathItem{"category", row.ID, locale, title, row.Status, defaultPagePath("category", locale, row.Slug), paths[fmt.Sprintf("category:%d:%s", row.ID, locale)]})
		}
		var entries []models.ContentEntry
		if err := h.DB.Where("type IN ? AND locale = ?", []string{"blog", "knowledge"}, locale).Find(&entries).Error; err != nil {
			Internal(c, err)
			return
		}
		for _, row := range entries {
			items = append(items, pagePathItem{row.Type, row.ID, locale, row.Title, row.Status, defaultPagePath(row.Type, locale, row.Slug), paths[fmt.Sprintf("%s:%d:%s", row.Type, row.ID, locale)]})
		}
	}
	OK(c, gin.H{"list": items})
}

func (h PagePathHandler) Save(c *gin.Context) {
	var input pagePathInput
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	input.Path = strings.TrimSpace(input.Path)
	if input.Path != "" && !strings.HasSuffix(input.Path, "/") {
		input.Path += "/"
	}
	if input.Locale != "en" && input.Locale != "es" {
		BadRequest(c, "locale must be en or es")
		return
	}
	if input.EntityID == 0 {
		BadRequest(c, "entity_id is required")
		return
	}
	slug, _, err := pagePathEntity(h.DB, input.Kind, input.EntityID)
	if err != nil {
		BadRequest(c, "page entity not found")
		return
	}
	if input.Kind == "blog" || input.Kind == "knowledge" {
		var count int64
		h.DB.Model(&models.ContentEntry{}).Where("id = ? AND locale = ?", input.EntityID, input.Locale).Count(&count)
		if count == 0 {
			BadRequest(c, "locale does not match article")
			return
		}
	}
	if input.Path == defaultPagePath(input.Kind, input.Locale, slug) {
		input.Path = ""
	}
	if input.Path != "" {
		if len(input.Path) > 255 || !customPagePathPattern.MatchString(input.Path) || (input.Locale == "es" && !strings.HasPrefix(input.Path, "/es/")) || (input.Locale == "en" && strings.HasPrefix(input.Path, "/es/")) {
			BadRequest(c, "English paths may use /abcd/ or /en/abcd/; Spanish paths must start with /es/")
			return
		}
		segments := strings.Split(strings.Trim(input.Path, "/"), "/")
		segment := segments[0]
		if segment == "en" || segment == "es" {
			if len(segments) < 2 {
				BadRequest(c, "path cannot be a language home page")
				return
			}
			if segment != input.Locale {
				BadRequest(c, "path language does not match the page locale")
				return
			}
			segment = segments[1]
		}
		if map[string]bool{"product": true, "category": true, "blog": true, "knowledge": true, "about": true, "contact": true}[segment] {
			BadRequest(c, "path conflicts with a reserved page section")
			return
		}
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		var existing models.PagePathOverride
		lookup := tx.Where("kind = ? AND entity_id = ? AND locale = ?", input.Kind, input.EntityID, input.Locale).First(&existing)
		if input.Path == "" {
			if lookup.Error == gorm.ErrRecordNotFound {
				return nil
			}
			if lookup.Error != nil {
				return lookup.Error
			}
			return tx.Unscoped().Delete(&existing).Error
		}
		var collision int64
		if err := tx.Model(&models.PagePathOverride{}).Where("path = ? AND NOT (kind = ? AND entity_id = ? AND locale = ?)", input.Path, input.Kind, input.EntityID, input.Locale).Count(&collision).Error; err != nil {
			return err
		}
		if collision > 0 {
			return fmt.Errorf("path is already assigned to another page")
		}
		if lookup.Error == gorm.ErrRecordNotFound {
			return tx.Create(&models.PagePathOverride{Kind: input.Kind, EntityID: input.EntityID, Locale: input.Locale, Path: input.Path}).Error
		}
		if lookup.Error != nil {
			return lookup.Error
		}
		return tx.Model(&existing).Update("path", input.Path).Error
	})
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	OK(c, gin.H{"saved": true})
}
