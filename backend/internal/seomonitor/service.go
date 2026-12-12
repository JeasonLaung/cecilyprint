// Package seomonitor runs shared Nginx analytics ingestion and citation monitoring jobs.
package seomonitor

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	appcrypto "github.com/jeason/starpleats/internal/crypto"
	"gorm.io/gorm"
)

var ErrAlreadyRunning = errors.New("citation monitor is already running")

type Service struct {
	db          *gorm.DB
	enc         *appcrypto.Encryptor
	client      *http.Client
	geoClient   *http.Client
	geoEndpoint string
	geoCache    map[string]string

	mu              sync.Mutex
	crawlerScanMu   sync.Mutex
	runningCitation map[uint]bool
	lastCrawlerPoll map[uint]time.Time
}

func New(db *gorm.DB, encryptionKey string) (*Service, error) {
	enc, err := appcrypto.New(encryptionKey)
	if err != nil {
		return nil, err
	}
	return &Service{
		db:              db,
		enc:             enc,
		client:          &http.Client{Timeout: 60 * time.Second},
		geoClient:       &http.Client{Timeout: 5 * time.Second},
		geoEndpoint:     "https://api.country.is",
		geoCache:        make(map[string]string),
		runningCitation: make(map[uint]bool),
		lastCrawlerPoll: make(map[uint]time.Time),
	}, nil
}

// Run starts both background monitors and stops when ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	s.runOnce(ctx)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runOnce(ctx)
		}
	}
}

func (s *Service) runOnce(ctx context.Context) {
	if err := s.ProcessCrawlerSources(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("Nginx analytics log ingestion failed: %v", err)
	}
	if err := s.ProcessDueCitations(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("AI citation monitoring failed: %v", err)
	}
}
