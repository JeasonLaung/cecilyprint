// Package config 加载并暴露 .env 中的全部配置项。
// 配置只在进程启动时读取一次，调用方通过 config.Get() 获取单例。
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config 全局配置单例。
type Config struct {
	AppEnv      string
	AppPort     string
	JWTSecret   string
	JWTTTLHours int

	CORSAllowedOrigins []string

	MySQLDSN string

	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	TrustedProxies []string

	BuildFrontendDir  string
	BuildAstroDist    string
	BuildAPIBase      string
	BuildAdminDir     string
	BuildAdminDist    string
	BuildReleaseDir   string
	BuildWorkerSocket string
	BuildLockPath     string
	DeployFrontendDir string
	DeployAdminDir    string

	NPMPath  string
	NodePath string

	FilePickerRoot       string
	FilePickerMaxMB      int
	FilePickerAllowedExt []string

	EdgeLogToken      string
	AppEncryptionKey  string
	GoogleAPIProxyURL string

	BuildScheduleTimezone string

	EmailProvider       string
	ResendAPIKey        string
	ResendWebhookSecret string
	SMTPHost            string
	SMTPPort            int
	SMTPUsername        string
	SMTPPassword        string
	SMTPFrom            string
	SMTPFromName        string
	MailArchiveDir      string
}

var cfg *Config

// Load 在 main 启动早期调用一次。envPath 可为空字符串，表示使用默认 .env。
func Load(envPath string) error {
	if envPath == "" {
		envPath = ".env"
	}
	if err := godotenv.Load(envPath); err != nil {
		// .env 不存在时回退到系统环境变量，允许通过 export 注入
		_ = err
	}
	appPort := getenv("APP_PORT", "8070")
	c := &Config{
		EdgeLogToken: strings.TrimSpace(getenv("EDGE_LOG_TOKEN", "")),
		AppEnv:       getenv("APP_ENV", "development"),
		AppPort:      appPort,
		JWTSecret:    getenv("JWT_SECRET", "change-me"),
		JWTTTLHours:  getenvInt("JWT_TTL_HOURS", 24),

		CORSAllowedOrigins: parseCSV(getenv("CORS_ALLOWED_ORIGINS", "http://localhost:5900,http://localhost:4900")),

		MySQLDSN: getenv("MYSQL_DSN", ""),

		RedisAddr:      getenv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:  getenv("REDIS_PASSWORD", ""),
		RedisDB:        getenvInt("REDIS_DB", 0),
		TrustedProxies: parseCSV(getenv("TRUSTED_PROXIES", "127.0.0.1,::1")),

		BuildFrontendDir:  getenv("BUILD_FRONTEND_DIR", ""),
		BuildAstroDist:    getenv("BUILD_ASTRO_DIST", ""),
		BuildAPIBase:      getenv("BUILD_API_BASE", "http://127.0.0.1:"+appPort),
		BuildAdminDir:     getenv("BUILD_ADMIN_DIR", ""),
		BuildAdminDist:    getenv("BUILD_ADMIN_DIST", ""),
		BuildReleaseDir:   getenv("BUILD_RELEASE_DIR", ""),
		BuildWorkerSocket: getenv("BUILD_WORKER_SOCKET", ""),
		BuildLockPath:     getenv("BUILD_LOCK_PATH", ""),
		DeployFrontendDir: getenv("DEPLOY_FRONTEND_DIR", ""),
		DeployAdminDir:    getenv("DEPLOY_ADMIN_DIR", ""),

		NPMPath:  getenv("NPM_PATH", "npm"),
		NodePath: getenv("NODE_PATH", "node"),

		FilePickerRoot:       getenv("FILE_PICKER_ROOT", "./uploads"),
		FilePickerMaxMB:      getenvInt("FILE_PICKER_MAX_MB", 50),
		FilePickerAllowedExt: parseCSV(getenv("FILE_PICKER_ALLOWED_EXT", "jpg,jpeg,png,gif,webp,pdf,docx,xlsx,csv,txt")),

		AppEncryptionKey:  getenv("APP_ENCRYPTION_KEY", "change-me-32-bytes-length-key!!"),
		GoogleAPIProxyURL: strings.TrimSpace(getenv("GOOGLE_API_PROXY_URL", "")),

		BuildScheduleTimezone: getenv("BUILD_SCHEDULE_TIMEZONE", "Europe/Berlin"),

		EmailProvider:       getenv("EMAIL_PROVIDER", ""),
		ResendAPIKey:        getenv("RESEND_API_KEY", ""),
		ResendWebhookSecret: getenv("RESEND_WEBHOOK_SECRET", ""),
		SMTPHost:            getenv("SMTP_HOST", ""),
		SMTPPort:            getenvInt("SMTP_PORT", 587),
		SMTPUsername:        getenv("SMTP_USERNAME", ""),
		SMTPPassword:        getenv("SMTP_PASSWORD", ""),
		SMTPFrom:            getenv("SMTP_FROM", ""),
		SMTPFromName:        getenv("SMTP_FROM_NAME", "Starpleats"),
		MailArchiveDir:      getenv("MAIL_ARCHIVE_DIR", "./mail-archive"),
	}
	cfg = c
	return nil
}

// Get 返回已加载的配置；未调用 Load 会触发 panic。
func Get() *Config {
	if cfg == nil {
		panic("config.Load() not called yet")
	}
	return cfg
}

// Validate 在启动期校验关键配置是否就绪。
func (c *Config) Validate() error {
	if c.MySQLDSN == "" {
		return fmt.Errorf("MYSQL_DSN 未配置")
	}
	if c.JWTSecret == "change-me" || len(c.JWTSecret) < 16 {
		return fmt.Errorf("JWT_SECRET 必须修改且长度 >= 16")
	}
	if len(c.AppEncryptionKey) != 32 {
		return fmt.Errorf("APP_ENCRYPTION_KEY 必须为 32 字节")
	}
	if c.GoogleAPIProxyURL != "" {
		proxyURL, err := url.Parse(c.GoogleAPIProxyURL)
		if err != nil || proxyURL.Host == "" || (proxyURL.Scheme != "http" && proxyURL.Scheme != "https" && proxyURL.Scheme != "socks5") {
			return fmt.Errorf("GOOGLE_API_PROXY_URL 必须是有效的 http、https 或 socks5 代理地址")
		}
	}
	if len(c.FilePickerAllowedExt) == 0 || c.FilePickerMaxMB < 1 {
		return fmt.Errorf("FILE_PICKER_ALLOWED_EXT 和 FILE_PICKER_MAX_MB 必须配置安全上限")
	}
	archive, err := filepath.Abs(c.MailArchiveDir)
	if err != nil || c.MailArchiveDir == "" {
		return fmt.Errorf("MAIL_ARCHIVE_DIR 必须是有效路径")
	}
	publicFiles, err := filepath.Abs(c.FilePickerRoot)
	if err != nil {
		return err
	}
	if relative, err := filepath.Rel(publicFiles, archive); err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("MAIL_ARCHIVE_DIR 必须位于公开文件目录之外")
	}
	for _, origin := range c.CORSAllowedOrigins {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("CORS_ALLOWED_ORIGINS 包含无效来源：%s", origin)
		}
		if c.AppEnv == "production" && parsed.Scheme != "https" {
			return fmt.Errorf("生产环境 CORS 来源必须使用 HTTPS：%s", origin)
		}
	}
	return nil
}

func getenv(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func getenvInt(k string, def int) int {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// parseCSV 解析逗号分隔的配置，忽略空项并统一去除末尾斜杠。
func parseCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, strings.TrimRight(part, "/"))
		}
	}
	return result
}
