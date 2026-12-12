package fileurl

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

const (
	KeyLocalPath = "files.public_path"
	KeyLocalURL  = "files.public_url"
	KeyOSSBucket = "files.oss_bucket"
	KeyOSSURL    = "files.oss_public_url"
	KeyCDNURL    = "files.cdn_public_url"
)

type Settings struct {
	PublicPath   string `json:"file_public_path"`
	PublicURL    string `json:"file_public_url"`
	OSSBucket    string `json:"oss_bucket"`
	OSSPublicURL string `json:"oss_public_url"`
	CDNPublicURL string `json:"cdn_public_url"`
}

func DefaultSettings() Settings { return Settings{PublicPath: "/static/files"} }

func SettingsFromValues(values map[string]string) Settings {
	settings := DefaultSettings()
	if value := strings.TrimSpace(values[KeyLocalPath]); value != "" {
		settings.PublicPath = normalizePath(value)
	}
	settings.PublicURL = strings.TrimRight(strings.TrimSpace(values[KeyLocalURL]), "/")
	settings.OSSBucket = strings.TrimSpace(values[KeyOSSBucket])
	settings.OSSPublicURL = strings.TrimRight(strings.TrimSpace(values[KeyOSSURL]), "/")
	settings.CDNPublicURL = strings.TrimRight(strings.TrimSpace(values[KeyCDNURL]), "/")
	return settings
}

func (s Settings) Values() map[string]string {
	return map[string]string{
		KeyLocalPath: normalizePath(s.PublicPath), KeyLocalURL: strings.TrimRight(strings.TrimSpace(s.PublicURL), "/"),
		KeyOSSBucket: strings.TrimSpace(s.OSSBucket), KeyOSSURL: strings.TrimRight(strings.TrimSpace(s.OSSPublicURL), "/"),
		KeyCDNURL: strings.TrimRight(strings.TrimSpace(s.CDNPublicURL), "/"),
	}
}

func (s Settings) Validate(production bool) error {
	publicPath := normalizePath(s.PublicPath)
	if publicPath == "/" || strings.ContainsAny(publicPath, "?#\\") || strings.Contains(publicPath, "//") || strings.Contains(publicPath, "..") || publicPath == "/api" || strings.HasPrefix(publicPath, "/api/") {
		return fmt.Errorf("file_public_path must be a valid non-API path")
	}
	for name, value := range map[string]string{"file_public_url": s.PublicURL, "oss_public_url": s.OSSPublicURL, "cdn_public_url": s.CDNPublicURL} {
		if strings.TrimSpace(value) == "" {
			continue
		}
		parsed, err := url.ParseRequestURI(value)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("%s must be a valid HTTP(S) URL", name)
		}
		if production && parsed.Scheme != "https" {
			return fmt.Errorf("%s must use HTTPS in production", name)
		}
	}
	return nil
}

func (s Settings) Resolver() *Resolver {
	return New(s.PublicPath, s.PublicURL, s.OSSBucket, s.OSSPublicURL, s.CDNPublicURL)
}

func LoadSettings(ctx context.Context, db *gorm.DB) (Settings, error) {
	var rows []models.SEOSetting
	if err := db.WithContext(ctx).Where("`key` IN ?", []string{KeyLocalPath, KeyLocalURL, KeyOSSBucket, KeyOSSURL, KeyCDNURL}).Find(&rows).Error; err != nil {
		return Settings{}, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	return SettingsFromValues(values), nil
}

func SaveSettings(ctx context.Context, db *gorm.DB, input Settings) (Settings, error) {
	if err := input.Validate(false); err != nil {
		return Settings{}, err
	}
	settings := SettingsFromValues(input.Values())
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for key, value := range settings.Values() {
			var row models.SEOSetting
			result := tx.Unscoped().Where("`key` = ?", key).First(&row)
			if errors.Is(result.Error, gorm.ErrRecordNotFound) {
				if err := tx.Create(&models.SEOSetting{Key: key, Value: value, Group: "files"}).Error; err != nil {
					return err
				}
				continue
			}
			if result.Error != nil {
				return result.Error
			}
			if err := tx.Unscoped().Model(&row).Updates(map[string]interface{}{
				"value": value, "encrypted": "", "is_secret": false,
				"group_name": "files", "deleted_at": nil,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return settings, err
}
