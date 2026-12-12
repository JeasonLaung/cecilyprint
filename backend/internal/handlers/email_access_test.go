package handlers

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestVisibleEmailMessagesRespectsMailboxBindings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.EmailMessage{}, &models.EmailRecipient{}, &models.SiteMailbox{}, &models.SiteMailboxBinding{}); err != nil {
		t.Fatal(err)
	}
	mailbox := models.SiteMailbox{Email: "inbox@example.com", Provider: "smtp", Enabled: true}
	if err := db.Create(&mailbox).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.SiteMailboxBinding{MailboxID: mailbox.ID, UserID: 7}).Error; err != nil {
		t.Fatal(err)
	}
	inbound := models.EmailMessage{Folder: models.EmailFolderInbox, Direction: models.EmailDirectionInbound, FromEmail: "sender@example.com", Subject: "private"}
	owned := models.EmailMessage{Folder: models.EmailFolderSent, Direction: models.EmailDirectionOutbound, CreatedByUserID: 7, FromEmail: "inbox@example.com", Subject: "owned"}
	other := models.EmailMessage{Folder: models.EmailFolderSent, Direction: models.EmailDirectionOutbound, CreatedByUserID: 8, FromEmail: "inbox@example.com", Subject: "other"}
	for _, message := range []*models.EmailMessage{&inbound, &owned, &other} {
		if err := db.Create(message).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.EmailRecipient{MessageID: inbound.ID, Email: mailbox.Email, Kind: "to"}).Error; err != nil {
		t.Fatal(err)
	}
	idsFor := func(userID uint, roles []string) []uint {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set(middleware.ContextUserID, userID)
		c.Set(middleware.ContextRoles, roles)
		var messages []models.EmailMessage
		if err := visibleEmailMessages(c, db).Order("email_messages.id").Find(&messages).Error; err != nil {
			t.Fatal(err)
		}
		ids := make([]uint, 0, len(messages))
		for _, message := range messages {
			ids = append(ids, message.ID)
		}
		return ids
	}
	if got := idsFor(7, nil); len(got) != 2 || got[0] != inbound.ID || got[1] != owned.ID {
		t.Fatalf("bound user sees %v", got)
	}
	if got := idsFor(8, nil); len(got) != 1 || got[0] != other.ID {
		t.Fatalf("unbound user sees %v", got)
	}
	if got := idsFor(9, []string{"admin"}); len(got) != 3 {
		t.Fatalf("admin sees %v", got)
	}
}
