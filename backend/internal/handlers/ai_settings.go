package handlers

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/aisettings"
	"github.com/jeason/starpleats/internal/config"
	"gorm.io/gorm"
)

type AISettingsHandler struct {
	Store *aisettings.Store
}

func NewAISettingsHandler(db *gorm.DB, cfg *config.Config) *AISettingsHandler {
	store, err := aisettings.NewStore(db, cfg.AppEncryptionKey)
	if err != nil {
		panic("aisettings.NewStore: " + err.Error())
	}
	return &AISettingsHandler{Store: store}
}

func (h *AISettingsHandler) Get(c *gin.Context) {
	settings, err := h.Store.Settings()
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, settings)
}

func (h *AISettingsHandler) Update(c *gin.Context) {
	var body aisettings.Settings
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	settings, err := h.Store.Save(body)
	if err != nil {
		if errors.Is(err, aisettings.ErrInvalidSettings) {
			BadRequest(c, strings.TrimPrefix(err.Error(), aisettings.ErrInvalidSettings.Error()+": "))
			return
		}
		Internal(c, err)
		return
	}
	OK(c, settings)
}
