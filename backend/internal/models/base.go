// Package models 定义全部 GORM 模型，对应 02-database.md 中确认的 21 张表。
// 每个文件按业务域分组：product / rbac / system / file / seo。
package models

import (
	"time"

	"gorm.io/gorm"
)

// Base 共用主键与软删除，避免重复定义
type Base struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time      `gorm:"index" json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}
