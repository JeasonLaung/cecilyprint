package handlers

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/notifications"
)

type NotificationSettingsHandler struct {
	Store   *notifications.Store
	Service *notifications.Service
}

func NewNotificationSettingsHandler(store *notifications.Store) *NotificationSettingsHandler {
	return &NotificationSettingsHandler{Store: store, Service: notifications.NewService(store)}
}

func (h *NotificationSettingsHandler) Get(c *gin.Context) {
	settings, err := h.Store.Settings()
	if err != nil {
		Internal(c, err)
		return
	}
	OK(c, settings)
}

func (h *NotificationSettingsHandler) Update(c *gin.Context) {
	var body notifications.Settings
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	settings, err := h.Store.Save(body)
	if err != nil {
		if errors.Is(err, notifications.ErrInvalidSettings) {
			BadRequest(c, strings.TrimPrefix(err.Error(), notifications.ErrInvalidSettings.Error()+": "))
			return
		}
		Internal(c, err)
		return
	}
	OK(c, settings)
}

func (h *NotificationSettingsHandler) Test(c *gin.Context) {
	var body struct {
		Platform string `json:"platform" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "请选择测试通道")
		return
	}
	if err := h.Service.Test(c.Request.Context(), strings.ToLower(strings.TrimSpace(body.Platform))); err != nil {
		BadRequest(c, "测试通知发送失败: "+err.Error())
		return
	}
	OK(c, gin.H{"sent": true, "platform": body.Platform})
}
