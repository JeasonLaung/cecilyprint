package seomonitor

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jeason/starpleats/internal/geoip"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var nginxCombinedPattern = regexp.MustCompile(`^(\S+) \S+ \S+ \[([^\]]+)\] "(\S+) ([^ ]+) [^"]*" (\d{3}) \S+ "([^"]*)" "([^"]*)"`)

var knownCrawlerAgents = []struct {
	needle string
	name   string
}{
	{"oai-searchbot", "OAI-SearchBot"},
	{"chatgpt-user", "ChatGPT-User"},
	{"gptbot", "GPTBot"},
	{"claude-user", "Claude-User"},
	{"claudebot", "ClaudeBot"},
	{"anthropic-ai", "anthropic-ai"},
	{"perplexity-user", "Perplexity-User"},
	{"perplexitybot", "PerplexityBot"},
	{"google-extended", "Google-Extended"},
	{"googleother", "GoogleOther"},
	{"bytespider", "Bytespider"},
	{"ccbot", "CCBot"},
	{"cohere-ai", "cohere-ai"},
	{"applebot-extended", "Applebot-Extended"},
	{"meta-externalagent", "Meta-ExternalAgent"},
	{"amazonbot", "Amazonbot"},
	{"youbot", "YouBot"},
	{"diffbot", "Diffbot"},
	{"bingbot", "Bingbot"},
	{"googlebot", "Googlebot"},
}

type CrawlerScanSummary struct {
	Sources   int `json:"sources"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

func (s *Service) ProcessCrawlerSources(ctx context.Context) error {
	_, err := s.processCrawlerSources(ctx, false)
	return err
}

// ScanCrawlerSourcesNow runs an immediate incremental scan without waiting for
// each source's configured polling interval.
func (s *Service) ScanCrawlerSourcesNow(ctx context.Context) (CrawlerScanSummary, error) {
	return s.processCrawlerSources(ctx, true)
}

func (s *Service) processCrawlerSources(ctx context.Context, force bool) (CrawlerScanSummary, error) {
	s.crawlerScanMu.Lock()
	defer s.crawlerScanMu.Unlock()

	var summary CrawlerScanSummary
	var sources []models.SEOCrawlerSource
	if err := s.db.WithContext(ctx).Where("enabled = ?", true).Find(&sources).Error; err != nil {
		return summary, err
	}
	summary.Sources = len(sources)
	now := time.Now()
	for i := range sources {
		// Push sources are updated by the ingestion endpoint, never by file scans.
		if sources[i].SourceType == "cloudflare_queue" {
			summary.Sources--
			continue
		}
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		source := &sources[i]
		interval := time.Duration(max(source.IntervalMinutes, 1)) * time.Minute
		s.mu.Lock()
		lastPoll := s.lastCrawlerPoll[source.ID]
		if !force && !lastPoll.IsZero() && now.Sub(lastPoll) < interval {
			s.mu.Unlock()
			continue
		}
		s.lastCrawlerPoll[source.ID] = now
		s.mu.Unlock()

		if err := s.processCrawlerSource(ctx, source); err != nil {
			s.db.WithContext(ctx).Model(source).Update("last_error", err.Error())
			summary.Failed++
			continue
		}
		summary.Succeeded++
	}
	// Enrich a bounded number of distinct IPs per cycle so a historical backfill
	// never delays log ingestion behind thousands of external geo lookups.
	s.enrichPendingTrafficLocations(ctx, 25)
	return summary, nil
}

func (s *Service) processCrawlerSource(ctx context.Context, source *models.SEOCrawlerSource) error {
	if source.SourceType != "nginx_file" {
		return fmt.Errorf("unsupported crawler source type %q", source.SourceType)
	}
	path := strings.TrimSpace(source.FilePath)
	if path == "" {
		return fmt.Errorf("log file path is required")
	}
	result, err := scanNginxLogIncremental(path, source)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var insertedTraffic int64
		for start := 0; start < len(result.CrawlerVisits); start += 500 {
			end := min(start+500, len(result.CrawlerVisits))
			if err := tx.Create(result.CrawlerVisits[start:end]).Error; err != nil {
				return err
			}
		}
		for start := 0; start < len(result.TrafficVisits); start += 500 {
			end := min(start+500, len(result.TrafficVisits))
			created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(result.TrafficVisits[start:end])
			if created.Error != nil {
				return created.Error
			}
			insertedTraffic += created.RowsAffected
		}
		return tx.Model(source).Updates(map[string]interface{}{
			"read_lines":            result.ReadLines,
			"traffic_read_lines":    result.ReadLines,
			"read_offset":           result.ReadOffset,
			"file_fingerprint":      result.FileFingerprint,
			"matched_lines":         gorm.Expr("matched_lines + ?", len(result.CrawlerVisits)),
			"traffic_matched_lines": gorm.Expr("traffic_matched_lines + ?", insertedTraffic),
			"last_scanned_at":       time.Now().Unix(),
			"last_error":            "",
		}).Error
	})
}

type nginxScanResult struct {
	ReadLines       int
	ReadOffset      int64
	FileFingerprint string
	CrawlerVisits   []models.SEOCrawlerVisit
	TrafficVisits   []models.TrafficAcquisitionVisit
}

func scanNginxLogIncremental(path string, source *models.SEOCrawlerSource) (nginxScanResult, error) {
	file, err := os.Open(path)
	if err != nil {
		return nginxScanResult{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nginxScanResult{}, err
	}
	fingerprint, err := nginxLogFingerprint(file)
	if err != nil {
		return nginxScanResult{}, err
	}

	startLine, offset := source.ReadLines, source.ReadOffset
	crawlerSkip, trafficSkip := startLine, startLine
	rotated := (source.FileFingerprint != "" && fingerprint != source.FileFingerprint) || offset > info.Size()
	if rotated {
		startLine, offset, crawlerSkip, trafficSkip = 0, 0, 0, 0
	} else if offset == 0 {
		// One-time migration from independent line cursors: start at the older
		// cursor and let each consumer catch up without duplicating the other.
		startLine = min(source.ReadLines, source.TrafficReadLines)
		crawlerSkip, trafficSkip = source.ReadLines, source.TrafficReadLines
		offset, err = nginxOffsetAfterLines(file, startLine)
		if err != nil {
			return nginxScanResult{}, err
		}
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nginxScanResult{}, err
	}

	result := nginxScanResult{ReadLines: startLine, ReadOffset: offset, FileFingerprint: fingerprint}
	reader := bufio.NewReaderSize(file, 64*1024)
	for {
		line, readErr := reader.ReadString('\n')
		if readErr == io.EOF {
			// Leave an incomplete trailing line for the next scan.
			break
		}
		if readErr != nil {
			return nginxScanResult{}, readErr
		}
		result.ReadOffset += int64(len(line))
		result.ReadLines++
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if source.CollectAICrawlers && result.ReadLines > crawlerSkip {
			if visit, ok := parseNginxCrawlerLine(line, source.ID); ok {
				result.CrawlerVisits = append(result.CrawlerVisits, visit)
			}
		}
		if source.CollectTraffic && result.ReadLines > trafficSkip {
			if visit, ok := parseNginxTrafficLine(line, source.ID); ok {
				result.TrafficVisits = append(result.TrafficVisits, visit)
			}
		}
	}
	return result, nil
}

func nginxLogFingerprint(file *os.File) (string, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	line, err := bufio.NewReaderSize(file, 64*1024).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	digest := sha256.Sum256([]byte(line))
	return hex.EncodeToString(digest[:]), nil
}

func nginxOffsetAfterLines(file *os.File, lines int) (int64, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	reader := bufio.NewReaderSize(file, 64*1024)
	var offset int64
	for index := 0; index < lines; index++ {
		line, err := reader.ReadString('\n')
		offset += int64(len(line))
		if err == io.EOF {
			return offset, nil
		}
		if err != nil {
			return 0, err
		}
	}
	return offset, nil
}

// AccessEvent is the common input for Nginx and authenticated edge logs.
// Query strings should contain attribution parameters only for edge events.
type AccessEvent struct {
	EventID    string `json:"event_id"`
	Host       string `json:"host"`
	Path       string `json:"path"`
	Method     string `json:"method"`
	Status     int    `json:"status"`
	UserAgent  string `json:"user_agent"`
	Referrer   string `json:"referrer"`
	ClientIP   string `json:"client_ip"`
	OccurredAt int64  `json:"occurred_at"`
}

func parseNginxEvent(line string) (AccessEvent, bool) {
	parts := nginxCombinedPattern.FindStringSubmatch(line)
	if len(parts) != 8 {
		return AccessEvent{}, false
	}
	occurredAt, err := time.Parse("02/Jan/2006:15:04:05 -0700", parts[2])
	if err != nil {
		return AccessEvent{}, false
	}
	status, err := strconv.Atoi(parts[5])
	if err != nil {
		return AccessEvent{}, false
	}
	requestPath := parts[4]
	if parsed, err := url.Parse(requestPath); err == nil && parsed.IsAbs() {
		requestPath = parsed.RequestURI()
	}
	return AccessEvent{Path: requestPath, Method: parts[3], Status: status, UserAgent: parts[7], Referrer: parts[6], ClientIP: parts[1], OccurredAt: occurredAt.Unix()}, true
}

func parseNginxCrawlerLine(line string, sourceID uint) (models.SEOCrawlerVisit, bool) {
	event, ok := parseNginxEvent(line)
	if !ok {
		return models.SEOCrawlerVisit{}, false
	}
	return event.crawlerVisit(sourceID)
}

func (event AccessEvent) crawlerVisit(sourceID uint) (models.SEOCrawlerVisit, bool) {
	crawlerName := identifyCrawler(event.UserAgent)
	if crawlerName == "" {
		return models.SEOCrawlerVisit{}, false
	}
	digest := sha256.Sum256([]byte(event.ClientIP))
	return models.SEOCrawlerVisit{SourceID: sourceID, CrawlerName: crawlerName, RequestPath: event.Path, StatusCode: event.Status, ClientIPHash: hex.EncodeToString(digest[:]), OccurredAt: event.OccurredAt}, true
}

func parseNginxTrafficLine(line string, sourceID uint) (models.TrafficAcquisitionVisit, bool) {
	event, ok := parseNginxEvent(line)
	if !ok {
		return models.TrafficAcquisitionVisit{}, false
	}
	digest := sha256.Sum256([]byte(strconv.FormatUint(uint64(sourceID), 10) + "\n" + line))
	return event.trafficVisit(sourceID, hex.EncodeToString(digest[:]))
}

func (event AccessEvent) trafficVisit(sourceID uint, eventHash string) (models.TrafficAcquisitionVisit, bool) {
	if identifyCrawler(event.UserAgent) != "" {
		return models.TrafficAcquisitionVisit{}, false
	}
	method := strings.ToUpper(event.Method)
	if method != "GET" && method != "HEAD" {
		return models.TrafficAcquisitionVisit{}, false
	}
	if event.Status < 200 || event.Status >= 400 {
		return models.TrafficAcquisitionVisit{}, false
	}
	requestURL, err := url.ParseRequestURI(event.Path)
	if err != nil || !isPagePath(requestURL.Path) {
		return models.TrafficAcquisitionVisit{}, false
	}
	platform, source, medium, clickIDType, matchedBy, referrerHost := classifyTraffic(requestURL.Query(), event.Referrer)
	if source == "" {
		return models.TrafficAcquisitionVisit{}, false
	}
	return models.TrafficAcquisitionVisit{
		LogSourceID: sourceID, Platform: platform, Source: source, Medium: medium,
		Campaign:    cleanTrafficValue(requestURL.Query().Get("utm_campaign"), 255),
		ClickIDType: clickIDType, MatchedBy: matchedBy, LandingPath: requestURL.Path,
		ReferrerHost: referrerHost, StatusCode: event.Status, ClientIP: event.ClientIP,
		EventHash: eventHash, OccurredAt: event.OccurredAt,
	}, true
}

func classifyTraffic(query url.Values, rawReferrer string) (platform, source, medium, clickIDType, matchedBy, referrerHost string) {
	utmSource := normalizeTrafficSource(query.Get("utm_source"))
	utmMedium := cleanTrafficValue(query.Get("utm_medium"), 64)
	referrerHost = trafficReferrerHost(rawReferrer)

	clickRules := []struct{ key, platform, source, medium string }{
		{"fbclid", "meta_ads", "meta", "paid_social"},
		{"ttclid", "tiktok_ads", "tiktok", "paid_social"},
		{"gclid", "google_ads", "google", "paid"},
		{"wbraid", "google_ads", "google", "paid"},
		{"gbraid", "google_ads", "google", "paid"},
		{"msclkid", "microsoft_ads", "bing", "paid_search"},
		{"li_fat_id", "linkedin_ads", "linkedin", "paid_social"},
	}
	for _, rule := range clickRules {
		if strings.TrimSpace(query.Get(rule.key)) == "" {
			continue
		}
		platform, source, medium, clickIDType, matchedBy = rule.platform, rule.source, rule.medium, rule.key, "click_id"
		if compatibleTrafficSource(platform, utmSource) {
			source, matchedBy = utmSource, "click_id+utm"
		}
		if utmMedium != "" {
			medium = utmMedium
		}
		return
	}
	if utmSource != "" {
		platform, source, medium, matchedBy = trafficPlatform(utmSource), utmSource, utmMedium, "utm"
		if medium == "" {
			medium = defaultTrafficMedium(source)
		}
		return
	}
	if referrerHost != "" && !isInternalTrafficHost(referrerHost) {
		source = sourceFromTrafficHost(referrerHost)
		platform, medium, matchedBy = trafficPlatform(source), defaultTrafficMedium(source), "referer"
	}
	return
}

func compatibleTrafficSource(platform, source string) bool {
	switch platform {
	case "meta_ads":
		return source == "facebook" || source == "instagram" || source == "meta"
	case "google_ads":
		return source == "google" || source == "youtube"
	case "tiktok_ads":
		return source == "tiktok"
	case "microsoft_ads":
		return source == "bing" || source == "microsoft"
	case "linkedin_ads":
		return source == "linkedin"
	}
	return false
}

func trafficPlatform(source string) string {
	switch source {
	case "chatgpt", "perplexity", "claude", "gemini", "copilot":
		return "ai_referral"
	case "facebook", "instagram", "meta":
		return "meta"
	case "youtube", "google":
		return "google"
	case "tiktok":
		return "tiktok"
	case "linkedin":
		return "linkedin"
	case "bing", "microsoft":
		return "microsoft"
	default:
		return "referral"
	}
}

func defaultTrafficMedium(source string) string {
	switch trafficPlatform(source) {
	case "ai_referral":
		return "ai_referral"
	case "meta", "tiktok", "linkedin":
		return "social"
	case "google", "microsoft":
		return "referral"
	default:
		return "referral"
	}
}

func normalizeTrafficSource(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if parsed, err := url.Parse(value); err == nil && parsed.Hostname() != "" {
		value = parsed.Hostname()
	}
	value = strings.TrimPrefix(value, "www.")
	aliases := map[string]string{
		"chatgpt.com": "chatgpt", "openai": "chatgpt", "openai.com": "chatgpt",
		"facebook.com": "facebook", "fb": "facebook", "instagram.com": "instagram",
		"youtube.com": "youtube", "youtu.be": "youtube", "tiktok.com": "tiktok",
		"linkedin.com": "linkedin", "google.com": "google", "bing.com": "bing",
	}
	if alias := aliases[value]; alias != "" {
		return alias
	}
	return cleanTrafficValue(value, 128)
}

func trafficReferrerHost(raw string) string {
	if raw == "" || raw == "-" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(parsed.Hostname(), "www."))
}

func sourceFromTrafficHost(host string) string {
	suffixes := []struct{ suffix, source string }{
		{"chatgpt.com", "chatgpt"}, {"openai.com", "chatgpt"},
		{"facebook.com", "facebook"}, {"instagram.com", "instagram"},
		{"youtube.com", "youtube"}, {"youtu.be", "youtube"}, {"tiktok.com", "tiktok"},
		{"linkedin.com", "linkedin"}, {"google.com", "google"}, {"bing.com", "bing"},
		{"perplexity.ai", "perplexity"}, {"claude.ai", "claude"},
	}
	for _, item := range suffixes {
		if host == item.suffix || strings.HasSuffix(host, "."+item.suffix) {
			return item.source
		}
	}
	return cleanTrafficValue(host, 128)
}

func isInternalTrafficHost(host string) bool {
	return host == "eurorefurb.com" || strings.HasSuffix(host, ".eurorefurb.com") || host == "localhost"
}

func isPagePath(requestPath string) bool {
	lower := strings.ToLower(requestPath)
	if strings.HasPrefix(lower, "/api/") || strings.HasPrefix(lower, "/admin/") || strings.HasPrefix(lower, "/_astro/") {
		return false
	}
	switch path.Ext(lower) {
	case ".css", ".js", ".mjs", ".map", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico", ".woff", ".woff2", ".ttf", ".pdf", ".xml", ".txt", ".json", ".mp4", ".webm":
		return false
	}
	return true
}

func cleanTrafficValue(value string, max int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > max {
		value = string(runes[:max])
	}
	return value
}

func (s *Service) enrichPendingTrafficLocations(ctx context.Context, limit int) {
	var pending []struct{ ClientIP string }
	if err := s.db.WithContext(ctx).Model(&models.TrafficAcquisitionVisit{}).
		Select("client_ip").Where("location = '' AND client_ip <> ''").
		Group("client_ip").Limit(limit).Scan(&pending).Error; err != nil {
		return
	}
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, 5)
	for _, row := range pending {
		ip := row.ClientIP
		wg.Add(1)
		go func() {
			defer wg.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()
			s.mu.Lock()
			location := s.geoCache[ip]
			s.mu.Unlock()
			if location == "" {
				resolved, ok := geoip.Lookup(ctx, s.geoClient, s.geoEndpoint, ip)
				if !ok {
					return
				}
				location = geoip.LabelZH(resolved)
				s.mu.Lock()
				s.geoCache[ip] = location
				s.mu.Unlock()
			}
			if location != "" {
				_ = s.db.WithContext(ctx).Model(&models.TrafficAcquisitionVisit{}).
					Where("client_ip = ? AND location = ''", ip).Update("location", location).Error
			}
		}()
	}
	wg.Wait()
}

func identifyCrawler(userAgent string) string {
	lower := strings.ToLower(userAgent)
	for _, crawler := range knownCrawlerAgents {
		if strings.Contains(lower, crawler.needle) {
			return crawler.name
		}
	}
	return ""
}
