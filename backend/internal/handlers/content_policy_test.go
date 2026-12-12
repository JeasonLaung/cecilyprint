package handlers

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/fileurl"
	"github.com/jeason/starpleats/internal/models"
)

func TestLegalContentSlugs(t *testing.T) {
	for _, slug := range []string{"privacy-policy", "refund-and-returns-policy", "terms-and-conditions", "copyright-notice", "terms-of-service"} {
		t.Run(slug, func(t *testing.T) {
			for _, locale := range []string{"en", "es"} {
				entry := models.ContentEntry{Type: "legal", Locale: locale, Slug: slug, Title: "Policy", Body: "<p>Policy content</p>", Status: "published"}
				if err := normalizeContent(&entry); err != nil {
					t.Fatalf("legal page %s/%s cannot be saved: %v", locale, slug, err)
				}
			}
		})
	}
	entry := models.ContentEntry{Type: "legal", Locale: "en", Slug: "unknown-policy", Title: "Unknown", Body: "<p>Content</p>"}
	if normalizeContent(&entry) == nil {
		t.Fatal("unrecognized legal route must be rejected")
	}
}

func TestPublicContentPolicyIframe(t *testing.T) {
	safe := publicContentPolicy.Sanitize(`<iframe src="https://www.youtube-nocookie.com/embed/example" title="Product video" width="640" height="360" style="width:640px;max-width:100%;height:auto;aspect-ratio:640/360" loading="lazy" allowfullscreen sandbox="allow-scripts allow-same-origin allow-presentation" onload="alert(1)" srcdoc="<script>alert(1)</script>"></iframe>`)
	if !strings.Contains(safe, `<iframe`) || !strings.Contains(safe, `src="https://www.youtube-nocookie.com/embed/example"`) || !strings.Contains(safe, `width="640"`) || !strings.Contains(safe, `height="360"`) || !strings.Contains(safe, `aspect-ratio: 640/360`) || !strings.Contains(safe, `sandbox="allow-scripts allow-same-origin allow-presentation"`) || strings.Contains(safe, "onload") || strings.Contains(safe, "srcdoc") {
		t.Fatalf("safe video iframe should survive without event handlers: %s", safe)
	}
	video := publicContentPolicy.Sanitize(`<video src="/static/files/catalog/demo.mp4" width="640" height="360" controls style="width:640px;max-width:100%;height:auto;aspect-ratio:640/360" onerror="alert(1)"></video>`)
	if !strings.Contains(video, `<video`) || !strings.Contains(video, `width="640"`) || !strings.Contains(video, `height="360"`) || !strings.Contains(video, `aspect-ratio: 640/360`) || strings.Contains(video, "onerror") {
		t.Fatalf("safe video dimensions should survive without event handlers: %s", video)
	}
	responsive := publicContentPolicy.Sanitize(`<iframe src="https://www.youtube-nocookie.com/embed/example" style="width:100%;max-width:100%;height:auto;aspect-ratio:100/177.78" sandbox="allow-scripts allow-same-origin allow-presentation"></iframe>`)
	if !strings.Contains(responsive, `width: 100%`) || !strings.Contains(responsive, `aspect-ratio: 100/177.78`) {
		t.Fatalf("percentage video dimensions should survive: %s", responsive)
	}
	fixed := publicContentPolicy.Sanitize(`<iframe src="https://www.youtube-nocookie.com/embed/example" width="640" height="360" style="width:640px;max-width:none;height:360px" sandbox="allow-scripts allow-same-origin allow-presentation"></iframe>`)
	if !strings.Contains(fixed, `max-width: none`) || !strings.Contains(fixed, `height: 360px`) {
		t.Fatalf("fixed pixel video dimensions should survive: %s", fixed)
	}
	for _, source := range []string{"javascript:alert(1)", "http://example.com/video", "//example.com/video"} {
		output := publicContentPolicy.Sanitize(`<iframe src="` + source + `"></iframe>`)
		if strings.Contains(output, `src=`) {
			t.Fatalf("unsafe iframe source should be removed: %s", output)
		}
	}
}

func TestLogicalImageURLsSurviveSaveAndResolveBeforePublicSanitization(t *testing.T) {
	entry := models.ContentEntry{Type: "blog", Locale: "en", Slug: "pleated-fabric", Title: "Pleated fabric", Body: `<p><img src="oss://catalog/SIZE(F).png"><img src="cdn://fabric/photo.jpg"><img src="local://fabric/photo.jpg"><img src="javascript:alert(1)"></p>`}
	if err := normalizeContent(&entry); err != nil {
		t.Fatal(err)
	}
	for _, uri := range []string{"oss://catalog/SIZE(F).png", "cdn://fabric/photo.jpg", "local://fabric/photo.jpg"} {
		if !strings.Contains(entry.Body, uri) {
			t.Fatalf("saved content lost %s: %s", uri, entry.Body)
		}
	}
	c, _ := gin.CreateTestContext(nil)
	c.Set(fileurl.ContextKey, fileurl.New("/static/files", "https://example.com/files", "", "https://example.com/oss", "https://example.com/cdn"))
	got := sanitizePublicHTML(c, entry.Body)
	for _, url := range []string{"https://example.com/oss/catalog/SIZE%28F%29.png", "https://example.com/cdn/fabric/photo.jpg", "https://example.com/files/fabric/photo.jpg"} {
		if !strings.Contains(got, url) {
			t.Fatalf("public content lost %s: %s", url, got)
		}
	}
	if strings.Contains(got, "javascript:") || strings.Contains(got, "oss://") || strings.Contains(got, "cdn://") || strings.Contains(got, "local://") {
		t.Fatalf("public content contains an unresolved or unsafe URL: %s", got)
	}
}
