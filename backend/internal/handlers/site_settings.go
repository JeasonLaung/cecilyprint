package handlers

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/siteinfo"
	"gorm.io/gorm"
)

type SiteSettingsHandler struct{ Store *siteinfo.Store }

func NewSiteSettingsHandler(db *gorm.DB) *SiteSettingsHandler {
	return &SiteSettingsHandler{Store: siteinfo.NewStore(db)}
}

func (h *SiteSettingsHandler) Get(c *gin.Context) {
	settings, err := h.Store.Load(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, settings)
}

func (h *SiteSettingsHandler) Update(c *gin.Context) {
	var body siteinfo.Settings
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	settings, err := h.Store.Save(c.Request.Context(), body)
	if err != nil {
		if errors.Is(err, siteinfo.ErrInvalidSettings) {
			BadRequest(c, strings.TrimPrefix(err.Error(), siteinfo.ErrInvalidSettings.Error()+": "))
			return
		}
		Internal(c, err)
		return
	}
	OK(c, settings)
}
