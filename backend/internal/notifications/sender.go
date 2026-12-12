package notifications

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Field struct {
	Label string
	Value string
}

type Message struct {
	Title    string
	Fields   []Field
	Link     string
	LinkText string
}

type Sender interface {
	Send(context.Context, Message) error
}

type Service struct {
	store *Store
	http  *http.Client
}

func NewService(store *Store) *Service {
	return &Service{store: store, http: &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (s *Service) Send(ctx context.Context, message Message) error {
	settings, err := s.store.Load()
	if err != nil {
		return err
	}
	// Revalidate at delivery time as a final SSRF guard even if rows were edited outside the admin API.
	if err := validateSettings(settings); err != nil {
		return err
	}
	channels := []struct {
		name string
		data PlatformSettings
		send func(context.Context, PlatformSettings, Message) error
	}{
		{"feishu", settings.Feishu, s.sendFeishu},
		{"wecom", settings.WeCom, s.sendWeCom},
		{"dingtalk", settings.DingTalk, s.sendDingTalk},
	}
	errCh := make(chan error, len(channels))
	var wg sync.WaitGroup
	for _, channel := range channels {
		if channel.data.Enabled {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := channel.send(ctx, channel.data, message); err != nil {
					errCh <- fmt.Errorf("%s: %w", channel.name, err)
				}
			}()
		}
	}
	wg.Wait()
	close(errCh)
	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (s *Service) Test(ctx context.Context, platform string) error {
	settings, err := s.store.Load()
	if err != nil {
		return err
	}
	if err := validateSettings(settings); err != nil {
		return err
	}
	message := Message{Title: "Starpleats 通知测试", Fields: []Field{{Label: "状态", Value: "机器人通道连接成功"}, {Label: "时间", Value: time.Now().Format("2006-01-02 15:04:05 MST")}}}
	switch platform {
	case "feishu":
		return s.sendFeishu(ctx, settings.Feishu, message)
	case "wecom":
		return s.sendWeCom(ctx, settings.WeCom, message)
	case "dingtalk":
		return s.sendDingTalk(ctx, settings.DingTalk, message)
	default:
		return errors.New("unsupported notification platform")
	}
}

func (s *Service) sendFeishu(ctx context.Context, settings PlatformSettings, message Message) error {
	if settings.WebhookURL == "" {
		return errors.New("Webhook 尚未配置")
	}
	content := map[string]interface{}{
		"config":   map[string]interface{}{"wide_screen_mode": true},
		"header":   map[string]interface{}{"template": "blue", "title": map[string]string{"tag": "plain_text", "content": message.Title}},
		"elements": feishuElements(message),
	}
	payload := map[string]interface{}{"msg_type": "interactive", "card": content}
	if settings.SigningSecret != "" {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		payload["timestamp"] = timestamp
		payload["sign"] = feishuSign(timestamp, settings.SigningSecret)
	}
	return s.postJSON(ctx, settings.WebhookURL, payload, validateFeishuResponse)
}

func feishuElements(message Message) []map[string]interface{} {
	elements := make([]map[string]interface{}, 0, len(message.Fields)+1)
	for _, field := range message.Fields {
		if strings.TrimSpace(field.Value) == "" {
			continue
		}
		elements = append(elements, map[string]interface{}{"tag": "div", "text": map[string]string{"tag": "lark_md", "content": "**" + escapeMarkdown(field.Label) + "**\n" + escapeMarkdown(field.Value)}})
	}
	if message.Link != "" {
		label := message.LinkText
		if label == "" {
			label = "查看详情"
		}
		elements = append(elements, map[string]interface{}{"tag": "action", "actions": []map[string]interface{}{{"tag": "button", "type": "primary", "text": map[string]string{"tag": "plain_text", "content": label}, "url": message.Link}}})
	}
	return elements
}

func (s *Service) sendWeCom(ctx context.Context, settings PlatformSettings, message Message) error {
	if settings.WebhookURL == "" {
		return errors.New("Webhook 尚未配置")
	}
	payload := map[string]interface{}{"msgtype": "markdown", "markdown": map[string]string{"content": markdownMessage(message)}}
	return s.postJSON(ctx, settings.WebhookURL, payload, validateWeComResponse)
}

func (s *Service) sendDingTalk(ctx context.Context, settings PlatformSettings, message Message) error {
	if settings.WebhookURL == "" {
		return errors.New("Webhook 尚未配置")
	}
	endpoint := settings.WebhookURL
	if settings.SigningSecret != "" {
		timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
		signature := hmacBase64(settings.SigningSecret, timestamp+"\n"+settings.SigningSecret)
		parsed, err := url.Parse(endpoint)
		if err != nil {
			return err
		}
		query := parsed.Query()
		query.Set("timestamp", timestamp)
		query.Set("sign", signature)
		parsed.RawQuery = query.Encode()
		endpoint = parsed.String()
	}
	text := markdownMessage(message)
	payload := map[string]interface{}{"msgtype": "markdown", "markdown": map[string]string{"title": message.Title, "text": text}}
	return s.postJSON(ctx, endpoint, payload, validateDingTalkResponse)
}

func markdownMessage(message Message) string {
	var lines []string
	lines = append(lines, "### "+escapeMarkdown(message.Title))
	for _, field := range message.Fields {
		if strings.TrimSpace(field.Value) != "" {
			lines = append(lines, "> **"+escapeMarkdown(field.Label)+"：** "+escapeMarkdown(field.Value))
		}
	}
	if message.Link != "" {
		label := message.LinkText
		if label == "" {
			label = "查看详情"
		}
		lines = append(lines, "["+escapeMarkdown(label)+"]("+message.Link+")")
	}
	return strings.Join(lines, "\n\n")
}

func escapeMarkdown(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	return strings.NewReplacer("*", "\\*", "_", "\\_", "`", "\\`", "[", "\\[", "]", "\\]").Replace(value)
}

func feishuSign(timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(timestamp+"\n"+secret))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func hmacBase64(secret, value string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(value))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Service) postJSON(ctx context.Context, endpoint string, payload interface{}, validate func([]byte) error) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return validate(responseBody)
}

func validateFeishuResponse(body []byte) error {
	var response struct {
		Code       int    `json:"code"`
		StatusCode int    `json:"StatusCode"`
		Message    string `json:"msg"`
		StatusMsg  string `json:"StatusMessage"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("invalid response: %w", err)
	}
	if response.Code != 0 || response.StatusCode != 0 {
		return fmt.Errorf("%s%s", response.Message, response.StatusMsg)
	}
	return nil
}

func validateWeComResponse(body []byte) error {
	var response struct {
		Code    int    `json:"errcode"`
		Message string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("invalid response: %w", err)
	}
	if response.Code != 0 {
		return fmt.Errorf("%d: %s", response.Code, response.Message)
	}
	return nil
}

func validateDingTalkResponse(body []byte) error { return validateWeComResponse(body) }
