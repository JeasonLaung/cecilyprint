package handlers

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"golang.org/x/net/html"
)

const auditBodyLimit = 2 << 20

type siteAuditCheck struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Passed   bool   `json:"passed"`
	Detail   string `json:"detail"`
	Category string `json:"category"`
}

type siteAuditResult struct {
	SiteURL string           `json:"site_url"`
	Checks  []siteAuditCheck `json:"checks"`
}

type pageSignals struct {
	Canonical     string
	HreflangCount int
	HasXDefault   bool
	JSONLDCount   int
	HeadingCount  int
	TextLength    int
}

type sitemapDocument struct {
	URLs     []sitemapLocation `xml:"url"`
	Sitemaps []sitemapLocation `xml:"sitemap"`
}

type sitemapLocation struct {
	Loc     string `xml:"loc"`
	Lastmod string `xml:"lastmod"`
}

type sitemapPage struct {
	URL     string `json:"url"`
	Path    string `json:"path"`
	Sitemap string `json:"sitemap"`
	Lastmod string `json:"lastmod,omitempty"`
}

// SiteAudit 直接检查正式站点输出，避免用后台元数据表或爬虫日志代替页面技术检查。
func (h *SEOHandler) SiteAudit(c *gin.Context) {
	var setting models.SEOSetting
	if err := h.DB.Where("`key` = ?", "seo.site_url").First(&setting).Error; err != nil {
		OK(c, unavailableSiteAudit("", "尚未配置站点地址"))
		return
	}
	siteURL := publicSiteURL(setting.Value)
	if siteURL == "" {
		OK(c, unavailableSiteAudit(setting.Value, "站点地址无效"))
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	OK(c, auditPublicSite(ctx, &http.Client{Timeout: 8 * time.Second}, siteURL))
}

// SitemapPages returns final page URLs from the public sitemap. Child sitemap
// files are read once when sitemap.xml is an index, but are never returned as pages.
func (h *SEOHandler) SitemapPages(c *gin.Context) {
	var setting models.SEOSetting
	if err := h.DB.Where("`key` = ?", "seo.site_url").First(&setting).Error; err != nil {
		BadRequest(c, "尚未配置站点地址")
		return
	}
	siteURL := publicSiteURL(setting.Value)
	if siteURL == "" {
		BadRequest(c, "站点地址无效")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	pages, err := loadSitemapPages(ctx, &http.Client{Timeout: 10 * time.Second}, siteURL)
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"list": pages})
}

func loadSitemapPages(ctx context.Context, client *http.Client, siteURL string) ([]sitemapPage, error) {
	rootBody, status, err := fetchAuditURL(ctx, client, siteURL+"/sitemap.xml")
	if err != nil {
		return nil, fmt.Errorf("读取 sitemap.xml：%w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("读取 sitemap.xml：HTTP %d", status)
	}
	rootPages, childMaps, err := parseSitemapDocumentWithMetadata(rootBody)
	if err != nil {
		return nil, fmt.Errorf("解析 sitemap.xml：%w", err)
	}
	locations := append([]sitemapLocation(nil), rootPages...)
	sources := make(map[string]string, len(rootPages))
	for _, location := range rootPages {
		sources[strings.TrimSpace(location.Loc)] = "sitemap.xml"
	}
	base, _ := url.Parse(siteURL)
	for index, child := range childMaps {
		if index >= 20 {
			break
		}
		parsed, parseErr := url.Parse(strings.TrimSpace(child.Loc))
		if parseErr != nil || parsed.Scheme != base.Scheme || !strings.EqualFold(parsed.Host, base.Host) {
			continue
		}
		body, childStatus, fetchErr := fetchAuditURL(ctx, client, parsed.String())
		if fetchErr != nil || childStatus != http.StatusOK {
			continue
		}
		pages, _, parseErr := parseSitemapDocumentWithMetadata(body)
		if parseErr == nil {
			locations = append(locations, pages...)
			source := strings.Trim(parsed.Path, "/")
			if parts := strings.Split(source, "/"); len(parts) > 0 {
				source = parts[len(parts)-1]
			}
			for _, location := range pages {
				sources[strings.TrimSpace(location.Loc)] = source
			}
		}
	}

	seen := make(map[string]struct{}, len(locations))
	pages := make([]sitemapPage, 0, len(locations))
	for _, location := range locations {
		parsed, parseErr := url.Parse(strings.TrimSpace(location.Loc))
		if parseErr != nil || parsed.Scheme != base.Scheme || !strings.EqualFold(parsed.Host, base.Host) {
			continue
		}
		path := parsed.Path
		if path == "" {
			path = "/"
		}
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		parsed.RawQuery, parsed.Fragment = "", ""
		pages = append(pages, sitemapPage{URL: parsed.String(), Path: path, Sitemap: sources[strings.TrimSpace(location.Loc)], Lastmod: strings.TrimSpace(location.Lastmod)})
		if len(pages) >= 10000 {
			break
		}
	}
	return pages, nil
}

func parseSitemapDocument(document string) (pages, childMaps []string, err error) {
	pageEntries, childEntries, err := parseSitemapDocumentWithMetadata(document)
	if err != nil {
		return nil, nil, err
	}
	for _, item := range pageEntries {
		pages = append(pages, strings.TrimSpace(item.Loc))
	}
	for _, item := range childEntries {
		childMaps = append(childMaps, strings.TrimSpace(item.Loc))
	}
	return pages, childMaps, nil
}

func parseSitemapDocumentWithMetadata(document string) (pages, childMaps []sitemapLocation, err error) {
	var sitemap sitemapDocument
	if err := xml.Unmarshal([]byte(document), &sitemap); err != nil {
		return nil, nil, err
	}
	for _, item := range sitemap.URLs {
		if location := strings.TrimSpace(item.Loc); location != "" {
			item.Loc = location
			pages = append(pages, item)
		}
	}
	for _, item := range sitemap.Sitemaps {
		if location := strings.TrimSpace(item.Loc); location != "" {
			item.Loc = location
			childMaps = append(childMaps, item)
		}
	}
	return pages, childMaps, nil
}

func unavailableSiteAudit(siteURL, detail string) siteAuditResult {
	titles := []struct{ key, title, category string }{
		{"robots", "robots.txt", "SEO"},
		{"sitemap", "XML Sitemap", "SEO"},
		{"canonical_hreflang", "Canonical / hreflang", "SEO"},
		{"structured_data", "结构化数据", "SEO"},
		{"llms", "llms.txt", "SEO"},
		{"crawlable_content", "可抓取正文", "GEO"},
	}
	checks := make([]siteAuditCheck, 0, len(titles))
	for _, item := range titles {
		checks = append(checks, siteAuditCheck{Key: item.key, Title: item.title, Detail: detail, Category: item.category})
	}
	return siteAuditResult{SiteURL: siteURL, Checks: checks}
}

func auditPublicSite(ctx context.Context, client *http.Client, siteURL string) siteAuditResult {
	result := unavailableSiteAudit(siteURL, "检测失败")
	resources := []struct {
		index int
		path  string
		valid func(string) bool
		pass  string
	}{
		{0, "/robots.txt", func(body string) bool { return strings.Contains(strings.ToLower(body), "user-agent:") }, "文件可访问且包含 User-agent 规则"},
		{1, "/sitemap.xml", func(body string) bool {
			lower := strings.ToLower(body)
			return strings.Contains(lower, "<sitemapindex") || strings.Contains(lower, "<urlset")
		}, "Sitemap 可访问且 XML 结构有效"},
		{4, "/llms.txt", func(body string) bool { return strings.Contains(body, "# ") }, "文件可访问且包含站点说明"},
	}
	for _, resource := range resources {
		body, status, err := fetchAuditURL(ctx, client, siteURL+resource.path)
		switch {
		case err != nil:
			result.Checks[resource.index].Detail = fmt.Sprintf("请求失败：%v", err)
		case status != http.StatusOK:
			result.Checks[resource.index].Detail = fmt.Sprintf("返回 HTTP %d", status)
		case !resource.valid(body):
			result.Checks[resource.index].Detail = "文件内容格式不符合预期"
		default:
			result.Checks[resource.index].Passed = true
			result.Checks[resource.index].Detail = resource.pass
		}
	}

	pageURL := siteURL + "/en/"
	body, status, err := fetchAuditURL(ctx, client, pageURL)
	if err != nil {
		detail := fmt.Sprintf("英语首页请求失败：%v", err)
		result.Checks[2].Detail, result.Checks[3].Detail, result.Checks[5].Detail = detail, detail, detail
		return result
	}
	if status != http.StatusOK {
		detail := fmt.Sprintf("英语首页返回 HTTP %d", status)
		result.Checks[2].Detail, result.Checks[3].Detail, result.Checks[5].Detail = detail, detail, detail
		return result
	}

	signals := inspectPageSignals(body)
	canonicalOK := normalizeAuditURL(signals.Canonical) == normalizeAuditURL(pageURL)
	hreflangOK := signals.HreflangCount > 0 && signals.HasXDefault
	result.Checks[2].Passed = canonicalOK && hreflangOK
	result.Checks[2].Detail = fmt.Sprintf("英语首页 canonical %s；%d 个 hreflang%s", passLabel(canonicalOK), signals.HreflangCount, passSuffix(signals.HasXDefault, "；含 x-default", "；缺少 x-default"))

	result.Checks[3].Passed = signals.JSONLDCount > 0
	result.Checks[3].Detail = fmt.Sprintf("英语首页检测到 %d 组有效 JSON-LD", signals.JSONLDCount)

	result.Checks[5].Passed = signals.HeadingCount > 0 && signals.TextLength >= 200
	result.Checks[5].Detail = fmt.Sprintf("英语首页正文约 %d 字符，H1 %d 个", signals.TextLength, signals.HeadingCount)
	return result
}

func fetchAuditURL(ctx context.Context, client *http.Client, rawURL string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("User-Agent", "Starpleats-Site-Audit/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, auditBodyLimit+1))
	if err != nil {
		return "", resp.StatusCode, err
	}
	if len(body) > auditBodyLimit {
		return "", resp.StatusCode, fmt.Errorf("响应内容超过 2 MB")
	}
	return string(body), resp.StatusCode, nil
}

func inspectPageSignals(document string) pageSignals {
	tokenizer := html.NewTokenizer(strings.NewReader(document))
	signals := pageSignals{}
	skipDepth := 0
	inBody := false
	for {
		tokenType := tokenizer.Next()
		if tokenType == html.ErrorToken {
			return signals
		}
		token := tokenizer.Token()
		switch tokenType {
		case html.StartTagToken:
			tag := strings.ToLower(token.Data)
			if tag == "body" {
				inBody = true
			}
			if tag == "script" {
				if strings.EqualFold(attribute(token, "type"), "application/ld+json") {
					if tokenizer.Next() == html.TextToken {
						var value any
						if json.Unmarshal([]byte(strings.TrimSpace(tokenizer.Token().Data)), &value) == nil {
							signals.JSONLDCount++
						}
					}
					continue
				}
				skipDepth++
			} else if tag == "style" || tag == "noscript" || tag == "template" || tag == "svg" {
				skipDepth++
			}
			if tag == "h1" {
				signals.HeadingCount++
			}
			if tag == "link" {
				rel := strings.Fields(strings.ToLower(attribute(token, "rel")))
				if auditContainsString(rel, "canonical") {
					signals.Canonical = attribute(token, "href")
				}
				if auditContainsString(rel, "alternate") && attribute(token, "hreflang") != "" {
					signals.HreflangCount++
					if strings.EqualFold(attribute(token, "hreflang"), "x-default") {
						signals.HasXDefault = true
					}
				}
			}
		case html.EndTagToken:
			tag := strings.ToLower(token.Data)
			if tag == "body" {
				inBody = false
			}
			if skipDepth > 0 && (tag == "script" || tag == "style" || tag == "noscript" || tag == "template" || tag == "svg") {
				skipDepth--
			}
		case html.TextToken:
			if inBody && skipDepth == 0 {
				signals.TextLength += len([]rune(strings.TrimSpace(token.Data)))
			}
		}
	}
}

func attribute(token html.Token, name string) string {
	for _, attr := range token.Attr {
		if strings.EqualFold(attr.Key, name) {
			return strings.TrimSpace(attr.Val)
		}
	}
	return ""
}

func auditContainsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func normalizeAuditURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return ""
	}
	parsed.RawQuery, parsed.Fragment = "", ""
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return strings.TrimRight(parsed.String(), "/")
}

func passLabel(passed bool) string {
	if passed {
		return "正确"
	}
	return "不匹配"
}

func passSuffix(passed bool, yes, no string) string {
	if passed {
		return yes
	}
	return no
}
