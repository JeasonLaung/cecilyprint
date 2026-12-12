package priceupdates

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func relaymeSettingsMailer(t *testing.T) *EmailMailer {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.SEOSetting{}, &models.SiteMailbox{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.SEOSetting{Key: "seo.site_url", Value: "https://example.com"}).Error; err != nil {
		t.Fatal(err)
	}
	return NewEmailMailer(db, &config.Config{AppEncryptionKey: "0123456789abcdef0123456789abcdef"})
}

func TestGlobalRelaymeSettingsEncryptPreserveAndSend(t *testing.T) {
	m := relaymeSettingsMailer(t)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/api/external/v1/emails" || r.Header.Get("Authorization") != "Bearer key.secret" {
			t.Error("incorrect Relayme request")
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"accepted","object":"email","status":"accepted"}`))
	}))
	defer server.Close()
	view, err := m.Save(EmailSettings{Provider: "quguo", FromEmail: "sender@example.com", RelaymeAPIURL: server.URL, RelaymeKeyID: "key", RelaymeSecret: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	if view.RelaymeSecret != "" || !view.RelaymeSecretConfigured {
		t.Fatal("Relayme secret was not redacted")
	}
	var row models.SEOSetting
	if err := m.db.Where("`key` = ?", "email.relayme_secret").First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Value != "" || !row.IsSecret || row.Encrypted == "" || row.Encrypted == "secret" {
		t.Fatal("Relayme secret was not encrypted")
	}
	if _, err := m.Save(view); err != nil {
		t.Fatal(err)
	}
	// Providing a pixel avoids unrelated automatic tracking database setup.
	if err := m.Send(Message{To: "buyer@example.com", Subject: "Subscription", HTML: "<p>Hello</p>", TrackingPixelURL: "https://example.com/pixel"}); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestGlobalMailboxReferenceUsesLatestConfigurationAndRejectsUnavailableMailbox(t *testing.T) {
	m := relaymeSettingsMailer(t)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer key.updated" {
			t.Error("mailbox credential was not refreshed")
		}
		var payload struct {
			From string `json:"from"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if !strings.Contains(payload.From, "Updated") || !strings.Contains(payload.From, "sender@example.com") {
			t.Error("mailbox sender was not used")
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"accepted","object":"email","status":"accepted"}`))
	}))
	defer server.Close()
	secret, _ := m.enc.Encrypt("original")
	key := "key"
	row := models.SiteMailbox{Name: "Notifications", Email: "sender@example.com", FromName: "Original", Provider: "quguo", Enabled: true, RelaymeAPIURL: server.URL, RelaymeKeyID: &key, RelaymeSecret: secret}
	if err := m.db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	view, err := m.Save(EmailSettings{Provider: "quguo", MailboxID: row.ID})
	if err != nil {
		t.Fatal(err)
	}
	if view.MailboxID != row.ID || view.RelaymeSecret != "" {
		t.Fatal("invalid mailbox reference view")
	}
	secret, _ = m.enc.Encrypt("updated")
	if err := m.db.Model(&row).Updates(map[string]interface{}{"from_name": "Updated", "relayme_secret": secret}).Error; err != nil {
		t.Fatal(err)
	}
	msg := Message{To: "buyer@example.com", Subject: "Quote", HTML: "<p>Quote</p>", TrackingPixelURL: "https://example.com/pixel"}
	if err := m.Send(msg); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Save(EmailSettings{Provider: "smtp", MailboxID: row.ID}); err == nil {
		t.Fatal("provider mismatch was accepted")
	}
	if err := m.db.Model(&row).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	if m.Ready() {
		t.Fatal("disabled mailbox is ready")
	}
	if err := m.Send(msg); err == nil {
		t.Fatal("disabled mailbox sent")
	}
	if _, err := m.Settings(); err != nil {
		t.Fatal("unavailable mailbox prevented reading settings")
	}
	if _, err := m.Save(EmailSettings{Provider: "quguo", MailboxID: row.ID}); err == nil {
		t.Fatal("disabled mailbox was accepted")
	}
	if err := m.db.Delete(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := m.Send(msg); err == nil {
		t.Fatal("deleted mailbox sent")
	}
	if _, err := m.Save(EmailSettings{Provider: "quguo", FromEmail: "replacement@example.com", RelaymeAPIURL: server.URL, RelaymeKeyID: "key", RelaymeSecret: "replacement"}); err != nil {
		t.Fatal("cannot replace deleted mailbox:", err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d", requests)
	}
}
