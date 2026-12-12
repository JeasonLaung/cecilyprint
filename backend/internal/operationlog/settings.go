// Package operationlog manages the global operation-log recording setting.
package operationlog

import (
	"errors"
	"strconv"
	"strings"

	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

const settingKey = "system.operation_log.enabled"

// Enabled returns whether operation requests should be recorded. Missing or
// unreadable configuration fails open so existing installations keep logging.
func Enabled(db *gorm.DB) bool {
	var row models.SEOSetting
	if err := db.Where("`key` = ?", settingKey).First(&row).Error; err != nil {
		return true
	}
	return parseEnabled(row.Value)
}

func parseEnabled(value string) bool {
	enabled, err := strconv.ParseBool(strings.TrimSpace(value))
	return err != nil || enabled
}

// Save persists the recording setting in the shared admin_settings table.
func Save(db *gorm.DB, enabled bool) error {
	var row models.SEOSetting
	result := db.Unscoped().Where("`key` = ?", settingKey).First(&row)
	value := strconv.FormatBool(enabled)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return db.Create(&models.SEOSetting{
			Key: settingKey, Value: value, Group: "system",
		}).Error
	}
	if result.Error != nil {
		return result.Error
	}
	return db.Unscoped().Model(&row).Updates(map[string]interface{}{
		"value": value, "encrypted": "", "is_secret": false,
		"group_name": "system", "deleted_at": nil,
	}).Error
}
