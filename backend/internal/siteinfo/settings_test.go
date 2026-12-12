package siteinfo

import (
	"strings"
	"testing"
)

func TestHomepageMetricsValidation(t *testing.T) {
	valid := func() []HomepageMetric {
		return []HomepageMetric{{Icon: "output", Translations: []MetricTranslation{{Locale: "en", Value: " 1,000,000+ ", Label: " Annual Output "}, {Locale: "es", Value: "1.000.000+", Label: "Producción anual"}}}}
	}
	rows := valid()
	if err := normalizeMetrics(rows); err != nil {
		t.Fatal(err)
	}
	if rows[0].Translations[0].Value != "1,000,000+" || rows[0].Translations[0].Label != "Annual Output" {
		t.Fatal("values were not trimmed")
	}
	tests := []struct {
		name string
		edit func([]HomepageMetric) []HomepageMetric
	}{
		{"regional locale", func(rows []HomepageMetric) []HomepageMetric { rows[0].Translations[1].Locale = "es-ES"; return rows }},
		{"unknown locale", func(rows []HomepageMetric) []HomepageMetric { rows[0].Translations[1].Locale = "zz"; return rows }},
		{"duplicate locale", func(rows []HomepageMetric) []HomepageMetric { rows[0].Translations[1].Locale = "en"; return rows }},
		{"missing English", func(rows []HomepageMetric) []HomepageMetric {
			rows[0].Translations = rows[0].Translations[1:]
			return rows
		}},
		{"partial translation", func(rows []HomepageMetric) []HomepageMetric { rows[0].Translations[1].Value = ""; return rows }},
		{"empty English", func(rows []HomepageMetric) []HomepageMetric {
			rows[0].Translations[0].Value = ""
			rows[0].Translations[0].Label = ""
			return rows
		}},
		{"long label", func(rows []HomepageMetric) []HomepageMetric {
			rows[0].Translations[0].Label = strings.Repeat("界", 121)
			return rows
		}},
		{"unknown icon", func(rows []HomepageMetric) []HomepageMetric { rows[0].Icon = "invalid"; return rows }},
		{"too many", func(rows []HomepageMetric) []HomepageMetric {
			return append(rows, rows[0], rows[0], rows[0], rows[0], rows[0], rows[0])
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := normalizeMetrics(test.edit(valid())); err == nil {
				t.Fatal("invalid metrics accepted")
			}
		})
	}
	rows = valid()
	rows[0].Translations[1].Value = ""
	rows[0].Translations[1].Label = ""
	if err := normalizeMetrics(rows); err != nil {
		t.Fatalf("empty optional translation: %v", err)
	}
	if err := normalizeMetrics([]HomepageMetric{}); err != nil {
		t.Fatalf("hidden section: %v", err)
	}
}

func TestGalleryKeepsYouTubeLinks(t *testing.T) {
	links := []string{
		"https://www.youtube.com/watch?v=XHyErYyRA9A",
		"https://youtu.be/XHyErYyRA9A?t=30",
		"https://www.youtube.com/shorts/XHyErYyRA9A",
		"https://www.youtube-nocookie.com/embed/XHyErYyRA9A",
	}
	for _, link := range links {
		t.Run(link, func(t *testing.T) {
			input := Settings{GalleryVideos: []GalleryVideo{{URL: link}}}
			if err := normalizeGallery(&input); err != nil {
				t.Fatal(err)
			}
			if input.GalleryVideos[0].URL != link {
				t.Fatalf("video URL changed: got %q, want %q", input.GalleryVideos[0].URL, link)
			}
		})
	}
}

func TestGalleryAcceptsIframeSourceAndRejectsUnsafeScheme(t *testing.T) {
	got, err := normalizeMediaURL(`<iframe src="https://www.youtube.com/embed/XHyErYyRA9A" allowfullscreen></iframe>`, true)
	if err != nil || got != "https://www.youtube.com/embed/XHyErYyRA9A" {
		t.Fatalf("iframe source: %q, %v", got, err)
	}
	if _, err := normalizeMediaURL(`<iframe src="javascript:alert(1)"></iframe>`, true); err == nil {
		t.Fatal("unsafe iframe source accepted")
	}
}
