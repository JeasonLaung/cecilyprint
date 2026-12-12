// Package models — SEO+GEO 运营域（共 8 张表，参考 seo-insights.html）
package models

// SEOSetting key/value 配置，包含 site_url / GA4 / GSC / IndexNow 等。
// is_secret 控制 API 脱敏；具体存储策略由各设置服务负责。
type SEOSetting struct {
	Base
	Key       string `gorm:"size:128;uniqueIndex;not null" json:"key"`
	Value     string `gorm:"type:longText" json:"value"` // 普通配置明文
	Encrypted string `gorm:"type:longText" json:"-"`     // 敏感配置 AES 密文
	IsSecret  bool   `gorm:"default:false" json:"is_secret"`
	Group     string `gorm:"size:32;index;column:group_name" json:"group"` // site / ga4 / gsc / indexnow
}

// TableName 将后台可编辑配置统一存放到 admin_settings。
func (SEOSetting) TableName() string { return "admin_settings" }

// SEOCrawlerSource feeds both crawler and traffic attribution analytics.
type SEOCrawlerSource struct {
	Base
	SourceName          string `gorm:"size:64;not null" json:"source_name"`
	SourceType          string `gorm:"size:32;default:nginx_file" json:"source_type"`
	FilePath            string `gorm:"size:255" json:"file_path"`
	SiteHost            string `gorm:"size:255" json:"site_host"`
	LastEventAt         int64  `json:"last_event_at"`
	IntervalMinutes     int    `gorm:"default:10" json:"interval_minutes"`
	Enabled             bool   `gorm:"default:true" json:"enabled"`
	CollectAICrawlers   bool   `gorm:"default:true" json:"collect_ai_crawlers"`
	CollectTraffic      bool   `gorm:"default:true" json:"collect_traffic"`
	MatchedLines        int    `gorm:"default:0" json:"matched_lines"`
	TrafficMatchedLines int64  `gorm:"default:0" json:"traffic_matched_lines"`
	ReadLines           int    `gorm:"default:0" json:"read_lines"`
	// TrafficReadLines is retained for compatibility; synchronized scans keep it equal to ReadLines.
	TrafficReadLines int    `gorm:"default:0" json:"traffic_read_lines"`
	ReadOffset       int64  `gorm:"default:0" json:"read_offset"`
	FileFingerprint  string `gorm:"size:64" json:"file_fingerprint"`
	LastScannedAt    int64  `gorm:"default:0" json:"last_scanned_at"`
	LastError        string `gorm:"type:text" json:"last_error,omitempty"`
}

// SEOCrawlerVisit AI Bot 访问记录（脱敏 IP）
type SEOCrawlerVisit struct {
	Base
	SourceID     uint    `gorm:"index;not null" json:"source_id"`
	EventHash    *string `gorm:"size:64;uniqueIndex" json:"-"`      // NULL for legacy file records
	CrawlerName  string  `gorm:"size:64;index" json:"crawler_name"` // OAI-SearchBot / Bingbot
	RequestPath  string  `gorm:"size:255;index:,length:191" json:"request_path"`
	StatusCode   int     `json:"status_code"`
	ClientIPHash string  `gorm:"size:64" json:"client_ip_hash"` // SHA256(IP)，脱敏
	OccurredAt   int64   `gorm:"index" json:"occurred_at"`      // Unix 秒
}

// TrafficAcquisitionVisit records attributable human landing-page visits.
type TrafficAcquisitionVisit struct {
	Base
	LogSourceID  uint   `gorm:"index;not null" json:"log_source_id"`
	Platform     string `gorm:"size:32;index;not null" json:"platform"`
	Source       string `gorm:"size:128;index;not null" json:"source"`
	Medium       string `gorm:"size:64;index" json:"medium"`
	Campaign     string `gorm:"size:255;index:,length:191" json:"campaign"`
	ClickIDType  string `gorm:"size:32;index" json:"click_id_type"`
	MatchedBy    string `gorm:"size:32;index" json:"matched_by"`
	LandingPath  string `gorm:"size:512;index:,length:191" json:"landing_path"`
	ReferrerHost string `gorm:"size:255;index:,length:191" json:"referrer_host"`
	StatusCode   int    `json:"status_code"`
	ClientIP     string `gorm:"size:45;index" json:"client_ip"`
	Location     string `gorm:"size:255;index:,length:191" json:"location"`
	EventHash    string `gorm:"size:64;uniqueIndex;not null" json:"-"`
	OccurredAt   int64  `gorm:"index" json:"occurred_at"`
}

// SEOCitationMonitor AI 引用监测任务
type SEOCitationMonitor struct {
	Base
	MonitorName     string `gorm:"size:64;not null" json:"monitor_name"`
	BrandName       string `gorm:"size:64;not null" json:"brand_name"`
	Provider        string `gorm:"size:16;not null;default:chatgpt" json:"provider"` // chatgpt/deepseek
	QueryText       string `gorm:"type:text;not null" json:"query_text"`
	IntervalMinutes int    `gorm:"default:1440" json:"interval_minutes"`
	Enabled         bool   `gorm:"default:true" json:"enabled"`
	LastRunAt       *int64 `json:"last_run_at,omitempty"`
}

// SEOCitationRun 单次采样运行
type SEOCitationRun struct {
	Base
	MonitorID      uint   `gorm:"index;not null" json:"monitor_id"`
	Provider       string `gorm:"size:16" json:"provider"`
	Model          string `gorm:"size:64" json:"model"`
	PromptText     string `gorm:"type:text" json:"prompt_text"`
	AnswerText     string `gorm:"type:longText" json:"answer_text"`
	Status         string `gorm:"size:16;default:running" json:"status"` // running/completed/failed
	BrandMentioned bool   `gorm:"default:false" json:"brand_mentioned"`
	CitationCount  int    `gorm:"default:0" json:"citation_count"`
	StartedAt      int64  `gorm:"index" json:"started_at"`
	FinishedAt     *int64 `json:"finished_at,omitempty"`
	ErrorMessage   string `gorm:"type:text" json:"error_message,omitempty"`
}

// SEOCitationEvidence AI 引用中提取出的 URL 证据
type SEOCitationEvidence struct {
	Base
	RunID       uint   `gorm:"index;not null" json:"run_id"`
	SourceURL   string `gorm:"size:512;index:,length:191" json:"source_url"`
	SourceTitle string `gorm:"size:512" json:"source_title"`
}

// SEOProviderConfig ChatGPT/DeepSeek 平台 API 配置（API key AES 密文）
type SEOProviderConfig struct {
	Base
	Provider         string `gorm:"size:16;uniqueIndex;not null" json:"provider"` // chatgpt/deepseek
	APIKeyEnc        string `gorm:"type:text" json:"-"`                           // AES 密文
	APIKeyConfigured bool   `gorm:"-" json:"api_key_configured"`
	BaseURL          string `gorm:"size:255" json:"base_url"`
	Model            string `gorm:"size:64" json:"model"`
	WireAPI          string `gorm:"size:16;default:responses" json:"wire_api"` // responses / chat / chat_input
}

// SEOPageMeta 页面级 SEO 元数据（per-path title/desc/hreflang/JSON-LD）
type SEOPageMeta struct {
	Base
	Path           string `gorm:"size:255;uniqueIndex:,length:191;not null" json:"path"`
	Title          string `gorm:"size:255" json:"title"`
	Description    string `gorm:"type:text" json:"description"`
	Canonical      string `gorm:"size:255" json:"canonical"`
	OgImage        string `gorm:"size:255" json:"og_image"`
	HreflangJSON   string `gorm:"type:JSON;column:hreflang" json:"hreflang"`               // {lang: url}
	StructuredJSON string `gorm:"type:JSON;column:structured_data" json:"structured_data"` // JSON-LD 数组
	Robots         string `gorm:"size:64;default:index,follow" json:"robots"`
}
