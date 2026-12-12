package middleware

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

var fixedWindowScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
local ttl = redis.call('PTTL', KEYS[1])
return {count, ttl}
`)

// RateLimitIP applies a Redis-backed fixed-window limit using a hashed client IP.
func RateLimitIP(client *redis.Client, namespace string, limit int64, window time.Duration) gin.HandlerFunc {
	return rateLimit(client, namespace, limit, window, func(c *gin.Context) string { return c.ClientIP() })
}

// RateLimitParam caps abuse of a single public token even when requests come
// from many source addresses.
func RateLimitParam(client *redis.Client, namespace, param string, limit int64, window time.Duration) gin.HandlerFunc {
	return rateLimit(client, namespace, limit, window, func(c *gin.Context) string { return c.Param(param) })
}

func rateLimit(client *redis.Client, namespace string, limit int64, window time.Duration, identity func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if client == nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"code": 503, "message": "request protection is temporarily unavailable"})
			return
		}
		sum := sha256.Sum256([]byte(identity(c)))
		key := "rate:" + namespace + ":" + hex.EncodeToString(sum[:])
		result, err := fixedWindowScript.Run(c.Request.Context(), client, []string{key}, window.Milliseconds()).Int64Slice()
		if err != nil || len(result) != 2 {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"code": 503, "message": "request protection is temporarily unavailable"})
			return
		}
		if result[0] > limit {
			seconds := int64(1)
			if result[1] > 0 {
				seconds = (result[1] + 999) / 1000
			}
			c.Header("Retry-After", strconv.FormatInt(seconds, 10))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"code": 429, "message": "too many requests; try again later"})
			return
		}
		c.Next()
	}
}
