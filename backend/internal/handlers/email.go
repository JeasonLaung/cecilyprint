package handlers

import (
	"errors"
	"html"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/priceupdates"
	"gorm.io/gorm"
)

type EmailHandler struct {
	Mailer *priceupdates.EmailMailer
}

func NewEmailHandler(db *gorm.DB, cfg *config.Config) *EmailHandler {
	return &EmailHandler{Mailer: priceupdates.NewEmailMailer(db, cfg)}
}

func (h *EmailHandler) GetSettings(c *gin.Context) {
	settings, err := h.Mailer.Settings()
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, settings)
}

func (h *EmailHandler) UpdateSettings(c *gin.Context) {
	var body priceupdates.EmailSettings
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	settings, err := h.Mailer.Save(body)
	if err != nil {
		if errors.Is(err, priceupdates.ErrInvalidEmailSettings) {
			BadRequest(c, strings.TrimPrefix(err.Error(), priceupdates.ErrInvalidEmailSettings.Error()+": "))
			return
		}
		Internal(c, err)
		return
	}
	OK(c, settings)
}

func (h *EmailHandler) SendTest(c *gin.Context) {
	var body struct {
		To string `json:"to" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "请输入测试收件邮箱")
		return
	}
	body.To = strings.TrimSpace(body.To)
	address, err := mail.ParseAddress(body.To)
	if err != nil || address.Address != body.To {
		BadRequest(c, "测试收件邮箱格式不正确")
		return
	}
	if !h.Mailer.Ready() {
		BadRequest(c, "请先保存完整的邮箱配置")
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05 MST")
	message := priceupdates.Message{
		To:      body.To,
		Subject: "邮箱配置测试邮件",
		HTML: `<div style="font-family:Arial,sans-serif;max-width:600px;margin:auto;padding:32px;color:#172033">` +
			`<h2 style="margin:0 0 16px">邮箱配置成功</h2>` +
			`<p>这是一封来自 Starpleats 后台的测试邮件。</p>` +
			`<p style="color:#667085">发送时间：` + html.EscapeString(now) + `</p></div>`,
	}
	if err := h.Mailer.Send(message); err != nil {
		Err(c, http.StatusBadGateway, 502, "测试邮件发送失败："+err.Error())
		return
	}
	OK(c, gin.H{"sent": true, "to": body.To})
}
