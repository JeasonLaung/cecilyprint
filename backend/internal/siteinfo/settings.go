// Package siteinfo manages public website information stored in admin_settings.
package siteinfo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/jeason/starpleats/internal/models"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"gorm.io/gorm"
)

const (
	keySiteName             = "site.name"
	keyPublicURL            = "seo.site_url"
	keyWholesaleMOQ         = "site.wholesale_moq"
	keyCurrency             = "site.currency"
	keyGalleryImages        = "homepage.gallery.images"
	keyGalleryVideos        = "homepage.gallery.videos"
	keyGalleryImagesEnabled = "homepage.gallery.images_enabled"
	keyGalleryVideosEnabled = "homepage.gallery.videos_enabled"
	keySocialLinks          = "site.social_links"
	keyHomepageMetrics      = "homepage.metrics"
)

var ErrInvalidSettings = errors.New("invalid site settings")
var ErrPublicURLNotConfigured = errors.New("public site URL is not configured")

type Settings struct {
	SiteName             string           `json:"site_name"`
	PublicURL            string           `json:"public_url"`
	WholesaleMOQ         int              `json:"wholesale_moq"`
	Currency             string           `json:"currency"`
	GalleryImages        []GalleryImage   `json:"gallery_images"`
	GalleryVideos        []GalleryVideo   `json:"gallery_videos"`
	GalleryImagesEnabled bool             `json:"gallery_images_enabled"`
	GalleryVideosEnabled bool             `json:"gallery_videos_enabled"`
	SocialLinks          SocialLinks      `json:"social_links"`
	HomepageMetrics      []HomepageMetric `json:"homepage_metrics"`
}

type MetricTranslation struct {
	Locale string `json:"locale"`
	Value  string `json:"value"`
	Label  string `json:"label"`
}

type HomepageMetric struct {
	Icon         string              `json:"icon"`
	Translations []MetricTranslation `json:"translations"`
}

type SocialLinks struct {
	TikTok   string `json:"tiktok"`
	Facebook string `json:"facebook"`
	YouTube  string `json:"youtube"`
	LinkedIn string `json:"linkedin"`
}

type GalleryImage struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
}

type GalleryVideo struct {
	URL    string `json:"url"`
	Poster string `json:"poster"`
	Title  string `json:"title"`
}

var iframeSrcPattern = regexp.MustCompile(`(?i)<iframe[^>]+\bsrc\s*=\s*["']([^"']+)["']`)

type Store struct{ DB *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{DB: db} }

func (s *Store) Load(ctx context.Context) (Settings, error) {
	var rows []models.SEOSetting
	keys := []string{keySiteName, keyPublicURL, keyWholesaleMOQ, keyCurrency, keyGalleryImages, keyGalleryVideos, keyGalleryImagesEnabled, keyGalleryVideosEnabled, keySocialLinks, keyHomepageMetrics}
	if err := s.DB.WithContext(ctx).Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return Settings{}, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	settings := Settings{
		SiteName: values[keySiteName], PublicURL: values[keyPublicURL],
		WholesaleMOQ:  settingInt(values[keyWholesaleMOQ], 20),
		Currency:      settingCurrency(values[keyCurrency]),
		GalleryImages: []GalleryImage{}, GalleryVideos: []GalleryVideo{},
		GalleryImagesEnabled: values[keyGalleryImagesEnabled] == "true",
		GalleryVideosEnabled: values[keyGalleryVideosEnabled] == "true",
		HomepageMetrics:      []HomepageMetric{},
	}
	if raw, exists := values[keyHomepageMetrics]; exists {
		if err := json.Unmarshal([]byte(raw), &settings.HomepageMetrics); err != nil {
			return Settings{}, fmt.Errorf("decode homepage metrics: %w", err)
		}
	}
	if raw, exists := values[keySocialLinks]; exists {
		if err := json.Unmarshal([]byte(raw), &settings.SocialLinks); err != nil {
			return Settings{}, fmt.Errorf("decode social links: %w", err)
		}
	}
	if raw, exists := values[keyGalleryImages]; exists {
		if err := json.Unmarshal([]byte(raw), &settings.GalleryImages); err != nil {
			return Settings{}, fmt.Errorf("decode gallery images: %w", err)
		}
	}
	if raw, exists := values[keyGalleryVideos]; exists {
		if err := json.Unmarshal([]byte(raw), &settings.GalleryVideos); err != nil {
			return Settings{}, fmt.Errorf("decode gallery videos: %w", err)
		}
	}
	return settings, nil
}

func (s *Store) Save(ctx context.Context, input Settings) (Settings, error) {
	input.SiteName = strings.TrimSpace(input.SiteName)
	if input.WholesaleMOQ < 1 {
		return Settings{}, fmt.Errorf("%w: wholesale MOQ must be at least 1", ErrInvalidSettings)
	}
	input.Currency = strings.ToUpper(strings.TrimSpace(input.Currency))
	if input.Currency == "" {
		input.Currency = "USD"
	}
	if _, err := currency.ParseISO(input.Currency); err != nil {
		return Settings{}, fmt.Errorf("%w: invalid currency", ErrInvalidSettings)
	}
	current, err := s.Load(ctx)
	if err != nil {
		return Settings{}, err
	}
	if current.Currency != input.Currency {
		var priced int64
		if err := s.DB.WithContext(ctx).Table("catalog_products").Where("unit_price IS NOT NULL AND deleted_at IS NULL").Count(&priced).Error; err != nil {
			return Settings{}, err
		}
		if priced > 0 {
			return Settings{}, fmt.Errorf("%w: clear or reprice products before changing currency", ErrInvalidSettings)
		}
	}
	if err := normalizeGallery(&input); err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}
	if err := normalizeSocialLinks(&input.SocialLinks); err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}
	publicURL, err := normalizePublicURL(input.PublicURL)
	// Older clients omit this field; an explicit empty list hides the section.
	if input.HomepageMetrics == nil {
		input.HomepageMetrics = current.HomepageMetrics
	}
	if metricsErr := normalizeMetrics(input.HomepageMetrics); metricsErr != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalidSettings, metricsErr)
	}
	if err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrInvalidSettings, err)
	}
	input.PublicURL = publicURL
	if input.SiteName == "" {
		return Settings{}, fmt.Errorf("%w: website name is required", ErrInvalidSettings)
	}
	imagesJSON, _ := json.Marshal(input.GalleryImages)
	videosJSON, _ := json.Marshal(input.GalleryVideos)
	socialLinksJSON, _ := json.Marshal(input.SocialLinks)
	metricsJSON, _ := json.Marshal(input.HomepageMetrics)
	values := map[string]string{
		keySiteName: input.SiteName, keyPublicURL: input.PublicURL,
		keyWholesaleMOQ:  strconv.Itoa(input.WholesaleMOQ),
		keyCurrency:      input.Currency,
		keyGalleryImages: string(imagesJSON), keyGalleryVideos: string(videosJSON),
		keyGalleryImagesEnabled: strconv.FormatBool(input.GalleryImagesEnabled),
		keyGalleryVideosEnabled: strconv.FormatBool(input.GalleryVideosEnabled),
		keySocialLinks:          string(socialLinksJSON),
		keyHomepageMetrics:      string(metricsJSON),
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			if err := upsert(tx, key, value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Settings{}, err
	}
	return input, nil
}

func normalizeMetrics(metrics []HomepageMetric) error {
	if len(metrics) > 6 {
		return errors.New("homepage supports up to 6 metrics")
	}
	icons := map[string]bool{"experience": true, "moq": true, "brands": true, "staff": true, "machines": true, "output": true}
	for index := range metrics {
		metric := &metrics[index]
		if !icons[metric.Icon] {
			return fmt.Errorf("metric %d: invalid icon", index+1)
		}
		seen := map[string]bool{}
		for i := range metric.Translations {
			translation := &metric.Translations[i]
			translation.Locale = strings.TrimSpace(translation.Locale)
			base, err := language.ParseBase(translation.Locale)
			if err != nil || len(translation.Locale) != 2 || base.String() != translation.Locale {
				return fmt.Errorf("metric %d: locale must be an ISO 639-1 base language code", index+1)
			}
			if seen[translation.Locale] {
				return fmt.Errorf("metric %d: duplicate locale", index+1)
			}
			seen[translation.Locale] = true
			translation.Value = strings.TrimSpace(translation.Value)
			translation.Label = strings.TrimSpace(translation.Label)
			if len([]rune(translation.Value)) > 32 || len([]rune(translation.Label)) > 120 {
				return fmt.Errorf("metric %d: value or label too long", index+1)
			}
			if (translation.Value == "") != (translation.Label == "") || (translation.Locale == "en" && translation.Value == "") {
				return fmt.Errorf("metric %d: value and label are required together", index+1)
			}
		}
		if !seen["en"] {
			return fmt.Errorf("metric %d: English translation is required", index+1)
		}
	}
	return nil
}

func normalizeSocialLinks(links *SocialLinks) error {
	items := []*string{&links.TikTok, &links.Facebook, &links.YouTube, &links.LinkedIn}
	for _, item := range items {
		value := strings.TrimSpace(*item)
		if value == "" {
			*item = ""
			continue
		}
		parsed, err := url.Parse(value)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return errors.New("social links must be complete http or https addresses")
		}
		*item = strings.TrimRight(parsed.String(), "/")
	}
	return nil
}

func settingInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}

func settingCurrency(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if _, err := currency.ParseISO(value); err == nil {
		return value
	}
	return "USD"
}

func normalizeGallery(input *Settings) error {
	if len(input.GalleryImages) > 30 || len(input.GalleryVideos) > 30 {
		return errors.New("each gallery supports up to 30 items")
	}
	for index := range input.GalleryImages {
		item := &input.GalleryImages[index]
		item.URL = strings.TrimSpace(item.URL)
		item.Alt = strings.TrimSpace(item.Alt)
		if item.URL == "" {
			return fmt.Errorf("image %d URL is required", index+1)
		}
		var err error
		item.URL, err = normalizeMediaURL(item.URL, false)
		if err != nil {
			return fmt.Errorf("image %d: %v", index+1, err)
		}
		if len([]rune(item.Alt)) > 240 {
			return fmt.Errorf("image %d alt text is too long", index+1)
		}
	}
	for index := range input.GalleryVideos {
		item := &input.GalleryVideos[index]
		var err error
		item.URL, err = normalizeMediaURL(item.URL, true)
		if err != nil {
			return fmt.Errorf("video %d: %v", index+1, err)
		}
		item.Poster = strings.TrimSpace(item.Poster)
		if item.Poster != "" {
			item.Poster, err = normalizeMediaURL(item.Poster, false)
			if err != nil {
				return fmt.Errorf("video %d poster: %v", index+1, err)
			}
		}
		item.Title = strings.TrimSpace(item.Title)
		if len([]rune(item.Title)) > 200 {
			return fmt.Errorf("video %d title is too long", index+1)
		}
	}
	return nil
}

// normalizeMediaURL accepts managed/local media, remote URLs and pasted iframe HTML.
// Keep video page links intact; players derive iframe URLs when rendering.
func normalizeMediaURL(value string, allowIframe bool) (string, error) {
	value = strings.TrimSpace(value)
	if allowIframe && strings.Contains(strings.ToLower(value), "<iframe") {
		match := iframeSrcPattern.FindStringSubmatch(value)
		if len(match) != 2 {
			return "", errors.New("iframe code must contain a src attribute")
		}
		value = html.UnescapeString(match[1])
	}
	if value == "" {
		return "", errors.New("URL is required")
	}
	if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") {
		return value, nil
	}
	if normalized, matched, valid := normalizeLogicalMediaURL(value); matched {
		if !valid {
			return "", errors.New("logical file URL is invalid")
		}
		return normalized, nil
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("URL must be local://, oss://, cdn://, a local path, or a complete http/https address")
	}
	return parsed.String(), nil
}

// normalizeLogicalMediaURL validates persistent file references without
// resolving them to deployment-specific public URLs.
func normalizeLogicalMediaURL(value string) (normalized string, matched, valid bool) {
	lower := strings.ToLower(value)
	for _, scheme := range []string{"local://", "oss://", "cdn://"} {
		if !strings.HasPrefix(lower, scheme) {
			continue
		}
		reference := value[len(scheme):]
		if reference == "" || strings.HasPrefix(reference, "/") || strings.ContainsAny(reference, "?#\\\r\n\t") {
			return "", true, false
		}
		parts := strings.Split(reference, "/")
		if scheme == "oss://" && len(parts) < 2 {
			return "", true, false
		}
		for _, part := range parts {
			if part == "" || part == "." || part == ".." {
				return "", true, false
			}
		}
		return scheme + reference, true, true
	}
	return "", false, false
}

func PublicURL(ctx context.Context, db *gorm.DB) (string, error) {
	var row models.SEOSetting
	if err := db.WithContext(ctx).Where("`key` = ?", keyPublicURL).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrPublicURLNotConfigured
		}
		return "", err
	}
	value, err := normalizePublicURL(row.Value)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrPublicURLNotConfigured, err)
	}
	return value, nil
}

func normalizePublicURL(value string) (string, error) {
	value = strings.TrimRight(strings.TrimSpace(value), "/")
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("public URL must be a complete http or https address")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", errors.New("public URL must contain only scheme and domain")
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

func upsert(tx *gorm.DB, key, value string) error {
	var row models.SEOSetting
	result := tx.Unscoped().Where("`key` = ?", key).First(&row)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return tx.Create(&models.SEOSetting{Key: key, Value: value, Group: "site"}).Error
	}
	if result.Error != nil {
		return result.Error
	}
	return tx.Unscoped().Model(&row).Updates(map[string]interface{}{
		"value": value, "encrypted": "", "is_secret": false,
		"group_name": "site", "deleted_at": nil,
	}).Error
}
