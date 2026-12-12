// Package notifications provides shared robot-notification settings and delivery.
package notifications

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

const settingsGroup = "notifications"

var ErrInvalidSettings = errors.New("invalid notification settings")

type PlatformSettings struct {
	Enabled                 bool   `json:"enabled"`
	WebhookURL              string `json:"webhook_url,omitempty"`
	WebhookConfigured       bool   `json:"webhook_configured"`
	SigningSecret           string `json:"signing_secret,omitempty"`
	SigningSecretConfigured bool   `json:"signing_secret_configured"`
}

type Settings struct {
	AdminURL string           `json:"admin_url"`
	Feishu   PlatformSettings `json:"feishu"`
	WeCom    PlatformSettings `json:"wecom"`
	DingTalk PlatformSettings `json:"dingtalk"`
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

func (s *Store) Settings() (Settings, error) {
	settings, err := s.Load()
	if err != nil {
		return Settings{}, err
	}
	redact := func(platform *PlatformSettings) {
		platform.WebhookConfigured = platform.WebhookURL != ""
		platform.SigningSecretConfigured = platform.SigningSecret != ""
		platform.WebhookURL = ""
		platform.SigningSecret = ""
	}
	redact(&settings.Feishu)
	redact(&settings.WeCom)
	redact(&settings.DingTalk)
	return settings, nil
}

func (s *Store) Load() (Settings, error) {
	var rows []models.SEOSetting
	if err := s.db.Where("group_name = ?", settingsGroup).Find(&rows).Error; err != nil {
		return Settings{}, fmt.Errorf("load notification settings: %w", err)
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
	settings := Settings{AdminURL: values["notifications.admin_url"]}
	loadPlatform := func(name string, platform *PlatformSettings) error {
		if raw := values["notifications."+name+".enabled"]; raw != "" {
			enabled, err := strconv.ParseBool(raw)
			if err != nil {
				return fmt.Errorf("invalid saved %s enabled flag: %w", name, err)
			}
			platform.Enabled = enabled
		}
		platform.WebhookURL = values["notifications."+name+".webhook_url"]
		platform.SigningSecret = values["notifications."+name+".signing_secret"]
		return nil
	}
	if err := loadPlatform("feishu", &settings.Feishu); err != nil {
		return Settings{}, err
	}
	if err := loadPlatform("wecom", &settings.WeCom); err != nil {
		return Settings{}, err
	}
	if err := loadPlatform("dingtalk", &settings.DingTalk); err != nil {
		return Settings{}, err
	}
	return settings, nil
}

// Save validates all channels atomically. Blank credential inputs preserve saved values.
func (s *Store) Save(input Settings) (Settings, error) {
	current, err := s.Load()
	if err != nil {
		return Settings{}, err
	}
	input.AdminURL = strings.TrimRight(strings.TrimSpace(input.AdminURL), "/")
	merge := func(next, saved *PlatformSettings) {
		next.WebhookURL = strings.TrimSpace(next.WebhookURL)
		next.SigningSecret = strings.TrimSpace(next.SigningSecret)
		if next.WebhookURL == "" {
			next.WebhookURL = saved.WebhookURL
		}
		if next.SigningSecret == "" {
			next.SigningSecret = saved.SigningSecret
		}
	}
	merge(&input.Feishu, &current.Feishu)
	merge(&input.WeCom, &current.WeCom)
	merge(&input.DingTalk, &current.DingTalk)
	if err := validateSettings(input); err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := s.upsert(tx, "notifications.admin_url", input.AdminURL, false); err != nil {
			return err
		}
		platforms := []struct {
			name string
			data PlatformSettings
		}{{"feishu", input.Feishu}, {"wecom", input.WeCom}, {"dingtalk", input.DingTalk}}
		for _, platform := range platforms {
			prefix := "notifications." + platform.name + "."
			if err := s.upsert(tx, prefix+"enabled", strconv.FormatBool(platform.data.Enabled), false); err != nil {
				return err
			}
			if platform.data.WebhookURL != "" {
				if err := s.upsert(tx, prefix+"webhook_url", platform.data.WebhookURL, true); err != nil {
					return err
				}
			}
			if platform.data.SigningSecret != "" {
				if err := s.upsert(tx, prefix+"signing_secret", platform.data.SigningSecret, true); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return Settings{}, fmt.Errorf("save notification settings: %w", err)
	}
	return s.Settings()
}

func validateSettings(settings Settings) error {
	if settings.AdminURL != "" {
		parsed, err := url.Parse(settings.AdminURL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
			return errors.New("后台访问地址必须是仅包含域名的完整 HTTPS 地址")
		}
	}
	if (settings.Feishu.Enabled || settings.WeCom.Enabled || settings.DingTalk.Enabled) && settings.AdminURL == "" {
		return errors.New("启用机器人通知前请填写后台访问地址")
	}
	platforms := []struct {
		name string
		host string
		path string
		data PlatformSettings
	}{
		{"飞书", "open.feishu.cn", "/open-apis/bot/v2/hook/", settings.Feishu},
		{"企业微信", "qyapi.weixin.qq.com", "/cgi-bin/webhook/send", settings.WeCom},
		{"钉钉", "oapi.dingtalk.com", "/robot/send", settings.DingTalk},
	}
	for _, platform := range platforms {
		if platform.data.Enabled && platform.data.WebhookURL == "" {
			return fmt.Errorf("%s已启用，请填写 Webhook 地址", platform.name)
		}
		if platform.data.WebhookURL == "" {
			continue
		}
		parsed, err := url.Parse(platform.data.WebhookURL)
		if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), platform.host) || !strings.HasPrefix(parsed.Path, platform.path) || parsed.Fragment != "" {
			return fmt.Errorf("%s Webhook 必须使用官方 HTTPS 地址", platform.name)
		}
	}
	return nil
}

func (s *Store) upsert(tx *gorm.DB, key, value string, secret bool) error {
	var row models.SEOSetting
	result := tx.Unscoped().Where("`key` = ?", key).First(&row)
	if result.Error != nil && !errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return result.Error
	}
	updates := map[string]interface{}{"group_name": settingsGroup, "is_secret": secret, "deleted_at": nil, "value": value, "encrypted": ""}
	if secret {
		encrypted, err := s.enc.Encrypt(value)
		if err != nil {
			return err
		}
		updates["value"], updates["encrypted"] = "", encrypted
	}
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return tx.Create(&models.SEOSetting{Key: key, Group: settingsGroup, IsSecret: secret, Value: updates["value"].(string), Encrypted: updates["encrypted"].(string)}).Error
	}
	return tx.Unscoped().Model(&row).Updates(updates).Error
}
