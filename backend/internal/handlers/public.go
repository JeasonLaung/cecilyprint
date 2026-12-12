// Package handlers exposes read-only catalog APIs used during Astro builds.
package handlers

import (
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/siteinfo"
	"gorm.io/gorm"
)

type PublicHandler struct{ DB *gorm.DB }

func NewPublicHandler(db *gorm.DB) *PublicHandler { return &PublicHandler{DB: db} }

type SiteInfo struct {
	SiteName             string                    `json:"site_name"`
	SiteURL              string                    `json:"site_url"`
	AnalyticsEnabled     bool                      `json:"analytics_enabled"`
	GA4MeasurementID     string                    `json:"ga4_measurement_id"`
	DefaultMOQ           int                       `json:"default_moq"`
	DefaultCurrency      string                    `json:"default_currency"`
	GalleryImages        []siteinfo.GalleryImage   `json:"gallery_images"`
	GalleryVideos        []siteinfo.GalleryVideo   `json:"gallery_videos"`
	GalleryImagesEnabled bool                      `json:"gallery_images_enabled"`
	GalleryVideosEnabled bool                      `json:"gallery_videos_enabled"`
	SocialLinks          siteinfo.SocialLinks      `json:"social_links"`
	HomepageMetrics      []siteinfo.HomepageMetric `json:"homepage_metrics"`
}

var ga4MeasurementIDPattern = regexp.MustCompile(`^G-[A-Z0-9]{4,20}$`)

func publicGA4Config(values map[string]string) (bool, string) {
	measurementID := strings.ToUpper(strings.TrimSpace(values["ga4.measurement_id"]))
	if !strings.EqualFold(strings.TrimSpace(values["analytics.enabled"]), "true") || !ga4MeasurementIDPattern.MatchString(measurementID) {
		return false, ""
	}
	return true, measurementID
}

type PublicSalesperson struct {
	Name      string   `json:"name"`
	Position  string   `json:"position"`
	WhatsApp  string   `json:"whatsapp"`
	Avatar    string   `json:"avatar"`
	Languages []string `json:"languages"`
	SortOrder int      `json:"sort_order"`
}

// Only the configured default contact exposes direct phone and email details.
type PublicSalespersonContact struct {
	PublicSalesperson
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	Address string `json:"address"`
}

func (h *PublicHandler) Site(c *gin.Context) {
	settings, err := siteinfo.NewStore(h.DB).Load(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	var analyticsRows []models.SEOSetting
	if err := h.DB.WithContext(c.Request.Context()).Where("`key` IN ?", []string{"analytics.enabled", "ga4.measurement_id"}).Find(&analyticsRows).Error; err != nil {
		Internal(c, err)
		return
	}
	analyticsValues := make(map[string]string, len(analyticsRows))
	for _, row := range analyticsRows {
		analyticsValues[row.Key] = strings.TrimSpace(row.Value)
	}
	analyticsEnabled, measurementID := publicGA4Config(analyticsValues)
	info := SiteInfo{
		SiteName: settings.SiteName, SiteURL: settings.PublicURL,
		AnalyticsEnabled: analyticsEnabled, GA4MeasurementID: measurementID,
		DefaultMOQ:      settings.WholesaleMOQ,
		DefaultCurrency: settings.Currency,
		GalleryImages:   settings.GalleryImages, GalleryVideos: settings.GalleryVideos,
		GalleryImagesEnabled: settings.GalleryImagesEnabled, GalleryVideosEnabled: settings.GalleryVideosEnabled,
		SocialLinks:     settings.SocialLinks,
		HomepageMetrics: settings.HomepageMetrics,
	}
	OK(c, info)
}

func (h *PublicHandler) ListSalespeople(c *gin.Context) {
	var rows []models.Salesperson
	if err := h.DB.Where("enabled = ?", true).Order("sort_order asc, id asc").Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	list := make([]PublicSalesperson, 0, len(rows))
	for _, row := range rows {
		list = append(list, PublicSalesperson{
			Name: row.Name, Position: row.Position, WhatsApp: row.WhatsApp,
			Avatar: row.Avatar, Languages: row.Languages, SortOrder: row.SortOrder,
		})
	}
	OK(c, gin.H{"list": list})
}

func (h *PublicHandler) DefaultSalesperson(c *gin.Context) {
	var salesperson models.Salesperson
	if err := h.DB.Where("is_default = ? AND enabled = ?", true, true).Order("sort_order asc, id asc").First(&salesperson).Error; err != nil && err != gorm.ErrRecordNotFound {
		Internal(c, err)
		return
	}
	if salesperson.ID == 0 {
		if err := h.DB.Where("enabled = ?", true).Order("sort_order asc, id asc").First(&salesperson).Error; err != nil && err != gorm.ErrRecordNotFound {
			Internal(c, err)
			return
		}
	}
	if salesperson.ID == 0 {
		NotFound(c, "no enabled salesperson")
		return
	}
	OK(c, PublicSalespersonContact{
		PublicSalesperson: PublicSalesperson{Name: salesperson.Name, Position: salesperson.Position, WhatsApp: salesperson.WhatsApp, Avatar: salesperson.Avatar, Languages: salesperson.Languages, SortOrder: salesperson.SortOrder},
		Phone:             salesperson.Phone,
		Email:             salesperson.Email,
		Address:           salesperson.Address,
	})
}
