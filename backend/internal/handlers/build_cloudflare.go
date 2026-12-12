package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jeason/starpleats/internal/models"
)

const SourcePagesHook = "cloudflare_hook"
const publicationMarker = ".publication.json"

type publicationDestination struct {
	Mode      string `json:"mode"`
	Target    string `json:"target"`
	Directory string `json:"directory,omitempty"`
}

// The caller holds startMu. Hook acknowledgement is deliberately separate from
// build success: Pages owns the remote job, logs, cancellation and rollback.
func (h *BuildHandler) triggerPagesHook(cfg publicationConfig, operatorID uint, operator string) (models.BuildRecord, error) {
	if err := validatePublicationConfig(cfg); err != nil {
		return models.BuildRecord{}, err
	}
	rec := models.BuildRecord{
		Version: time.Now().Format("20060102150405.000000000"), SourceType: SourcePagesHook,
		SourceRef: TargetFront, Status: StatusPending, OperatorID: operatorID, Operator: operator,
		StartedAt: ptrInt64(time.Now().Unix()),
	}
	if err := h.DB.Create(&rec).Error; err != nil {
		return rec, err
	}
	deploymentID, err := postPagesHook(h.PagesHTTPClient, cfg.HookURL)
	if deploymentID != "" {
		rec.SourceRef = "pages:" + deploymentID
	}
	rec.Status = StatusTriggered
	if err != nil {
		rec.Status = StatusFailed
		rec.FinishedAt = ptrInt64(time.Now().Unix())
		rec.Error = err.Error()
	}
	if dbErr := h.DB.Model(&rec).Updates(map[string]interface{}{"status": rec.Status, "source_ref": rec.SourceRef, "error": rec.Error, "finished_at": rec.FinishedAt}).Error; dbErr != nil {
		return rec, fmt.Errorf("云构建触发记录保存失败，请在 Pages 控制台确认请求结果后再重试")
	}
	return rec, err
}

func postPagesHook(client *http.Client, hookURL string) (string, error) {
	if err := validatePagesHookURL(hookURL); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hookURL, nil)
	if err != nil {
		return "", fmt.Errorf("Deploy Hook 请求创建失败")
	}
	// Do not follow redirects or expose the secret URL in network errors/logs.
	configured := http.Client{}
	if client != nil {
		configured = *client
	}
	configured.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := configured.Do(req)
	if err != nil {
		return "", fmt.Errorf("Deploy Hook 触发结果未确认，请先在 Pages 控制台检查，避免重复触发")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Deploy Hook 请求失败（HTTP %d），请检查 Hook 是否有效", resp.StatusCode)
	}
	var response struct {
		Success bool `json:"success"`
		Result  struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&response); err != nil || !response.Success {
		return "", fmt.Errorf("Deploy Hook 未确认触发成功，请在 Pages 控制台检查")
	}
	return response.Result.Job.ID, nil
}
