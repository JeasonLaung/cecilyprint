// Package middleware — 操作日志，写入 operation_log 表
package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/operationlog"
	"gorm.io/gorm"
)

const operationLogCaptureLimit = 64 << 10

// OperationLog 操作日志中间件；记录请求方法/路径/状态码/耗时/请求/响应摘要
func OperationLog(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if db == nil {
			c.Next()
			return
		}
		// 在读取请求体、拦截响应之前检查开关，关闭时不产生日志采集开销。
		if !operationlog.Enabled(db) {
			c.Next()
			return
		}

		// 跳过健康检查等高频探活请求
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/health") || strings.HasPrefix(path, "/static") ||
			strings.HasPrefix(path, "/api/public/") || path == "/api/auth/login" ||
			strings.HasSuffix(path, "/crawler/events") {
			c.Next()
			return
		}

		// 缓存请求体（用于日志）
		var reqBody []byte
		if c.Request.Body != nil {
			reqBody, _ = io.ReadAll(io.LimitReader(c.Request.Body, operationLogCaptureLimit))
			c.Request.Body = io.NopCloser(io.MultiReader(bytes.NewReader(reqBody), c.Request.Body))
		}

		// 拦截响应
		writer := &bodyWriter{body: &bytes.Buffer{}, ResponseWriter: c.Writer, remaining: operationLogCaptureLimit}
		c.Writer = writer

		start := time.Now()
		c.Next()
		latency := time.Since(start).Milliseconds()

		user := FromContext(c)
		log := models.OperationLog{
			UserID:          user.ID,
			Username:        user.Username,
			Method:          c.Request.Method,
			Path:            path,
			StatusCode:      c.Writer.Status(),
			IP:              c.ClientIP(),
			UserAgent:       c.Request.UserAgent(),
			RequestSummary:  truncate(redactJSONSecrets(reqBody), 1024),
			ResponseSummary: truncate(redactJSONSecrets(writer.body.Bytes()), 1024),
			LatencyMS:       int(latency),
		}
		// 异步写入避免阻塞主流程；失败忽略（日志不影响业务）
		go func(l models.OperationLog) {
			_ = db.Create(&l).Error
		}(log)
	}
}

type bodyWriter struct {
	gin.ResponseWriter
	body      *bytes.Buffer
	remaining int
}

func (w *bodyWriter) Write(b []byte) (int, error) {
	if w.remaining > 0 {
		captured := b
		if len(captured) > w.remaining {
			captured = captured[:w.remaining]
		}
		_, _ = w.body.Write(captured)
		w.remaining -= len(captured)
	}
	return w.ResponseWriter.Write(b)
}

// truncate 截断字符串到 maxLen
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "...[truncated]"
}

func redactJSONSecrets(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var value interface{}
	if err := json.Unmarshal(body, &value); err != nil {
		return string(body)
	}
	redactValue(value)
	redacted, err := json.Marshal(value)
	if err != nil {
		return string(body)
	}
	return string(redacted)
}

func redactValue(value interface{}) {
	switch item := value.(type) {
	case map[string]interface{}:
		for key, child := range item {
			normalized := strings.ToLower(key)
			if strings.Contains(normalized, "password") || strings.Contains(normalized, "secret") ||
				strings.Contains(normalized, "api_key") || strings.Contains(normalized, "webhook") ||
				normalized == "token" || strings.HasSuffix(normalized, "_token") {
				item[key] = "********"
				continue
			}
			redactValue(child)
		}
	case []interface{}:
		for _, child := range item {
			redactValue(child)
		}
	}
}
