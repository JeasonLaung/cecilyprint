package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
)

const notificationSecret = "notification-test-secret-32-characters"

func configureNotifications(t *testing.T, r *gin.Engine) {
	t.Helper()
	body := `{"frontend_mode":"cloudflare","cloudflare_webhook_url":"` + testPagesHook + `","cloudflare_project_name":"eurorefurb","cloudflare_notification_secret":"` + notificationSecret + `"}`
	if w := hookRequest(r, "PUT", "/config", body); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

func notificationRequest(r *gin.Engine, secret, id, event, project, environment string) *httptest.ResponseRecorder {
	body := map[string]interface{}{"alert_type": "pages_event_alert", "ts": 1700000000, "text": "Cloudflare deployment notification", "data": map[string]string{
		"project_name": project, "deployment_id": id, "environment": environment, "event": event, "commit_hash": "abcdef1234567", "timestamp": "2026-10-31T15:00:00Z",
	}}
	data, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/notification", strings.NewReader(string(data)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("cf-webhook-auth", secret)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestPagesNotificationsAuthenticateFilterAndPersist(t *testing.T) {
	h, r := setupHookRouter(t)
	configureNotifications(t, r)
	for _, secret := range []string{"", "wrong"} {
		if w := notificationRequest(r, secret, "dep-one", "EVENT_DEPLOYMENT_SUCCESS", "eurorefurb", "ENVIRONMENT_PRODUCTION"); w.Code != 401 {
			t.Fatal(w.Body.String())
		}
	}
	for _, filter := range [][2]string{{"other", "ENVIRONMENT_PRODUCTION"}, {"eurorefurb", "ENVIRONMENT_PREVIEW"}} {
		w := notificationRequest(r, notificationSecret, "dep-one", "EVENT_DEPLOYMENT_SUCCESS", filter[0], filter[1])
		if w.Code != 200 || !strings.Contains(w.Body.String(), "ignored") {
			t.Fatal(w.Body.String())
		}
	}
	var count int64
	h.DB.Model(&models.BuildRecord{}).Count(&count)
	if count != 0 {
		t.Fatal("rejected notification created build")
	}
	for _, event := range []string{"EVENT_DEPLOYMENT_STARTED", "EVENT_DEPLOYMENT_STARTED", "EVENT_DEPLOYMENT_SUCCESS", "EVENT_DEPLOYMENT_SUCCESS", "EVENT_DEPLOYMENT_STARTED"} {
		if w := notificationRequest(r, notificationSecret, "dep-one", event, "eurorefurb", "ENVIRONMENT_PRODUCTION"); w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	var record models.BuildRecord
	h.DB.First(&record)
	h.DB.Model(&models.BuildRecord{}).Count(&count)
	if count != 1 || record.Status != StatusDone || record.FinishedAt == nil || record.SourceRef != "pages:dep-one" {
		t.Fatalf("bad record: %+v count=%d", record, count)
	}
	restarted := NewBuildHandler(h.DB, h.Cfg)
	events, err := pagesLogEvents(restarted.DB, record.ID)
	if err != nil || len(events) != 2 {
		t.Fatalf("persisted events: %+v %v", events, err)
	}
	if !strings.Contains(events[1].Line, "发布已完成") || !strings.Contains(events[1].Line, "abcdef1234567") {
		t.Fatal(events)
	}
	w := hookRequest(r, "GET", "/logs/"+record.Version, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "部署已开始") || !strings.Contains(w.Body.String(), "发布已完成") || !strings.Contains(w.Body.String(), "event: end") {
		t.Fatal(w.Body.String())
	}
	w = hookRequest(r, "GET", "/config", "")
	if strings.Contains(w.Body.String(), notificationSecret) || !strings.Contains(w.Body.String(), `"cloudflare_notification_configured":true`) {
		t.Fatal(w.Body.String())
	}
	w = hookRequest(r, "PUT", "/config", `{"cloudflare_notification_secret":""}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	cfg, err := restarted.loadPublicationConfig()
	if err != nil || cfg.NotifySecret != notificationSecret {
		t.Fatal("saved secret was replaced")
	}
}

func TestPagesNotificationsCorrelateOnlyExactDeployment(t *testing.T) {
	h, r := setupHookRouter(t)
	configureNotifications(t, r)
	h.PagesHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":true,"result":{"job":{"id":"manual-deploy"}}}`)), Header: make(http.Header)}, nil
	})}
	w := hookRequest(r, "POST", "/trigger", `{"target":"frontend"}`)
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var manual models.BuildRecord
	h.DB.First(&manual)
	if manual.FinishedAt != nil {
		t.Fatal("hook acknowledgment marked deployment finished")
	}
	for _, id := range []string{"git-push-deploy", "manual-deploy"} {
		w := notificationRequest(r, notificationSecret, id, "EVENT_DEPLOYMENT_FAILED", "eurorefurb", "ENVIRONMENT_PRODUCTION")
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		if id == "git-push-deploy" {
			h.DB.First(&manual, manual.ID)
			if manual.Status != StatusTriggered {
				t.Fatal("unrelated deployment changed manual build")
			}
		}
	}
	h.DB.First(&manual, manual.ID)
	if manual.Status != StatusFailed || manual.Error == "" || manual.FinishedAt == nil {
		t.Fatalf("failure not written back: %+v", manual)
	}
	var count int64
	h.DB.Model(&models.BuildRecord{}).Count(&count)
	if count != 2 {
		t.Fatalf("unexpected records: %d", count)
	}
	// A later success for a conflicting terminal result is logged, not applied.
	notificationRequest(r, notificationSecret, "manual-deploy", "EVENT_DEPLOYMENT_SUCCESS", "eurorefurb", "ENVIRONMENT_PRODUCTION")
	h.DB.First(&manual, manual.ID)
	if manual.Status != StatusFailed {
		t.Fatal("terminal result was overwritten")
	}
}

func TestPagesNotificationValidationAndTestDelivery(t *testing.T) {
	_, r := setupHookRouter(t)
	// Endpoint is disabled until a secret is configured.
	if w := notificationRequest(r, notificationSecret, "dep", "EVENT_DEPLOYMENT_SUCCESS", "eurorefurb", "production"); w.Code != 401 {
		t.Fatal(w.Body.String())
	}
	configureNotifications(t, r)
	for _, values := range [][2]string{{"", "EVENT_DEPLOYMENT_SUCCESS"}, {"../../invalid", "EVENT_DEPLOYMENT_SUCCESS"}, {"dep", "unknown"}} {
		if w := notificationRequest(r, notificationSecret, values[0], values[1], "eurorefurb", "production"); w.Code != 400 {
			t.Fatal(w.Body.String())
		}
	}
	req := httptest.NewRequest("POST", "/notification", strings.NewReader(`{"text":"Hello World! This is a test message sent from https://cloudflare.com."}`))
	req.Header.Set("cf-webhook-auth", notificationSecret)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "test") {
		t.Fatal(w.Body.String())
	}
	for _, body := range []string{`{"cloudflare_notification_secret":"short"}`, `{"cloudflare_project_name":""}`} {
		w := hookRequest(r, "PUT", "/config", body)
		if w.Code != 400 {
			t.Fatal(fmt.Sprintf("invalid config accepted: %s", w.Body.String()))
		}
	}
}
