package seomonitor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrEdgeSourceUnavailable = errors.New("edge source is missing, disabled, or not a Cloudflare source")

type InvalidEdgeEvent struct{ Reason string }

func (e *InvalidEdgeEvent) Error() string { return e.Reason }

type EdgeIngestResult struct {
	Crawlers int64 `json:"crawlers"`
	Traffic  int64 `json:"traffic"`
}

// IngestEdgeEvents shares classifiers with file ingestion. The transaction and
// unique event hashes make queue redelivery safe, including concurrent consumers.
func IngestEdgeEvents(ctx context.Context, db *gorm.DB, sourceID uint, events []AccessEvent) (EdgeIngestResult, error) {
	var result EdgeIngestResult
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var source models.SEOCrawlerSource
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&source, sourceID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrEdgeSourceUnavailable
		}
		if err != nil {
			return err
		}
		if !source.Enabled || source.SourceType != "cloudflare_queue" {
			return ErrEdgeSourceUnavailable
		}
		if len(events) == 0 || len(events) > 100 {
			return &InvalidEdgeEvent{"events must contain 1 to 100 items"}
		}
		latest := source.LastEventAt
		for _, event := range events {
			if err := validateEdgeEvent(event, source.SiteHost); err != nil {
				return err
			}
			digest := sha256.Sum256([]byte(strconv.FormatUint(uint64(sourceID), 10) + "\n" + event.Host + "\n" + event.EventID))
			eventHash := hex.EncodeToString(digest[:])
			if source.CollectAICrawlers {
				if visit, ok := event.crawlerVisit(source.ID); ok {
					// Query tokens never belong in crawler analytics.
					parsed, _ := url.ParseRequestURI(event.Path)
					visit.RequestPath = cleanTrafficValue(parsed.Path, 255)
					visit.EventHash = &eventHash
					created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&visit)
					if created.Error != nil {
						return created.Error
					}
					result.Crawlers += created.RowsAffected
				}
			}
			if source.CollectTraffic {
				if visit, ok := event.trafficVisit(source.ID, eventHash); ok {
					visit.LandingPath = cleanTrafficValue(visit.LandingPath, 512)
					created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&visit)
					if created.Error != nil {
						return created.Error
					}
					result.Traffic += created.RowsAffected
				}
			}
			latest = max(latest, event.OccurredAt)
		}
		return tx.Model(&source).Updates(map[string]interface{}{
			"matched_lines":         gorm.Expr("matched_lines + ?", result.Crawlers),
			"traffic_matched_lines": gorm.Expr("traffic_matched_lines + ?", result.Traffic),
			"last_event_at":         latest, "last_scanned_at": time.Now().Unix(), "last_error": "",
		}).Error
	})
	if err != nil {
		return EdgeIngestResult{}, err
	}
	return result, nil
}

func validateEdgeEvent(event AccessEvent, host string) error {
	invalid := func(reason string) error { return &InvalidEdgeEvent{fmt.Sprintf("invalid edge event: %s", reason)} }
	if host == "" || event.Host != host {
		return invalid("host does not match source")
	}
	if event.EventID == "" || len(event.EventID) > 128 {
		return invalid("event_id is required and limited to 128 bytes")
	}
	if event.Method != "GET" && event.Method != "HEAD" {
		return invalid("method must be GET or HEAD")
	}
	if event.Status < 100 || event.Status > 599 {
		return invalid("invalid status")
	}
	parsed, err := url.ParseRequestURI(event.Path)
	if err != nil || !strings.HasPrefix(event.Path, "/") || strings.HasPrefix(event.Path, "//") || parsed.IsAbs() || !utf8.ValidString(parsed.Path) || len(event.Path) > 2048 {
		return invalid("invalid path")
	}
	if len(event.UserAgent) > 1024 || len(event.Referrer) > 512 || net.ParseIP(event.ClientIP) == nil {
		return invalid("invalid client metadata")
	}
	if event.OccurredAt < time.Now().Add(-30*24*time.Hour).Unix() || event.OccurredAt > time.Now().Add(5*time.Minute).Unix() {
		return invalid("timestamp outside accepted window")
	}
	return nil
}
