package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const attachmentMail = "From: sender@example.com\r\nTo: inbox@example.com\r\nSubject: Attachments\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=demo\r\n\r\n" +
	"--demo\r\nContent-Type: text/html\r\n\r\n<p>Body <img src=\"cid:logo\"></p>\r\n" +
	"--demo\r\nContent-Type: image/gif\r\nContent-ID: <logo>\r\nContent-Transfer-Encoding: base64\r\n\r\nR0lGODlhAQABAAD/ACwAAAAAAQABAAACAUwAOw==\r\n" +
	"--demo\r\nContent-Type: image/webp; name=photo.webp\r\nContent-Disposition: attachment; filename=photo.webp\r\nContent-Transfer-Encoding: base64\r\n\r\ndGVzdC1maWxl\r\n--demo--\r\n"

func TestArchivedAttachmentsExcludeCIDAndDecodeFile(t *testing.T) {
	attachments, err := archivedAttachments([]byte(attachmentMail))
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 || attachments[0].Name != "photo.webp" || string(attachments[0].Data) != "test-file" || attachments[0].Index != 0 {
		t.Fatalf("unexpected attachments: %+v", attachments)
	}
}

func TestArchivedAttachmentsDecodeFoldedBase64(t *testing.T) {
	raw := strings.Replace(attachmentMail, "dGVzdC1maWxl", " dGVz\r\n dC1m\t aWxl", 1)
	attachments, err := archivedAttachments([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 || string(attachments[0].Data) != "test-file" {
		t.Fatalf("unexpected attachments: %+v", attachments)
	}
}

func TestInboxAttachmentDownloadUsesSafeHeaders(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.EmailMessage{}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "mail.eml")
	if err := os.WriteFile(path, []byte(attachmentMail), 0600); err != nil {
		t.Fatal(err)
	}
	message := models.EmailMessage{Folder: models.EmailFolderInbox, Direction: models.EmailDirectionInbound, RawFile: path, FromEmail: "sender@example.com", Subject: "Attachments"}
	if err := db.Create(&message).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("ctx.roles", []string{"admin"}); c.Next() })
	router.GET("/inbox/:id/attachments/:index", NewEmailInboxHandler(db).DownloadAttachment)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/inbox/1/attachments/0", nil))
	if response.Code != http.StatusOK || response.Body.String() != "test-file" || response.Header().Get("Content-Type") != "application/octet-stream" || !strings.Contains(response.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("unsafe download response: status=%d headers=%v body=%q", response.Code, response.Header(), response.Body.String())
	}
	missing := httptest.NewRecorder()
	router.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/inbox/1/attachments/1", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing attachment status = %d", missing.Code)
	}
}

func TestSafeAttachmentName(t *testing.T) {
	if got := safeAttachmentName("../folder\\evil\r\n.html"); got != "evil.html" {
		t.Fatalf("unsafe name = %q", got)
	}
}
