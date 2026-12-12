package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"github.com/jeason/starpleats/internal/geoip"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/notifications"
	"gorm.io/gorm"
)

type InquiryHandler struct {
	DB                *gorm.DB
	Redis             *redis.Client
	Captcha           *FormCaptchaHandler
	NotificationStore *notifications.Store
	Notifier          notifications.Sender
	Files             *FileHandler
}

func NewInquiryHandler(db *gorm.DB, client *redis.Client, stores ...*notifications.Store) *InquiryHandler {
	handler := &InquiryHandler{DB: db, Redis: client}
	if len(stores) > 0 && stores[0] != nil {
		handler.NotificationStore = stores[0]
		handler.Notifier = notifications.NewService(stores[0])
	}
	return handler
}

var reserveInquiryScript = redis.NewScript(`
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[2])
local count = redis.call('ZCARD', KEYS[1])
if count >= tonumber(ARGV[4]) then
  local oldest = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
  return {0, math.max(1000, tonumber(oldest[2]) + tonumber(ARGV[3]) - tonumber(ARGV[1]))}
end
redis.call('ZADD', KEYS[1], ARGV[1], ARGV[5])
redis.call('PEXPIRE', KEYS[1], ARGV[3])
return {1, 0}
`)

type inquiryInput struct {
	Name        string `json:"name"`
	Email       string `json:"email"`
	Phone       string `json:"phone"`
	WhatsApp    string `json:"whatsapp"`
	Message     string `json:"message"`
	Locale      string `json:"locale"`
	InquiryType string `json:"inquiry_type"`
	Website     string `json:"website"`
	CaptchaID   string `json:"captcha_id"`
	CaptchaCode string `json:"captcha_code"`
}

var inquiryEmail = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]{2,}$`)
var dangerousInquiry = regexp.MustCompile(`(?i)<\s*/?\s*(script|style|iframe|object|embed|form|svg|img)|javascript\s*:|on[a-z]+\s*=|\b(drop\s+table|union\s+select|insert\s+into|<\s*script)`)
var inquiryMarkup = regexp.MustCompile(`<[^>]*>`)

const inquiryGeoTimeout = 5 * time.Second

var inquiryGeoClient = &http.Client{Timeout: inquiryGeoTimeout}

func normalizeInquiryType(value string) string {
	switch value {
	case "wholesale", "cooperation", "other":
		return value
	}
	return "wholesale"
}

func inquiryTypeLabel(value string) string {
	switch normalizeInquiryType(value) {
	case "cooperation":
		return "长期合作"
	case "other":
		return "其他"
	default:
		return "批发采购"
	}
}

func cleanInquiry(value string, max int) string {
	value = strings.TrimSpace(html.UnescapeString(value))
	value = regexp.MustCompile(`[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]`).ReplaceAllString(value, "")
	if len([]rune(value)) > max {
		value = string([]rune(value)[:max])
	}
	return value
}

func (h *InquiryHandler) reserveSuccessSlot(c *gin.Context, ip string) (string, string, int64, bool) {
	if h.Redis == nil {
		return "", "", 0, false
	}
	sum := sha256.Sum256([]byte(ip))
	key := "inquiry:success:" + hex.EncodeToString(sum[:])
	now := time.Now().UnixMilli()
	window := time.Hour.Milliseconds()
	member := strconv.FormatInt(now, 10) + ":" + uuid.NewString()
	result, err := reserveInquiryScript.Run(c.Request.Context(), h.Redis, []string{key}, now, now-window, window, 3, member).Int64Slice()
	if err != nil || len(result) != 2 {
		return "", "", 0, false
	}
	return key, member, result[1], result[0] == 1
}

// CreatePublic accepts JSON and bounded multipart image attachments.
func (h *InquiryHandler) CreatePublic(c *gin.Context) {
	var in inquiryInput
	var files []*multipart.FileHeader
	if strings.HasPrefix(c.ContentType(), "multipart/form-data") {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 7*1024*1024)
		if err := c.Request.ParseMultipartForm(7 * 1024 * 1024); err != nil {
			BadRequest(c, "Invalid upload (maximum 3 images, 2MB each).")
			return
		}
		defer c.Request.MultipartForm.RemoveAll()
		if err := json.Unmarshal([]byte(c.PostForm("payload")), &in); err != nil {
			BadRequest(c, "Invalid inquiry.")
			return
		}
		for key, entries := range c.Request.MultipartForm.File {
			if key != "images" {
				BadRequest(c, "Only image attachments are allowed.")
				return
			}
			files = append(files, entries...)
		}
		if err := validateInquiryImages(files); err != nil {
			BadRequest(c, err.Error())
			return
		}
	} else {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32*1024)
		if err := c.ShouldBindJSON(&in); err != nil {
			BadRequest(c, "Please submit a valid inquiry.")
			return
		}
	}
	// Honeypot fields are silently accepted to avoid teaching bots the rule.
	if strings.TrimSpace(in.Website) != "" {
		c.JSON(http.StatusAccepted, R{Code: 0, Message: "received", Data: gin.H{"received": true}})
		return
	}
	in.Name, in.Email, in.Phone, in.WhatsApp, in.Message, in.Locale, in.InquiryType = cleanInquiry(in.Name, 120), cleanInquiry(in.Email, 190), cleanInquiry(in.Phone, 40), cleanInquiry(in.WhatsApp, 40), cleanInquiry(in.Message, 5000), cleanInquiry(in.Locale, 8), cleanInquiry(in.InquiryType, 16)
	if in.Name == "" || len([]rune(in.Name)) < 2 || !inquiryEmail.MatchString(in.Email) || in.Message == "" {
		BadRequest(c, "Please check your name, email and inquiry.")
		return
	}
	allInput := in.Name + " " + in.Email + " " + in.Phone + " " + in.WhatsApp + " " + in.Message
	if dangerousInquiry.MatchString(allInput) || inquiryMarkup.MatchString(allInput) {
		BadRequest(c, "Your inquiry contains unsupported content.")
		return
	}
	clientIP := c.ClientIP()
	key, member, retryMs, allowed := h.reserveSuccessSlot(c, clientIP)
	if key == "" {
		c.JSON(http.StatusServiceUnavailable, R{Code: 503, Message: "Inquiry protection is temporarily unavailable. Please try again shortly."})
		return
	}
	if !allowed {
		retryAfter := (retryMs + 999) / 1000
		c.Header("Retry-After", strconv.FormatInt(retryAfter, 10))
		c.JSON(http.StatusTooManyRequests, R{Code: 429, Message: "You have reached the limit of 3 inquiries per hour. Please try again later."})
		return
	}
	switch in.Locale {
	case "en", "de", "fr", "es", "nl":
	default:
		in.Locale = "en"
	}
	// Older clients and general contact links remain wholesale enquiries by default.
	in.InquiryType = normalizeInquiryType(in.InquiryType)
	row := models.Inquiry{Name: in.Name, Email: in.Email, Phone: in.Phone, WhatsApp: in.WhatsApp, Message: in.Message, Locale: in.Locale, InquiryType: in.InquiryType, SourceIP: clientIP, Status: "pending"}
	if err := h.saveInquiryWithImages(c, &row, files); err != nil {
		_ = h.Redis.ZRem(c.Request.Context(), key, member).Err()
		Internal(c, err)
		return
	}
	go h.enrichAndNotifyInquiry(row, clientIP)
	c.JSON(http.StatusAccepted, R{Code: 0, Message: "received", Data: gin.H{"received": true}})
}

// enrichAndNotifyInquiry waits for IP enrichment before sending the notification,
// without delaying the inquiry response.
func (h *InquiryHandler) enrichAndNotifyInquiry(row models.Inquiry, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), inquiryGeoTimeout)
	defer cancel()
	location, ok := geoip.Lookup(ctx, inquiryGeoClient, geoip.DefaultEndpoint, ip)
	if ok {
		row.SourceContinent = location.Continent
		row.SourceCountry = location.Country
		row.SourceRegion = location.City
		if err := h.DB.Model(&models.Inquiry{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
			"source_continent": location.Continent,
			"source_country":   location.Country,
			"source_region":    location.City,
		}).Error; err != nil {
			log.Printf("inquiry %d source enrichment save failed: %v", row.ID, err)
		}
	}
	h.notifyInquiry(row)
}

func (h *InquiryHandler) notifyInquiry(row models.Inquiry) {
	if h.NotificationStore == nil || h.Notifier == nil {
		return
	}
	settings, err := h.NotificationStore.Load()
	if err != nil {
		log.Printf("inquiry %d notification settings load failed: %v", row.ID, err)
		return
	}
	if !settings.Feishu.Enabled && !settings.WeCom.Enabled && !settings.DingTalk.Enabled {
		return
	}
	title := "新批发采购询盘"
	switch row.InquiryType {
	case "cooperation":
		title = "新长期合作询盘"
	case "other":
		title = "新其他类型询盘"
	}
	fields := []notifications.Field{
		{Label: "时间", Value: row.CreatedAt.Format("2006-01-02 15:04:05 MST")},
		{Label: "联系人", Value: row.Name},
		{Label: "WhatsApp / 手机", Value: joinedContact(row.WhatsApp, row.Phone)},
		{Label: "邮箱", Value: row.Email},
		{Label: "类别", Value: inquiryTypeLabel(row.InquiryType)},
		{Label: "地区", Value: sourceLocationLabel(row)},
		{Label: "内容", Value: row.Message},
	}
	message := notifications.Message{
		Title: title, Fields: fields,
		Link:     settings.AdminURL + "/operations/inquiries/" + strconv.FormatUint(uint64(row.ID), 10),
		LinkText: "查看询盘详情",
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := h.Notifier.Send(ctx, message); err != nil {
			log.Printf("inquiry %d robot notification failed: %v", row.ID, err)
		}
	}()
}

func joinedContact(whatsApp, phone string) string {
	items := make([]string, 0, 2)
	if strings.TrimSpace(whatsApp) != "" {
		items = append(items, "WhatsApp: "+whatsApp)
	}
	if strings.TrimSpace(phone) != "" {
		items = append(items, "手机: "+phone)
	}
	return strings.Join(items, " / ")
}

func sourceLocationLabel(row models.Inquiry) string {
	return geoip.LabelZH(geoip.Location{Continent: row.SourceContinent, Country: row.SourceCountry, City: row.SourceRegion})
}

type inquiryStatusInput struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

func (h *InquiryHandler) List(c *gin.Context) {
	page, size := Page(c)
	var rows []models.Inquiry
	var total int64
	tx := h.DB.Model(&models.Inquiry{})
	if status := c.Query("status"); status == "pending" || status == "processed" {
		tx = tx.Where("status = ?", status)
	}
	if q := cleanInquiry(c.Query("q"), 190); q != "" {
		like := "%" + q + "%"
		tx = tx.Where("name LIKE ? OR email LIKE ? OR message LIKE ?", like, like, like)
	}
	tx.Count(&total)
	if err := tx.Order("created_at DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

func (h *InquiryHandler) Get(c *gin.Context) {
	var row models.Inquiry
	if err := h.DB.First(&row, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			NotFound(c, "inquiry not found")
			return
		}
		Internal(c, err)
		return
	}
	row.SourceLocation = sourceLocationLabel(row)
	var attachments []models.FileAsset
	if err := h.DB.Where("path LIKE ?", fmt.Sprintf("inquiries/%d/%%", row.ID)).Find(&attachments).Error; err != nil {
		Internal(c, err)
		return
	}
	row.Attachments = attachments
	OK(c, row)
}
func (h *InquiryHandler) UpdateStatus(c *gin.Context) { h.update(c, strings.Split(c.Param("id"), ",")) }
func (h *InquiryHandler) BatchUpdateStatus(c *gin.Context) {
	var body struct {
		IDs    []uint `json:"ids"`
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.IDs) == 0 {
		BadRequest(c, "Please select at least one inquiry.")
		return
	}
	ids := make([]string, len(body.IDs))
	for i, id := range body.IDs {
		ids[i] = strconv.FormatUint(uint64(id), 10)
	}
	h.applyStatus(c, ids, body.Status, body.Note)
}
func (h *InquiryHandler) update(c *gin.Context, ids []string) {
	var body inquiryStatusInput
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "Invalid inquiry status.")
		return
	}
	h.applyStatus(c, ids, body.Status, body.Note)
}
func (h *InquiryHandler) applyStatus(c *gin.Context, ids []string, status, rawNote string) {
	if status != "pending" && status != "processed" {
		BadRequest(c, "Invalid inquiry status.")
		return
	}
	note := cleanInquiry(rawNote, 2000)
	user := middleware.FromContext(c)
	now := time.Now()
	// Keep the latest operator for both processing and reopening actions.
	updates := map[string]interface{}{"status": status, "note": note, "processed_by": user.ID, "operator": user.Username, "processed_at": now}
	result := h.DB.Model(&models.Inquiry{}).Where("id IN ?", ids).Updates(updates)
	if result.Error != nil {
		Internal(c, result.Error)
		return
	}
	OK(c, gin.H{"updated": result.RowsAffected})
}
