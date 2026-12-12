package handlers

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/fileurl"
	"github.com/jeason/starpleats/internal/models"
	"github.com/microcosm-cc/bluemonday"
	"gorm.io/gorm"
)

var contentSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

var legalContentSlugs = map[string]bool{
	"terms-of-service":          true,
	"privacy-policy":            true,
	"refund-and-returns-policy": true,
	"terms-and-conditions":      true,
	"copyright-notice":          true,
}

var publicContentPolicy = func() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowStandardURLs()
	policy.AllowURLSchemes("local", "oss", "cdn")
	policy.AllowElements(
		"p", "br", "hr", "strong", "b", "em", "i", "u", "s", "blockquote",
		"h2", "h3", "h4", "h5", "h6", "ul", "ol", "li", "dl", "dt", "dd",
		"div", "section", "span", "table", "thead", "tbody", "tfoot", "tr", "th", "td",
		"figure", "figcaption", "a", "img", "code", "pre", "sup", "sub",
		"iframe", "video",
	)
	policy.AllowAttrs("href", "title", "target", "rel").OnElements("a")
	policy.AllowAttrs("src", "alt", "title", "width", "height", "loading").OnElements("img")
	policy.AllowAttrs("src").Matching(regexp.MustCompile(`^https://[^\s/]+(?:/[^\s]*)?$`)).OnElements("iframe")
	policy.AllowAttrs("title", "loading", "allowfullscreen").OnElements("iframe")
	policy.AllowAttrs("width", "height").Matching(regexp.MustCompile(`^[1-9][0-9]{0,3}$`)).OnElements("iframe", "video")
	policy.AllowAttrs("sandbox").Matching(regexp.MustCompile(`^allow-scripts allow-same-origin allow-presentation$`)).OnElements("iframe")
	policy.AllowAttrs("src").Matching(regexp.MustCompile(`^(?:https?://[^\s/]+|/static/files/[^\s]+)(?:/[^\s]*)?$`)).OnElements("video")
	policy.AllowAttrs("controls", "title", "aria-label").OnElements("video")
	policy.AllowAttrs("preload").Matching(regexp.MustCompile(`^(?:metadata|none)$`)).OnElements("video")
	policy.AllowStyles("width").Matching(regexp.MustCompile(`^[1-9][0-9]{0,3}(?:px|(?:\.[0-9]{1,2})?%)$`)).OnElements("iframe", "video")
	policy.AllowStyles("height").Matching(regexp.MustCompile(`^(?:auto|[1-9][0-9]{0,3}(?:px|(?:\.[0-9]{1,2})?%))$`)).OnElements("iframe", "video")
	policy.AllowStyles("max-width").Matching(regexp.MustCompile(`^(?:100%|none)$`)).OnElements("iframe", "video")
	policy.AllowStyles("aspect-ratio").Matching(regexp.MustCompile(`^[1-9][0-9]{0,3}(?:\.[0-9]{1,2})?\s*/\s*[1-9][0-9]{0,3}(?:\.[0-9]{1,2})?$`)).OnElements("iframe", "video")
	policy.AllowAttrs("colspan", "rowspan", "scope").OnElements("th", "td")
	policy.AllowAttrs("data-faq").OnElements("section")
	policy.AllowAttrs("class").Matching(regexp.MustCompile(`^[a-zA-Z0-9 _-]{1,120}$`)).OnElements("div", "section", "span", "p", "table")
	return policy
}()

func sanitizePublicHTML(c *gin.Context, body string) string {
	if _, ok := c.Get(fileurl.ContextKey); !ok {
		return publicContentPolicy.Sanitize(fileurl.DefaultSettings().Resolver().ResolveText(body))
	}
	resolved, _ := resolvePublicFileURLs(c, body).(string)
	return publicContentPolicy.Sanitize(resolved)
}

func isContentType(value string) bool {
	return value == "blog" || value == "knowledge" || value == "legal" || value == "page"
}

type ContentHandler struct{ DB *gorm.DB }

func NewContentHandler(db *gorm.DB) *ContentHandler { return &ContentHandler{DB: db} }

func (h *ContentHandler) List(c *gin.Context) {
	page, size := Page(c)
	var list []models.ContentEntry
	var total int64
	tx := h.DB.Model(&models.ContentEntry{})
	for column, value := range map[string]string{"type": c.Query("type"), "locale": c.Query("locale"), "status": c.Query("status")} {
		if value != "" {
			tx = tx.Where(column+" = ?", value)
		}
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		tx = tx.Where("title LIKE ? OR slug LIKE ?", "%"+q+"%", "%"+q+"%")
	}
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Order("sort_order, published_at desc, id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	for index := range list {
		list[index].Body = publicContentPolicy.Sanitize(list[index].Body)
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

func (h *ContentHandler) Get(c *gin.Context) {
	var entry models.ContentEntry
	if err := h.DB.First(&entry, c.Param("id")).Error; err != nil {
		NotFound(c, "content not found")
		return
	}
	entry.Body = publicContentPolicy.Sanitize(entry.Body)
	OK(c, entry)
}

func (h *ContentHandler) Create(c *gin.Context) {
	var entry models.ContentEntry
	if err := c.ShouldBindJSON(&entry); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := normalizeContent(&entry); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := h.DB.Create(&entry).Error; err != nil {
		Internal(c, err)
		return
	}
	Created(c, entry)
}

func (h *ContentHandler) Update(c *gin.Context) {
	var entry models.ContentEntry
	if err := h.DB.First(&entry, c.Param("id")).Error; err != nil {
		NotFound(c, "content not found")
		return
	}
	id, createdAt, contentType := entry.ID, entry.CreatedAt, entry.Type
	if err := c.ShouldBindJSON(&entry); err != nil {
		BadRequest(c, err.Error())
		return
	}
	entry.ID, entry.CreatedAt = id, createdAt
	if strings.TrimSpace(entry.Type) != contentType {
		BadRequest(c, "content type cannot be changed")
		return
	}
	if err := normalizeContent(&entry); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := h.DB.Save(&entry).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, entry)
}

func (h *ContentHandler) Delete(c *gin.Context) {
	result := h.DB.Delete(&models.ContentEntry{}, c.Param("id"))
	if result.Error != nil {
		Internal(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		NotFound(c, "content not found")
		return
	}
	OK(c, gin.H{"deleted": true})
}

func normalizeContent(entry *models.ContentEntry) error {
	entry.Type = strings.ToLower(strings.TrimSpace(entry.Type))
	entry.Locale = strings.TrimSpace(entry.Locale)
	entry.Slug = strings.ToLower(strings.TrimSpace(entry.Slug))
	entry.Title = strings.TrimSpace(entry.Title)
	entry.Status = strings.ToLower(strings.TrimSpace(entry.Status))
	entry.Body = publicContentPolicy.Sanitize(entry.Body)
	if !isContentType(entry.Type) {
		return fmt.Errorf("type must be blog, knowledge, legal or page")
	}
	if entry.Locale == "" {
		entry.Locale = "en"
	}
	if entry.Title == "" || !contentSlugPattern.MatchString(entry.Slug) {
		return fmt.Errorf("title is required and slug must contain lowercase letters, numbers and hyphens only")
	}
	if entry.Type == "legal" && !legalContentSlugs[entry.Slug] {
		return fmt.Errorf("legal slug must be privacy-policy, refund-and-returns-policy, terms-and-conditions, copyright-notice or legacy terms-of-service")
	}
	if entry.Type == "page" && entry.Slug != "about" {
		return fmt.Errorf("page slug must be about")
	}
	if entry.Status == "" {
		entry.Status = "draft"
	}
	if entry.Status != "draft" && entry.Status != "published" && entry.Status != "disabled" {
		return fmt.Errorf("status must be draft, published or disabled")
	}
	if entry.Status == "published" && entry.PublishedAt == nil {
		now := time.Now()
		entry.PublishedAt = &now
	}
	return nil
}

// PublicList is consumed by Astro at build time. Drafts and future scheduled
// entries are excluded so a rebuild cannot publish them early.
func (h *ContentHandler) PublicList(c *gin.Context) {
	contentType := strings.ToLower(c.Param("type"))
	if !isContentType(contentType) {
		BadRequest(c, "type must be blog, knowledge, legal or page")
		return
	}
	locale := strings.TrimSpace(c.DefaultQuery("locale", "en"))
	var list []models.ContentEntry
	err := h.DB.Where("type = ? AND locale = ? AND status = ? AND (published_at IS NULL OR published_at <= ?)", contentType, locale, "published", time.Now()).
		Order("sort_order, published_at desc, id desc").Find(&list).Error
	if err != nil {
		Internal(c, err)
		return
	}
	for index := range list {
		list[index].Body = sanitizePublicHTML(c, list[index].Body)
	}
	OK(c, gin.H{"list": list})
}

func (h *ContentHandler) PublicGet(c *gin.Context) {
	contentType := strings.ToLower(c.Param("type"))
	if !isContentType(contentType) {
		BadRequest(c, "type must be blog, knowledge, legal or page")
		return
	}
	locale := strings.TrimSpace(c.DefaultQuery("locale", "en"))
	var entry models.ContentEntry
	now := time.Now()
	err := h.DB.Where("type = ? AND slug = ? AND locale = ? AND status = ? AND (published_at IS NULL OR published_at <= ?)",
		contentType, c.Param("slug"), locale, "published", now).First(&entry).Error
	if err != nil {
		NotFound(c, "content not found")
		return
	}
	entry.Body = sanitizePublicHTML(c, entry.Body)
	OK(c, entry)
}
