package handlers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	imapclient "github.com/emersion/go-imap/client"
	"github.com/gin-gonic/gin"
	appcrypto "github.com/jeason/starpleats/internal/crypto"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/notifications"
	"github.com/jeason/starpleats/internal/siteinfo"
	"github.com/microcosm-cc/bluemonday"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RelaymeCallbackHandler struct {
	DB                *gorm.DB
	NotificationStore *notifications.Store
	Notifier          notifications.Sender
	enc               *appcrypto.Encryptor
	archiveDir        string
}

func NewRelaymeCallbackHandler(db *gorm.DB, key, archiveDir string, notificationStore *notifications.Store) *RelaymeCallbackHandler {
	enc, err := appcrypto.New(key)
	if err != nil {
		panic(err)
	}
	return &RelaymeCallbackHandler{DB: db, NotificationStore: notificationStore, Notifier: notifications.NewService(notificationStore), enc: enc, archiveDir: archiveDir}
}

type relaymeCallback struct {
	EventID         string    `json:"event_id"`
	EventType       string    `json:"event_type"`
	Username        string    `json:"username"`
	OccurredAt      time.Time `json:"occurred_at"`
	Mailbox         string    `json:"mailbox"`
	FromAddress     string    `json:"from_address"`
	FromDisplayName string    `json:"from_display_name"`
	ToAddress       string    `json:"to_address"`
	Subject         string    `json:"subject"`
	SubmissionID    string    `json:"submission_id"`
	MailFrom        string    `json:"mail_from"`
	MessageID       string    `json:"message_id"`
	Recipient       string    `json:"recipient"`
	Status          string    `json:"status"`
	SMTPCode        *int      `json:"smtp_code"`
	EnhancedCode    string    `json:"enhanced_code"`
	Diagnostic      string    `json:"diagnostic"`
}

func verifyRelayme(method, path string, body []byte, timestamp, nonce, signature, secret string, now time.Time) error {
	if timestamp == "" || nonce == "" || signature == "" {
		return errors.New("missing signature header")
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || now.Sub(time.Unix(seconds, 0)) > 5*time.Minute || time.Unix(seconds, 0).Sub(now) > 5*time.Minute {
		return errors.New("invalid timestamp")
	}
	digest := sha256.Sum256(body)
	text := method + "\n" + path + "\n" + timestamp + "\n" + nonce + "\n" + hex.EncodeToString(digest[:])
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(text))
	got, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(mac.Sum(nil), got) {
		return errors.New("invalid signature")
	}
	return nil
}

func (h *RelaymeCallbackHandler) Receive(c *gin.Context) {
	var body []byte
	result := "accepted"
	status := http.StatusNoContent
	defer func() {
		log.Printf("[relayme-callback] method=%s path=%s query=%q status=%d result=%q params=%s",
			c.Request.Method, c.Request.URL.EscapedPath(), c.Request.URL.RawQuery, status, result, callbackLogValue(body))
	}()
	reject := func(code int, reason string) {
		status = code
		result = reason
		c.AbortWithStatus(code)
	}
	var box models.SiteMailbox
	var secret string
	var err error
	keyID := c.GetHeader("X-Relayme-Key-ID")
	if keyID == "" {
		reject(http.StatusUnauthorized, "missing key id")
		return
	}
	if err := h.DB.WithContext(c).Where("relayme_key_id = ? AND enabled = ?", keyID, true).First(&box).Error; err != nil || box.RelaymeSecret == "" {
		reject(http.StatusUnauthorized, "mailbox key not found or disabled")
		return
	}
	secret, err = h.enc.Decrypt(box.RelaymeSecret)
	if err != nil {
		reject(http.StatusServiceUnavailable, "unable to decrypt mailbox secret: "+err.Error())
		return
	}
	body, err = io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		reject(http.StatusBadRequest, "unable to read request body: "+err.Error())
		return
	}
	var event relaymeCallback
	if err := json.Unmarshal(body, &event); err != nil || event.EventID == "" || event.OccurredAt.IsZero() {
		reject(http.StatusBadRequest, "invalid event JSON or missing event_id/occurred_at")
		return
	}
	if event.EventID != c.GetHeader("X-Relayme-Event-ID") {
		reject(http.StatusBadRequest, "event id header does not match payload")
		return
	}
	path := c.Request.URL.EscapedPath()
	if err := verifyRelayme(c.Request.Method, path, body, c.GetHeader("X-Relayme-Timestamp"), c.GetHeader("X-Relayme-Nonce"), c.GetHeader("X-Relayme-Signature"), secret, time.Now()); err != nil {
		reject(http.StatusUnauthorized, "signature verification failed: "+err.Error())
		return
	}
	var existing models.RelaymeEvent
	if err := h.DB.WithContext(c).Where("event_id = ?", event.EventID).First(&existing).Error; err == nil {
		result = "duplicate event; acknowledged"
		c.Status(http.StatusNoContent)
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		reject(http.StatusServiceUnavailable, "failed to check duplicate event: "+err.Error())
		return
	}
	var message *models.EmailMessage
	if event.EventType == "" {
		if !strings.EqualFold(strings.TrimSpace(event.ToAddress), box.Email) {
			result = "ignored unconfigured inbound mailbox"
			c.Status(http.StatusNoContent)
			return
		}
		if !validRelaymeInbox(event, box.Email, c, h.DB) {
			reject(http.StatusBadRequest, "inbound event mailbox/address validation failed")
			return
		}
		message, err = h.fetchInbound(box, event)
		if err != nil {
			reject(http.StatusServiceUnavailable, "failed to fetch inbound message: "+err.Error())
			return
		}
	} else if event.EventType == "delivery_status" || strings.HasPrefix(event.EventType, "remote_dsn_") {
		if strings.HasPrefix(event.EventType, "remote_dsn_") && strings.TrimPrefix(event.EventType, "remote_dsn_") != event.Status {
			reject(http.StatusBadRequest, "delivery event type and status disagree")
			return
		}
		if event.SubmissionID == "" || event.MailFrom == "" || event.MessageID == "" || event.Recipient == "" || (event.Status != "success" && event.Status != "delayed" && event.Status != "failed") {
			reject(http.StatusBadRequest, "invalid delivery_status event fields")
			return
		}
		if !strings.EqualFold(strings.TrimSpace(event.MailFrom), box.Email) {
			result = "ignored unconfigured delivery sender"
			c.Status(http.StatusNoContent)
			return
		}
	} else {
		reject(http.StatusBadRequest, "unsupported event_type")
		return
	}
	record := models.RelaymeEvent{EventID: event.EventID, EventType: event.EventType, Payload: string(body), SubmissionID: event.SubmissionID, MailFrom: event.MailFrom, SMTPMessageID: event.MessageID, Recipient: event.Recipient, Status: event.Status, SMTPCode: event.SMTPCode, EnhancedCode: event.EnhancedCode, Diagnostic: event.Diagnostic, OccurredAt: event.OccurredAt}
	newInbound := false
	err = h.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		if message != nil {
			result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "provider_message_id"}}, DoNothing: true}).Create(message)
			if result.Error != nil {
				return result.Error
			}
			newInbound = result.RowsAffected == 1
			if result.RowsAffected == 0 {
				if err := tx.Where("provider_message_id = ?", *message.ProviderMessageID).First(message).Error; err != nil {
					return err
				}
			}
			record.MessageID = &message.ID
		}
		insert := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true}).Create(&record)
		if insert.Error != nil || insert.RowsAffected == 0 || (event.EventType != "delivery_status" && !strings.HasPrefix(event.EventType, "remote_dsn_")) {
			return insert.Error
		}
		return applyRelaymeDeliveryStatus(tx, event.SubmissionID, event.Recipient, event.Status, event.OccurredAt)
	})
	if err != nil {
		reject(http.StatusServiceUnavailable, "failed to persist callback event: "+err.Error())
		return
	}
	c.Status(http.StatusNoContent)
	if newInbound {
		go h.notifyInbound(*message)
	}
}

func (h *RelaymeCallbackHandler) notifyInbound(message models.EmailMessage) {
	if h.NotificationStore == nil || h.Notifier == nil {
		return
	}
	settings, err := h.NotificationStore.Load()
	if err != nil {
		log.Printf("inbound email %d notification settings load failed: %v", message.ID, err)
		return
	}
	if !settings.Feishu.Enabled && !settings.WeCom.Enabled && !settings.DingTalk.Enabled {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := h.Notifier.Send(ctx, inboundNotification(message, settings.AdminURL)); err != nil {
		log.Printf("inbound email %d robot notification failed: %v", message.ID, err)
	}
}

func inboundNotification(message models.EmailMessage, adminURL string) notifications.Message {
	text := strings.TrimSpace(message.TextBody)
	if runes := []rune(text); len(runes) > 2000 {
		text = string(runes[:2000]) + "…"
	}
	return notifications.Message{
		Title:    "新邮件",
		Fields:   []notifications.Field{{Label: "主题", Value: message.Subject}, {Label: "正文", Value: text}},
		Link:     strings.TrimRight(adminURL, "/") + "/email/inbox/" + strconv.FormatUint(uint64(message.ID), 10),
		LinkText: "查看邮件",
	}
}

func applyRelaymeDeliveryStatus(tx *gorm.DB, submissionID, recipient, status string, occurredAt time.Time) error {
	updates := map[string]interface{}{}
	switch status {
	case "success":
		updates["status"] = "sent"
		updates["sent_at"] = occurredAt
		updates["error_message"] = ""
	case "failed":
		updates["status"] = "failed"
	case "delayed":
		return nil
	default:
		return nil
	}
	return tx.Model(&models.MarketingDelivery{}).
		Where("submission_id = ? AND LOWER(email) = LOWER(?) AND status = ?", submissionID, recipient, "sending").
		Updates(updates).Error
}

func callbackLogValue(body []byte) string {
	if len(body) == 0 {
		return "<empty>"
	}
	return strconv.Quote(string(body))
}

func validRelaymeInbox(event relaymeCallback, boxEmail string, c *gin.Context, db *gorm.DB) bool {
	if event.Mailbox == "" || event.Username == "" || event.FromAddress == "" || event.ToAddress == "" {
		return false
	}
	to := strings.ToLower(strings.TrimSpace(event.ToAddress))
	if to != strings.ToLower(boxEmail) {
		return false
	}
	parts := strings.SplitN(to, "@", 2)
	if len(parts) != 2 || (!strings.EqualFold(parts[0], strings.TrimSpace(event.Username)) && !strings.EqualFold(to, strings.TrimSpace(event.Username))) {
		return false
	}
	publicURL, err := siteinfo.PublicURL(c, db)
	if err != nil {
		return false
	}
	parsed, err := url.Parse(publicURL)
	if err != nil {
		return false
	}
	domain := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	return parts[1] == domain
}

func (h *RelaymeCallbackHandler) fetchInbound(box models.SiteMailbox, event relaymeCallback) (*models.EmailMessage, error) {
	if box.IMAPHost == "" || box.IMAPPort < 1 {
		return nil, errors.New("IMAP unavailable")
	}
	password, err := h.enc.Decrypt(box.IMAPPassword)
	if err != nil {
		return nil, err
	}
	address := fmt.Sprintf("%s:%d", box.IMAPHost, box.IMAPPort)
	tlsConfig, err := relaymeIMAPTLSConfig(box)
	if err != nil {
		return nil, err
	}
	var client *imapclient.Client
	if box.IMAPEncryption == "tls" {
		client, err = imapclient.DialTLS(address, tlsConfig)
	} else if box.IMAPEncryption == "starttls" {
		client, err = imapclient.Dial(address)
		if err == nil {
			err = client.StartTLS(tlsConfig)
			if err != nil {
				client.Terminate()
				return nil, err
			}
		}
	} else {
		return nil, errors.New("IMAP requires TLS")
	}
	if err != nil {
		return nil, err
	}
	defer client.Logout()
	client.Timeout = 20 * time.Second
	if err := client.Login(box.IMAPUsername, password); err != nil {
		return nil, err
	}
	selected, err := client.Select(event.Mailbox, true)
	if err != nil {
		return nil, err
	}
	criteria := imap.NewSearchCriteria()
	criteria.Since = event.OccurredAt.Add(-48 * time.Hour)
	criteria.Before = event.OccurredAt.Add(48 * time.Hour)
	criteria.Header = map[string][]string{"From": {event.FromAddress}, "To": {event.ToAddress}}
	uids, err := client.UidSearch(criteria)
	if err != nil {
		return nil, err
	}
	if len(uids) > 200 {
		uids = uids[len(uids)-200:]
	}
	section := &imap.BodySectionName{Peek: true}
	var match []byte
	var matchUID uint32
	bestDelta := 31 * time.Minute
	ambiguous := false
	for _, uid := range uids {
		set := new(imap.SeqSet)
		set.AddNum(uid)
		messages := make(chan *imap.Message, 1)
		goErr := make(chan error, 1)
		go func() {
			goErr <- client.UidFetch(set, []imap.FetchItem{section.FetchItem(), imap.FetchUid, imap.FetchInternalDate}, messages)
		}()
		for item := range messages {
			reader := item.GetBody(section)
			if reader == nil {
				continue
			}
			raw, readErr := io.ReadAll(io.LimitReader(reader, 26<<20))
			if readErr != nil {
				continue
			}
			parsed, parseErr := mail.ReadMessage(bytes.NewReader(raw))
			if parseErr != nil {
				continue
			}
			from, fromErr := mail.ParseAddress(parsed.Header.Get("From"))
			if fromErr != nil {
				continue
			}
			toList, toErr := mail.ParseAddressList(parsed.Header.Get("To"))
			if toErr != nil {
				continue
			}
			toMatch := false
			for _, addr := range toList {
				if strings.EqualFold(addr.Address, event.ToAddress) {
					toMatch = true
				}
			}
			subject, _ := (&mime.WordDecoder{CharsetReader: charset.NewReaderLabel}).DecodeHeader(parsed.Header.Get("Subject"))
			if !strings.EqualFold(from.Address, event.FromAddress) || !toMatch || subject != event.Subject {
				continue
			}
			delta := item.InternalDate.Sub(event.OccurredAt)
			if delta < 0 {
				delta = -delta
			}
			if delta > 30*time.Minute {
				continue
			}
			if delta < bestDelta {
				ambiguous = match != nil && bestDelta-delta < time.Minute
				bestDelta, match, matchUID = delta, raw, uid
			} else if match != nil && delta-bestDelta < time.Minute {
				ambiguous = true
			}
		}
		if err := <-goErr; err != nil {
			return nil, err
		}
	}
	if match == nil {
		return nil, errors.New("email not found on IMAP")
	}
	if ambiguous {
		return nil, errors.New("ambiguous IMAP match")
	}
	key := fmt.Sprintf("imap:%d:%s:%d:%d", box.ID, event.Mailbox, selected.UidValidity, matchUID)
	hash := sha256.Sum256([]byte(key))
	filename := hex.EncodeToString(hash[:]) + ".eml"
	archiveRoot, err := filepath.Abs(h.archiveDir)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(archiveRoot, filename[:2], filename)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if err := writeMailArchive(path, match); err != nil {
		return nil, err
	}
	text, htmlBody := parseArchivedBody(match)
	if text == "" && htmlBody != "" {
		text = strings.TrimSpace(html.UnescapeString(bluemonday.StrictPolicy().Sanitize(htmlBody)))
	}
	name := event.FromDisplayName
	providerID := hex.EncodeToString(hash[:])
	return &models.EmailMessage{Folder: models.EmailFolderInbox, Direction: models.EmailDirectionInbound, ProviderMessageID: &providerID, RawFile: path, FromEmail: event.FromAddress, FromName: name, Subject: event.Subject, TextBody: text, ReceivedAt: &event.OccurredAt, Recipients: []models.EmailRecipient{{Email: event.ToAddress, Kind: "to"}}}, nil
}

func relaymeIMAPTLSConfig(box models.SiteMailbox) (*tls.Config, error) {
	cfg := &tls.Config{ServerName: box.IMAPHost, MinVersion: tls.VersionTLS12}
	if box.IMAPCertSHA256 == "" {
		return cfg, nil
	}
	expected, err := hex.DecodeString(box.IMAPCertSHA256)
	if err != nil || len(expected) != sha256.Size {
		return nil, errors.New("invalid IMAP certificate SHA-256 fingerprint")
	}
	// A pinned leaf certificate is the trust anchor for this mailbox. The
	// default CA and hostname check remains active when no pin is configured.
	cfg.InsecureSkipVerify = true
	cfg.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return errors.New("IMAP server did not present a certificate")
		}
		cert := state.PeerCertificates[0]
		actual := sha256.Sum256(cert.Raw)
		if subtle.ConstantTimeCompare(actual[:], expected) != 1 {
			return errors.New("IMAP certificate SHA-256 fingerprint mismatch")
		}
		now := time.Now()
		if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
			return errors.New("IMAP certificate is outside its validity period")
		}
		return nil
	}
	return cfg, nil
}

func writeMailArchive(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".mail-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func loadArchivedEmail(message *models.EmailMessage) error {
	raw, err := os.ReadFile(message.RawFile)
	if err != nil {
		return err
	}
	images := make(map[string]string)
	text, html := parseArchivedContent(raw, images)
	message.TextBody = text
	html, allowed := embedArchivedImages(html, images)
	policy := bluemonday.UGCPolicy()
	policy.AllowURLSchemeWithCustomPolicy("data", func(value *url.URL) bool {
		_, ok := allowed[value.String()]
		return ok
	})
	message.HTMLBody = policy.Sanitize(html)
	return nil
}

func parseArchivedBody(raw []byte) (string, string) {
	return parseArchivedContent(raw, nil)
}

func parseArchivedContent(raw []byte, images map[string]string) (string, string) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return "", ""
	}
	return readMailPart(msg.Header.Get("Content-Type"), msg.Header.Get("Content-Transfer-Encoding"), msg.Header.Get("Content-ID"), msg.Body, images, 0)
}

func readMailPart(contentType, transfer, contentID string, body io.Reader, images map[string]string, depth int) (string, string) {
	if depth > 8 {
		return "", ""
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = "text/plain"
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		reader := multipart.NewReader(body, params["boundary"])
		var text, html string
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			if strings.HasPrefix(strings.ToLower(part.Header.Get("Content-Disposition")), "attachment") && part.Header.Get("Content-ID") == "" {
				part.Close()
				continue
			}
			t, h := readMailPart(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"), part.Header.Get("Content-ID"), part, images, depth+1)
			if text == "" {
				text = t
			}
			if html == "" {
				html = h
			}
			part.Close()
		}
		return text, html
	}
	var decoded io.Reader = body
	switch strings.ToLower(strings.TrimSpace(transfer)) {
	case "base64":
		decoded = base64.NewDecoder(base64.StdEncoding, body)
	case "quoted-printable":
		decoded = quotedprintable.NewReader(body)
	}
	if label := params["charset"]; label != "" {
		if reader, err := charset.NewReaderLabel(label, decoded); err == nil {
			decoded = reader
		}
	}
	if images != nil && contentID != "" && strings.HasPrefix(mediaType, "image/") && len(images) < 10 {
		value, err := io.ReadAll(io.LimitReader(decoded, (2<<20)+1))
		if err == nil && len(value) <= 2<<20 && http.DetectContentType(value) == mediaType {
			switch mediaType {
			case "image/png", "image/jpeg", "image/gif", "image/webp":
				images[strings.ToLower(strings.Trim(contentID, " <>"))] = "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(value)
			}
		}
		return "", ""
	}
	value, err := io.ReadAll(io.LimitReader(decoded, 10<<20))
	if err != nil {
		return "", ""
	}
	if mediaType == "text/plain" {
		return string(value), ""
	}
	if mediaType == "text/html" {
		return "", string(value)
	}
	return "", ""
}

func embedArchivedImages(body string, images map[string]string) (string, map[string]struct{}) {
	allowed := make(map[string]struct{})
	if body == "" || len(images) == 0 {
		return body, allowed
	}
	fragment, err := xhtml.ParseFragment(strings.NewReader(body), &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"})
	if err != nil {
		return body, allowed
	}
	var visit func(*xhtml.Node)
	visit = func(node *xhtml.Node) {
		if node.Type == xhtml.ElementNode && node.Data == "img" {
			for i := range node.Attr {
				attr := &node.Attr[i]
				if attr.Key != "src" || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(attr.Val)), "cid:") {
					continue
				}
				id, err := url.PathUnescape(strings.TrimSpace(attr.Val[4:]))
				if err != nil {
					continue
				}
				if data, ok := images[strings.ToLower(strings.Trim(id, " <>"))]; ok {
					attr.Val = data
					allowed[data] = struct{}{}
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	var output strings.Builder
	for _, node := range fragment {
		visit(node)
		if err := xhtml.Render(&output, node); err != nil {
			return body, map[string]struct{}{}
		}
	}
	return output.String(), allowed
}
