// Package models — 用户 / 角色 / 权限（RBAC）
package models

// User 后台用户
type User struct {
	Base
	Username      string `gorm:"size:64;uniqueIndex;not null" json:"username"`
	Nickname      string `gorm:"size:64;not null;default:''" json:"nickname"`
	Email         string `gorm:"size:128;index" json:"email"`
	Password      string `gorm:"size:128;not null" json:"-"` // bcrypt 哈希，不外露
	Phone         string `gorm:"size:32" json:"phone"`
	Status        string `gorm:"size:16;default:active" json:"status"` // active/disabled
	LastLoginAt   *int64 `json:"last_login_at,omitempty"`
	LastLoginIP   string `gorm:"size:64" json:"last_login_ip"`
	Roles         []Role `gorm:"many2many:user_roles;" json:"roles,omitempty"`
}

// Role 角色
type Role struct {
	Base
	Code        string       `gorm:"size:32;uniqueIndex;not null" json:"code"` // admin / editor / seo
	Name        string       `gorm:"size:64;not null" json:"name"`
	Description string       `gorm:"size:255" json:"description"`
	Status      string       `gorm:"size:16;default:active" json:"status"`
	Users       []User       `gorm:"many2many:user_roles;" json:"users,omitempty"`
	Permissions []Permission `gorm:"many2many:role_permissions;" json:"permissions,omitempty"`
}

// Permission 权限项：菜单 + API 双类型
type Permission struct {
	Base
	Code      string `gorm:"size:64;uniqueIndex;not null" json:"code"` // 如 product:sku:create
	Name      string `gorm:"size:64;not null" json:"name"`
	Type      string `gorm:"size:16;default:api" json:"type"`  // menu / api / data
	ParentID  *uint  `gorm:"index" json:"parent_id,omitempty"` // 树形菜单
	Path      string `gorm:"size:128" json:"path"`             // 前端路由或接口 path
	Icon      string `gorm:"size:64" json:"icon"`              // 前端菜单图标标识
	Method    string `gorm:"size:16" json:"method"`            // GET/POST/PUT/DELETE（api 类型）
	SortOrder int    `gorm:"default:0" json:"sort_order"`
	Status    string `gorm:"size:16;default:active" json:"status"`
	Roles     []Role `gorm:"many2many:role_permissions;" json:"roles,omitempty"`
}
