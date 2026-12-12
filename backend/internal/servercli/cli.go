// Package servercli provides command-line parsing for the backend server.
package servercli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jeason/starpleats/internal/config"
)

const defaultEnvPath = ".env"

type configLine struct {
	key         string
	value       string
	defaultText string
	description string
	secret      bool
}

// Handle parses the server command line without touching MySQL or Redis.
// Running without arguments remains backwards-compatible and starts the server.
func Handle(args []string, stdout, stderr io.Writer) (serve bool, envPath string, exitCode int) {
	if len(args) == 0 {
		return true, defaultEnvPath, 0
	}

	switch args[0] {
	case "-h", "--help", "help":
		if len(args) == 1 {
			printRootHelp(stdout)
			return false, "", 0
		}
		if args[0] == "help" && len(args) == 2 {
			switch args[1] {
			case "serve":
				printServeHelp(stdout)
				return false, "", 0
			case "config":
				printConfigHelp(stdout)
				return false, "", 0
			}
		}
		fmt.Fprintf(stderr, "无法识别的帮助主题：%s\n\n", strings.Join(args[1:], " "))
		printRootHelp(stderr)
		return false, "", 2
	case "serve":
		return handleServeCommand(args[1:], stdout, stderr)
	case "config":
		return handleConfigCommand(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "未知命令：%s\n\n", args[0])
		printRootHelp(stderr)
		return false, "", 2
	}
}

func handleServeCommand(args []string, stdout, stderr io.Writer) (bool, string, int) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	envPath := fs.String("env", defaultEnvPath, "配置文件路径")
	fs.Usage = func() { printServeHelp(stdout) }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return false, "", 0
		}
		return false, "", 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "serve 不接受位置参数：%s\n\n", strings.Join(fs.Args(), " "))
		printServeHelp(stderr)
		return false, "", 2
	}
	return true, *envPath, 0
}

func handleConfigCommand(args []string, stdout, stderr io.Writer) (bool, string, int) {
	action := "show"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		action = args[0]
		args = args[1:]
	}
	if action != "show" && action != "check" {
		fmt.Fprintf(stderr, "未知 config 操作：%s\n\n", action)
		printConfigHelp(stderr)
		return false, "", 2
	}

	fs := flag.NewFlagSet("config "+action, flag.ContinueOnError)
	fs.SetOutput(stderr)
	envPath := fs.String("env", defaultEnvPath, "配置文件路径")
	fs.Usage = func() { printConfigHelp(stdout) }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return false, "", 0
		}
		return false, "", 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "config %s 不接受位置参数：%s\n\n", action, strings.Join(fs.Args(), " "))
		printConfigHelp(stderr)
		return false, "", 2
	}

	if err := config.Load(*envPath); err != nil {
		fmt.Fprintf(stderr, "配置加载失败：%v\n", err)
		return false, "", 1
	}
	cfg := config.Get()
	if action == "check" {
		if err := cfg.Validate(); err != nil {
			fmt.Fprintf(stderr, "配置检查失败：%v\n", err)
			return false, "", 1
		}
		fmt.Fprintf(stdout, "配置检查通过：%s\n", displayPath(*envPath))
		return false, "", 0
	}

	fmt.Fprintf(stdout, "有效配置（敏感值已隐藏）\n来源：%s\n\n", displayPath(*envPath))
	for _, line := range effectiveConfig(cfg) {
		value := line.value
		if line.secret {
			value = secretStatus(value)
		} else if value == "" {
			value = "(未配置)"
		}
		fmt.Fprintf(stdout, "%-34s %s\n", line.key, value)
	}
	return false, "", 0
}

func printRootHelp(w io.Writer) {
	fmt.Fprintln(w, `Starpleats 后端服务

用法：
  eurorefurb-server [命令] [参数]

命令：
  serve                 启动 HTTP 服务（省略命令时默认执行）
  config show           显示当前有效配置，敏感值自动隐藏
  config check          检查启动必需配置，但不连接 MySQL/Redis
  help <命令>           显示指定命令的帮助

通用帮助：
  -h, --help            显示本帮助

示例：
  eurorefurb-server
  eurorefurb-server serve --env /etc/eurorefurb/backend.env
  eurorefurb-server config show --env /etc/eurorefurb/backend.env
  eurorefurb-server config check
  eurorefurb-server config -h

配置方式：编辑 .env，或通过系统环境变量覆盖同名配置。执行 config -h 可查看全部配置项。`)
}

func printServeHelp(w io.Writer) {
	fmt.Fprintln(w, `启动后端 HTTP 服务

用法：
  eurorefurb-server serve [参数]
  eurorefurb-server [无参数]

参数：
  --env <路径>          配置文件路径（默认 .env）
  -h, --help            显示本帮助

说明：系统环境变量优先于配置文件中的同名值。`)
}

func printConfigHelp(w io.Writer) {
	fmt.Fprintln(w, `查看或检查后端配置

用法：
  eurorefurb-server config [show] [--env <路径>]
  eurorefurb-server config check [--env <路径>]

操作：
  show                  显示有效配置（默认，敏感值隐藏）
  check                 校验服务启动必需配置，不连接外部服务

参数：
  --env <路径>          配置文件路径（默认 .env）
  -h, --help            显示本帮助

配置项（系统环境变量优先于 .env）：`)
	for _, line := range effectiveConfig(nil) {
		requirement := ""
		if line.defaultText != "" {
			requirement = "；默认 " + line.defaultText
		}
		fmt.Fprintf(w, "  %-34s %s%s\n", line.key, line.description, requirement)
	}
}

func effectiveConfig(cfg *config.Config) []configLine {
	value := func(actual string) string {
		if cfg == nil {
			return ""
		}
		return actual
	}
	integer := func(actual int) string {
		if cfg == nil {
			return ""
		}
		return strconv.Itoa(actual)
	}
	extensions := ""
	corsAllowedOrigins := ""
	trustedProxies := ""
	if cfg != nil {
		extensions = strings.Join(cfg.FilePickerAllowedExt, ",")
		corsAllowedOrigins = strings.Join(cfg.CORSAllowedOrigins, ",")
		trustedProxies = strings.Join(cfg.TrustedProxies, ",")
	}

	lines := []configLine{
		{"APP_ENV", value(field(cfg, func(c *config.Config) string { return c.AppEnv })), "development", "运行环境", false},
		{"APP_PORT", value(field(cfg, func(c *config.Config) string { return c.AppPort })), "8070", "HTTP 监听端口", false},
		{"CORS_ALLOWED_ORIGINS", corsAllowedOrigins, "http://localhost:5900,http://localhost:4900", "CORS 允许的来源，逗号分隔", false},
		{"JWT_SECRET", value(field(cfg, func(c *config.Config) string { return c.JWTSecret })), "", "JWT 密钥，至少 16 个字符（必需）", true},
		{"JWT_TTL_HOURS", integer(intField(cfg, func(c *config.Config) int { return c.JWTTTLHours })), "24", "登录令牌有效小时数", false},
		{"MYSQL_DSN", value(field(cfg, func(c *config.Config) string { return c.MySQLDSN })), "", "MySQL DSN（必需）", true},
		{"REDIS_ADDR", value(field(cfg, func(c *config.Config) string { return c.RedisAddr })), "127.0.0.1:6379", "Redis 地址", false},
		{"REDIS_PASSWORD", value(field(cfg, func(c *config.Config) string { return c.RedisPassword })), "", "Redis 密码", true},
		{"REDIS_DB", integer(intField(cfg, func(c *config.Config) int { return c.RedisDB })), "0", "Redis 数据库编号", false},
		{"TRUSTED_PROXIES", trustedProxies, "127.0.0.1,::1", "可信反向代理 IP 或 CIDR，逗号分隔", false},
		{"APP_ENCRYPTION_KEY", value(field(cfg, func(c *config.Config) string { return c.AppEncryptionKey })), "", "敏感数据加密密钥，必须为 32 字节（必需）", true},
		{"BUILD_FRONTEND_DIR", value(field(cfg, func(c *config.Config) string { return c.BuildFrontendDir })), "", "前台源码目录", false},
		{"BUILD_ASTRO_DIST", value(field(cfg, func(c *config.Config) string { return c.BuildAstroDist })), "", "前台构建产物目录", false},
		{"BUILD_API_BASE", value(field(cfg, func(c *config.Config) string { return c.BuildAPIBase })), "http://127.0.0.1:8070", "前台静态构建访问后台 API 的绝对地址", false},
		{"BUILD_ADMIN_DIR", value(field(cfg, func(c *config.Config) string { return c.BuildAdminDir })), "", "后台 Web 源码目录", false},
		{"BUILD_ADMIN_DIST", value(field(cfg, func(c *config.Config) string { return c.BuildAdminDist })), "", "后台 Web 构建产物目录", false},
		{"BUILD_RELEASE_DIR", value(field(cfg, func(c *config.Config) string { return c.BuildReleaseDir })), "", "版本归档目录", false},
		{"DEPLOY_FRONTEND_DIR", value(field(cfg, func(c *config.Config) string { return c.DeployFrontendDir })), "", "前台部署目录", false},
		{"DEPLOY_ADMIN_DIR", value(field(cfg, func(c *config.Config) string { return c.DeployAdminDir })), "", "后台 Web 部署目录", false},
		{"NPM_PATH", value(field(cfg, func(c *config.Config) string { return c.NPMPath })), "npm", "npm 可执行文件路径", false},
		{"NODE_PATH", value(field(cfg, func(c *config.Config) string { return c.NodePath })), "node", "Node.js 可执行文件路径", false},
		{"FILE_PICKER_ROOT", value(field(cfg, func(c *config.Config) string { return c.FilePickerRoot })), "./uploads", "文件管理器根目录", false},
		{"FILE_PICKER_MAX_MB", integer(intField(cfg, func(c *config.Config) int { return c.FilePickerMaxMB })), "50", "单文件大小上限（MB）", false},
		{"FILE_PICKER_ALLOWED_EXT", extensions, "jpg,jpeg,png,gif,webp,pdf,docx,xlsx,csv,txt", "允许的扩展名，逗号分隔", false},
		{"BUILD_SCHEDULE_TIMEZONE", value(field(cfg, func(c *config.Config) string { return c.BuildScheduleTimezone })), "Europe/Berlin", "每日定时构建的时区", false},
		{"EMAIL_PROVIDER", value(field(cfg, func(c *config.Config) string { return c.EmailProvider })), "", "邮件服务商：smtp 或 resend", false},
		{"RESEND_API_KEY", value(field(cfg, func(c *config.Config) string { return c.ResendAPIKey })), "", "Resend API 密钥", true},
		{"SMTP_HOST", value(field(cfg, func(c *config.Config) string { return c.SMTPHost })), "", "SMTP 主机", false},
		{"SMTP_PORT", integer(intField(cfg, func(c *config.Config) int { return c.SMTPPort })), "587", "SMTP 端口", false},
		{"SMTP_USERNAME", value(field(cfg, func(c *config.Config) string { return c.SMTPUsername })), "", "SMTP 用户名", false},
		{"SMTP_PASSWORD", value(field(cfg, func(c *config.Config) string { return c.SMTPPassword })), "", "SMTP 密码", true},
		{"SMTP_FROM", value(field(cfg, func(c *config.Config) string { return c.SMTPFrom })), "", "发件邮箱", false},
		{"SMTP_FROM_NAME", value(field(cfg, func(c *config.Config) string { return c.SMTPFromName })), "Starpleats", "发件人名称", false},
	}
	return lines
}

func field(cfg *config.Config, getter func(*config.Config) string) string {
	if cfg == nil {
		return ""
	}
	return getter(cfg)
}

func intField(cfg *config.Config, getter func(*config.Config) int) int {
	if cfg == nil {
		return 0
	}
	return getter(cfg)
}

func secretStatus(value string) string {
	if strings.TrimSpace(value) == "" || value == "change-me" || strings.HasPrefix(value, "change-me-") {
		return "(未配置)"
	}
	return "(已配置，已隐藏)"
}

func displayPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}
