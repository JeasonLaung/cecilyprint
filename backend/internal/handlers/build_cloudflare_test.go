package handlers

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const testPagesHook = "https://api.cloudflare.com/client/v4/pages/webhooks/deploy_hooks/private-test-hook"

func setupHookRouter(t *testing.T) (*BuildHandler, *gin.Engine) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "settings.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.SEOSetting{}, &models.BuildRecord{}); err != nil {
		t.Fatal(err)
	}
	h := NewBuildHandler(db, &config.Config{AppEncryptionKey: strings.Repeat("k", 32), NPMPath: "/missing/npm", NodePath: "/missing/node"})
	r := gin.New()
	r.PUT("/config", h.UpdateConfig)
	r.GET("/config", h.GetConfig)
	r.POST("/trigger", h.TriggerBuild)
	r.POST("/upload", h.UploadRelease)
	r.POST("/stop/:id", h.StopBuild)
	r.POST("/rollback/:id", h.Rollback)
	r.GET("/logs/:version", h.StreamLogs)
	r.POST("/notification", h.ReceivePagesNotification)
	return h, r
}

func hookRequest(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}
func saveTestHook(t *testing.T, r *gin.Engine) {
	t.Helper()
	w := hookRequest(r, "PUT", "/config", `{"frontend_mode":"cloudflare","cloudflare_webhook_url":"`+testPagesHook+`"}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

func TestPagesHookConfigPersistsAndRedactsURL(t *testing.T) {
	h, r := setupHookRouter(t)
	saveTestHook(t, r)
	var row models.SEOSetting
	h.DB.First(&row)
	if !row.IsSecret || row.Value != "" || row.Encrypted == "" || strings.Contains(row.Encrypted, "private-test-hook") {
		t.Fatal("hook URL must be encrypted")
	}
	restarted := NewBuildHandler(h.DB, h.Cfg)
	saved, err := restarted.loadPublicationConfig()
	if err != nil || saved.HookURL != testPagesHook {
		t.Fatalf("persistent config: %+v %v", saved, err)
	}
	w := hookRequest(r, "GET", "/config", "")
	if strings.Contains(w.Body.String(), "private-test-hook") || !strings.Contains(w.Body.String(), `"cloudflare_webhook_configured":true`) {
		t.Fatalf("unsafe response: %s", w.Body.String())
	}
	w = hookRequest(r, "PUT", "/config", `{"cloudflare_webhook_url":""}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	saved, _ = restarted.loadPublicationConfig()
	if saved.HookURL != testPagesHook {
		t.Fatal("empty input replaced saved hook")
	}
}

func TestPagesHookTriggersWithoutLocalBuildRequirements(t *testing.T) {
	h, r := setupHookRouter(t)
	saveTestHook(t, r)
	calls := 0
	h.PagesHTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "POST" || req.URL.String() != testPagesHook || req.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected hook request: %s %s", req.Method, req.URL)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"success":true,"result":{"job":{"id":"test"}}}`))}, nil
	})}
	w := hookRequest(r, "POST", "/trigger", `{"target":"frontend"}`)
	if w.Code != 201 || calls != 1 {
		t.Fatalf("trigger: %d %s calls=%d", w.Code, w.Body.String(), calls)
	}
	var rec models.BuildRecord
	h.DB.First(&rec)
	if rec.Status != StatusTriggered || rec.SourceType != SourcePagesHook || rec.ReleaseDir != "" || rec.LogPath != "" || rec.SourceRef != "pages:test" {
		t.Fatalf("unexpected record: %+v", rec)
	}
	if strings.Contains(w.Body.String(), "private-test-hook") {
		t.Fatal("hook URL exposed in record")
	}
	// Triggered is not deployment completion, and local commands/paths are absent.
	w = hookRequest(r, "GET", "/logs/"+rec.Version, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Pages 控制台") || strings.Contains(w.Body.String(), "private-test-hook") {
		t.Fatal(w.Body.String())
	}
	w = hookRequest(r, "POST", "/upload", "")
	if w.Code != 400 || !strings.Contains(w.Body.String(), "云构建") {
		t.Fatal("upload could invoke a local build")
	}
	w = hookRequest(r, "POST", fmt.Sprintf("/stop/%d", rec.ID), "")
	if w.Code != 400 {
		t.Fatal("cloud build cancellation exposed as local stop")
	}
	w = hookRequest(r, "POST", fmt.Sprintf("/rollback/%d", rec.ID), "")
	if w.Code != 400 {
		t.Fatal("cloud hook record exposed as local rollback")
	}
}

func TestPagesHookFailuresAreRecordedWithoutLeakingSecrets(t *testing.T) {
	for _, scenario := range []string{"network", "status", "rejected", "malformed", "redirect"} {
		t.Run(scenario, func(t *testing.T) {
			h, r := setupHookRouter(t)
			saveTestHook(t, r)
			calls := 0
			h.PagesHTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if scenario == "network" {
					return nil, fmt.Errorf("network error for %s", testPagesHook)
				}
				status, body := 200, `{"success":false,"errors":[{"message":"`+testPagesHook+`"}]}`
				if scenario == "status" {
					status = 403
				}
				if scenario == "malformed" {
					body = "not JSON"
				}
				if scenario == "redirect" {
					status = 302
				}
				return &http.Response{StatusCode: status, Header: http.Header{"Location": []string{"https://example.com"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			w := hookRequest(r, "POST", "/trigger", `{"target":"frontend"}`)
			if w.Code != 400 || calls != 1 {
				t.Fatalf("failure response: %d %s calls=%d", w.Code, w.Body.String(), calls)
			}
			var rec models.BuildRecord
			h.DB.First(&rec)
			if rec.Status != StatusFailed || rec.Error == "" || rec.FinishedAt == nil {
				t.Fatalf("failed record: %+v", rec)
			}
			if strings.Contains(w.Body.String(), "private-test-hook") || strings.Contains(rec.Error, "private-test-hook") {
				t.Fatal("hook secret leaked through failure")
			}
		})
	}
}

func TestPagesHookURLValidation(t *testing.T) {
	for _, value := range []string{"", "http://api.cloudflare.com/client/v4/pages/webhooks/deploy_hooks/x", "https://example.com/hook", "https://api.cloudflare.com.evil.test/client/v4/pages/webhooks/deploy_hooks/x", "https://api.cloudflare.com/client/v4/pages/webhooks/deploy_hooks/", "https://api.cloudflare.com/client/v4/pages/webhooks/deploy_hooks/x?token=secret", "https://api.cloudflare.com/client/v4/pages/webhooks/deploy_hooks/a/b", "https://user@api.cloudflare.com/client/v4/pages/webhooks/deploy_hooks/x"} {
		if validatePagesHookURL(value) == nil {
			t.Fatalf("invalid URL accepted: %s", value)
		}
	}
	if err := validatePagesHookURL(testPagesHook); err != nil {
		t.Fatal(err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
