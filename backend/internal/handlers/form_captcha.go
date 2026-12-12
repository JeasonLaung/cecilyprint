package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dchest/captcha"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	appcrypto "github.com/jeason/starpleats/internal/crypto"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const formCaptchaSettingKey = "security.form_captcha_mode"
const formCaptchaTTL = 2 * time.Minute
const recaptchaVerifyURL = "https://www.google.com/recaptcha/api/siteverify"

const (
	v2SiteKey      = "security.recaptcha_v2_site_key"
	v2SecretKey    = "security.recaptcha_v2_secret_key"
	v3SiteKey      = "security.recaptcha_v3_site_key"
	v3SecretKey    = "security.recaptcha_v3_secret_key"
	v3ThresholdKey = "security.recaptcha_v3_threshold"
)

var captchaIDPattern = regexp.MustCompile(`^[a-f0-9-]{36}$`)

var saveCaptcha = redis.NewScript(`
redis.call('HSET', KEYS[1], 'answer', ARGV[1], 'attempts', 0)
redis.call('PEXPIRE', KEYS[1], ARGV[2])
return 1
`)

var checkCaptcha = redis.NewScript(`
local answer = redis.call('HGET', KEYS[1], 'answer')
if not answer then return 0 end
local attempts = redis.call('HINCRBY', KEYS[1], 'attempts', 1)
if attempts >= 3 then redis.call('DEL', KEYS[1]) end
if answer ~= ARGV[1] then return 0 end
redis.call('DEL', KEYS[1])
return 1
`)

type FormCaptchaHandler struct {
	DB            *gorm.DB
	Redis         *redis.Client
	EncryptionKey string
	HTTPClient    *http.Client
	VerifyURL     string
}

type captchaSettings struct {
	Mode               string  `json:"mode"`
	V2SiteKey          string  `json:"v2_site_key"`
	V2SecretKey        string  `json:"v2_secret_key,omitempty"`
	V2SecretConfigured bool    `json:"v2_secret_configured"`
	V3SiteKey          string  `json:"v3_site_key"`
	V3SecretKey        string  `json:"v3_secret_key,omitempty"`
	V3SecretConfigured bool    `json:"v3_secret_configured"`
	V3Threshold        float64 `json:"v3_threshold"`
}

type recaptchaVerification struct {
	Success  bool    `json:"success"`
	Hostname string  `json:"hostname"`
	Action   string  `json:"action"`
	Score    float64 `json:"score"`
}

func (h *FormCaptchaHandler) settings(ctx context.Context) (captchaSettings, error) {
	s := captchaSettings{Mode: "off", V3Threshold: 0.5}
	var rows []models.SEOSetting
	keys := []string{formCaptchaSettingKey, v2SiteKey, v2SecretKey, v3SiteKey, v3SecretKey, v3ThresholdKey}
	if err := h.DB.WithContext(ctx).Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return s, err
	}
	for _, row := range rows {
		switch row.Key {
		case formCaptchaSettingKey:
			s.Mode = row.Value
		case v2SiteKey:
			s.V2SiteKey = row.Value
		case v2SecretKey:
			s.V2SecretConfigured = row.Encrypted != ""
		case v3SiteKey:
			s.V3SiteKey = row.Value
		case v3SecretKey:
			s.V3SecretConfigured = row.Encrypted != ""
		case v3ThresholdKey:
			if n, err := strconv.ParseFloat(row.Value, 64); err == nil && n >= 0 && n <= 1 {
				s.V3Threshold = n
			}
		}
	}
	if s.Mode != "off" && s.Mode != "image" && s.Mode != "recaptcha_v2" && s.Mode != "recaptcha_v3" {
		return s, errors.New("unsupported form captcha setting")
	}
	return s, nil
}

func (h *FormCaptchaHandler) mode(ctx context.Context) (string, error) {
	s, err := h.settings(ctx)
	return s.Mode, err
}

func (h *FormCaptchaHandler) PublicConfig(c *gin.Context) {
	s, err := h.settings(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	OK(c, gin.H{"mode": s.Mode, "site_key": map[string]string{"recaptcha_v2": s.V2SiteKey, "recaptcha_v3": s.V3SiteKey}[s.Mode]})
}

func (h *FormCaptchaHandler) GetSettings(c *gin.Context) {
	s, err := h.settings(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	OK(c, s)
}

func (h *FormCaptchaHandler) UpdateSettings(c *gin.Context) {
	var body captchaSettings
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, "Invalid security settings.")
		return
	}
	if body.Mode != "off" && body.Mode != "image" && body.Mode != "recaptcha_v2" && body.Mode != "recaptcha_v3" {
		BadRequest(c, "Select a valid verification mode.")
		return
	}
	body.V2SecretKey = strings.TrimSpace(body.V2SecretKey)
	body.V3SecretKey = strings.TrimSpace(body.V3SecretKey)
	if body.V3Threshold < 0 || body.V3Threshold > 1 {
		BadRequest(c, "v3 threshold must be between 0 and 1.")
		return
	}
	current, err := h.settings(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	if body.Mode == "recaptcha_v2" && (strings.TrimSpace(body.V2SiteKey) == "" || (body.V2SecretKey == "" && !current.V2SecretConfigured)) {
		BadRequest(c, "reCAPTCHA v2 site key and secret key are required.")
		return
	}
	if body.Mode == "recaptcha_v3" && (strings.TrimSpace(body.V3SiteKey) == "" || (body.V3SecretKey == "" && !current.V3SecretConfigured)) {
		BadRequest(c, "reCAPTCHA v3 site key and secret key are required.")
		return
	}
	enc, err := appcrypto.New(h.EncryptionKey)
	if err != nil {
		Internal(c, err)
		return
	}
	write := func(tx *gorm.DB, key, value string, secret bool) error {
		row := models.SEOSetting{Key: key, Group: "security", IsSecret: secret, Value: value}
		if secret {
			row.Value = ""
			row.Encrypted, err = enc.Encrypt(value)
			if err != nil {
				return err
			}
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.Assignments(map[string]interface{}{"value": row.Value, "encrypted": row.Encrypted, "is_secret": secret, "group_name": "security", "deleted_at": nil, "updated_at": time.Now()})}).Create(&row).Error
	}
	err = h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := write(tx, formCaptchaSettingKey, body.Mode, false); err != nil {
			return err
		}
		for _, pair := range [][2]string{{v2SiteKey, strings.TrimSpace(body.V2SiteKey)}, {v3SiteKey, strings.TrimSpace(body.V3SiteKey)}, {v3ThresholdKey, strconv.FormatFloat(body.V3Threshold, 'f', 2, 64)}} {
			if err := write(tx, pair[0], pair[1], false); err != nil {
				return err
			}
		}
		if body.V2SecretKey != "" {
			if err := write(tx, v2SecretKey, strings.TrimSpace(body.V2SecretKey), true); err != nil {
				return err
			}
		}
		if body.V3SecretKey != "" {
			if err := write(tx, v3SecretKey, strings.TrimSpace(body.V3SecretKey), true); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		Internal(c, err)
		return
	}
	h.GetSettings(c)
}

func (h *FormCaptchaHandler) secret(ctx context.Context, key string) (string, error) {
	var row models.SEOSetting
	if err := h.DB.WithContext(ctx).Where("`key` = ?", key).First(&row).Error; err != nil {
		return "", err
	}
	enc, err := appcrypto.New(h.EncryptionKey)
	if err != nil {
		return "", err
	}
	return enc.Decrypt(row.Encrypted)
}

// Require protects browser form submissions. The request body is restored for the destination handler.
func (h *FormCaptchaHandler) Require(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		s, err := h.settings(c.Request.Context())
		if err != nil {
			Internal(c, err)
			c.Abort()
			return
		}
		if s.Mode == "off" {
			c.Next()
			return
		}
		var body []byte
		if action == "inquiry" && strings.HasPrefix(c.ContentType(), "multipart/form-data") {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 7*1024*1024)
			if err := c.Request.ParseMultipartForm(7 * 1024 * 1024); err != nil {
				BadRequest(c, "Invalid upload.")
				c.Abort()
				return
			}
			defer c.Request.MultipartForm.RemoveAll()
			body = []byte(c.PostForm("payload"))
		} else {
			var err error
			body, err = io.ReadAll(io.LimitReader(c.Request.Body, 32*1024+1))
			if err != nil {
				BadRequest(c, "Invalid form body.")
				c.Abort()
				return
			}
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
		}
		if len(body) > 32*1024 {
			BadRequest(c, "Invalid form body.")
			c.Abort()
			return
		}
		var proof struct {
			ID    string `json:"captcha_id"`
			Code  string `json:"captcha_code"`
			Token string `json:"recaptcha_token"`
		}
		if err := json.Unmarshal(body, &proof); err != nil {
			BadRequest(c, "Invalid form body.")
			c.Abort()
			return
		}
		valid := false
		if s.Mode == "image" {
			valid, err = h.Verify(c.Request.Context(), proof.ID, proof.Code)
		} else {
			valid, err = h.verifyGoogle(c, s, action, proof.Token)
		}
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, R{Code: 503, Message: "Verification is temporarily unavailable."})
			c.Abort()
			return
		}
		if !valid {
			c.JSON(http.StatusBadRequest, R{Code: 400, Message: "Verification failed or expired.", Data: gin.H{"reason": "captcha_invalid"}})
			c.Abort()
			return
		}
		c.Next()
	}
}

func (h *FormCaptchaHandler) verifyGoogle(c *gin.Context, s captchaSettings, action, token string) (bool, error) {
	if token == "" || len(token) > 4096 {
		return false, nil
	}
	key := v2SecretKey
	if s.Mode == "recaptcha_v3" {
		key = v3SecretKey
	}
	secret, err := h.secret(c.Request.Context(), key)
	if err != nil || secret == "" {
		return false, errors.New("reCAPTCHA secret unavailable")
	}
	endpoint := h.VerifyURL
	if endpoint == "" {
		endpoint = recaptchaVerifyURL
	}
	client := h.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	values := url.Values{"secret": {secret}, "response": {token}, "remoteip": {c.ClientIP()}}
	request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, endpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return false, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.Do(request)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false, errors.New("reCAPTCHA verification service unavailable")
	}
	var result recaptchaVerification
	if err := json.NewDecoder(io.LimitReader(response.Body, 8192)).Decode(&result); err != nil {
		return false, err
	}
	// Google returns the browser host; compare it to the allowed form origin.
	origin := c.GetHeader("Origin")
	if origin == "" {
		origin = c.GetHeader("Referer")
	}
	return validRecaptchaResult(result, s, action, origin), nil
}

func validRecaptchaResult(result recaptchaVerification, settings captchaSettings, action, origin string) bool {
	if !result.Success || result.Hostname == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Hostname() == "" || !strings.EqualFold(result.Hostname, parsed.Hostname()) {
		return false
	}
	return settings.Mode != "recaptcha_v3" || (result.Action == action && result.Score >= settings.V3Threshold)
}

func (h *FormCaptchaHandler) Issue(c *gin.Context) {
	mode, err := h.mode(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	if mode != "image" {
		c.JSON(http.StatusConflict, R{Code: 409, Message: "Image verification is not enabled."})
		return
	}
	if h.Redis == nil {
		c.JSON(http.StatusServiceUnavailable, R{Code: 503, Message: "Verification is temporarily unavailable."})
		return
	}
	digits := make([]byte, 6)
	for i := range digits {
		var n [1]byte
		if _, err := rand.Read(n[:]); err != nil {
			Internal(c, err)
			return
		}
		digits[i] = n[0] % 10
	}
	id := uuid.NewString()
	var image bytes.Buffer
	if _, err := captcha.NewImage(id, digits, 240, 80).WriteTo(&image); err != nil {
		Internal(c, err)
		return
	}
	answer := make([]byte, len(digits))
	for i, digit := range digits {
		answer[i] = '0' + digit
	}
	if err := saveCaptcha.Run(c.Request.Context(), h.Redis, []string{"form-captcha:" + id}, string(answer), formCaptchaTTL.Milliseconds()).Err(); err != nil {
		c.JSON(http.StatusServiceUnavailable, R{Code: 503, Message: "Verification is temporarily unavailable."})
		return
	}
	c.Header("Cache-Control", "no-store")
	OK(c, gin.H{"id": id, "image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(image.Bytes()), "expires_in": int(formCaptchaTTL.Seconds())})
}

func (h *FormCaptchaHandler) Audio(c *gin.Context) {
	id := c.Param("id")
	if !captchaIDPattern.MatchString(id) || h.Redis == nil {
		c.Status(http.StatusNotFound)
		return
	}
	answer, err := h.Redis.HGet(c.Request.Context(), "form-captcha:"+id, "answer").Result()
	if err != nil || len(answer) != 6 {
		c.Status(http.StatusNotFound)
		return
	}
	digits := make([]byte, 6)
	for i := range digits {
		digits[i] = answer[i] - '0'
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Type", "audio/wav")
	_, _ = captcha.NewAudio(id, digits, "en").WriteTo(c.Writer)
}

func (h *FormCaptchaHandler) Verify(ctx context.Context, id, answer string) (bool, error) {
	if !captchaIDPattern.MatchString(id) || len(answer) != 6 || h.Redis == nil {
		if h.Redis == nil {
			return false, errors.New("captcha store unavailable")
		}
		return false, nil
	}
	answer = strings.TrimSpace(answer)
	for _, digit := range answer {
		if digit < '0' || digit > '9' {
			return false, nil
		}
	}
	result, err := checkCaptcha.Run(ctx, h.Redis, []string{"form-captcha:" + id}, answer).Int()
	return result == 1, err
}
