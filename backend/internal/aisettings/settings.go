// Package aisettings manages the global AI configuration stored in admin_settings.
package aisettings

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	appcrypto "github.com/jeason/starpleats/internal/crypto"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

const (
	settingsGroup = "ai"

	keyAPIKey         = "AI_API_KEY"
	keyBaseURL        = "AI_BASE_URL"
	keyModel          = "AI_MODEL"
	keyWireAPI        = "AI_WIRE_API"
	keyTimeoutSeconds = "AI_TIMEOUT_SECONDS"
	keyEnabled        = "AI_ENABLED"
)

var ErrInvalidSettings = errors.New("invalid AI settings")

// Settings is the admin API payload. APIKey is accepted on save but never
// returned by Settings; APIKeyConfigured tells the UI whether a secret exists.
type Settings struct {
	APIKey           string `json:"ai_api_key,omitempty"`
	APIKeyConfigured bool   `json:"ai_api_key_configured"`
	BaseURL          string `json:"ai_base_url"`
	Model            string `json:"ai_model"`
	WireAPI          string `json:"ai_wire_api"`
	TimeoutSeconds   int    `json:"ai_timeout_seconds"`
	Enabled          bool   `json:"ai_enabled"`
}

type Store struct {
	db  *gorm.DB
	enc *appcrypto.Encryptor
}

func NewStore(db *gorm.DB, encryptionKey string) (*Store, error) {
	enc, err := appcrypto.New(encryptionKey)
	if err != nil {
		return nil, err
	}
	return &Store{db: db, enc: enc}, nil
}

func defaults() Settings {
	return Settings{
		WireAPI:        "responses",
		TimeoutSeconds: 60,
	}
}

// Settings returns a redacted view suitable for the system-management UI.
func (s *Store) Settings() (Settings, error) {
	settings, err := s.Load()
	if err != nil {
		return Settings{}, err
	}
	settings.APIKeyConfigured = settings.APIKey != ""
	settings.APIKey = ""
	return settings, nil
}

// Load returns the effective configuration, including the decrypted API key,
// for backend consumers. Callers must never expose the returned APIKey.
func (s *Store) Load() (Settings, error) {
	settings := defaults()
	var rows []models.SEOSetting
	keys := []string{keyAPIKey, keyBaseURL, keyModel, keyWireAPI, keyTimeoutSeconds, keyEnabled}
	if err := s.db.Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return Settings{}, fmt.Errorf("load AI settings: %w", err)
	}

	values := make(map[string]string, len(rows))
	for _, row := range rows {
		value := row.Value
		if row.IsSecret && row.Encrypted != "" {
			decrypted, err := s.enc.Decrypt(row.Encrypted)
			if err != nil {
				return Settings{}, fmt.Errorf("decrypt %s: %w", row.Key, err)
			}
			value = decrypted
		}
		values[row.Key] = value
	}

	settings.APIKey = values[keyAPIKey]
	settings.BaseURL = values[keyBaseURL]
	settings.Model = values[keyModel]
	if value, ok := values[keyWireAPI]; ok && value != "" {
		settings.WireAPI = value
	}
	if value, ok := values[keyTimeoutSeconds]; ok && value != "" {
		timeout, err := strconv.Atoi(value)
		if err != nil {
			return Settings{}, fmt.Errorf("invalid saved %s: %w", keyTimeoutSeconds, err)
		}
		settings.TimeoutSeconds = timeout
	}
	if value, ok := values[keyEnabled]; ok && value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Settings{}, fmt.Errorf("invalid saved %s: %w", keyEnabled, err)
		}
		settings.Enabled = enabled
	}
	return settings, nil
}

// Save validates and atomically persists all six AI settings. A blank API key
// preserves the existing secret.
func (s *Store) Save(input Settings) (Settings, error) {
	current, err := s.Load()
	if err != nil {
		return Settings{}, err
	}
	input.APIKey = strings.TrimSpace(input.APIKey)
	input.BaseURL = strings.TrimSpace(input.BaseURL)
	input.Model = strings.TrimSpace(input.Model)
	input.WireAPI = strings.ToLower(strings.TrimSpace(input.WireAPI))
	if input.APIKey == "" {
		input.APIKey = current.APIKey
	}
	if input.WireAPI == "" {
		input.WireAPI = "responses"
	}
	if input.TimeoutSeconds == 0 {
		input.TimeoutSeconds = 60
	}
	if err := validate(input); err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		values := []struct {
			key, value string
			secret     bool
		}{
			{keyAPIKey, input.APIKey, true},
			{keyBaseURL, input.BaseURL, false},
			{keyModel, input.Model, false},
			{keyWireAPI, input.WireAPI, false},
			{keyTimeoutSeconds, strconv.Itoa(input.TimeoutSeconds), false},
			{keyEnabled, strconv.FormatBool(input.Enabled), false},
		}
		for _, item := range values {
			if err := s.upsert(tx, item.key, item.value, item.secret); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Settings{}, fmt.Errorf("save AI settings: %w", err)
	}
	return s.Settings()
}

func validate(settings Settings) error {
	if settings.TimeoutSeconds < 1 || settings.TimeoutSeconds > 600 {
		return errors.New("AI_TIMEOUT_SECONDS 必须在 1-600 之间")
	}
	switch settings.WireAPI {
	case "responses", "chat":
	default:
		return errors.New("AI_WIRE_API 必须是 responses 或 chat")
	}
	if settings.BaseURL != "" {
		parsed, err := url.ParseRequestURI(settings.BaseURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return errors.New("AI_BASE_URL 必须是有效的 HTTP(S) 地址")
		}
	}
	if !settings.Enabled {
		return nil
	}
	if settings.APIKey == "" {
		return errors.New("启用 AI 时 AI_API_KEY 不能为空")
	}
	if settings.BaseURL == "" {
		return errors.New("启用 AI 时 AI_BASE_URL 不能为空")
	}
	if settings.Model == "" {
		return errors.New("启用 AI 时 AI_MODEL 不能为空")
	}
	return nil
}

func (s *Store) upsert(tx *gorm.DB, key, value string, secret bool) error {
	var row models.SEOSetting
	result := tx.Unscoped().Where("`key` = ?", key).First(&row)
	if result.Error != nil && !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return result.Error
	}

	updates := map[string]interface{}{
		"group_name": settingsGroup,
		"is_secret":  secret,
		"deleted_at": nil,
		"value":      value,
		"encrypted":  "",
	}
	if secret {
		encrypted, err := s.enc.Encrypt(value)
		if err != nil {
			return err
		}
		updates["value"] = ""
		updates["encrypted"] = encrypted
	}

	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		row = models.SEOSetting{
			Key: key, Group: settingsGroup, IsSecret: secret,
			Value: updates["value"].(string), Encrypted: updates["encrypted"].(string),
		}
		return tx.Create(&row).Error
	}
	return tx.Unscoped().Model(&row).Updates(updates).Error
}
