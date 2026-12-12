// Package routes 注册全部 API 路由，按模块分组
package routes

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/jeason/starpleats/internal/auth"
	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/fileurl"
	"github.com/jeason/starpleats/internal/handlers"
	"github.com/jeason/starpleats/internal/marketing"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/notifications"
	"github.com/jeason/starpleats/internal/priceupdates"
	"github.com/jeason/starpleats/internal/seomonitor"
	"gorm.io/gorm"
)

// Deps 路由依赖；main 构造后传入
type Deps struct {
	Cfg          *config.Config
	DB           *gorm.DB
	JWT          *auth.Manager
	Redis        *redis.Client
	PriceUpdates *priceupdates.Service
	Build        *handlers.BuildHandler
	SEOMonitor   *seomonitor.Service
}

// Register 在 gin engine 上挂全部路由
func Register(r *gin.Engine, d *Deps) {
	r.Use(dynamicPublicFiles(d.DB, d.Cfg.FilePickerRoot))
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.LimitRequestBody())
	allowedOrigins := make(map[string]struct{}, len(d.Cfg.CORSAllowedOrigins))
	for _, origin := range d.Cfg.CORSAllowedOrigins {
		allowedOrigins[strings.TrimRight(origin, "/")] = struct{}{}
	}
	r.Use(func(c *gin.Context) {
		origin := strings.TrimRight(c.GetHeader("Origin"), "/")
		if origin != "" && !isCORSOriginAllowed(allowedOrigins, origin) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	})

	r.Use(cors.New(cors.Config{
		AllowOriginFunc: func(origin string) bool {
			return isCORSOriginAllowed(allowedOrigins, origin)
		},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	// 操作日志中间件（仅在 dev/prod 都开启）
	r.Use(middleware.OperationLog(d.DB))

	// ====== 对外公开（无需登录） ======
	pub := handlers.NewPublicHandler(d.DB)
	catalog := handlers.CatalogHandler{DB: d.DB}
	notificationStore, err := notifications.NewStore(d.DB, d.Cfg.AppEncryptionKey)
	if err != nil {
		panic("notifications.NewStore: " + err.Error())
	}
	inquiries := handlers.NewInquiryHandler(d.DB, d.Redis, notificationStore)
	formCaptcha := &handlers.FormCaptchaHandler{DB: d.DB, Redis: d.Redis, EncryptionKey: d.Cfg.AppEncryptionKey}
	inquiries.Captcha = formCaptcha
	inquiries.Files = handlers.NewFileHandler(d.DB, d.Cfg)
	content := handlers.NewContentHandler(d.DB)
	pagePaths := handlers.PagePathHandler{DB: d.DB}
	i18n := handlers.NewI18nHandler(d.DB)
	marketingService := marketing.New(d.DB, d.Cfg)
	priceUpdates := handlers.NewPriceUpdateHandler(d.PriceUpdates, marketingService)
	marketingTracking := handlers.NewMarketingTrackingHandler(d.DB)
	resendWebhook := handlers.NewResendWebhookHandler(d.DB, priceupdates.NewEmailMailer(d.DB, d.Cfg))
	relaymeCallback := handlers.NewRelaymeCallbackHandler(d.DB, d.Cfg.AppEncryptionKey, d.Cfg.MailArchiveDir, notificationStore)
	r.POST("/api/callback/quguo_mail", relaymeCallback.Receive)
	r.POST("/api/callback/quguo_notify", relaymeCallback.Receive)
	pubAPI := r.Group("/api/public")
	pubAPI.Use(func(c *gin.Context) {
		settings, err := fileurl.LoadSettings(c.Request.Context(), d.DB)
		if err != nil {
			settings = fileurl.DefaultSettings()
		}
		c.Set(fileurl.ContextKey, settings.Resolver())
		c.Next()
	})
	pubAPI.Use(middleware.RateLimitIP(d.Redis, "public-api", 2000, time.Minute))
	{
		pubAPI.GET("/site", pub.Site)
		pubAPI.GET("/file-urls", handlers.NewFileHandler(d.DB, d.Cfg).GetSettings)
		pubAPI.GET("/catalog/categories", catalog.Categories)
		pubAPI.GET("/catalog/products", catalog.Products)
		pubAPI.GET("/catalog/products/:id", catalog.Product)
		pubAPI.GET("/catalog/attributes", catalog.Attributes)
		pubAPI.GET("/page-paths", pagePaths.PublicList)
		pubAPI.GET("/salespeople", pub.ListSalespeople)
		pubAPI.GET("/default-salesperson", pub.DefaultSalesperson)
		pubAPI.GET("/content/:type", middleware.RateLimitIP(d.Redis, "public-content", 300, time.Minute), content.PublicList)
		pubAPI.GET("/content/:type/:slug", middleware.RateLimitIP(d.Redis, "public-content-entry", 300, time.Minute), content.PublicGet)
		pubAPI.GET("/i18n", i18n.Get)
		pubAPI.GET("/form-captcha/config", formCaptcha.PublicConfig)
		pubAPI.POST("/form-captcha/challenge", middleware.RateLimitIP(d.Redis, "form-captcha-challenge", 10, time.Minute), formCaptcha.Issue)
		pubAPI.GET("/form-captcha/audio/:id", middleware.RateLimitIP(d.Redis, "form-captcha-audio", 20, time.Minute), formCaptcha.Audio)
		pubAPI.POST("/price-subscriptions", middleware.RateLimitIP(d.Redis, "price-subscription", 5, 10*time.Minute), formCaptcha.Require("subscribe"), priceUpdates.Subscribe)
		pubAPI.POST("/price-subscriptions/preferences", middleware.RateLimitIP(d.Redis, "price-subscription-preferences", 30, time.Minute), priceUpdates.GetPreferences)
		pubAPI.POST("/price-subscriptions/preferences/update", middleware.RateLimitIP(d.Redis, "price-subscription-preferences-update", 15, time.Minute), formCaptcha.Require("preferences_update"), priceUpdates.UpdatePreferences)
		pubAPI.POST("/price-subscriptions/preferences/unsubscribe", middleware.RateLimitIP(d.Redis, "price-subscription-preferences-update", 15, time.Minute), formCaptcha.Require("preferences_unsubscribe"), priceUpdates.UnsubscribeAllPreferences)
		pubAPI.POST("/inquiries", formCaptcha.Require("inquiry"), inquiries.CreatePublic)
		pubAPI.GET("/price-subscriptions/confirm", priceUpdates.Confirm)
		pubAPI.GET("/price-subscriptions/unsubscribe", priceUpdates.Unsubscribe)
		pubAPI.POST("/price-subscriptions/unsubscribe", formCaptcha.Require("unsubscribe"), priceUpdates.Unsubscribe)
		pubAPI.GET("/marketing/open/:token", middleware.RateLimitIP(d.Redis, "marketing-open-ip", 120, time.Minute), middleware.RateLimitParam(d.Redis, "marketing-open-token", "token", 300, time.Hour), marketingTracking.Open)
		pubAPI.GET("/marketing/click/:token", middleware.RateLimitIP(d.Redis, "marketing-click-ip", 60, time.Minute), middleware.RateLimitParam(d.Redis, "marketing-click-token", "token", 100, time.Hour), marketingTracking.Click)
		pubAPI.POST("/email/webhooks/resend", resendWebhook.Receive)
	}

	// ====== 鉴权：login 公开；logout/profile 需登录 ======
	authH := handlers.NewAuthHandler(d.DB, d.JWT, auth.NewLoginAttemptLimiter(d.Redis))
	authAPI := r.Group("/api/auth")
	{
		authAPI.POST("/login", formCaptcha.Require("login"), authH.Login)
	}

	// ====== 已登录区 ======
	authed := r.Group("")
	authed.Use(middleware.Auth(d.JWT))
	authed.Use(middleware.RequireRoutePermission(d.DB))
	{
		authed.POST("/api/auth/logout", authH.Logout)
		authed.GET("/api/auth/profile", authH.Profile)
		authed.PUT("/api/auth/profile", authH.UpdateProfile)
		authed.PUT("/api/auth/password", authH.ChangePassword)
		authed.GET("/api/auth/menus", authH.Menus)
	}

	// ====== 新项目批发商品管理 ======
	catalogAPI := authed.Group("/api/catalog")
	{
		catalogAPI.GET("/categories", catalog.Categories)
		catalogAPI.POST("/categories", catalog.SaveCategory)
		catalogAPI.PUT("/categories/:id", catalog.SaveCategory)
		catalogAPI.PATCH("/categories/:id/list-field", catalog.UpdateCategoryListField)
		catalogAPI.DELETE("/categories/:id", catalog.DeleteCategory)
		catalogAPI.GET("/products", catalog.Products)
		catalogAPI.GET("/products/:id", catalog.Product)
		catalogAPI.POST("/products", catalog.SaveProduct)
		catalogAPI.PUT("/products/:id", catalog.SaveProduct)
		catalogAPI.PATCH("/products/:id/list-field", catalog.UpdateProductListField)
		catalogAPI.DELETE("/products/:id", catalog.DeleteProduct)
		catalogAPI.GET("/attributes", catalog.Attributes)
		catalogAPI.POST("/attributes", catalog.SaveAttribute)
		catalogAPI.PUT("/attributes/:id", catalog.SaveAttribute)
		catalogAPI.PATCH("/attributes/:id/list-field", catalog.UpdateAttributeListField)
		catalogAPI.DELETE("/attributes/:id", catalog.DeleteAttribute)
	}

	// ===== 内容管理 =====
	contentAPI := authed.Group("/api/content")
	{
		contentAPI.GET("", content.List)
		contentAPI.GET("/:id", content.Get)
		contentAPI.POST("", content.Create)
		contentAPI.PUT("/:id", content.Update)
		contentAPI.DELETE("/:id", content.Delete)
	}
	pagePathAPI := authed.Group("/api/page-paths")
	{
		pagePathAPI.GET("", pagePaths.AdminList)
		pagePathAPI.PUT("", pagePaths.Save)
	}

	// ===== 系统管理：日志 / 用户 / 角色 / 权限 =====
	sys := handlers.NewSystemHandler(d.DB)
	email := handlers.NewEmailHandler(d.DB, d.Cfg)
	aiSettings := handlers.NewAISettingsHandler(d.DB, d.Cfg)
	siteSettings := handlers.NewSiteSettingsHandler(d.DB)
	notificationSettings := handlers.NewNotificationSettingsHandler(notificationStore)
	sysAPI := authed.Group("/api/system")
	{
		// 操作日志
		sysAPI.GET("/logs", sys.ListLogs)
		sysAPI.GET("/logs/settings", sys.GetOperationLogSettings)
		sysAPI.PUT("/logs/settings", sys.UpdateOperationLogSettings)
		sysAPI.GET("/logs/:id", sys.GetLog)
		// 全局国际化设置（复用 admin_settings，不新增数据表）
		sysAPI.GET("/i18n", i18n.Get)
		sysAPI.PUT("/i18n", i18n.Update)
		// 邮件发送配置（Resend / SMTP）
		sysAPI.GET("/email-settings", email.GetSettings)
		sysAPI.PUT("/email-settings", email.UpdateSettings)
		sysAPI.POST("/email-settings/test", email.SendTest)
		// 全局 AI 接口配置
		sysAPI.GET("/ai-settings", aiSettings.Get)
		sysAPI.PUT("/ai-settings", aiSettings.Update)
		// 主站名称、公开域名和联系资料
		sysAPI.GET("/site-settings", siteSettings.Get)
		sysAPI.PUT("/site-settings", siteSettings.Update)
		sysAPI.GET("/security-settings", formCaptcha.GetSettings)
		sysAPI.PUT("/security-settings", formCaptcha.UpdateSettings)
		// 飞书、企业微信、钉钉机器人通知通道
		sysAPI.GET("/notification-settings", notificationSettings.Get)
		sysAPI.PUT("/notification-settings", notificationSettings.Update)
		sysAPI.POST("/notification-settings/test", notificationSettings.Test)
		// 用户
		sysAPI.GET("/users", sys.ListUsers)
		sysAPI.POST("/users", sys.CreateUser)
		sysAPI.PUT("/users/:id", sys.UpdateUser)
		sysAPI.DELETE("/users/:id", sys.DeleteUser)
		// 销售人员
		sysAPI.GET("/salespeople", sys.ListSalespeople)
		sysAPI.GET("/salespeople/:id", sys.GetSalesperson)
		sysAPI.POST("/salespeople", sys.CreateSalesperson)
		sysAPI.PUT("/salespeople/:id", sys.UpdateSalesperson)
		sysAPI.DELETE("/salespeople/:id", sys.DeleteSalesperson)
		sysAPI.GET("/default-salesperson", sys.GetDefaultSalesperson)
		sysAPI.PUT("/default-salesperson", sys.SetDefaultSalesperson)
		// 角色
		sysAPI.GET("/roles", sys.ListRoles)
		sysAPI.POST("/roles", sys.CreateRole)
		sysAPI.PUT("/roles/:id", sys.UpdateRole)
		sysAPI.DELETE("/roles/:id", sys.DeleteRole)
		// 权限
		sysAPI.GET("/permissions", sys.ListPermissions)
		sysAPI.POST("/permissions", sys.CreatePermission)
		sysAPI.PUT("/permissions/reorder", sys.ReorderPermissions)
		sysAPI.PUT("/permissions/:id", sys.UpdatePermission)
		sysAPI.DELETE("/permissions/:id", sys.DeletePermission)
	}

	// ===== 文件选择器 =====
	file := handlers.NewFileHandler(d.DB, d.Cfg)
	fileAPI := authed.Group("/api/files")
	{
		fileAPI.GET("/settings", file.GetSettings)
		fileAPI.PUT("/settings", file.UpdateSettings)
		fileAPI.GET("/browse", file.Browse)
		fileAPI.POST("/upload", file.Upload)
		fileAPI.GET("", file.List)
		fileAPI.DELETE("/:id", file.Delete)
		fileAPI.POST("/mkdir", file.Mkdir)
		fileAPI.POST("/copy", file.Copy)
		fileAPI.POST("/move", file.Move)
		fileAPI.DELETE("", file.DeleteEntry)
	}
	// 旧地址永久保留兼容；后台配置的新路径由 dynamicPublicFiles 提供。
	if d.Cfg.FilePickerRoot != "" {
		r.Static("/static/files", d.Cfg.FilePickerRoot)
	}

	// ===== 构建发布 =====
	build := d.Build
	if build == nil {
		build = handlers.NewBuildHandler(d.DB, d.Cfg)
	}
	r.POST("/api/build/cloudflare/webhook", build.ReceivePagesNotification)
	r.POST("/api/ingest/edge-access", handlers.EdgeLogReceiver(d.DB, d.Cfg.EdgeLogToken))
	buildAPI := authed.Group("/api/build")
	{
		buildAPI.GET("/records", build.ListBuilds)
		buildAPI.GET("/records/:id", build.GetBuild)
		buildAPI.DELETE("/records/:id", build.DeleteBuild)
		buildAPI.POST("/trigger", build.TriggerBuild)
		buildAPI.POST("/stop/:id", build.StopBuild)
		buildAPI.POST("/upload", build.UploadRelease)
		buildAPI.POST("/rollback/:id", build.Rollback)
		buildAPI.GET("/logs/:version", build.StreamLogs)
		buildAPI.GET("/config", build.GetConfig)
		buildAPI.PUT("/config", build.UpdateConfig)
		buildAPI.GET("/schedule", build.GetSchedule)
		buildAPI.PUT("/schedule", build.UpdateSchedule)
	}

	// ===== 运营 SEO+GEO =====
	seo := handlers.NewSEOHandler(d.DB, d.Cfg)
	seo.Monitor = d.SEOMonitor
	seoAPI := authed.Group("/api/operations/seo")
	{
		// 全局设置
		seoAPI.GET("/settings", seo.ListSettings)
		seoAPI.PUT("/settings/:key", seo.UpsertSetting)
		seoAPI.DELETE("/settings/:key", seo.DeleteSetting)
		seoAPI.POST("/google-connections/:provider/test", seo.TestGoogleConnection)
		seoAPI.POST("/indexnow/submit", seo.SubmitIndexNow)
		seoAPI.GET("/google-overview", seo.GoogleOverview)
		seoAPI.GET("/site-audit", seo.SiteAudit)
		seoAPI.GET("/sitemap-pages", seo.SitemapPages)
		// 爬虫来源
		seoAPI.GET("/crawler-sources", seo.ListCrawlerSources)
		seoAPI.POST("/crawler-sources", seo.UpsertCrawlerSource)
		seoAPI.POST("/crawler-sources/scan", seo.ScanCrawlerSources)
		seoAPI.PUT("/crawler-sources/:id", seo.UpsertCrawlerSource)
		seoAPI.DELETE("/crawler-sources/:id", seo.DeleteCrawlerSource)
		// 爬虫访问记录
		seoAPI.GET("/crawler-visits", seo.ListCrawlerVisits)
		seoAPI.GET("/crawler-stats", seo.CrawlerStats)
		seoAPI.GET("/traffic-visits", seo.ListTrafficVisits)
		seoAPI.GET("/traffic-stats", seo.TrafficStats)
		// AI 引用监测
		seoAPI.GET("/citation-monitors", seo.ListCitationMonitors)
		seoAPI.POST("/citation-monitors", seo.UpsertCitationMonitor)
		seoAPI.PUT("/citation-monitors/:id", seo.UpsertCitationMonitor)
		seoAPI.DELETE("/citation-monitors/:id", seo.DeleteCitationMonitor)
		seoAPI.GET("/citation-runs", seo.ListCitationRuns)
		seoAPI.GET("/citation-runs/:id", seo.GetCitationRun)
		seoAPI.POST("/citation-runs", seo.CreateCitationRun)
		// 平台 Provider 配置
		seoAPI.GET("/providers", seo.ListProviderConfigs)
		seoAPI.POST("/providers", seo.UpsertProviderConfig)
		seoAPI.PUT("/providers/:id", seo.UpsertProviderConfig)
		seoAPI.DELETE("/providers/:id", seo.DeleteProviderConfig)
		// 页面 SEO 元数据
		seoAPI.GET("/page-metas", seo.ListPageMetas)
		seoAPI.POST("/page-metas", seo.UpsertPageMeta)
		seoAPI.PUT("/page-metas/:id", seo.UpsertPageMeta)
		seoAPI.DELETE("/page-metas/:id", seo.DeletePageMeta)
	}

	priceAPI := authed.Group("/api/operations/price-updates")
	{
		priceAPI.GET("/email-templates", priceUpdates.GetEmailTemplates)
		priceAPI.PUT("/email-templates", priceUpdates.UpdateEmailTemplates)
		priceAPI.GET("/subscribers", priceUpdates.ListSubscribers)
		priceAPI.PUT("/subscribers/:id", priceUpdates.UpdateSubscriber)
		priceAPI.PUT("/subscribers/:id/disable", priceUpdates.DisableSubscriber)
		priceAPI.POST("/subscribers/:id/resend-confirmation", priceUpdates.ResendConfirmation)
	}

	inventoryBroadcastAPI := authed.Group("/api/operations/inventory-price-broadcast")
	{
		inventoryBroadcastAPI.POST("/preview", priceUpdates.PreviewInventoryPriceBroadcast)
		inventoryBroadcastAPI.POST("", priceUpdates.BroadcastInventoryPrices)
		inventoryBroadcastAPI.GET("/broadcasts", priceUpdates.ListInventoryPriceBroadcasts)
	}

	// ===== 运营：询盘管理 =====
	inquiryAPI := authed.Group("/api/operations/inquiries")
	{
		inquiryAPI.GET("", inquiries.List)
		inquiryAPI.GET("/:id", inquiries.Get)
		inquiryAPI.PATCH("/:id/status", inquiries.UpdateStatus)
		inquiryAPI.PATCH("/batch/status", inquiries.BatchUpdateStatus)
	}

	// ===== 运营营销：活动、邮件模板与投递明细 =====
	marketingHandler := handlers.NewMarketingHandler(d.DB, marketingService)
	mailboxHandler := handlers.NewEmailMailboxHandler(d.DB, d.Cfg.AppEncryptionKey, priceupdates.NewEmailMailer(d.DB, d.Cfg))
	contactHandler := handlers.NewEmailContactHandler(d.DB)
	mailboxAPI := authed.Group("/api/email/mailboxes")
	{
		mailboxAPI.GET("", mailboxHandler.List)
		mailboxAPI.POST("", mailboxHandler.Save)
		mailboxAPI.PUT("/:id", mailboxHandler.Save)
		mailboxAPI.PUT("/:id/bindings", mailboxHandler.Bind)
		mailboxAPI.POST("/:id/test-send", mailboxHandler.TestSend)
		mailboxAPI.DELETE("/:id", mailboxHandler.Delete)
	}
	contactAPI := authed.Group("/api/email/contacts")
	{
		contactAPI.GET("", contactHandler.List)
		contactAPI.GET("/recent", contactHandler.Recent)
		contactAPI.POST("", contactHandler.Save)
		contactAPI.PUT("/:id", contactHandler.Save)
		contactAPI.DELETE("/:id", contactHandler.Delete)
	}
	emailInboxHandler := handlers.NewEmailInboxHandler(d.DB)
	emailTrashHandler := handlers.NewEmailTrashHandler(d.DB)
	emailInboxAPI := authed.Group("/api/email/inbox")
	{
		emailInboxAPI.GET("", emailInboxHandler.List)
		emailInboxAPI.GET("/:id", emailInboxHandler.Get)
		emailInboxAPI.GET("/:id/attachments/:index", emailInboxHandler.DownloadAttachment)
		emailInboxAPI.DELETE("/:id", emailInboxHandler.Delete)
		emailInboxAPI.POST("/batch-delete", emailInboxHandler.BatchDelete)
	}
	emailTrashAPI := authed.Group("/api/email/trash")
	{
		emailTrashAPI.GET("", emailTrashHandler.List)
		emailTrashAPI.POST("/:id/restore", emailTrashHandler.Restore)
		emailTrashAPI.DELETE("/:id", emailTrashHandler.Destroy)
	}
	marketingAPI := authed.Group("/api/operations/marketing")
	{
		marketingAPI.GET("/templates", marketingHandler.ListTemplates)
		marketingAPI.GET("/templates/:id", marketingHandler.GetTemplate)
		marketingAPI.POST("/templates", marketingHandler.CreateTemplate)
		marketingAPI.PUT("/templates/:id", marketingHandler.UpdateTemplate)
		marketingAPI.DELETE("/templates/:id", marketingHandler.DeleteTemplate)
		marketingAPI.POST("/templates/:id/test-send", marketingHandler.SendTemplateTest)
		marketingAPI.GET("/campaigns", marketingHandler.ListCampaigns)
		marketingAPI.GET("/campaigns/:id", marketingHandler.GetCampaign)
		marketingAPI.POST("/campaigns", marketingHandler.CreateCampaign)
		marketingAPI.PUT("/campaigns/:id", marketingHandler.UpdateCampaign)
		marketingAPI.DELETE("/campaigns/:id", marketingHandler.DeleteCampaign)
		marketingAPI.POST("/campaigns/:id/send", marketingHandler.SendCampaign)
		marketingAPI.GET("/campaigns/:id/deliveries", marketingHandler.ListDeliveries)
		marketingAPI.GET("/drafts", marketingHandler.ListEmailDrafts)
		marketingAPI.GET("/sent", marketingHandler.ListSentEmails)
		marketingAPI.GET("/drafts/:id", marketingHandler.GetEmailDraft)
		marketingAPI.POST("/drafts", marketingHandler.CreateEmailDraft)
		marketingAPI.PUT("/drafts/:id", marketingHandler.UpdateEmailDraft)
		marketingAPI.DELETE("/drafts/:id", marketingHandler.DeleteEmailDraft)
		marketingAPI.POST("/drafts/:id/send", marketingHandler.SendEmailDraft)
		marketingAPI.GET("/drafts/:id/deliveries", marketingHandler.ListEmailDraftDeliveries)
		marketingAPI.POST("/drafts/batch-delete", marketingHandler.BatchDeleteEmailDrafts)
		marketingAPI.GET("/send-logs", marketingHandler.ListSendLogs)
		marketingAPI.GET("/send-logs/:id/open-events", marketingHandler.ListOpenEvents)
		marketingAPI.GET("/send-logs/:id/click-events", marketingHandler.ListClickEvents)
		marketingAPI.GET("/stats", marketingHandler.Stats)
	}

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
}

func dynamicPublicFiles(db *gorm.DB, root string) gin.HandlerFunc {
	var cache struct {
		sync.RWMutex
		settings fileurl.Settings
		loadedAt time.Time
	}
	return func(c *gin.Context) {
		if root == "" || (c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) || strings.HasPrefix(c.Request.URL.Path, "/api/") || strings.HasPrefix(c.Request.URL.Path, "/static/files/") {
			c.Next()
			return
		}
		cache.RLock()
		settings, fresh := cache.settings, time.Since(cache.loadedAt) < time.Second
		cache.RUnlock()
		var err error
		if !fresh {
			settings, err = fileurl.LoadSettings(c.Request.Context(), db)
			if err == nil {
				cache.Lock()
				cache.settings, cache.loadedAt = settings, time.Now()
				cache.Unlock()
			}
		}
		if err != nil || settings.PublicPath == "/static/files" || (c.Request.URL.Path != settings.PublicPath && !strings.HasPrefix(c.Request.URL.Path, settings.PublicPath+"/")) {
			c.Next()
			return
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(c.Request.URL.Path, settings.PublicPath), "/")
		rootAbs, _ := filepath.Abs(root)
		target, _ := filepath.Abs(filepath.Join(rootAbs, filepath.FromSlash(rel)))
		within, relErr := filepath.Rel(rootAbs, target)
		info, statErr := os.Stat(target)
		if relErr != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) || statErr != nil || !info.Mode().IsRegular() {
			c.Next()
			return
		}
		c.File(target)
		c.Abort()
	}
}

func isCORSOriginAllowed(allowedOrigins map[string]struct{}, origin string) bool {
	_, allowed := allowedOrigins[strings.TrimRight(origin, "/")]
	return allowed
}
