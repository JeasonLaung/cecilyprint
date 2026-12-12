package seomonitor

import (
	"context"
	"errors"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"testing"
	"time"

	"github.com/jeason/starpleats/internal/models"
)

func TestEdgeIngestionSharesClassifiersAndDeduplicates(t *testing.T) {
	s := newTestService(t)
	s.geoCache["203.0.113.7"] = "Germany" // Avoid external GeoIP during the scan regression test.
	source := models.SEOCrawlerSource{SourceName: "Pages", SourceType: "cloudflare_queue", SiteHost: "www.eurorefurb.com", Enabled: true}
	if err := s.db.Create(&source).Error; err != nil {
		t.Fatal(err)
	}
	event := AccessEvent{EventID: "request-1", Host: source.SiteHost, Path: "/en/?key=private", Method: "GET", Status: 404, UserAgent: "GPTBot/1.0", ClientIP: "203.0.113.7", OccurredAt: time.Now().Unix()}
	human := event
	human.EventID, human.Path, human.Status, human.UserAgent = "request-2", "/en/?utm_source=chatgpt&utm_medium=referral", 200, "Mozilla/5.0"
	for i := 0; i < 2; i++ {
		result, err := IngestEdgeEvents(context.Background(), s.db, source.ID, []AccessEvent{event, human})
		if err != nil {
			t.Fatal(err)
		}
		expected := int64(1 - i)
		if result.Crawlers != expected || result.Traffic != expected {
			t.Fatalf("delivery %d: %+v", i, result)
		}
	}
	var bot models.SEOCrawlerVisit
	if err := s.db.First(&bot).Error; err != nil {
		t.Fatal(err)
	}
	if bot.RequestPath != "/en/" || bot.StatusCode != 404 || bot.ClientIPHash == event.ClientIP || bot.EventHash == nil {
		t.Fatalf("bad crawler record: %+v", bot)
	}
	var visit models.TrafficAcquisitionVisit
	if err := s.db.First(&visit).Error; err != nil {
		t.Fatal(err)
	}
	if visit.Source != "chatgpt" || visit.LandingPath != "/en/" {
		t.Fatalf("bad attribution: %+v", visit)
	}
	s.db.First(&source, source.ID)
	if source.MatchedLines != 1 || source.TrafficMatchedLines != 1 || source.LastEventAt != event.OccurredAt || source.LastScannedAt == 0 {
		t.Fatalf("bad health: %+v", source)
	}
	// Push sources must not be reported as failed file scans.
	summary, err := s.ScanCrawlerSourcesNow(context.Background())
	if err != nil || summary.Sources != 0 || summary.Failed != 0 {
		t.Fatalf("push scanned as file: %+v %v", summary, err)
	}
}

func TestEdgeBatchValidationIsAtomic(t *testing.T) {
	s := newTestService(t)
	source := models.SEOCrawlerSource{SourceName: "Pages", SourceType: "cloudflare_queue", SiteHost: "www.eurorefurb.com", Enabled: true}
	s.db.Create(&source)
	event := AccessEvent{EventID: "one", Host: source.SiteHost, Path: "/robots.txt", Method: "GET", Status: 200, UserAgent: "Googlebot", ClientIP: "2001:db8::1", OccurredAt: time.Now().Unix()}
	for _, mutate := range []func(*AccessEvent){
		func(e *AccessEvent) { e.Host = "preview.pages.dev" },
		func(e *AccessEvent) { e.Path = "https://other.example/" },
		func(e *AccessEvent) { e.Path = "/%FF" },
		func(e *AccessEvent) { e.ClientIP = "spoofed" },
		func(e *AccessEvent) { e.OccurredAt = 1 },
		func(e *AccessEvent) { e.Status = 999 },
		func(e *AccessEvent) { e.Method = "POST" },
	} {
		invalid := event
		invalid.EventID = "two"
		mutate(&invalid)
		_, err := IngestEdgeEvents(context.Background(), s.db, source.ID, []AccessEvent{event, invalid})
		var validation *InvalidEdgeEvent
		if !errors.As(err, &validation) {
			t.Fatalf("expected validation error: %v", err)
		}
		var count int64
		s.db.Model(&models.SEOCrawlerVisit{}).Count(&count)
		if count != 0 {
			t.Fatal("invalid batch partially committed")
		}
	}
	s.db.Model(&source).Update("enabled", false)
	_, err := IngestEdgeEvents(context.Background(), s.db, source.ID, []AccessEvent{event})
	if !errors.Is(err, ErrEdgeSourceUnavailable) {
		t.Fatalf("disabled source accepted: %v", err)
	}
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.SEOCrawlerSource{}, &models.SEOCrawlerVisit{}, &models.TrafficAcquisitionVisit{}); err != nil {
		t.Fatal(err)
	}
	service, err := New(db, "12345678901234567890123456789012")
	if err != nil {
		t.Fatal(err)
	}
	return service
}
