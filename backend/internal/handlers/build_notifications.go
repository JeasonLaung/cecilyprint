package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type pagesNotification struct {
	AlertType string `json:"alert_type"`
	Text      string `json:"text"`
	TS        int64  `json:"ts"`
	Data      struct {
		AlertName    string `json:"alert_name"`
		ProjectName  string `json:"project_name"`
		DeploymentID string `json:"deployment_id"`
		Event        string `json:"event"`
		Environment  string `json:"environment"`
		CommitHash   string `json:"commit_hash"`
		Timestamp    string `json:"timestamp"`
	} `json:"data"`
}

type pagesLogEvent struct {
	Event string `json:"event"`
	Line  string `json:"line"`
}

func pagesLogKey(id uint) string { return "build.pages.log." + strconv.FormatUint(uint64(id), 10) }

func pagesLogEvents(db *gorm.DB, id uint) ([]pagesLogEvent, error) {
	var row models.SEOSetting
	if err := db.Where("`key` = ?", pagesLogKey(id)).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var events []pagesLogEvent
	err := json.Unmarshal([]byte(row.Value), &events)
	return events, err
}

// This endpoint authenticates Cloudflare directly; it deliberately does not use
// the operator's JWT. Unknown deployments get their own record, never the latest
// manually triggered build. A deployment ID is the only correlation key.
func (h *BuildHandler) ReceivePagesNotification(c *gin.Context) {
	h.startMu.Lock()
	defer h.startMu.Unlock()
	cfg, err := h.loadPublicationConfig()
	if err != nil {
		Internal(c, err)
		return
	}
	secret := c.GetHeader("cf-webhook-auth")
	if cfg.NotifySecret == "" || subtle.ConstantTimeCompare([]byte(secret), []byte(cfg.NotifySecret)) != 1 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid webhook credentials"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var payload pagesNotification
	if err := c.ShouldBindJSON(&payload); err != nil {
		BadRequest(c, "invalid notification JSON")
		return
	}
	// Cloudflare's Save and Test sends a text-only notification.
	if payload.AlertType == "" && payload.Data.AlertName == "" && payload.Data.DeploymentID == "" && payload.Text != "" {
		OK(c, gin.H{"test": true})
		return
	}
	if payload.AlertType != "pages_event_alert" && !(payload.AlertType == "" && payload.Data.AlertName == "pages_event_alert") {
		OK(c, gin.H{"ignored": true})
		return
	}
	if cfg.Mode != "cloudflare" || payload.Data.ProjectName != cfg.ProjectName ||
		(payload.Data.Environment != "ENVIRONMENT_PRODUCTION" && payload.Data.Environment != "production") {
		OK(c, gin.H{"ignored": true})
		return
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`).MatchString(payload.Data.DeploymentID) {
		BadRequest(c, "missing or invalid Pages deployment ID")
		return
	}
	status, label := "", ""
	switch payload.Data.Event {
	case "EVENT_DEPLOYMENT_STARTED":
		status, label = StatusRunning, "Pages 部署已开始"
	case "EVENT_DEPLOYMENT_SUCCESS":
		status, label = StatusDone, "Pages 发布已完成"
	case "EVENT_DEPLOYMENT_FAILED":
		status, label = StatusFailed, "Pages 部署失败"
	default:
		BadRequest(c, "unsupported Pages deployment event")
		return
	}
	at := time.Now().UTC()
	if parsed, parseErr := time.Parse(time.RFC3339, payload.Data.Timestamp); parseErr == nil {
		at = parsed
	} else if payload.TS > 0 {
		at = time.Unix(payload.TS, 0).UTC()
	}
	// Only known fields and the human-readable notification are logged. Never
	// persist auth headers, the trigger hook URL, or the complete request body.
	text := strings.ReplaceAll(payload.Text, cfg.NotifySecret, "[redacted]")
	if cfg.HookURL != "" {
		text = strings.ReplaceAll(text, cfg.HookURL, "[redacted]")
	}
	line := fmt.Sprintf("[%s] %s | 项目: %s | 部署: %s", at.Format(time.RFC3339), label, payload.Data.ProjectName, payload.Data.DeploymentID)
	if regexp.MustCompile(`^[a-fA-F0-9]{7,64}$`).MatchString(payload.Data.CommitHash) {
		line += " | Commit: " + payload.Data.CommitHash
	}
	if strings.TrimSpace(text) != "" {
		line += "\n" + strings.TrimSpace(text)
	}
	var record models.BuildRecord
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		// Serialize notification inserts across server processes as well as
		// goroutines. Config exists because webhook credentials were saved there.
		var configRow models.SEOSetting
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("`key` = ?", buildConfigKey).First(&configRow).Error; err != nil {
			return err
		}
		ref := "pages:" + payload.Data.DeploymentID
		err := tx.Unscoped().Where("source_type = ? AND source_ref = ?", SourcePagesHook, ref).First(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			record = models.BuildRecord{Version: time.Now().Format("20060102150405.000000000"), SourceType: SourcePagesHook, SourceRef: ref, Status: StatusTriggered, Operator: "Cloudflare", StartedAt: ptrInt64(at.Unix())}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if record.DeletedAt.Valid {
			return nil
		}
		events, err := pagesLogEvents(tx, record.ID)
		if err != nil {
			return err
		}
		for _, event := range events {
			if event.Event == payload.Data.Event {
				return nil
			}
		}
		// A delayed start must never undo a completed deployment. Conflicting
		// terminal events are retained in logs without replacing the first result.
		terminal := record.Status == StatusDone || record.Status == StatusFailed
		if !terminal {
			record.Status = status
			if status == StatusDone || status == StatusFailed {
				record.FinishedAt = ptrInt64(at.Unix())
			}
			if status == StatusFailed {
				record.Error = label
			}
			if err := tx.Model(&record).Updates(map[string]interface{}{"status": record.Status, "finished_at": record.FinishedAt, "error": record.Error}).Error; err != nil {
				return err
			}
		}
		events = append(events, pagesLogEvent{Event: payload.Data.Event, Line: line})
		data, err := json.Marshal(events)
		if err != nil {
			return err
		}
		row := models.SEOSetting{Key: pagesLogKey(record.ID), Value: string(data), Group: "build"}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).Create(&row).Error
	})
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"received": true, "record_id": record.ID})
}

func (h *BuildHandler) streamPagesNotificationLogs(c *gin.Context, record models.BuildRecord) {
	// Check storage before committing SSE headers so database errors are visible.
	events, err := pagesLogEvents(h.DB, record.ID)
	if err != nil {
		Internal(c, err)
		return
	}
	cfg, err := h.loadPublicationConfig()
	if err != nil {
		Internal(c, err)
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	line := "Cloudflare Pages 云构建触发请求已记录。"
	uncorrelated := !strings.HasPrefix(record.SourceRef, "pages:")
	if uncorrelated {
		line += " 触发响应未提供部署 ID，后续通知将单独记录，请查看构建列表。"
	}
	if record.Status == StatusFailed && len(events) == 0 {
		line = record.Error
	}
	if cfg.NotifySecret == "" {
		line += " 部署通知尚未配置，实际结果请在 Pages 控制台查看。"
	}
	_, _ = c.Writer.Write(sseData(line))
	sent := 0
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		for sent < len(events) {
			for _, line := range strings.Split(events[sent].Line, "\n") {
				_, _ = c.Writer.Write(sseData(line))
			}
			sent++
		}
		if record.Status == StatusDone || record.Status == StatusFailed || cfg.NotifySecret == "" || uncorrelated {
			_, _ = c.Writer.Write(sseEvent("end"))
			c.Writer.Flush()
			return
		}
		_, _ = c.Writer.Write([]byte(": waiting for Pages notification\n\n"))
		c.Writer.Flush()
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
		}
		if err := h.DB.First(&record, record.ID).Error; err != nil {
			return
		}
		events, err = pagesLogEvents(h.DB, record.ID)
		if err != nil {
			return
		}
	}
}
