package priceupdates

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRelaymeAcceptsMessageAndReturnsSubmissionID(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/external/v1/emails" || r.Header.Get("Authorization") != "Bearer key-1.secret-1" {
			t.Errorf("unexpected Relayme request: %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		var payload struct {
			From        string   `json:"from"`
			To          []string `json:"to"`
			Cc          []string `json:"cc"`
			Bcc         []string `json:"bcc"`
			Attachments []struct {
				Filename string `json:"filename"`
				Content  string `json:"content"`
			} `json:"attachments"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload.From != "\"Starpleats\" <sales@example.com>" || len(payload.To) != 1 || payload.To[0] != "buyer@example.com" || len(payload.Cc) != 1 || payload.Cc[0] != "copy@example.com" || len(payload.Bcc) != 1 || payload.Bcc[0] != "hidden@example.com" {
			t.Errorf("wrong Relayme recipients: %+v", payload)
		}
		if len(payload.Attachments) != 1 || payload.Attachments[0].Filename != "quote.pdf" || payload.Attachments[0].Content != base64.StdEncoding.EncodeToString([]byte("PDF")) {
			t.Errorf("wrong Relayme attachment: %+v", payload.Attachments)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"submission-1","object":"email","status":"accepted","delivery_status":"awaiting_dsn"}`))
	}))
	defer server.Close()
	mailer := &EmailMailer{http: server.Client()}
	id, err := mailer.sendRelayme(EmailSettings{FromEmail: "sales@example.com", FromName: "Starpleats", RelaymeAPIURL: server.URL, RelaymeKeyID: "key-1", RelaymeSecret: "secret-1"}, Message{To: "buyer@example.com", Cc: []string{"copy@example.com"}, Bcc: []string{"hidden@example.com"}, Subject: "Quote", HTML: "<p>Quote</p>", Attachments: []Attachment{{Name: "quote.pdf", Content: []byte("PDF")}}})
	if err != nil || id != "submission-1" {
		t.Fatalf("submission = %q, %v", id, err)
	}
}
