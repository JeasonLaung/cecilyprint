package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/crypto"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

const buildConfigKey = "build.publication.config"

type publicationConfig struct {
	Mode         string `json:"frontend_mode"`
	AdminDir     string `json:"deploy_admin_dir"`
	FrontendDir  string `json:"deploy_frontend_dir"`
	HookURL      string `json:"cloudflare_webhook_url,omitempty"`
	NotifySecret string `json:"cloudflare_notification_secret,omitempty"`
	ProjectName  string `json:"cloudflare_project_name"`
}

func (h *BuildHandler) loadPublicationConfig() (publicationConfig, error) {
	cfg := publicationConfig{Mode: "server", FrontendDir: h.Cfg.DeployFrontendDir, AdminDir: h.Cfg.DeployAdminDir}
	if h.DB == nil {
		return cfg, nil
	}
	var row models.SEOSetting
	err := h.DB.Where("`key` = ?", buildConfigKey).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	enc, err := crypto.New(h.Cfg.AppEncryptionKey)
	if err != nil {
		return cfg, err
	}
	data, err := enc.Decrypt(row.Encrypted)
	if err != nil {
		return cfg, fmt.Errorf("decrypt build configuration: %w", err)
	}
	err = json.Unmarshal([]byte(data), &cfg)
	return cfg, err
}

func validatePublicationConfig(cfg publicationConfig) error {
	if cfg.Mode != "server" && cfg.Mode != "cloudflare" {
		return fmt.Errorf("请选择服务器本地或 Cloudflare Pages")
	}
	if cfg.Mode == "server" {
		if cfg.FrontendDir == "" || !filepath.IsAbs(cfg.FrontendDir) {
			return fmt.Errorf("对外部署目录必须是绝对路径")
		}
		return nil
	}
	if cfg.NotifySecret != "" {
		if len(cfg.NotifySecret) < 32 || len(cfg.NotifySecret) > 256 {
			return fmt.Errorf("通知密钥长度需为 32 至 256 个字符")
		}
		if !regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`).MatchString(cfg.ProjectName) {
			return fmt.Errorf("请输入有效的 Pages 项目名")
		}
	}
	return validatePagesHookURL(cfg.HookURL)
}

func validatePagesHookURL(value string) error {
	u, err := url.Parse(value)
	const prefix = "/client/v4/pages/webhooks/deploy_hooks/"
	if err != nil || u.Scheme != "https" || u.Host != "api.cloudflare.com" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !strings.HasPrefix(u.Path, prefix) || u.RawPath != "" {
		return fmt.Errorf("请输入 Cloudflare Pages 提供的 HTTPS Deploy Hook URL")
	}
	id := strings.TrimPrefix(u.Path, prefix)
	if id == "" {
		return fmt.Errorf("Deploy Hook URL 缺少 Hook ID")
	}
	for _, ch := range id {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
			return fmt.Errorf("Deploy Hook URL 的 Hook ID 无效")
		}
	}
	return nil
}

func (h *BuildHandler) GetConfig(c *gin.Context) {
	cfg, err := h.loadPublicationConfig()
	if err != nil {
		Internal(c, err)
		return
	}
	configured := cfg.HookURL != ""
	notifyConfigured := cfg.NotifySecret != ""
	cfg.HookURL = ""
	cfg.NotifySecret = ""
	data, _ := json.Marshal(cfg)
	result := map[string]interface{}{}
	_ = json.Unmarshal(data, &result)
	result["cloudflare_webhook_configured"] = configured
	result["cloudflare_notification_configured"] = notifyConfigured
	result["cloudflare_notification_path"] = "/api/build/cloudflare/webhook"
	result["build_admin_dir"] = h.Cfg.BuildAdminDir
	result["build_admin_dist"] = h.Cfg.BuildAdminDist
	result["build_frontend_dir"] = h.Cfg.BuildFrontendDir
	result["build_astro_dist"] = h.Cfg.BuildAstroDist
	result["build_release_dir"] = h.Cfg.BuildReleaseDir
	result["npm_path"] = h.Cfg.NPMPath
	result["node_path"] = h.Cfg.NodePath
	OK(c, result)
}

func (h *BuildHandler) UpdateConfig(c *gin.Context) {
	h.startMu.Lock()
	defer h.startMu.Unlock()
	if h.hasActiveBuild() {
		BadRequest(c, "请等待当前构建完成后修改配置")
		return
	}
	cfg, err := h.loadPublicationConfig()
	if err != nil {
		Internal(c, err)
		return
	}
	oldHook, oldSecret := cfg.HookURL, cfg.NotifySecret
	if err := c.ShouldBindJSON(&cfg); err != nil {
		BadRequest(c, err.Error())
		return
	}
	cfg.HookURL = strings.TrimSpace(cfg.HookURL)
	cfg.NotifySecret = strings.TrimSpace(cfg.NotifySecret)
	cfg.ProjectName = strings.TrimSpace(cfg.ProjectName)
	if cfg.NotifySecret == "" {
		cfg.NotifySecret = oldSecret
	}
	if cfg.HookURL == "" {
		cfg.HookURL = oldHook
	}
	if err := validatePublicationConfig(cfg); err != nil {
		BadRequest(c, err.Error())
		return
	}
	enc, err := crypto.New(h.Cfg.AppEncryptionKey)
	if err != nil {
		Internal(c, err)
		return
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		Internal(c, err)
		return
	}
	encrypted, err := enc.Encrypt(string(data))
	if err != nil {
		Internal(c, err)
		return
	}
	err = h.DB.Transaction(func(tx *gorm.DB) error {
		var row models.SEOSetting
		err := tx.Unscoped().Where("`key` = ?", buildConfigKey).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(&models.SEOSetting{Key: buildConfigKey, Encrypted: encrypted, IsSecret: true, Group: "build"}).Error
		}
		if err != nil {
			return err
		}
		return tx.Unscoped().Model(&row).Updates(map[string]interface{}{"value": "", "encrypted": encrypted, "is_secret": true, "group_name": "build", "deleted_at": nil}).Error
	})
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"updated": true})
}
