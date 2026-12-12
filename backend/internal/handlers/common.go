// Package handlers — 公用响应封装
package handlers

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/fileurl"
)

// R 统一响应体
type R struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// OK 200 + data
func OK(c *gin.Context, data interface{}) {
	data = resolvePublicFileURLs(c, data)
	c.JSON(http.StatusOK, R{Code: 0, Message: "ok", Data: data})
}

// Created 201 + data
func Created(c *gin.Context, data interface{}) {
	data = resolvePublicFileURLs(c, data)
	c.JSON(http.StatusCreated, R{Code: 0, Message: "created", Data: data})
}

func resolvePublicFileURLs(c *gin.Context, data interface{}) interface{} {
	resolver, exists := c.Get(fileurl.ContextKey)
	if !exists {
		return data
	}
	if configured, ok := resolver.(*fileurl.Resolver); ok {
		return configured.ResolveData(data)
	}
	return data
}

// Err 业务错误：自定义 code 与 message
func Err(c *gin.Context, status int, code int, msg string) {
	c.JSON(status, R{Code: code, Message: msg})
}

// BadRequest 400
func BadRequest(c *gin.Context, msg string) {
	Err(c, http.StatusBadRequest, 400, msg)
}

// Unauthorized 401
func Unauthorized(c *gin.Context, msg string) {
	Err(c, http.StatusUnauthorized, 401, msg)
}

// NotFound 404
func NotFound(c *gin.Context, msg string) {
	Err(c, http.StatusNotFound, 404, msg)
}

// Internal 500
func Internal(c *gin.Context, err error) {
	log.Printf("request failed method=%s path=%s: %v", c.Request.Method, c.Request.URL.Path, err)
	Err(c, http.StatusInternalServerError, 500, "internal server error")
}

// PageResult 分页响应包装
type PageResult struct {
	List  interface{} `json:"list"`
	Total int64       `json:"total"`
	Page  int         `json:"page"`
	Size  int         `json:"size"`
}

// Page 分页参数解析；page 从 1 计数
func Page(c *gin.Context) (page, size int) {
	page = atoiDefault(c.Query("page"), 1)
	size = atoiDefault(c.Query("size"), 20)
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 20
	}
	return
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n := 0
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return def
		}
		n = n*10 + int(ch-'0')
	}
	return n
}
