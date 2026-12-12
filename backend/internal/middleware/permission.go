package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

// RequireRoutePermission maps every authenticated management route to an
// existing menu permission and denies routes that have no explicit mapping.
func RequireRoutePermission(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/auth/") {
			c.Next()
			return
		}
		code, err := routePermission(c, db)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": 400, "message": "unable to determine route permission"})
			return
		}
		allowed := code != "" && userHasPermission(db, FromContext(c).ID, code)
		if !allowed && strings.HasPrefix(c.Request.URL.Path, "/api/operations/price-updates/subscribers") {
			allowed = userHasPermission(db, FromContext(c).ID, "menu:marketing:unsubscribed")
		}
		if !allowed {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": 403, "message": "forbidden"})
			return
		}
		c.Next()
	}
}

func userHasPermission(db *gorm.DB, userID uint, code string) bool {
	var count int64
	err := db.Table("users").
		Joins("JOIN user_roles ur ON ur.user_id = users.id").
		Joins("JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL AND r.status = ?", "active").
		Joins("LEFT JOIN role_permissions rp ON rp.role_id = r.id").
		Joins("LEFT JOIN permissions p ON p.id = rp.permission_id AND p.deleted_at IS NULL AND p.status = ?", "active").
		Where("users.id = ? AND users.deleted_at IS NULL AND users.status = ? AND (r.code = ? OR (? <> ? AND p.code = ?))", userID, "active", "admin", code, "role:admin", code).
		Limit(1).Count(&count).Error
	return err == nil && count > 0
}

func routePermission(c *gin.Context, db *gorm.DB) (string, error) {
	path := c.Request.URL.Path
	switch {
	case strings.HasPrefix(path, "/api/catalog/categories"):
		return "menu:catalog:categories", nil
	case strings.HasPrefix(path, "/api/catalog/products"):
		return "menu:catalog:products", nil
	case strings.HasPrefix(path, "/api/catalog/attributes"):
		return "menu:catalog:attributes", nil
	case strings.HasPrefix(path, "/api/content"):
		contentType, err := contentPermissionType(c, db)
		return "menu:content:" + contentType, err
	case strings.HasPrefix(path, "/api/page-paths"):
		return "menu:content:page-paths", nil
	case strings.HasPrefix(path, "/api/system/logs"):
		return "menu:system:logs", nil
	case strings.HasPrefix(path, "/api/system/users"):
		return "role:admin", nil
	case strings.HasPrefix(path, "/api/system/salespeople"), strings.HasPrefix(path, "/api/system/default-salesperson"):
		return "menu:system:salespeople", nil
	case strings.HasPrefix(path, "/api/system/roles"):
		return "role:admin", nil
	case strings.HasPrefix(path, "/api/system/permissions"):
		return "role:admin", nil
	case strings.HasPrefix(path, "/api/system/i18n"):
		return "menu:system:i18n", nil
	case strings.HasPrefix(path, "/api/system/email-settings"):
		return "role:admin", nil
	case strings.HasPrefix(path, "/api/system/ai-settings"):
		return "role:admin", nil
	case strings.HasPrefix(path, "/api/system/site-settings"):
		return "menu:system:site", nil
	case strings.HasPrefix(path, "/api/system/security-settings"):
		return "menu:system:security", nil
	case strings.HasPrefix(path, "/api/system/notification-settings"):
		return "role:admin", nil
	case strings.HasPrefix(path, "/api/files"):
		return "menu:system:files", nil
	case strings.HasPrefix(path, "/api/build"):
		return "role:admin", nil
	case strings.HasPrefix(path, "/api/operations/seo"):
		return "menu:operations:seo", nil
	case strings.HasPrefix(path, "/api/operations/inventory-price-broadcast"):
		return "menu:inventory-price-broadcast", nil
	case strings.HasPrefix(path, "/api/operations/price-updates"):
		return "menu:price-updates", nil
	case strings.HasPrefix(path, "/api/operations/inquiries"):
		return "menu:inquiries", nil
	case strings.HasPrefix(path, "/api/operations/marketing/templates"):
		return "menu:marketing:templates", nil
	case strings.HasPrefix(path, "/api/operations/marketing/campaigns"):
		return "menu:marketing:campaigns", nil
	case strings.HasPrefix(path, "/api/operations/marketing/drafts"):
		return "menu:email-management:compose", nil
	case strings.HasPrefix(path, "/api/operations/marketing/sent"):
		return "menu:email-management:sent", nil
	case strings.HasPrefix(path, "/api/email/inbox"):
		return "menu:email-management:inbox", nil
	case strings.HasPrefix(path, "/api/email/mailboxes"):
		if c.Request.Method == http.MethodGet {
			return "menu:email-management:compose", nil
		}
		return "role:admin", nil
	case strings.HasPrefix(path, "/api/email/contacts"):
		return "menu:email-management:contacts", nil
	case strings.HasPrefix(path, "/api/email/trash"):
		return "menu:email-management:trash", nil
	case strings.HasPrefix(path, "/api/operations/marketing/send-logs"):
		return "menu:marketing:send-logs", nil
	case strings.HasPrefix(path, "/api/operations/marketing/stats"):
		return "menu:marketing:stats", nil
	}
	return "", nil
}

func contentPermissionType(c *gin.Context, db *gorm.DB) (string, error) {
	if value := strings.TrimSpace(c.Query("type")); value != "" {
		return value, nil
	}
	if c.Request.Method == http.MethodPost {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			return "", err
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		var payload struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return "", err
		}
		return strings.TrimSpace(payload.Type), nil
	}
	var entry models.ContentEntry
	if err := db.Select("type").First(&entry, c.Param("id")).Error; err != nil {
		return "", err
	}
	return entry.Type, nil
}
