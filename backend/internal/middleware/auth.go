// Package middleware 包含 JWT 鉴权、RBAC、操作日志三类中间件
package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/auth"
)

// contextKey 是 *gin.Context 中的用户信息键
const (
	ContextUserID   = "ctx.uid"
	ContextUsername = "ctx.username"
	ContextRoles    = "ctx.roles"
	ContextJTI      = "ctx.jti"
)

// Auth 返回 JWT 鉴权中间件；未通过返回 401
func Auth(m *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		claims, err := m.Verify(raw)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    401,
				"message": "unauthorized",
			})
			return
		}
		c.Set(ContextUserID, claims.UserID)
		c.Set(ContextUsername, claims.Username)
		c.Set(ContextRoles, claims.Roles)
		c.Set(ContextJTI, claims.ID)
		c.Next()
	}
}

// RequireRoles 仅当用户角色命中任一 allowRoles 才放行
// 空切片表示任意已登录用户均可
func RequireRoles(allow ...string) gin.HandlerFunc {
	allowSet := make(map[string]struct{}, len(allow))
	for _, r := range allow {
		allowSet[r] = struct{}{}
	}
	return func(c *gin.Context) {
		if len(allowSet) == 0 {
			c.Next()
			return
		}
		roles, _ := c.Get(ContextRoles)
		rs, _ := roles.([]string)
		for _, r := range rs {
			if _, ok := allowSet[r]; ok {
				c.Next()
				return
			}
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code":    403,
			"message": "forbidden",
		})
	}
}

// CtxUser 在 handler 中读取已登录用户信息
type CtxUser struct {
	ID       uint
	Username string
	Roles    []string
	JTI      string
}

// FromContext 从 gin.Context 提取当前用户
func FromContext(c *gin.Context) CtxUser {
	u := CtxUser{}
	if v, ok := c.Get(ContextUserID); ok {
		u.ID, _ = v.(uint)
	}
	if v, ok := c.Get(ContextUsername); ok {
		u.Username, _ = v.(string)
	}
	if v, ok := c.Get(ContextRoles); ok {
		u.Roles, _ = v.([]string)
	}
	if v, ok := c.Get(ContextJTI); ok {
		u.JTI, _ = v.(string)
	}
	return u
}
