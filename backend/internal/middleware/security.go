package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const defaultRequestBodyLimit int64 = 2 << 20

// SecurityHeaders applies headers suitable for API, tracking and static-file responses.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if strings.Contains(c.Request.URL.Path, "/price-subscriptions/") {
			c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		} else {
			c.Header("Content-Security-Policy", "default-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		}
		c.Next()
	}
}

// LimitRequestBody rejects oversized non-upload requests before logging or JSON binding.
func LimitRequestBody() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if isUploadPath(path) {
			c.Next()
			return
		}
		if c.Request.ContentLength > defaultRequestBodyLimit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"code": 413, "message": "request body too large"})
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, defaultRequestBodyLimit)
		}
		c.Next()
	}
}

func isUploadPath(path string) bool {
	return path == "/api/files/upload" || path == "/api/build/upload"
}
