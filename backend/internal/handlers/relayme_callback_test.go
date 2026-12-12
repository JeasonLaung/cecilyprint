package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/notifications"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type inboundNotifierStub struct{ messages []notifications.Message }

func (stub *inboundNotifierStub) Send(_ context.Context, message notifications.Message) error {
	stub.messages = append(stub.messages, message)
	return nil
}

func TestVerifyRelaymeUsesRawBodyAndEscapedPath(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	body := []byte("{ \"event_id\": \"one\" }")
	digest := sha256.Sum256(body)
	mac := hmac.New(sha256.New, []byte("client-secret"))
	mac.Write([]byte("POST\n/api/callback/quguo%5Fmail\n1800000000\nnonce-1\n" + hex.EncodeToString(digest[:])))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if err := verifyRelayme("POST", "/api/callback/quguo%5Fmail", body, "1800000000", "nonce-1", signature, "client-secret", now); err != nil {
		t.Fatal(err)
	}
	if err := verifyRelayme("POST", "/api/callback/quguo_mail", body, "1800000000", "nonce-1", signature, "client-secret", now); err == nil {
		t.Fatal("decoded path accepted")
	}
	if err := verifyRelayme("POST", "/api/callback/quguo%5Fmail", []byte(`{"event_id":"one"}`), "1800000000", "nonce-1", signature, "client-secret", now); err == nil {
		t.Fatal("changed body accepted")
	}
	if err := verifyRelayme("POST", "/api/callback/quguo%5Fmail", body, "1800000000", "nonce-1", signature, "client-secret", now.Add(6*time.Minute)); err == nil {
		t.Fatal("expired timestamp accepted")
	}
}

func TestInboundNotificationIncludesSubjectAndText(t *testing.T) {
	message := models.EmailMessage{Base: models.Base{ID: 42}, Subject: "Wholesale iPhone inquiry", TextBody: "  Hello, please send a quote.  "}
	notice := inboundNotification(message, "https://admin.example.com/")
	if notice.Title != "新邮件" || notice.Link != "https://admin.example.com/email/inbox/42" || len(notice.Fields) != 2 ||
		notice.Fields[0].Label != "主题" || notice.Fields[0].Value != message.Subject ||
		notice.Fields[1].Label != "正文" || notice.Fields[1].Value != "Hello, please send a quote." {
		t.Fatalf("unexpected inbound notification: %+v", notice)
	}
	message.TextBody = strings.Repeat("a", 2100)
	notice = inboundNotification(message, "https://admin.example.com")
	if len([]rune(notice.Fields[1].Value)) != 2001 || !strings.HasSuffix(notice.Fields[1].Value, "…") {
		t.Fatalf("notification body was not limited: %d runes", len([]rune(notice.Fields[1].Value)))
	}
}

func TestInboundNotificationUsesEnabledGlobalWebhook(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.SEOSetting{}); err != nil {
		t.Fatal(err)
	}
	store, err := notifications.NewStore(db, "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	stub := &inboundNotifierStub{}
	handler := &RelaymeCallbackHandler{NotificationStore: store, Notifier: stub}
	email := models.EmailMessage{Base: models.Base{ID: 42}, Subject: "New stock request", TextBody: "Please quote 100 units."}
	handler.notifyInbound(email)
	if len(stub.messages) != 0 {
		t.Fatal("sent notification while global webhook was disabled")
	}
	_, err = store.Save(notifications.Settings{AdminURL: "https://admin.example.com", WeCom: notifications.PlatformSettings{Enabled: true, WebhookURL: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=test"}})
	if err != nil {
		t.Fatal(err)
	}
	handler.notifyInbound(email)
	if len(stub.messages) != 1 || stub.messages[0].Fields[0].Value != email.Subject || stub.messages[0].Fields[1].Value != email.TextBody {
		t.Fatalf("unexpected webhook notification: %+v", stub.messages)
	}
}

func TestParseArchivedBody(t *testing.T) {
	raw := "From: Sender <sender@example.com>\r\nTo: Inbox <inbox@example.com>\r\nSubject: Sample\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=demo\r\n\r\n" +
		"--demo\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nHello=20world\r\n" +
		"--demo\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Hello world</p>\r\n--demo--\r\n"
	plain, html := parseArchivedBody([]byte(raw))
	if !strings.Contains(plain, "Hello world") || !strings.Contains(html, "<p>Hello world</p>") {
		t.Fatalf("plain=%q html=%q", plain, html)
	}
}

func TestArchivedEmailDetailReadsSourceFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.eml")
	raw := []byte("From: sender@example.com\r\nTo: inbox@example.com\r\nSubject: Sample\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nOriginal text")
	if err := writeMailArchive(path, raw); err != nil {
		t.Fatal(err)
	}
	message := &models.EmailMessage{RawFile: path, TextBody: "stale index"}
	if err := loadArchivedEmail(message); err != nil {
		t.Fatal(err)
	}
	if message.TextBody != "Original text" {
		t.Fatalf("detail body = %q", message.TextBody)
	}
	if err := os.WriteFile(path, []byte("From: sender@example.com\r\nTo: inbox@example.com\r\nSubject: Sample\r\n\r\nUpdated source"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := loadArchivedEmail(message); err != nil {
		t.Fatal(err)
	}
	if message.TextBody != "Updated source" {
		t.Fatalf("detail did not reload source: %q", message.TextBody)
	}
}

func TestArchivedEmailRendersSafeCIDImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.eml")
	raw := "From: sender@example.com\r\nTo: inbox@example.com\r\nSubject: Inline image\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=demo\r\n\r\n" +
		"--demo\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
		`<p><strong>Hello</strong> <img src="cid:logo%40example.com" onerror="alert(1)"></p><script>alert(2)</script><img src="data:text/html;base64,PHNjcmlwdD4=">` + "\r\n" +
		"--demo\r\nContent-Type: image/gif\r\nContent-ID: <logo@example.com>\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: inline\r\n\r\n" +
		"R0lGODlhAQABAAD/ACwAAAAAAQABAAACAUwAOw==\r\n" +
		"--demo\r\nContent-Type: text/plain; name=render-test.txt\r\nContent-Disposition: attachment; filename=render-test.txt\r\nContent-Transfer-Encoding: base64\r\n\r\nVGVzdCBhdHRhY2htZW50Lg==\r\n--demo--\r\n"
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	message := &models.EmailMessage{RawFile: path}
	if err := loadArchivedEmail(message); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message.HTMLBody, "data:image/gif;base64,R0lGODlhAQABAAD/ACwAAAAAAQABAAACAUwAOw==") {
		t.Fatalf("CID image was not rendered: %s", message.HTMLBody)
	}
	if !strings.Contains(message.HTMLBody, "<strong>Hello</strong>") {
		t.Fatalf("HTML formatting was not rendered: %s", message.HTMLBody)
	}
	if message.Attachments != "" || !strings.Contains(string(raw), "filename=render-test.txt") {
		t.Fatal("inbound attachment should remain only in the archived source")
	}
	for _, unsafe := range []string{"onerror", "<script", "data:text/html", "cid:"} {
		if strings.Contains(message.HTMLBody, unsafe) {
			t.Fatalf("unsafe content %q remained: %s", unsafe, message.HTMLBody)
		}
	}
}

func TestArchivedEmailRejectsCIDSVG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.eml")
	raw := "From: sender@example.com\r\nTo: inbox@example.com\r\nSubject: SVG\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=demo\r\n\r\n" +
		"--demo\r\nContent-Type: text/html\r\n\r\n<img src=\"cid:unsafe\">\r\n" +
		"--demo\r\nContent-Type: image/svg+xml\r\nContent-ID: <unsafe>\r\n\r\n<svg xmlns=\"http://www.w3.org/2000/svg\"><script>alert(1)</script></svg>\r\n--demo--\r\n"
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	message := &models.EmailMessage{RawFile: path}
	if err := loadArchivedEmail(message); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(message.HTMLBody, "data:") || strings.Contains(message.HTMLBody, "cid:") || strings.Contains(message.HTMLBody, "<svg") {
		t.Fatalf("unsafe CID image remained: %s", message.HTMLBody)
	}
}
