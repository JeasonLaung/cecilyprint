// Package handlers — 鉴权：登录 / 登出 / 当前用户
package handlers

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jeason/starpleats/internal/auth"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// AuthHandler 处理 /api/auth/*
type AuthHandler struct {
	DB           *gorm.DB
	JWT          *auth.Manager
	Users        auth.UserStore
	LoginLimiter loginAttemptLimiter
}

type loginAttemptLimiter interface {
	Blocked(ctx context.Context, ip string) (bool, time.Duration, error)
	RegisterFailure(ctx context.Context, ip string) error
	Reset(ctx context.Context, ip string) error
}

// newAuthHandler 简化构造
func NewAuthHandler(db *gorm.DB, jwt *auth.Manager, limiter ...loginAttemptLimiter) *AuthHandler {
	handler := &AuthHandler{DB: db, JWT: jwt, Users: &auth.DBUserStore{DB: db}}
	if len(limiter) > 0 {
		handler.LoginLimiter = limiter[0]
	}
	return handler
}

// LoginRequest 登录请求体
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// Login POST /api/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	ip := c.ClientIP()
	if h.LoginLimiter != nil {
		blocked, retryAfter, err := h.LoginLimiter.Blocked(c.Request.Context(), ip)
		if err != nil {
			log.Printf("login rate-limit check failed: %v", err)
			Err(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, "login protection is temporarily unavailable")
			return
		} else if blocked {
			seconds := int((retryAfter + time.Second - 1) / time.Second)
			if seconds < 1 {
				seconds = 1
			}
			c.Header("Retry-After", strconv.Itoa(seconds))
			Err(c, http.StatusTooManyRequests, http.StatusTooManyRequests, "too many failed login attempts; try again later")
			return
		}
	}

	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	user, err := h.Users.FindUserByUsername(req.Username)
	if err != nil || user == nil {
		h.recordLoginFailure(c.Request.Context(), ip)
		Unauthorized(c, "invalid credentials")
		return
	}
	if user.Status != "active" {
		h.recordLoginFailure(c.Request.Context(), ip)
		Unauthorized(c, "user disabled")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		h.recordLoginFailure(c.Request.Context(), ip)
		Unauthorized(c, "invalid credentials")
		return
	}
	if h.LoginLimiter != nil {
		if err := h.LoginLimiter.Reset(c.Request.Context(), ip); err != nil {
			log.Printf("login rate-limit reset failed: %v", err)
		}
	}
	roles := auth.RoleCodes(user)
	token, _, err := h.JWT.Issue(user, roles)
	if err != nil {
		Internal(c, err)
		return
	}

	// 更新最后登录信息（非关键，失败忽略）
	now := time.Now().Unix()
	_ = h.DB.Model(&models.User{}).Where("id = ?", user.ID).
		Updates(map[string]interface{}{"last_login_at": now, "last_login_ip": c.ClientIP()}).Error

	OK(c, gin.H{
		"token":      token,
		"token_type": "Bearer",
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
			"nickname": user.Nickname,
			"email":    user.Email,
			"roles":    roles,
		},
	})
}

func (h *AuthHandler) recordLoginFailure(ctx context.Context, ip string) {
	if h.LoginLimiter == nil {
		return
	}
	if err := h.LoginLimiter.RegisterFailure(ctx, ip); err != nil {
		log.Printf("login rate-limit update failed: %v", err)
	}
}

// Logout POST /api/auth/logout — 把当前 jti 加入黑名单
func (h *AuthHandler) Logout(c *gin.Context) {
	jti, _ := c.Get(middleware.ContextJTI)
	jtiStr, _ := jti.(string)
	if err := h.JWT.Revoke(c.Request.Context(), jtiStr); err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"revoked": true})
}

// Profile GET /api/auth/profile
func (h *AuthHandler) Profile(c *gin.Context) {
	u := middleware.FromContext(c)
	// 从 DB 重新拉取，确保信息新鲜
	var user models.User
	if err := h.DB.First(&user, u.ID).Error; err != nil {
		NotFound(c, "user not found")
		return
	}
	_ = h.DB.Model(&user).Association("Roles").Find(&user.Roles)
	OK(c, gin.H{
		"id":       user.ID,
		"username": user.Username,
		"nickname": user.Nickname,
		"email":    user.Email,
		"phone":    user.Phone,
		"status":   user.Status,
		"roles":    auth.RoleCodes(&user),
	})
}

type updateProfileRequest struct {
	Nickname string `json:"nickname"`
}

// UpdateProfile PUT /api/auth/profile updates fields owned by the current user.
func (h *AuthHandler) UpdateProfile(c *gin.Context) {
	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	nickname := strings.TrimSpace(req.Nickname)
	if len([]rune(nickname)) > 64 {
		BadRequest(c, "nickname must be at most 64 characters")
		return
	}
	user := middleware.FromContext(c)
	if err := h.DB.Model(&models.User{}).Where("id = ?", user.ID).Update("nickname", nickname).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"nickname": nickname})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// ChangePassword PUT /api/auth/password verifies the current password before replacement.
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, "invalid request body")
		return
	}
	if len([]rune(req.NewPassword)) < 8 || len([]byte(req.NewPassword)) > 72 {
		BadRequest(c, "new password must be between 8 and 72 bytes")
		return
	}
	current := middleware.FromContext(c)
	var user models.User
	if err := h.DB.Select("id", "password").First(&user, current.ID).Error; err != nil {
		NotFound(c, "user not found")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.CurrentPassword)); err != nil {
		BadRequest(c, "current password is incorrect")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		Internal(c, err)
		return
	}
	if err := h.DB.Model(&user).Update("password", string(hash)).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"updated": true})
}

// Menus GET /api/auth/menus — 返回当前用户可见的后台菜单树。
func (h *AuthHandler) Menus(c *gin.Context) {
	user := middleware.FromContext(c)
	var activeAdminRoles int64
	_ = h.DB.Table("roles").
		Joins("JOIN user_roles ON user_roles.role_id = roles.id").
		Where("user_roles.user_id = ? AND roles.code = ? AND roles.status = ? AND roles.deleted_at IS NULL", user.ID, "admin", "active").
		Count(&activeAdminRoles).Error
	var granted []models.Permission
	query := h.DB.Model(&models.Permission{}).
		Distinct("permissions.*").
		Joins("JOIN role_permissions ON role_permissions.permission_id = permissions.id").
		Joins("JOIN user_roles ON user_roles.role_id = role_permissions.role_id").
		Joins("JOIN roles ON roles.id = role_permissions.role_id").
		Where("user_roles.user_id = ? AND roles.deleted_at IS NULL AND roles.status = ? AND permissions.type = ? AND permissions.status = ?", user.ID, "active", "menu", "active")
	if activeAdminRoles > 0 {
		query = h.DB.Model(&models.Permission{}).
			Where("permissions.type = ? AND permissions.status = ?", "menu", "active")
	} else {
		query = query.Where("permissions.code NOT IN ?", []string{
			"menu:system:users", "menu:system:roles", "menu:system:permissions",
			"menu:system:email", "menu:system:site-mailboxes", "menu:system:ai", "menu:build",
		})
	}
	err := query.Order("permissions.sort_order, permissions.id").Find(&granted).Error
	if err != nil {
		Internal(c, err)
		return
	}

	// 子菜单被单独授权时，自动补全它的上级容器菜单。
	var allMenus []models.Permission
	if err := h.DB.Where("type = ? AND status = ?", "menu", "active").Order("sort_order, id").Find(&allMenus).Error; err != nil {
		Internal(c, err)
		return
	}
	byID := make(map[uint]models.Permission, len(allMenus))
	selected := make(map[uint]models.Permission, len(granted))
	for _, menu := range allMenus {
		byID[menu.ID] = menu
	}
	for _, menu := range granted {
		selected[menu.ID] = menu
		parentID := menu.ParentID
		for parentID != nil {
			parent, ok := byID[*parentID]
			if !ok {
				break
			}
			selected[parent.ID] = parent
			parentID = parent.ParentID
		}
	}
	visible := make([]models.Permission, 0, len(selected))
	for _, menu := range allMenus {
		if _, ok := selected[menu.ID]; ok {
			visible = append(visible, menu)
		}
	}
	OK(c, gin.H{"list": buildPermTree(visible, nil)})
}

// 占位：避免 import 警告
var _ = http.StatusOK
var _ = jwt.RegisteredClaims{}
