package handlers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
)

type indexNowSubmitResult struct {
	Success         bool        `json:"success"`
	SubmittedCount  int         `json:"submitted_count"`
	HTTPStatus      int         `json:"http_status"`
	ResponseHeaders http.Header `json:"response_headers"`
	ResponseBody    string      `json:"response_body"`
	SubmittedAt     string      `json:"submitted_at,omitempty"`
	Error           string      `json:"error,omitempty"`
}

// SubmitIndexNow POST /api/operations/seo/indexnow/submit
// 从当前前台部署产物的 Sitemap 收集规范 URL，并立即提交到 IndexNow。
func (h *SEOHandler) SubmitIndexNow(c *gin.Context) {
	var body struct {
		URLs *[]string `json:"urls"`
	}
	if err := c.ShouldBindJSON(&body); err != nil && err != io.EOF {
		BadRequest(c, "请求格式无效")
		return
	}
	result, err := h.submitIndexNow(c.Request.Context(), body.URLs)
	if err != nil {
		if result.HTTPStatus > 0 {
			// IndexNow 已返回 HTTP 响应时，将原始响应交给管理端展示。
			OK(c, result)
			return
		}
		Err(c, http.StatusBadGateway, http.StatusBadGateway, "IndexNow 推送失败："+err.Error())
		return
	}
	OK(c, result)
}

func (h *SEOHandler) submitIndexNow(ctx context.Context, requestedURLs *[]string) (indexNowSubmitResult, error) {
	keys := []string{"seo.site_url", "seo.indexnow_enabled", "seo.indexnow_key"}
	var rows []models.SEOSetting
	if err := h.DB.WithContext(ctx).Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return indexNowSubmitResult{}, fmt.Errorf("读取配置失败")
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = strings.TrimSpace(row.Value)
	}
	if !strings.EqualFold(values["seo.indexnow_enabled"], "true") {
		return indexNowSubmitResult{}, fmt.Errorf("请先启用并保存 IndexNow 配置")
	}
	publication := &publicSearchPublication{
		SiteURL:         publicSiteURL(values["seo.site_url"]),
		IndexNowKey:     values["seo.indexnow_key"],
		IndexNowEnabled: true,
	}
	if publication.SiteURL == "" {
		return indexNowSubmitResult{}, fmt.Errorf("请先配置有效的公开站点地址")
	}
	if !indexNowKeyPattern.MatchString(publication.IndexNowKey) {
		return indexNowSubmitResult{}, fmt.Errorf("IndexNow Key 必须为 8–128 位字母、数字或连字符")
	}
	if strings.TrimSpace(h.Cfg.DeployFrontendDir) == "" {
		return indexNowSubmitResult{}, fmt.Errorf("前台部署目录尚未配置")
	}
	var urls []string
	var err error
	if requestedURLs == nil {
		urls, err = collectIndexNowURLs(h.Cfg.DeployFrontendDir, publication.SiteURL)
		if err != nil {
			return indexNowSubmitResult{}, fmt.Errorf("读取 Sitemap 失败：%w", err)
		}
	} else {
		urls, err = validateIndexNowURLs(*requestedURLs, publication.SiteURL)
		if err != nil {
			return indexNowSubmitResult{}, err
		}
	}
	if len(urls) == 0 {
		return indexNowSubmitResult{}, fmt.Errorf("Sitemap 中没有可提交的站内 URL")
	}
	// 手动推送应当可以在保存 IndexNow 配置后立即使用，不必等待下一次整站发布。
	if err := removeManagedVerificationFiles(h.Cfg.DeployFrontendDir); err != nil {
		return indexNowSubmitResult{}, fmt.Errorf("清理旧 IndexNow 验证文件失败：%w", err)
	}
	if err := writeIndexNowKeyFile(h.Cfg.DeployFrontendDir, publication.IndexNowKey); err != nil {
		return indexNowSubmitResult{}, fmt.Errorf("写入 IndexNow 验证文件失败：%w", err)
	}
	response, err := postIndexNowDetailed(h.HTTPClient, h.IndexNowEndpoint, publication, urls)
	result := indexNowSubmitResult{
		Success:         err == nil,
		SubmittedCount:  len(urls),
		HTTPStatus:      response.Status,
		ResponseHeaders: response.Headers,
		ResponseBody:    response.Body,
	}
	if err != nil {
		result.Error = err.Error()
		return result, err
	}
	submittedAt, err := recordIndexNowSubmission(h.DB, time.Now().UTC())
	if err != nil {
		result.Success = false
		result.Error = "记录最后推送时间失败：" + err.Error()
		return result, fmt.Errorf("%s", result.Error)
	}
	result.SubmittedAt = submittedAt
	return result, nil
}

func writeIndexNowKeyFile(deployDir, key string) error {
	return os.WriteFile(filepath.Join(deployDir, key+".txt"), []byte(key), 0o644)
}

func validateIndexNowURLs(values []string, siteURL string) ([]string, error) {
	base, err := url.Parse(siteURL)
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("公开站点地址无效")
	}
	seen := make(map[string]struct{}, len(values))
	urls := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		parsed, parseErr := url.Parse(value)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.EqualFold(parsed.Host, base.Host) {
			return nil, fmt.Errorf("只能推送当前站点的完整 URL：%s", value)
		}
		parsed.Fragment = ""
		canonical := parsed.String()
		if _, exists := seen[canonical]; exists {
			continue
		}
		seen[canonical] = struct{}{}
		urls = append(urls, canonical)
		if len(urls) > 10000 {
			return nil, fmt.Errorf("单次最多推送 10000 个 URL")
		}
	}
	if len(urls) == 0 {
		return nil, fmt.Errorf("请至少选择一个 URL")
	}
	return urls, nil
}
