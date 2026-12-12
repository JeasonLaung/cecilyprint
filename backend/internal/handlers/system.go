// Package handlers — 系统管理：操作日志查询 + 用户/角色/权限 CRUD
package handlers

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/operationlog"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// SystemHandler 处理 /api/system/*
type SystemHandler struct {
	DB *gorm.DB
}

func NewSystemHandler(db *gorm.DB) *SystemHandler {
	return &SystemHandler{DB: db}
}

// ===== 操作日志 =====

type operationLogSettingsDTO struct {
	Enabled bool `json:"enabled"`
}

// GetOperationLogSettings GET /api/system/logs/settings
func (h *SystemHandler) GetOperationLogSettings(c *gin.Context) {
	OK(c, operationLogSettingsDTO{Enabled: operationlog.Enabled(h.DB)})
}

// UpdateOperationLogSettings PUT /api/system/logs/settings
func (h *SystemHandler) UpdateOperationLogSettings(c *gin.Context) {
	var body operationLogSettingsDTO
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := operationlog.Save(h.DB, body.Enabled); err != nil {
		Internal(c, err)
		return
	}
	OK(c, body)
}

// ListLogs GET /api/system/logs
// 支持过滤：username / method / path / status_code / 时间范围
func (h *SystemHandler) ListLogs(c *gin.Context) {
	page, size := Page(c)
	var list []models.OperationLog
	var total int64
	tx := h.DB.Model(&models.OperationLog{})
	if v := c.Query("username"); v != "" {
		tx = tx.Where("username LIKE ?", "%"+v+"%")
	}
	if v := c.Query("method"); v != "" {
		tx = tx.Where("method = ?", strings.ToUpper(v))
	}
	if v := c.Query("path"); v != "" {
		tx = tx.Where("path LIKE ?", "%"+v+"%")
	}
	if v := c.Query("status_code"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			tx = tx.Where("status_code = ?", n)
		}
	}
	if v := c.Query("start"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			tx = tx.Where("created_at >= ?", n)
		}
	}
	if v := c.Query("end"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			tx = tx.Where("created_at <= ?", n)
		}
	}
	tx.Count(&total)
	if err := tx.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

// GetLog GET /api/system/logs/:id
func (h *SystemHandler) GetLog(c *gin.Context) {
	id := c.Param("id")
	var log models.OperationLog
	if err := h.DB.First(&log, id).Error; err != nil {
		NotFound(c, "log not found")
		return
	}
	OK(c, log)
}

// ===== 用户管理 =====

// userDTO 用于接收前端请求体（密码可选；更新时为空表示不变）
type userDTO struct {
	Username      string   `json:"username"`
	Nickname      string   `json:"nickname"`
	Email         string   `json:"email"`
	Phone         string   `json:"phone"`
	Password      string   `json:"password"`
	Status        string   `json:"status"`
	RoleIDs       []uint   `json:"role_ids"`
	Roles         []string `json:"roles"` // 兼容字段：角色 code 列表
}

// ListUsers GET /api/system/users
func (h *SystemHandler) ListUsers(c *gin.Context) {
	page, size := Page(c)
	var list []models.User
	var total int64
	tx := h.DB.Model(&models.User{})
	if v := c.Query("q"); v != "" {
		tx = tx.Where("username LIKE ? OR nickname LIKE ? OR email LIKE ?", "%"+v+"%", "%"+v+"%", "%"+v+"%")
	}
	if v := c.Query("status"); v != "" {
		tx = tx.Where("status = ?", v)
	}
	tx.Count(&total)
	if err := tx.Preload("Roles").Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

// CreateUser POST /api/system/users
func (h *SystemHandler) CreateUser(c *gin.Context) {
	var dto userDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		BadRequest(c, err.Error())
		return
	}
	dto.Nickname = strings.TrimSpace(dto.Nickname)
	if len([]rune(dto.Nickname)) > 64 {
		BadRequest(c, "nickname must be at most 64 characters")
		return
	}
	if dto.Username == "" || dto.Password == "" {
		BadRequest(c, "username and password required")
		return
	}
	if dto.Status == "" {
		dto.Status = "active"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		Internal(c, err)
		return
	}
	user := models.User{
		Username:      dto.Username,
		Nickname:      dto.Nickname,
		Email:         dto.Email,
		Phone:         dto.Phone,
		Password:      string(hash),
		Status:        dto.Status,
	}
	if err := h.DB.Create(&user).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := h.bindRoles(&user, dto); err != nil {
		Internal(c, err)
		return
	}
	Created(c, user)
}

// UpdateUser PUT /api/system/users/:id
// 密码为空表示不修改；role_ids 全量替换
func (h *SystemHandler) UpdateUser(c *gin.Context) {
	id := c.Param("id")
	var user models.User
	if err := h.DB.First(&user, id).Error; err != nil {
		NotFound(c, "user not found")
		return
	}
	var dto userDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		BadRequest(c, err.Error())
		return
	}
	dto.Nickname = strings.TrimSpace(dto.Nickname)
	if len([]rune(dto.Nickname)) > 64 {
		BadRequest(c, "nickname must be at most 64 characters")
		return
	}
	updates := map[string]interface{}{
		"nickname":       dto.Nickname,
		"email":          dto.Email,
		"phone":          dto.Phone,
		"status":         dto.Status,
	}
	if dto.Username != "" {
		updates["username"] = dto.Username
	}
	if dto.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
		if err != nil {
			Internal(c, err)
			return
		}
		updates["password"] = string(hash)
	}
	if err := h.DB.Model(&user).Updates(updates).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := h.bindRoles(&user, dto); err != nil {
		Internal(c, err)
		return
	}
	OK(c, user)
}

// DeleteUser DELETE /api/system/users/:id
// 不允许删除当前登录用户
func (h *SystemHandler) DeleteUser(c *gin.Context) {
	id := c.Param("id")
	cur := middleware.FromContext(c)
	if cur.Username == "admin" {
		BadRequest(c, "admin 账号不可删除")
		return
	}
	uid, _ := strconv.ParseUint(id, 10, 64)
	if uint(uid) == cur.ID {
		BadRequest(c, "不能删除自己")
		return
	}
	if err := h.DB.Delete(&models.User{}, id).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// bindRoles 按 dto.RoleIDs 或 dto.Roles(code) 全量替换用户角色
func (h *SystemHandler) bindRoles(user *models.User, dto userDTO) error {
	if len(dto.RoleIDs) == 0 && len(dto.Roles) == 0 {
		return nil
	}
	var roles []models.Role
	if len(dto.RoleIDs) > 0 {
		if err := h.DB.Where("id IN ?", dto.RoleIDs).Find(&roles).Error; err != nil {
			return err
		}
	} else {
		if err := h.DB.Where("code IN ?", dto.Roles).Find(&roles).Error; err != nil {
			return err
		}
	}
	return h.DB.Model(user).Association("Roles").Replace(&roles)
}

// ===== 角色管理 =====

type roleDTO struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Status        string `json:"status"`
	PermissionIDs []uint `json:"permission_ids"`
}

// ListRoles GET /api/system/roles
func (h *SystemHandler) ListRoles(c *gin.Context) {
	page, size := Page(c)
	var list []models.Role
	var total int64
	tx := h.DB.Model(&models.Role{})
	if v := c.Query("q"); v != "" {
		tx = tx.Where("code LIKE ? OR name LIKE ?", "%"+v+"%", "%"+v+"%")
	}
	if v := c.Query("status"); v != "" {
		tx = tx.Where("status = ?", v)
	}
	tx.Count(&total)
	if err := tx.Preload("Permissions").Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

// CreateRole POST /api/system/roles
func (h *SystemHandler) CreateRole(c *gin.Context) {
	var dto roleDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if dto.Code == "" || dto.Name == "" {
		BadRequest(c, "code and name required")
		return
	}
	if dto.Status == "" {
		dto.Status = "active"
	}
	role := models.Role{
		Code:        dto.Code,
		Name:        dto.Name,
		Description: dto.Description,
		Status:      dto.Status,
	}
	if err := h.DB.Create(&role).Error; err != nil {
		Internal(c, err)
		return
	}
	if len(dto.PermissionIDs) > 0 {
		var perms []models.Permission
		if err := h.DB.Where("id IN ?", dto.PermissionIDs).Find(&perms).Error; err == nil {
			_ = h.DB.Model(&role).Association("Permissions").Replace(&perms)
		}
	}
	Created(c, role)
}

// UpdateRole PUT /api/system/roles/:id
func (h *SystemHandler) UpdateRole(c *gin.Context) {
	id := c.Param("id")
	var role models.Role
	if err := h.DB.First(&role, id).Error; err != nil {
		NotFound(c, "role not found")
		return
	}
	var dto roleDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		BadRequest(c, err.Error())
		return
	}
	updates := map[string]interface{}{
		"name":        dto.Name,
		"description": dto.Description,
		"status":      dto.Status,
	}
	if err := h.DB.Model(&role).Updates(updates).Error; err != nil {
		Internal(c, err)
		return
	}
	if len(dto.PermissionIDs) > 0 {
		var perms []models.Permission
		if err := h.DB.Where("id IN ?", dto.PermissionIDs).Find(&perms).Error; err == nil {
			_ = h.DB.Model(&role).Association("Permissions").Replace(&perms)
		}
	}
	OK(c, role)
}

// DeleteRole DELETE /api/system/roles/:id
// admin 角色禁止删除
func (h *SystemHandler) DeleteRole(c *gin.Context) {
	id := c.Param("id")
	var role models.Role
	if err := h.DB.First(&role, id).Error; err != nil {
		NotFound(c, "role not found")
		return
	}
	if role.Code == "admin" {
		BadRequest(c, "admin 角色不可删除")
		return
	}
	if err := h.DB.Delete(&role).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// ===== 权限管理 =====

type permissionDTO struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	ParentID  *uint  `json:"parent_id"`
	Path      string `json:"path"`
	Icon      string `json:"icon"`
	Method    string `json:"method"`
	SortOrder int    `json:"sort_order"`
	Status    string `json:"status"`
}

// ListPermissions GET /api/system/permissions
// 默认返回树形（按 parent_id 组装）；?flat=true 返回平铺列表
func (h *SystemHandler) ListPermissions(c *gin.Context) {
	var list []models.Permission
	tx := h.DB.Model(&models.Permission{})
	if v := c.Query("type"); v != "" {
		tx = tx.Where("type = ?", v)
	}
	if v := c.Query("status"); v != "" {
		tx = tx.Where("status = ?", v)
	}
	if err := tx.Order("sort_order, id").Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	if c.Query("flat") == "true" {
		OK(c, gin.H{"list": list})
		return
	}
	// 组装树形
	root := buildPermTree(list, nil)
	OK(c, gin.H{"list": root})
}

type permNode struct {
	models.Permission
	Children []permNode `json:"children,omitempty"`
}

func buildPermTree(list []models.Permission, parentID *uint) []permNode {
	out := []permNode{}
	for _, p := range list {
		pp := p.ParentID
		if (pp == nil && parentID == nil) || (pp != nil && parentID != nil && *pp == *parentID) {
			node := permNode{Permission: p}
			node.Children = buildPermTree(list, &p.ID)
			out = append(out, node)
		}
	}
	return out
}

// CreatePermission POST /api/system/permissions
func (h *SystemHandler) CreatePermission(c *gin.Context) {
	var dto permissionDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if dto.Code == "" || dto.Name == "" {
		BadRequest(c, "code and name required")
		return
	}
	if dto.Type == "" {
		dto.Type = "api"
	}
	if dto.Status == "" {
		dto.Status = "active"
	}
	perm := models.Permission{
		Code:      dto.Code,
		Name:      dto.Name,
		Type:      dto.Type,
		ParentID:  dto.ParentID,
		Path:      dto.Path,
		Icon:      dto.Icon,
		Method:    strings.ToUpper(dto.Method),
		SortOrder: dto.SortOrder,
		Status:    dto.Status,
	}
	tx := h.DB.Begin()
	if tx.Error != nil {
		Internal(c, tx.Error)
		return
	}
	if err := tx.Create(&perm).Error; err != nil {
		tx.Rollback()
		Internal(c, err)
		return
	}
	// 超级管理员自动获得后续创建的任何菜单/权限。
	var adminRole models.Role
	result := tx.Where("code = ?", "admin").First(&adminRole)
	if result.Error == nil {
		if err := tx.Model(&adminRole).Association("Permissions").Append(&perm); err != nil {
			tx.Rollback()
			Internal(c, err)
			return
		}
	} else if result.Error != gorm.ErrRecordNotFound {
		tx.Rollback()
		Internal(c, result.Error)
		return
	}
	if err := tx.Commit().Error; err != nil {
		Internal(c, err)
		return
	}
	Created(c, perm)
}

// UpdatePermission PUT /api/system/permissions/:id
func (h *SystemHandler) UpdatePermission(c *gin.Context) {
	id := c.Param("id")
	var perm models.Permission
	if err := h.DB.First(&perm, id).Error; err != nil {
		NotFound(c, "permission not found")
		return
	}
	var dto permissionDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		BadRequest(c, err.Error())
		return
	}
	updates := map[string]interface{}{
		"name":       dto.Name,
		"type":       dto.Type,
		"parent_id":  dto.ParentID,
		"path":       dto.Path,
		"icon":       dto.Icon,
		"method":     strings.ToUpper(dto.Method),
		"sort_order": dto.SortOrder,
		"status":     dto.Status,
	}
	if err := h.DB.Model(&perm).Updates(updates).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, perm)
}

type permissionPositionDTO struct {
	ID        uint  `json:"id" binding:"required"`
	ParentID  *uint `json:"parent_id"`
	SortOrder int   `json:"sort_order"`
}

// ReorderPermissions PUT /api/system/permissions/reorder
// 拖拽后一次性保存树中节点的父级和同级顺序。
func (h *SystemHandler) ReorderPermissions(c *gin.Context) {
	var positions []permissionPositionDTO
	if err := c.ShouldBindJSON(&positions); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if len(positions) == 0 {
		BadRequest(c, "positions required")
		return
	}
	ids := make([]uint, 0, len(positions))
	parents := make(map[uint]*uint, len(positions))
	for _, position := range positions {
		ids = append(ids, position.ID)
		parents[position.ID] = position.ParentID
	}
	for _, parentID := range parents {
		if parentID != nil {
			if _, ok := parents[*parentID]; !ok {
				BadRequest(c, "positions must contain the complete permission tree")
				return
			}
		}
	}
	var found int64
	if err := h.DB.Model(&models.Permission{}).Where("id IN ?", ids).Count(&found).Error; err != nil {
		Internal(c, err)
		return
	}
	if found != int64(len(positions)) {
		BadRequest(c, "positions contain unknown or duplicate permissions")
		return
	}
	for id := range parents {
		seen := map[uint]bool{id: true}
		parentID := parents[id]
		for parentID != nil {
			if seen[*parentID] {
				BadRequest(c, "permission tree cannot contain a cycle")
				return
			}
			seen[*parentID] = true
			parentID = parents[*parentID]
		}
	}
	tx := h.DB.Begin()
	if tx.Error != nil {
		Internal(c, tx.Error)
		return
	}
	for _, position := range positions {
		if position.ParentID != nil && *position.ParentID == position.ID {
			tx.Rollback()
			BadRequest(c, "permission cannot be its own parent")
			return
		}
		result := tx.Model(&models.Permission{}).Where("id = ?", position.ID).Updates(map[string]interface{}{
			"parent_id":  position.ParentID,
			"sort_order": position.SortOrder,
		})
		if result.Error != nil {
			tx.Rollback()
			Internal(c, result.Error)
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"updated": len(positions)})
}

// DeletePermission DELETE /api/system/permissions/:id
func (h *SystemHandler) DeletePermission(c *gin.Context) {
	id := c.Param("id")
	if err := h.DB.Delete(&models.Permission{}, id).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}
