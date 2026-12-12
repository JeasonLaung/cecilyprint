// main.go 是后端 HTTP 服务入口。
// 启动流程：加载 .env → 校验配置 → 连接 MySQL/Redis → 注册路由 → 监听端口。
// 数据库结构与初始化数据必须通过项目根目录 update.sql 维护，启动时禁止迁移或写入。
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/auth"
	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/db"
	"github.com/jeason/starpleats/internal/handlers"
	"github.com/jeason/starpleats/internal/priceupdates"
	"github.com/jeason/starpleats/internal/routes"
	"github.com/jeason/starpleats/internal/seomonitor"
	"github.com/jeason/starpleats/internal/servercli"
)

func main() {
	serve, envPath, exitCode := servercli.Handle(os.Args[1:], os.Stdout, os.Stderr)
	if exitCode != 0 {
		os.Exit(exitCode)
	}
	if !serve {
		return
	}
	runServer(envPath)
}

func runServer(envPath string) {
	// 1. 加载 .env
	if err := config.Load(envPath); err != nil {
		failStartup("加载配置", err)
	}
	cfg := config.Get()

	// 2. 校验关键配置
	if err := cfg.Validate(); err != nil {
		failStartup("配置校验", err)
	}

	// 3. 连接 MySQL / Redis（启动期失败即退出）
	mysqlDB, err := db.NewMySQL(cfg.MySQLDSN)
	if err != nil {
		failStartup("MySQL 数据库连接", err)
	}
	redisCli, err := db.NewRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		failStartup("Redis 连接", err)
	}
	defer func() {
		sqlDB, _ := mysqlDB.DB()
		_ = sqlDB.Close()
		_ = redisCli.Close()
	}()

	// 4. 路由
	if cfg.AppEnv != "development" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		failStartup("可信代理配置", err)
	}
	r.Use(gin.Recovery(), gin.Logger())

	jwtMgr := auth.New(cfg.JWTSecret, cfg.JWTTTLHours, redisCli)
	priceService := priceupdates.New(mysqlDB, cfg)
	jobCtx, stopJobs := context.WithCancel(context.Background())
	defer stopJobs()
	buildHandler := handlers.NewBuildHandler(mysqlDB, cfg)
	seoMonitor, err := seomonitor.New(mysqlDB, cfg.AppEncryptionKey)
	if err != nil {
		failStartup("SEO/GEO 监测服务", err)
	}
	routes.Register(r, &routes.Deps{
		Cfg:          cfg,
		DB:           mysqlDB,
		JWT:          jwtMgr,
		Redis:        redisCli,
		PriceUpdates: priceService,
		Build:        buildHandler,
		SEOMonitor:   seoMonitor,
	})
	go buildHandler.RunDailyBuild(jobCtx)
	go seoMonitor.Run(jobCtx)

	// 5. 启动 HTTP，支持优雅退出
	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("server listening on :%s (env=%s)", cfg.AppPort, cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			serverErr <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-serverErr:
		failStartup("HTTP 端口监听", err)
	case <-quit:
	}
	stopJobs()
	log.Println("shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
	log.Println("server exited")
}

// failStartup 将启动失败转换成可以直接交给运维/开发人员的提示。
// 具体错误仍保留在最后一行，便于从日志中继续定位。
func failStartup(stage string, err error) {
	log.Printf("[后台启动失败] %s", stage)
	switch {
	case errors.Is(err, context.DeadlineExceeded), isTimeout(err):
		log.Println("提示：连接超时，请确认目标服务已启动、地址/端口可访问，并检查防火墙或网络配置。")
	case stage == "MySQL 数据库连接":
		log.Println("提示：请确认 MySQL 服务已启动，MYSQL_DSN 中的主机、端口、数据库名、用户名和密码正确。")
	case stage == "Redis 连接":
		log.Println("提示：请确认 Redis 服务已启动，REDIS_ADDR、密码和数据库编号配置正确。")
	case stage == "HTTP 端口监听":
		log.Println("提示：请确认 APP_PORT 未被其他程序占用，或修改 .env 中的 APP_PORT 后重试。")
	default:
		log.Println("提示：请根据下面的具体原因修正配置或依赖服务后重试。")
	}
	log.Printf("具体原因：%v", err)
	os.Exit(1)
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
