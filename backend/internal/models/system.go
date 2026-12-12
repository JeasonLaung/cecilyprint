// Package models — 系统/构建/日志
package models

// OperationLog 操作日志，由 middleware 写入
type OperationLog struct {
	Base
	UserID          uint   `gorm:"index" json:"user_id,omitempty"`
	Username        string `gorm:"size:64" json:"username"`     // 冗余用户名便于查询
	Method          string `gorm:"size:16;index" json:"method"` // GET/POST/...
	Path            string `gorm:"size:255;index:,length:191" json:"path"`
	StatusCode      int    `json:"status_code"`
	IP              string `gorm:"size:64" json:"ip"`
	UserAgent       string `gorm:"size:255" json:"user_agent"`
	RequestSummary  string `gorm:"type:text" json:"request_summary"`  // 截断后的请求体
	ResponseSummary string `gorm:"type:text" json:"response_summary"` // 截断后的响应体
	LatencyMS       int    `json:"latency_ms"`
}

// BuildRecord 前端构建发布记录，version = YYYYMMDDHHMMSS
type BuildRecord struct {
	Base
	Version    string `gorm:"size:32;uniqueIndex;not null" json:"version"` // 20260901232412
	SourceType string `gorm:"size:16;not null" json:"source_type"`         // build / upload
	SourceRef  string `gorm:"size:255" json:"source_ref"`                  // commit/zip 名
	Status     string `gorm:"size:16;default:pending" json:"status"`       // pending/running/completed/failed/stopped
	LogPath    string `gorm:"size:255" json:"log_path"`                    // 构建日志文件路径
	ReleaseDir string `gorm:"size:255" json:"release_dir"`                 // 释放目录路径
	OperatorID uint   `gorm:"index" json:"operator_id,omitempty"`
	Operator   string `gorm:"size:64" json:"operator"`
	StartedAt  *int64 `json:"started_at,omitempty"`
	FinishedAt *int64 `json:"finished_at,omitempty"`
	Error      string `gorm:"type:text" json:"error,omitempty"`
}
