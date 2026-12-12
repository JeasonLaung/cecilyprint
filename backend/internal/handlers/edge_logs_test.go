package handlers

import (
	"bytes"
	"encoding/json"
	"github.com/jeason/starpleats/internal/config"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/seomonitor"
)

func TestEdgeReceiverAuthAndRedelivery(t *testing.T) {
	_, db, _ := setupSEORouter(t)
	source := models.SEOCrawlerSource{SourceName: "Pages", SourceType: "cloudflare_queue", SiteHost: "www.eurorefurb.com", Enabled: true}
	db.Create(&source)
	token := strings.Repeat("test-secret-", 4)
	r := gin.New()
	r.POST("/ingest", EdgeLogReceiver(db, token))
	body, _ := json.Marshal(map[string]interface{}{"source_id": source.ID, "events": []seomonitor.AccessEvent{{EventID: "same-request", Host: source.SiteHost, Path: "/en/", Method: "GET", Status: 200, ClientIP: "203.0.113.1", UserAgent: "GPTBot", OccurredAt: time.Now().Unix()}}})
	send := func(auth string, payload []byte) int {
		req := httptest.NewRequest("POST", "/ingest", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	if got := send("", body); got != 401 {
		t.Fatalf("missing token: %d", got)
	}
	if got := send("Bearer wrong", body); got != 401 {
		t.Fatalf("bad token: %d", got)
	}
	for i := 0; i < 2; i++ {
		if got := send("Bearer "+token, body); got != 200 {
			t.Fatalf("delivery: %d", got)
		}
	}
	var count int64
	db.Model(&models.SEOCrawlerVisit{}).Count(&count)
	if count != 1 {
		t.Fatalf("redelivery inserted %d visits", count)
	}
	if got := send("Bearer "+token, []byte(`{"source_id":1,"events":[]}`)); got != 400 {
		t.Fatalf("empty batch: %d", got)
	}
	if got := send("Bearer "+token, []byte(`{"events":"`+strings.Repeat("a", 513<<10)+`"}`)); got != 400 {
		t.Fatalf("oversized batch: %d", got)
	}
	disabled := gin.New()
	disabled.POST("/ingest", EdgeLogReceiver(db, ""))
	w := httptest.NewRecorder()
	disabled.ServeHTTP(w, httptest.NewRequest("POST", "/ingest", nil))
	if w.Code != 503 {
		t.Fatalf("unconfigured receiver: %d", w.Code)
	}
}

func TestCloudflareSourceConfiguration(t *testing.T) {
	r, _, token := setupSEORouter(t)
	w := doJSON(r, "POST", "/api/operations/seo/crawler-sources", `{"source_name":"Pages","source_type":"cloudflare_queue","site_host":"www.eurorefurb.com"}`, token)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	w = doJSON(r, "POST", "/api/operations/seo/crawler-sources", `{"source_name":"Pages","source_type":"cloudflare_queue","site_host":"www.eurorefurb.com/private"}`, token)
	if w.Code != 400 {
		t.Fatalf("invalid host: %d", w.Code)
	}
}

func TestNewEdgeSourcePreservesDisabledSwitches(t *testing.T) {
	r, db, token := setupSEORouter(t)
	w := doJSON(r, "POST", "/api/operations/seo/crawler-sources", `{"source_name":"Paused Pages","source_type":"cloudflare_queue","site_host":"www.eurorefurb.com","enabled":false,"collect_ai_crawlers":false,"collect_traffic":true}`, token)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var source models.SEOCrawlerSource
	if err := db.First(&source).Error; err != nil {
		t.Fatal(err)
	}
	if source.Enabled || source.CollectAICrawlers || !source.CollectTraffic {
		t.Fatalf("off switches lost: %+v", source)
	}
	var response struct {
		Data models.SEOCrawlerSource `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.Enabled || response.Data.CollectAICrawlers {
		t.Fatalf("response differs from saved switches: %s", w.Body.String())
	}
}

func TestEdgeReceiverFixedSourceName(t *testing.T) {
	_, db, _ := setupSEORouter(t)
	source := models.SEOCrawlerSource{SourceName: "cloudflare-eurorefurb", SourceType: "cloudflare_queue", SiteHost: "www.eurorefurb.com", Enabled: true}
	if err := db.Create(&source).Error; err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("test-secret-", 4)
	r := gin.New()
	r.POST("/ingest", EdgeLogReceiver(db, token))
	send := func(name string, id uint) int {
		body, _ := json.Marshal(map[string]interface{}{"source_name": name, "source_id": id, "events": []seomonitor.AccessEvent{{EventID: "fixed-name-event", Host: source.SiteHost, Path: "/en/", Method: "GET", Status: 200, ClientIP: "203.0.113.1", UserAgent: "GPTBot", OccurredAt: time.Now().Unix()}}})
		req := httptest.NewRequest("POST", "/ingest", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code
	}
	for i := 0; i < 2; i++ {
		if got := send(source.SourceName, 0); got != 200 {
			t.Fatalf("named delivery: %d", got)
		}
	}
	var visits []models.SEOCrawlerVisit
	db.Find(&visits)
	if len(visits) != 1 || visits[0].SourceID != source.ID {
		t.Fatalf("incorrect attribution or dedup: %+v", visits)
	}
	if got := send("missing-source", 0); got != 409 {
		t.Fatalf("missing name: %d", got)
	}
	if got := send(source.SourceName, source.ID); got != 400 {
		t.Fatalf("ambiguous selectors: %d", got)
	}
	db.Model(&source).Update("enabled", false)
	if got := send(source.SourceName, 0); got != 409 {
		t.Fatalf("disabled source: %d", got)
	}
	duplicate := models.SEOCrawlerSource{SourceName: source.SourceName, SourceType: source.SourceType, SiteHost: source.SiteHost, Enabled: true}
	db.Create(&duplicate)
	if got := send(source.SourceName, 0); got != 409 {
		t.Fatalf("duplicate name must not pick first: %d", got)
	}
}

func TestCloudflareSourceNamesCannotBeReused(t *testing.T) {
	r, _, token := setupSEORouter(t)
	body := `{"source_name":"cloudflare-eurorefurb","source_type":"cloudflare_queue","site_host":"www.eurorefurb.com"}`
	if w := doJSON(r, "POST", "/api/operations/seo/crawler-sources", body, token); w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	if w := doJSON(r, "POST", "/api/operations/seo/crawler-sources", body, token); w.Code != 400 {
		t.Fatalf("duplicate: %d %s", w.Code, w.Body.String())
	}
}

func setupSEORouter(t *testing.T) (*gin.Engine, *gorm.DB, string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.SEOSetting{}, &models.SEOCrawlerSource{}, &models.SEOCrawlerVisit{}, &models.TrafficAcquisitionVisit{}); err != nil {
		t.Fatal(err)
	}
	h := NewSEOHandler(db, &config.Config{AppEncryptionKey: strings.Repeat("k", 32)})
	r := gin.New()
	r.POST("/api/operations/seo/crawler-sources", h.UpsertCrawlerSource)
	r.PUT("/api/operations/seo/crawler-sources/:id", h.UpsertCrawlerSource)
	return r, db, ""
}
func doJSON(r *gin.Engine, method, path, body, token string) *httptest.ResponseRecorder {
	return hookRequest(r, method, path, body)
}
