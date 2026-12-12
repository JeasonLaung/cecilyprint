package handlers

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const i18nSettingKey = "i18n.languages"

var localeCodePattern = regexp.MustCompile(`^[a-z]{2,3}$`)

type I18nLanguage struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	NativeName string `json:"native_name"`
	Enabled    bool   `json:"enabled"`
	IsDefault  bool   `json:"is_default"`
	SortOrder  int    `json:"sort_order"`
}

type I18nSettings struct {
	Languages []I18nLanguage `json:"languages"`
}

type I18nHandler struct{ DB *gorm.DB }

func NewI18nHandler(db *gorm.DB) *I18nHandler { return &I18nHandler{DB: db} }

func defaultI18nSettings() I18nSettings {
	return I18nSettings{Languages: []I18nLanguage{
		{Code: "en", Name: "English", NativeName: "English", Enabled: true, IsDefault: true, SortOrder: 10},
		{Code: "de", Name: "German", NativeName: "Deutsch", Enabled: true, SortOrder: 20},
		{Code: "fr", Name: "French", NativeName: "Français", Enabled: true, SortOrder: 30},
		{Code: "it", Name: "Italian", NativeName: "Italiano", SortOrder: 40},
		{Code: "es", Name: "Spanish", NativeName: "Español", Enabled: true, SortOrder: 50},
		{Code: "pl", Name: "Polish", NativeName: "Polski", SortOrder: 60},
		{Code: "nl", Name: "Dutch", NativeName: "Nederlands", Enabled: true, SortOrder: 70},
		{Code: "ro", Name: "Romanian", NativeName: "Română", SortOrder: 80},
		{Code: "ru", Name: "Russian", NativeName: "Русский", SortOrder: 90},
		{Code: "uk", Name: "Ukrainian", NativeName: "Українська", SortOrder: 100},
	}}
}

func (h *I18nHandler) Get(c *gin.Context) {
	settings, err := h.load()
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, settings)
}

func (h *I18nHandler) Update(c *gin.Context) {
	var settings I18nSettings
	if err := c.ShouldBindJSON(&settings); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := normalizeI18nSettings(&settings); err != nil {
		BadRequest(c, err.Error())
		return
	}
	value, err := json.Marshal(settings)
	if err != nil {
		Internal(c, err)
		return
	}
	setting := models.SEOSetting{Key: i18nSettingKey, Group: "i18n", Value: string(value)}
	if err := h.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "group_name", "is_secret", "encrypted", "deleted_at", "updated_at"}),
	}).Create(&setting).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, settings)
}

func (h *I18nHandler) load() (I18nSettings, error) {
	var setting models.SEOSetting
	result := h.DB.Where("`key` = ?", i18nSettingKey).First(&setting)
	if result.Error == gorm.ErrRecordNotFound {
		return defaultI18nSettings(), nil
	}
	if result.Error != nil {
		return I18nSettings{}, result.Error
	}
	var settings I18nSettings
	if err := json.Unmarshal([]byte(setting.Value), &settings); err != nil {
		return I18nSettings{}, fmt.Errorf("invalid i18n settings: %w", err)
	}
	if err := normalizeI18nSettings(&settings); err != nil {
		return I18nSettings{}, err
	}
	return settings, nil
}

func normalizeI18nSettings(settings *I18nSettings) error {
	if len(settings.Languages) == 0 {
		return fmt.Errorf("at least one language is required")
	}
	seen := make(map[string]bool, len(settings.Languages))
	defaultCount := 0
	for index := range settings.Languages {
		language := &settings.Languages[index]
		language.Code = strings.TrimSpace(language.Code)
		language.Name = strings.TrimSpace(language.Name)
		language.NativeName = strings.TrimSpace(language.NativeName)
		if !localeCodePattern.MatchString(language.Code) {
			return fmt.Errorf("invalid language code: %s", language.Code)
		}
		if seen[language.Code] {
			return fmt.Errorf("duplicate language code: %s", language.Code)
		}
		if language.Name == "" {
			return fmt.Errorf("language name is required")
		}
		if language.NativeName == "" {
			language.NativeName = language.Name
		}
		if language.SortOrder == 0 {
			language.SortOrder = (index + 1) * 10
		}
		if language.IsDefault {
			defaultCount++
			language.Enabled = true
		}
		seen[language.Code] = true
	}
	if defaultCount != 1 {
		return fmt.Errorf("exactly one default language is required")
	}
	return nil
}
