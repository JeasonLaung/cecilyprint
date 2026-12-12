// Package auth 实现 JWT 签发 + 验证 + Redis 黑名单
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

// Claims JWT 自定义声明
type Claims struct {
	UserID   uint     `json:"uid"`
	Username string   `json:"usr"`
	Roles    []string `json:"rls,omitempty"`
	jwt.RegisteredClaims
}

// Manager 管理签发与验证；持有 Redis 用于黑名单
type Manager struct {
	secret []byte
	ttl    time.Duration
	rdb    *redis.Client
}

// New 创建 JWT Manager；rdb 为空表示不走黑名单（多用于测试）
func New(secret string, ttlHours int, rdb *redis.Client) *Manager {
	return &Manager{
		secret: []byte(secret),
		ttl:    time.Duration(ttlHours) * time.Hour,
		rdb:    rdb,
	}
}

// Issue 签发新 token；jti 唯一 ID 用于黑名单标记
func (m *Manager) Issue(user *models.User, roles []string) (token, jti string, err error) {
	now := time.Now()
	exp := now.Add(m.ttl)
	jti = uuid.NewString()
	claims := Claims{
		UserID:   user.ID,
		Username: user.Username,
		Roles:    roles,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(m.secret)
	if err != nil {
		return "", "", fmt.Errorf("sign: %w", err)
	}
	return signed, jti, nil
}

// Verify 验证 token 字符串，返回 Claims；先去 Bearer 前缀，再查黑名单
func (m *Manager) Verify(raw string) (*Claims, error) {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
	if raw == "" {
		return nil, errors.New("empty token")
	}
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		return nil, err
	}
	// 黑名单校验
	if m.rdb != nil && claims.ID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		exists, err := m.rdb.Exists(ctx, blacklistKey(claims.ID)).Result()
		if err != nil {
			return nil, fmt.Errorf("blacklist check: %w", err)
		}
		if exists > 0 {
			return nil, errors.New("token revoked")
		}
	}
	return claims, nil
}

// Revoke 把 jti 加入黑名单；TTL = token 剩余有效期
func (m *Manager) Revoke(ctx context.Context, jti string) error {
	if m.rdb == nil || jti == "" {
		return nil
	}
	return m.rdb.Set(ctx, blacklistKey(jti), "1", m.ttl).Err()
}

// UserStore 用户加载接口
type UserStore interface {
	FindUserByUsername(username string) (*models.User, error)
}

// DBUserStore 实现 UserStore
type DBUserStore struct {
	DB *gorm.DB
}

// FindUserByUsername 加载用户 + 角色
func (s *DBUserStore) FindUserByUsername(username string) (*models.User, error) {
	var u models.User
	if err := s.DB.Where("username = ?", username).First(&u).Error; err != nil {
		return nil, err
	}
	if err := s.DB.Model(&u).Association("Roles").Find(&u.Roles); err != nil {
		return nil, err
	}
	return &u, nil
}

// RoleCodes 提取用户角色 code 列表
func RoleCodes(u *models.User) []string {
	if u == nil {
		return nil
	}
	out := make([]string, 0, len(u.Roles))
	for _, r := range u.Roles {
		out = append(out, r.Code)
	}
	return out
}

func blacklistKey(jti string) string {
	return "jwt:blacklist:" + jti
}
