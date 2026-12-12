// Package handlers — SEO+GEO 运营：设置 / 爬虫日志 / 引用监测 / 页面元数据
package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/crypto"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/seomonitor"
	"gorm.io/gorm"
)

// SEOHandler 处理 /api/operations/seo/*
type SEOHandler struct {
	DB                         *gorm.DB
	Cfg                        *config.Config
	Enc                        *crypto.Encryptor
	HTTPClient                 *http.Client
	GoogleTokenURL             string
	GoogleAnalyticsBaseURL     string
	GoogleSearchConsoleBaseURL string
	IndexNowEndpoint           string
	Monitor                    *seomonitor.Service
}

func NewSEOHandler(db *gorm.DB, cfg *config.Config) *SEOHandler {
	enc, err := crypto.New(cfg.AppEncryptionKey)
	if err != nil {
		// 启动期已校验过 key 长度，这里防御性 panic
		panic("crypto.New: " + err.Error())
	}
	httpClient := &http.Client{Timeout: 20 * time.Second}
	if cfg.GoogleAPIProxyURL != "" {
		proxyURL, err := url.Parse(cfg.GoogleAPIProxyURL)
		if err != nil {
			panic("invalid GOOGLE_API_PROXY_URL: " + err.Error())
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = http.ProxyURL(proxyURL)
		httpClient.Transport = transport
	}
	return &SEOHandler{
		DB:                         db,
		Cfg:                        cfg,
		Enc:                        enc,
		HTTPClient:                 httpClient,
		GoogleTokenURL:             "https://oauth2.googleapis.com/token",
		GoogleAnalyticsBaseURL:     "https://analyticsdata.googleapis.com/v1beta",
		GoogleSearchConsoleBaseURL: "https://www.googleapis.com/webmasters/v3",
		IndexNowEndpoint:           indexNowEndpoint,
	}
}

// ===== 全局设置 =====

// ListSettings GET /api/operations/seo/settings?group=
// 敏感字段（is_secret=true）返回值脱敏为 ****
func (h *SEOHandler) ListSettings(c *gin.Context) {
	var list []models.SEOSetting
	tx := h.DB.Model(&models.SEOSetting{})
	if v := c.Query("group"); v != "" {
		// 用 map 方式让 GORM 自动 quote 列名（"group" 在 SQLite/MySQL 均为保留字）
		tx = tx.Where(map[string]interface{}{"group_name": v})
	}
	if err := tx.Order("id desc").Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	// 脱敏
	for i := range list {
		if list[i].IsSecret {
			configured := list[i].Value != "" || list[i].Encrypted != ""
			list[i].Value = ""
			if configured {
				list[i].Value = "********"
			}
			list[i].Encrypted = ""
		}
	}
	OK(c, gin.H{"list": list})
}

// UpsertSetting PUT /api/operations/seo/settings/:key
// body: { value, is_secret, group }
// GA4/GSC 配置按项目约定明文写入 value；is_secret 仅用于 API 脱敏。
// 其他敏感设置仍使用 encrypted。
func (h *SEOHandler) UpsertSetting(c *gin.Context) {
	key := c.Param("key")
	var body struct {
		Value       string `json:"value"`
		IsSecret    bool   `json:"is_secret"`
		ClearSecret bool   `json:"clear_secret"`
		Group       string `json:"group"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if body.Group == "" {
		body.Group = "site"
	}
	body.Value = strings.TrimSpace(body.Value)
	switch key {
	case "seo.indexnow_key":
		if body.Value != "" && !indexNowKeyPattern.MatchString(body.Value) {
			BadRequest(c, "IndexNow key must contain 8-128 letters, numbers, or dashes")
			return
		}
	case "bing.site_auth_xml":
		if body.Value != "" {
			if err := validateBingSiteAuthXML(body.Value); err != nil {
				BadRequest(c, err.Error())
				return
			}
		}
	case "seo.indexnow_enabled", "seo.indexnow_auto_submit", "bing.verification_enabled", "analytics.enabled", "seo.google_search_console.enabled":
		if body.Value != "true" && body.Value != "false" {
			BadRequest(c, "enabled setting must be true or false")
			return
		}
	}
	var s models.SEOSetting
	res := h.DB.Where("`key` = ?", key).First(&s)
	if res.Error == gorm.ErrRecordNotFound {
		s = models.SEOSetting{Key: key, Group: body.Group, IsSecret: body.IsSecret}
		if body.IsSecret && !isPlaintextGoogleSetting(key) {
			enc, err := h.Enc.Encrypt(body.Value)
			if err != nil {
				Internal(c, err)
				return
			}
			s.Encrypted = enc
			s.Value = ""
		} else {
			s.Value = body.Value
		}
		if err := h.DB.Create(&s).Error; err != nil {
			Internal(c, err)
			return
		}
		Created(c, s)
		return
	}
	if res.Error != nil {
		Internal(c, res.Error)
		return
	}
	updates := map[string]interface{}{
		"is_secret":  body.IsSecret,
		"group_name": body.Group,
	}
	if body.IsSecret {
		if body.ClearSecret {
			updates["encrypted"] = ""
			updates["value"] = ""
			s.Value = ""
			s.Encrypted = ""
			s.IsSecret = true
			if err := h.DB.Model(&s).Updates(updates).Error; err != nil {
				Internal(c, err)
				return
			}
			OK(c, s)
			return
		}
		// 密钥字段留空表示保持原值，便于前端编辑时不回显敏感信息。
		if body.Value == "" && (s.Value != "" || s.Encrypted != "") {
			s.Value = "********"
			s.IsSecret = true
			if err := h.DB.Model(&s).Updates(updates).Error; err != nil {
				Internal(c, err)
				return
			}
			OK(c, s)
			return
		}
		if isPlaintextGoogleSetting(key) {
			updates["value"] = body.Value
			updates["encrypted"] = ""
			s.Value = "********"
			s.Encrypted = ""
			s.IsSecret = true
		} else {
			enc, err := h.Enc.Encrypt(body.Value)
			if err != nil {
				Internal(c, err)
				return
			}
			updates["encrypted"] = enc
			updates["value"] = ""
			// 脱敏返回
			s.Value = "********"
			s.Encrypted = enc
			s.IsSecret = true
		}
	} else {
		updates["value"] = body.Value
		updates["encrypted"] = ""
		s.Value = body.Value
		s.Encrypted = ""
		s.IsSecret = false
	}
	if err := h.DB.Model(&s).Updates(updates).Error; err != nil {
		Internal(c, err)
		return
	}
	if s.IsSecret {
		s.Value = "********"
		s.Encrypted = ""
	}
	OK(c, s)
}

func isPlaintextGoogleSetting(key string) bool {
	return strings.HasPrefix(key, "ga4.") || strings.HasPrefix(key, "gsc.")
}

// DeleteSetting DELETE /api/operations/seo/settings/:key
func (h *SEOHandler) DeleteSetting(c *gin.Context) {
	key := c.Param("key")
	if err := h.DB.Where("`key` = ?", key).Delete(&models.SEOSetting{}).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// ===== Shared Nginx log sources =====

// ListCrawlerSources GET /api/operations/seo/crawler-sources
func (h *SEOHandler) ListCrawlerSources(c *gin.Context) {
	var list []models.SEOCrawlerSource
	if err := h.DB.Order("id desc").Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"list": list})
}

// UpsertCrawlerSource POST/PUT /api/operations/seo/crawler-sources[/:id]
func (h *SEOHandler) UpsertCrawlerSource(c *gin.Context) {
	var input struct {
		SourceName        string `json:"source_name"`
		SourceType        string `json:"source_type"`
		FilePath          string `json:"file_path"`
		SiteHost          string `json:"site_host"`
		IntervalMinutes   int    `json:"interval_minutes"`
		Enabled           *bool  `json:"enabled"`
		CollectAICrawlers *bool  `json:"collect_ai_crawlers"`
		CollectTraffic    *bool  `json:"collect_traffic"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	input.SourceName = strings.TrimSpace(input.SourceName)
	input.SourceType = strings.TrimSpace(input.SourceType)
	input.FilePath = strings.TrimSpace(input.FilePath)
	if input.SourceType == "" {
		input.SourceType = "nginx_file"
	}
	input.SiteHost = strings.ToLower(strings.TrimSpace(input.SiteHost))
	if input.SourceName == "" || len(input.SourceName) > 64 {
		BadRequest(c, "source_name is required (maximum 64 bytes)")
		return
	}
	switch input.SourceType {
	case "nginx_file":
		if input.FilePath == "" {
			BadRequest(c, "file_path is required")
			return
		}
		input.SiteHost = ""
	case "cloudflare_queue":
		parsed, err := url.Parse("https://" + input.SiteHost)
		if err != nil || input.SiteHost == "" || len(input.SiteHost) > 255 || parsed.Host != input.SiteHost || parsed.Hostname() != input.SiteHost || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || !strings.Contains(input.SiteHost, ".") {
			BadRequest(c, "site_host must be a hostname, for example www.eurorefurb.com")
			return
		}
		input.FilePath = ""
	default:
		BadRequest(c, "unsupported source_type")
		return
	}
	if input.IntervalMinutes <= 0 {
		input.IntervalMinutes = 10
	}
	id := c.Param("id")
	if input.SourceType == "cloudflare_queue" {
		query := h.DB.Model(&models.SEOCrawlerSource{}).Where("source_type = ? AND source_name = ?", input.SourceType, input.SourceName)
		if id != "" {
			query = query.Where("id <> ?", id)
		}
		var count int64
		if err := query.Count(&count).Error; err != nil {
			Internal(c, err)
			return
		}
		if count != 0 {
			BadRequest(c, "Cloudflare source_name is already in use")
			return
		}
	}
	if id == "" {
		enabled, collectAI, collectTraffic := true, true, true
		if input.Enabled != nil {
			enabled = *input.Enabled
		}
		if input.CollectAICrawlers != nil {
			collectAI = *input.CollectAICrawlers
		}
		if input.CollectTraffic != nil {
			collectTraffic = *input.CollectTraffic
		}
		if !collectAI && !collectTraffic {
			BadRequest(c, "at least one collection type must be enabled")
			return
		}
		s := models.SEOCrawlerSource{SourceName: input.SourceName, SourceType: input.SourceType, FilePath: input.FilePath, SiteHost: input.SiteHost, IntervalMinutes: input.IntervalMinutes, Enabled: enabled, CollectAICrawlers: collectAI, CollectTraffic: collectTraffic}
		// GORM fills true defaults on Create; persist explicit off switches in
		// the same transaction so disabled sources never briefly accept pushes.
		if err := h.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&s).Error; err != nil {
				return err
			}
			return tx.Model(&s).Updates(map[string]interface{}{
				"enabled": enabled, "collect_ai_crawlers": collectAI, "collect_traffic": collectTraffic,
			}).Error
		}); err != nil {
			Internal(c, err)
			return
		}
		s.Enabled, s.CollectAICrawlers, s.CollectTraffic = enabled, collectAI, collectTraffic
		Created(c, s)
		return
	}
	var existing models.SEOCrawlerSource
	if err := h.DB.First(&existing, id).Error; err != nil {
		NotFound(c, "crawler source not found")
		return
	}
	enabled, collectAI, collectTraffic := existing.Enabled, existing.CollectAICrawlers, existing.CollectTraffic
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	if input.CollectAICrawlers != nil {
		collectAI = *input.CollectAICrawlers
	}
	if input.CollectTraffic != nil {
		collectTraffic = *input.CollectTraffic
	}
	if !collectAI && !collectTraffic {
		BadRequest(c, "at least one collection type must be enabled")
		return
	}
	updates := map[string]interface{}{
		"source_name":         input.SourceName,
		"source_type":         input.SourceType,
		"file_path":           input.FilePath,
		"site_host":           input.SiteHost,
		"interval_minutes":    input.IntervalMinutes,
		"enabled":             enabled,
		"collect_ai_crawlers": collectAI,
		"collect_traffic":     collectTraffic,
	}
	if existing.FilePath != input.FilePath || existing.SourceType != input.SourceType || existing.SiteHost != input.SiteHost {
		updates["last_event_at"], updates["last_scanned_at"] = 0, 0
		updates["read_lines"], updates["traffic_read_lines"], updates["read_offset"] = 0, 0, 0
		updates["file_fingerprint"], updates["last_error"] = "", ""
	}
	if err := h.DB.Model(&existing).Updates(updates).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := h.DB.First(&existing, existing.ID).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, existing)
}

// DeleteCrawlerSource DELETE /api/operations/seo/crawler-sources/:id
func (h *SEOHandler) DeleteCrawlerSource(c *gin.Context) {
	id := c.Param("id")
	if err := h.DB.Delete(&models.SEOCrawlerSource{}, id).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// ScanCrawlerSources POST /api/operations/seo/crawler-sources/scan
func (h *SEOHandler) ScanCrawlerSources(c *gin.Context) {
	if h.Monitor == nil {
		Err(c, http.StatusServiceUnavailable, http.StatusServiceUnavailable, "Nginx log scanner is unavailable")
		return
	}
	summary, err := h.Monitor.ScanCrawlerSourcesNow(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, summary)
}

// ===== AI 爬虫访问记录 =====

// ListCrawlerVisits GET /api/operations/seo/crawler-visits?source_id=&crawler=&start=&end=&page=&size=
func (h *SEOHandler) ListCrawlerVisits(c *gin.Context) {
	page, size := Page(c)
	list := make([]models.SEOCrawlerVisit, 0)
	var total int64
	tx := h.DB.Model(&models.SEOCrawlerVisit{})
	if v := c.Query("source_id"); v != "" {
		tx = tx.Where("source_id = ?", v)
	}
	if v := c.Query("crawler"); v != "" {
		tx = tx.Where("crawler_name LIKE ?", "%"+v+"%")
	}
	if v := c.Query("path"); v != "" {
		tx = tx.Where("request_path LIKE ?", "%"+v+"%")
	}
	if v := c.Query("start"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			tx = tx.Where("occurred_at >= ?", n)
		}
	}
	if v := c.Query("end"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			tx = tx.Where("occurred_at <= ?", n)
		}
	}
	tx.Count(&total)
	if err := tx.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

// CrawlerStats GET /api/operations/seo/crawler-stats?start=&end=
// 返回 Top crawlers / Top paths / 每日趋势。
func (h *SEOHandler) CrawlerStats(c *gin.Context) {
	start := c.Query("start")
	end := c.Query("end")
	applyRange := func(tx *gorm.DB) *gorm.DB {
		if start != "" {
			if n, err := strconv.ParseInt(start, 10, 64); err == nil {
				tx = tx.Where("occurred_at >= ?", n)
			}
		}
		if end != "" {
			if n, err := strconv.ParseInt(end, 10, 64); err == nil {
				tx = tx.Where("occurred_at <= ?", n)
			}
		}
		return tx
	}

	// Top crawlers
	type topRow struct {
		Name  string `json:"name"`
		Count int64  `json:"count"`
	}
	topCrawlers := make([]topRow, 0)
	if err := applyRange(h.DB.Model(&models.SEOCrawlerVisit{})).
		Select("crawler_name as name, COUNT(*) as count").
		Group("crawler_name").Order("count desc").Limit(20).Scan(&topCrawlers).Error; err != nil {
		Internal(c, err)
		return
	}

	topPaths := make([]topRow, 0)
	if err := applyRange(h.DB.Model(&models.SEOCrawlerVisit{})).
		Select("request_path as name, COUNT(*) as count").
		Group("request_path").Order("count desc").Limit(20).Scan(&topPaths).Error; err != nil {
		Internal(c, err)
		return
	}

	type trendRow struct {
		DayBucket int64 `gorm:"column:day_bucket"`
		Count     int64 `gorm:"column:count"`
	}
	type trendPoint struct {
		Date  string `json:"date"`
		Count int64  `json:"count"`
	}
	bucketExpression := "FLOOR(occurred_at / 86400)"
	if h.DB.Dialector.Name() == "sqlite" {
		bucketExpression = "CAST(occurred_at / 86400 AS INTEGER)"
	}
	var dailyRows []trendRow
	if err := applyRange(h.DB.Model(&models.SEOCrawlerVisit{})).
		Select(bucketExpression + " AS day_bucket, COUNT(*) AS count").
		Group("day_bucket").Order("day_bucket ASC").Scan(&dailyRows).Error; err != nil {
		Internal(c, err)
		return
	}
	trend := make([]trendPoint, 0, len(dailyRows))
	for _, row := range dailyRows {
		trend = append(trend, trendPoint{Date: time.Unix(row.DayBucket*86400, 0).UTC().Format("2006-01-02"), Count: row.Count})
	}

	var total int64
	if err := applyRange(h.DB.Model(&models.SEOCrawlerVisit{})).Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}

	OK(c, gin.H{
		"top_crawlers": topCrawlers,
		"top_paths":    topPaths,
		"trend":        trend,
		"total_count":  total,
	})
}

// ListTrafficVisits GET /api/operations/seo/traffic-visits
func (h *SEOHandler) ListTrafficVisits(c *gin.Context) {
	page, size := Page(c)
	list := make([]models.TrafficAcquisitionVisit, 0)
	var total int64
	tx := trafficVisitFilters(h.DB.Model(&models.TrafficAcquisitionVisit{}), c)
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := tx.Order("occurred_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

// TrafficStats GET /api/operations/seo/traffic-stats
func (h *SEOHandler) TrafficStats(c *gin.Context) {
	type topRow struct {
		Name  string `json:"name"`
		Count int64  `json:"count"`
	}
	type pathRow struct {
		Name               string   `json:"name"`
		Count              int64    `json:"count"`
		DailyUniqueIPCount int64    `json:"daily_unique_ip_count" gorm:"column:daily_unique_ip_count"`
		Sources            []topRow `json:"sources" gorm:"-"`
	}
	type trendPoint struct {
		Date  string `json:"date"`
		Count int64  `json:"count"`
	}
	aggregate := func(column string, limit int) ([]topRow, error) {
		rows := make([]topRow, 0)
		err := trafficVisitFilters(h.DB.Model(&models.TrafficAcquisitionVisit{}), c).
			Select(column + " AS name, COUNT(*) AS count").
			Where(column + " <> ''").Group(column).Order("count DESC").Limit(limit).Scan(&rows).Error
		return rows, err
	}
	// Distribution cards show five named entries and combine the complete remainder.
	topFivePlusOther := func(column string) ([]topRow, error) {
		rows, err := aggregate(column, 5)
		if err != nil {
			return nil, err
		}
		var total int64
		if err := trafficVisitFilters(h.DB.Model(&models.TrafficAcquisitionVisit{}), c).
			Where(column + " <> ''").Count(&total).Error; err != nil {
			return nil, err
		}
		var topCount int64
		for _, row := range rows {
			topCount += row.Count
		}
		if otherCount := total - topCount; otherCount > 0 {
			rows = append(rows, topRow{Name: "其他", Count: otherCount})
		}
		return rows, nil
	}
	topSources, err := topFivePlusOther("source")
	if err != nil {
		Internal(c, err)
		return
	}
	topPlatforms, err := topFivePlusOther("platform")
	if err != nil {
		Internal(c, err)
		return
	}
	dailyUniqueIPExpression := "COUNT(DISTINCT CASE WHEN client_ip <> '' THEN CONCAT(client_ip, ':', FLOOR(occurred_at / 86400)) END)"
	if h.DB.Dialector.Name() == "sqlite" {
		dailyUniqueIPExpression = "COUNT(DISTINCT CASE WHEN client_ip <> '' THEN client_ip || ':' || CAST(occurred_at / 86400 AS INTEGER) END)"
	}
	pathPage := atoiDefault(c.Query("path_page"), 1)
	if pathPage < 1 {
		pathPage = 1
	}
	pathQuery := strings.TrimSpace(c.Query("path_query"))
	pathSource := strings.TrimSpace(c.Query("path_source"))
	pathScope := func(tx *gorm.DB) *gorm.DB {
		tx = trafficVisitFilters(tx, c).Where("landing_path <> ''")
		if pathQuery != "" {
			tx = tx.Where("landing_path LIKE ?", "%"+pathQuery+"%")
		}
		if pathSource != "" {
			tx = tx.Where("source LIKE ?", "%"+pathSource+"%")
		}
		return tx
	}
	var topPathsTotal int64
	if err := pathScope(h.DB.Model(&models.TrafficAcquisitionVisit{})).Distinct("landing_path").Count(&topPathsTotal).Error; err != nil {
		Internal(c, err)
		return
	}
	topPaths := make([]pathRow, 0)
	if err := pathScope(h.DB.Model(&models.TrafficAcquisitionVisit{})).
		Select("landing_path AS name, COUNT(*) AS count, " + dailyUniqueIPExpression + " AS daily_unique_ip_count").
		Group("landing_path").Order("count DESC, landing_path ASC").Offset((pathPage - 1) * 10).Limit(10).Scan(&topPaths).Error; err != nil {
		Internal(c, err)
		return
	}
	if len(topPaths) > 0 {
		type pathSourceRow struct {
			Path  string `gorm:"column:path"`
			Name  string `gorm:"column:name"`
			Count int64  `gorm:"column:count"`
		}
		pathNames := make([]string, 0, len(topPaths))
		for _, row := range topPaths {
			pathNames = append(pathNames, row.Name)
		}
		pathSources := make([]pathSourceRow, 0)
		if err := pathScope(h.DB.Model(&models.TrafficAcquisitionVisit{})).
			Select("landing_path AS path, source AS name, COUNT(*) AS count").
			Where("landing_path IN ? AND source <> ''", pathNames).
			Group("landing_path, source").Order("count DESC").Scan(&pathSources).Error; err != nil {
			Internal(c, err)
			return
		}
		sourcesByPath := make(map[string][]topRow, len(topPaths))
		for _, row := range pathSources {
			sourcesByPath[row.Path] = append(sourcesByPath[row.Path], topRow{Name: row.Name, Count: row.Count})
		}
		for index := range topPaths {
			topPaths[index].Sources = append([]topRow{}, sourcesByPath[topPaths[index].Name]...)
		}
	}
	topLocations, err := topFivePlusOther("location")
	if err != nil {
		Internal(c, err)
		return
	}
	var total int64
	if err := trafficVisitFilters(h.DB.Model(&models.TrafficAcquisitionVisit{}), c).Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	type dailyRow struct {
		DayBucket int64 `gorm:"column:day_bucket"`
		Count     int64 `gorm:"column:count"`
	}
	bucketExpression := "FLOOR(occurred_at / 86400)"
	if h.DB.Dialector.Name() == "sqlite" {
		bucketExpression = "CAST(occurred_at / 86400 AS INTEGER)"
	}
	var dailyRows []dailyRow
	if err := trafficVisitFilters(h.DB.Model(&models.TrafficAcquisitionVisit{}), c).
		Select(bucketExpression + " AS day_bucket, COUNT(*) AS count").
		Group("day_bucket").Order("day_bucket ASC").Scan(&dailyRows).Error; err != nil {
		Internal(c, err)
		return
	}
	trend := make([]trendPoint, 0, len(dailyRows))
	for _, row := range dailyRows {
		trend = append(trend, trendPoint{Date: time.Unix(row.DayBucket*86400, 0).UTC().Format("2006-01-02"), Count: row.Count})
	}
	OK(c, gin.H{
		"total_count": total, "top_sources": topSources, "top_platforms": topPlatforms,
		"top_paths": topPaths, "top_paths_total": topPathsTotal, "top_locations": topLocations, "trend": trend,
	})
}

func trafficVisitFilters(tx *gorm.DB, c *gin.Context) *gorm.DB {
	for query, column := range map[string]string{"source": "source", "platform": "platform"} {
		if value := strings.TrimSpace(c.Query(query)); value != "" {
			tx = tx.Where(column+" LIKE ?", "%"+value+"%")
		}
	}
	if value := strings.TrimSpace(c.Query("path")); value != "" {
		tx = tx.Where("landing_path = ?", value)
	}
	if locale := strings.ToLower(strings.TrimSpace(c.Query("locale"))); isBasicLocale(locale) {
		tx = tx.Where("landing_path LIKE ?", "/"+locale+"/%")
	}
	if value := c.Query("start"); value != "" {
		if timestamp, err := strconv.ParseInt(value, 10, 64); err == nil {
			tx = tx.Where("occurred_at >= ?", timestamp)
		}
	}
	if value := c.Query("end"); value != "" {
		if timestamp, err := strconv.ParseInt(value, 10, 64); err == nil {
			tx = tx.Where("occurred_at <= ?", timestamp)
		}
	}
	return tx
}

func isBasicLocale(value string) bool {
	return len(value) == 2 && value[0] >= 'a' && value[0] <= 'z' && value[1] >= 'a' && value[1] <= 'z'
}

// ===== AI 引用监测任务 =====

// ListCitationMonitors GET /api/operations/seo/citation-monitors
func (h *SEOHandler) ListCitationMonitors(c *gin.Context) {
	var list []models.SEOCitationMonitor
	if err := h.DB.Order("id desc").Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"list": list})
}

// UpsertCitationMonitor POST/PUT /api/operations/seo/citation-monitors[/:id]
func (h *SEOHandler) UpsertCitationMonitor(c *gin.Context) {
	var m models.SEOCitationMonitor
	if err := c.ShouldBindJSON(&m); err != nil {
		BadRequest(c, err.Error())
		return
	}
	m.MonitorName = strings.TrimSpace(m.MonitorName)
	m.BrandName = strings.TrimSpace(m.BrandName)
	m.Provider = strings.ToLower(strings.TrimSpace(m.Provider))
	m.QueryText = strings.TrimSpace(m.QueryText)
	if m.Provider == "" {
		m.Provider = "chatgpt"
	}
	if m.MonitorName == "" || m.BrandName == "" || m.QueryText == "" {
		BadRequest(c, "monitor_name, brand_name and query_text are required")
		return
	}
	if m.Provider != "chatgpt" && m.Provider != "deepseek" {
		BadRequest(c, "provider must be chatgpt or deepseek")
		return
	}
	if m.IntervalMinutes <= 0 {
		m.IntervalMinutes = 1440
	}
	id := c.Param("id")
	if id == "" {
		if err := h.DB.Create(&m).Error; err != nil {
			Internal(c, err)
			return
		}
		Created(c, m)
		return
	}
	var existing models.SEOCitationMonitor
	if err := h.DB.First(&existing, id).Error; err != nil {
		NotFound(c, "monitor not found")
		return
	}
	if err := h.DB.Model(&existing).Updates(map[string]interface{}{
		"monitor_name": m.MonitorName, "brand_name": m.BrandName, "provider": m.Provider,
		"query_text": m.QueryText, "interval_minutes": m.IntervalMinutes, "enabled": m.Enabled,
	}).Error; err != nil {
		Internal(c, err)
		return
	}
	m.ID = existing.ID
	OK(c, m)
}

// DeleteCitationMonitor DELETE /api/operations/seo/citation-monitors/:id
func (h *SEOHandler) DeleteCitationMonitor(c *gin.Context) {
	id := c.Param("id")
	if err := h.DB.Delete(&models.SEOCitationMonitor{}, id).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// ===== AI 引用采样运行 =====

// ListCitationRuns GET /api/operations/seo/citation-runs?monitor_id=&page=&size=
func (h *SEOHandler) ListCitationRuns(c *gin.Context) {
	page, size := Page(c)
	var list []models.SEOCitationRun
	var total int64
	tx := h.DB.Model(&models.SEOCitationRun{})
	if v := c.Query("monitor_id"); v != "" {
		tx = tx.Where("monitor_id = ?", v)
	}
	tx.Count(&total)
	if err := tx.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

// GetCitationRun GET /api/operations/seo/citation-runs/:id  含证据列表
func (h *SEOHandler) GetCitationRun(c *gin.Context) {
	id := c.Param("id")
	var run models.SEOCitationRun
	if err := h.DB.First(&run, id).Error; err != nil {
		NotFound(c, "run not found")
		return
	}
	var evidence []models.SEOCitationEvidence
	h.DB.Where("run_id = ?", id).Find(&evidence)
	OK(c, gin.H{"run": run, "evidence": evidence})
}

// CreateCitationRun POST /api/operations/seo/citation-runs
// 用户手动触发一次真实采样；Provider、模型与 Prompt 均来自监测任务配置。
func (h *SEOHandler) CreateCitationRun(c *gin.Context) {
	var body struct {
		MonitorID uint `json:"monitor_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if body.MonitorID == 0 {
		BadRequest(c, "monitor_id required")
		return
	}
	service := h.Monitor
	if service == nil {
		var err error
		service, err = seomonitor.New(h.DB, h.Cfg.AppEncryptionKey)
		if err != nil {
			Internal(c, err)
			return
		}
	}
	run, err := service.RunCitation(c.Request.Context(), body.MonitorID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		NotFound(c, "monitor not found")
		return
	}
	if errors.Is(err, seomonitor.ErrAlreadyRunning) {
		Err(c, http.StatusConflict, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		Err(c, http.StatusBadGateway, http.StatusBadGateway, err.Error())
		return
	}
	Created(c, run)
}

// ===== Provider 配置 =====

// ListProviderConfigs GET /api/operations/seo/providers
// API key 脱敏
func (h *SEOHandler) ListProviderConfigs(c *gin.Context) {
	var list []models.SEOProviderConfig
	if err := h.DB.Order("id desc").Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	for i := range list {
		list[i].APIKeyConfigured = list[i].APIKeyEnc != ""
	}
	OK(c, gin.H{"list": list})
}

// UpsertProviderConfig POST/PUT /api/operations/seo/providers[/:id]
func (h *SEOHandler) UpsertProviderConfig(c *gin.Context) {
	var body struct {
		Provider string `json:"provider"`
		APIKey   string `json:"api_key"`
		BaseURL  string `json:"base_url"`
		Model    string `json:"model"`
		WireAPI  string `json:"wire_api"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	body.Provider = strings.ToLower(strings.TrimSpace(body.Provider))
	body.APIKey = strings.TrimSpace(body.APIKey)
	body.BaseURL = strings.TrimRight(strings.TrimSpace(body.BaseURL), "/")
	body.Model = strings.TrimSpace(body.Model)
	body.WireAPI = strings.ToLower(strings.TrimSpace(body.WireAPI))
	id := c.Param("id")
	var p models.SEOProviderConfig
	if id != "" {
		if err := h.DB.First(&p, id).Error; err != nil {
			NotFound(c, "provider not found")
			return
		}
	}
	effectiveProvider := body.Provider
	if effectiveProvider == "" {
		effectiveProvider = p.Provider
	}
	if effectiveProvider != "chatgpt" && effectiveProvider != "deepseek" {
		BadRequest(c, "provider must be chatgpt or deepseek")
		return
	}
	if body.WireAPI == "" {
		if effectiveProvider == "deepseek" {
			body.WireAPI = "chat"
		} else {
			body.WireAPI = "chat"
		}
	}
	if body.WireAPI != "responses" && body.WireAPI != "chat" && body.WireAPI != "chat_input" {
		BadRequest(c, "wire_api must be responses, chat, or chat_input")
		return
	}
	if body.Model == "" {
		BadRequest(c, "model required")
		return
	}
	if body.BaseURL != "" {
		parsed, err := url.Parse(body.BaseURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			BadRequest(c, "base_url must be an HTTP or HTTPS URL")
			return
		}
	}
	if id == "" {
		// 新增
		if body.Provider == "" {
			BadRequest(c, "provider required")
			return
		}
		p = models.SEOProviderConfig{
			Provider: body.Provider,
			BaseURL:  body.BaseURL,
			Model:    body.Model,
			WireAPI:  body.WireAPI,
		}
		if body.APIKey != "" {
			enc, err := h.Enc.Encrypt(body.APIKey)
			if err != nil {
				Internal(c, err)
				return
			}
			p.APIKeyEnc = enc
		}
		if err := h.DB.Create(&p).Error; err != nil {
			Internal(c, err)
			return
		}
		p.APIKeyConfigured = p.APIKeyEnc != ""
		Created(c, p)
		return
	}
	// 更新
	updates := map[string]interface{}{
		"base_url": body.BaseURL,
		"model":    body.Model,
		"wire_api": body.WireAPI,
	}
	if body.APIKey != "" {
		enc, err := h.Enc.Encrypt(body.APIKey)
		if err != nil {
			Internal(c, err)
			return
		}
		updates["api_key_enc"] = enc
	}
	if err := h.DB.Model(&p).Updates(updates).Error; err != nil {
		Internal(c, err)
		return
	}
	p.APIKeyConfigured = p.APIKeyEnc != "" || body.APIKey != ""
	OK(c, p)
}

// DeleteProviderConfig DELETE /api/operations/seo/providers/:id
func (h *SEOHandler) DeleteProviderConfig(c *gin.Context) {
	id := c.Param("id")
	if err := h.DB.Delete(&models.SEOProviderConfig{}, id).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// ===== 页面 SEO 元数据 =====

// ListPageMetas GET /api/operations/seo/page-metas?q=&page=&size=
// q 同时匹配 path / title / description
func (h *SEOHandler) ListPageMetas(c *gin.Context) {
	page, size := Page(c)
	var list []models.SEOPageMeta
	var total int64
	tx := h.DB.Model(&models.SEOPageMeta{})
	if v := c.Query("q"); v != "" {
		like := "%" + v + "%"
		tx = tx.Where("path LIKE ? OR title LIKE ? OR description LIKE ?", like, like, like)
	}
	tx.Count(&total)
	if err := tx.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

// UpsertPageMeta PUT /api/operations/seo/page-metas/:path*
// 这里用 id 作为参数更稳：path 可能含 /
func (h *SEOHandler) UpsertPageMeta(c *gin.Context) {
	id := c.Param("id")
	var body models.SEOPageMeta
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if body.Robots == "" {
		body.Robots = "index,follow"
	}
	if id == "" {
		if body.Path == "" {
			BadRequest(c, "path required")
			return
		}
		if err := h.DB.Create(&body).Error; err != nil {
			Internal(c, err)
			return
		}
		Created(c, body)
		return
	}
	var p models.SEOPageMeta
	if err := h.DB.First(&p, id).Error; err != nil {
		NotFound(c, "page meta not found")
		return
	}
	if err := h.DB.Model(&p).Updates(map[string]interface{}{
		"path":            body.Path,
		"title":           body.Title,
		"description":     body.Description,
		"canonical":       body.Canonical,
		"og_image":        body.OgImage,
		"hreflang":        body.HreflangJSON,
		"structured_data": body.StructuredJSON,
		"robots":          body.Robots,
	}).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, p)
}

// DeletePageMeta DELETE /api/operations/seo/page-metas/:id
func (h *SEOHandler) DeletePageMeta(c *gin.Context) {
	id := c.Param("id")
	if err := h.DB.Delete(&models.SEOPageMeta{}, id).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// 占位：避免 import 报错
var _ = middleware.FromContext
