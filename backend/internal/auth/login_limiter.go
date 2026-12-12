package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/go-redis/redis/v8"
)

const (
	loginFailureWindow = 3 * time.Minute
	loginBlockDuration = 3 * time.Minute
	loginFailureLimit  = 3
)

var registerLoginFailureScript = redis.NewScript(`
local blocked_ttl = redis.call('PTTL', KEYS[2])
if blocked_ttl > 0 then
  return blocked_ttl
end

local failures = redis.call('INCR', KEYS[1])
if failures == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
if failures >= tonumber(ARGV[2]) then
  redis.call('SET', KEYS[2], '1', 'PX', ARGV[3])
  redis.call('DEL', KEYS[1])
  return tonumber(ARGV[3])
end
return 0
`)

// LoginAttemptLimiter stores login failures and temporary IP blocks in Redis.
type LoginAttemptLimiter struct {
	redis *redis.Client
}

func NewLoginAttemptLimiter(client *redis.Client) *LoginAttemptLimiter {
	return &LoginAttemptLimiter{redis: client}
}

// Blocked reports whether the IP is currently blocked and how long remains.
func (l *LoginAttemptLimiter) Blocked(ctx context.Context, ip string) (bool, time.Duration, error) {
	if l == nil || l.redis == nil {
		return false, 0, nil
	}
	ttl, err := l.redis.PTTL(ctx, loginBlockKey(ip)).Result()
	if err != nil {
		return false, 0, err
	}
	return ttl > 0, ttl, nil
}

// RegisterFailure atomically counts a failure and starts a block on the third
// failure inside the three-minute window.
func (l *LoginAttemptLimiter) RegisterFailure(ctx context.Context, ip string) error {
	if l == nil || l.redis == nil {
		return nil
	}
	return registerLoginFailureScript.Run(ctx, l.redis,
		[]string{loginFailureKey(ip), loginBlockKey(ip)},
		loginFailureWindow.Milliseconds(), loginFailureLimit, loginBlockDuration.Milliseconds(),
	).Err()
}

// Reset clears consecutive failures after a successful login.
func (l *LoginAttemptLimiter) Reset(ctx context.Context, ip string) error {
	if l == nil || l.redis == nil {
		return nil
	}
	return l.redis.Del(ctx, loginFailureKey(ip), loginBlockKey(ip)).Err()
}

func loginFailureKey(ip string) string { return "auth:login:fail:" + loginIPHash(ip) }
func loginBlockKey(ip string) string   { return "auth:login:block:" + loginIPHash(ip) }

func loginIPHash(ip string) string {
	sum := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(sum[:])
}
