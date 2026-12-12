package handlers

import (
	"testing"

	appcrypto "github.com/jeason/starpleats/internal/crypto"
	"github.com/jeason/starpleats/internal/models"
)

func TestMailboxAcceptsRelaymeHTTPDomainRootURL(t *testing.T) {
	enc, err := appcrypto.New("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	input := mailboxInput{
		Email: "info@example.com", Provider: "quguo", Enabled: true,
		RelaymeAPIURL: "http://mail.example.com/", RelaymeKeyID: "key", RelaymeSecret: "secret",
		IMAPHost: "imap.example.com", IMAPPort: 993, IMAPUsername: "info@example.com", IMAPPassword: "password", IMAPEncryption: "tls",
	}
	var mailbox models.SiteMailbox
	if err := applyMailbox(&mailbox, input, enc); err != nil {
		t.Fatalf("HTTP domain root URL should be accepted: %v", err)
	}
	if mailbox.RelaymeAPIURL != "http://mail.example.com" {
		t.Fatalf("unexpected Relayme URL: %q", mailbox.RelaymeAPIURL)
	}
}
