package seomonitor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

var answerURLPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

type citationEvidence struct {
	URL   string
	Title string
}

func (s *Service) ProcessDueCitations(ctx context.Context) error {
	var monitors []models.SEOCitationMonitor
	if err := s.db.WithContext(ctx).Where("enabled = ?", true).Order("id").Find(&monitors).Error; err != nil {
		return err
	}
	now := time.Now().Unix()
	for i := range monitors {
		monitor := &monitors[i]
		intervalSeconds := int64(max(monitor.IntervalMinutes, 1) * 60)
		if monitor.LastRunAt != nil && now-*monitor.LastRunAt < intervalSeconds {
			continue
		}
		if _, err := s.RunCitation(ctx, monitor.ID); err != nil && err != ErrAlreadyRunning {
			// RunCitation persists failures for the operator; continue with other monitors.
			continue
		}
	}
	return nil
}

func (s *Service) RunCitation(ctx context.Context, monitorID uint) (models.SEOCitationRun, error) {
	s.mu.Lock()
	if s.runningCitation[monitorID] {
		s.mu.Unlock()
		return models.SEOCitationRun{}, ErrAlreadyRunning
	}
	s.runningCitation[monitorID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.runningCitation, monitorID)
		s.mu.Unlock()
	}()

	var monitor models.SEOCitationMonitor
	if err := s.db.WithContext(ctx).First(&monitor, monitorID).Error; err != nil {
		return models.SEOCitationRun{}, err
	}
	startedAt := time.Now().Unix()
	run := models.SEOCitationRun{
		MonitorID:  monitor.ID,
		Provider:   strings.ToLower(strings.TrimSpace(monitor.Provider)),
		PromptText: strings.TrimSpace(monitor.QueryText),
		Status:     "running",
		StartedAt:  startedAt,
	}
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&run).Error; err != nil {
			return err
		}
		return tx.Model(&monitor).Update("last_run_at", startedAt).Error
	}); err != nil {
		return run, err
	}

	fail := func(err error) (models.SEOCitationRun, error) {
		finishedAt := time.Now().Unix()
		run.Status = "failed"
		run.FinishedAt = &finishedAt
		run.ErrorMessage = err.Error()
		s.db.WithContext(context.WithoutCancel(ctx)).Model(&run).Updates(map[string]interface{}{
			"status": "failed", "finished_at": finishedAt, "error_message": run.ErrorMessage,
		})
		return run, err
	}
	if run.Provider == "" || run.PromptText == "" {
		return fail(fmt.Errorf("monitor provider and query text are required"))
	}

	var provider models.SEOProviderConfig
	if err := s.db.WithContext(ctx).Where("provider = ?", run.Provider).First(&provider).Error; err != nil {
		return fail(fmt.Errorf("provider %q is not configured", run.Provider))
	}
	apiKey, err := s.enc.Decrypt(provider.APIKeyEnc)
	if err != nil {
		return fail(fmt.Errorf("decrypt provider API key: %w", err))
	}
	if strings.TrimSpace(apiKey) == "" || strings.TrimSpace(provider.Model) == "" {
		return fail(fmt.Errorf("provider %q requires an API key and model", run.Provider))
	}
	run.Model = provider.Model
	answer, evidence, err := s.requestProvider(ctx, provider, apiKey, run.PromptText)
	if err != nil {
		return fail(err)
	}
	evidence = mergeAnswerURLs(evidence, answer)
	finishedAt := time.Now().Unix()
	run.AnswerText = answer
	run.Status = "completed"
	brandName := strings.ToLower(strings.TrimSpace(monitor.BrandName))
	run.BrandMentioned = brandName != "" && strings.Contains(strings.ToLower(answer), brandName)
	run.CitationCount = len(evidence)
	run.FinishedAt = &finishedAt
	run.ErrorMessage = ""
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&run).Updates(map[string]interface{}{
			"model": provider.Model, "answer_text": answer, "status": "completed",
			"brand_mentioned": run.BrandMentioned, "citation_count": len(evidence),
			"finished_at": finishedAt, "error_message": "",
		}).Error; err != nil {
			return err
		}
		for _, item := range evidence {
			row := models.SEOCitationEvidence{RunID: run.ID, SourceURL: item.URL, SourceTitle: item.Title}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return run, err
	}
	return run, nil
}

func (s *Service) requestProvider(ctx context.Context, provider models.SEOProviderConfig, apiKey, prompt string) (string, []citationEvidence, error) {
	wireAPI := strings.ToLower(strings.TrimSpace(provider.WireAPI))
	if strings.EqualFold(provider.Provider, "chatgpt") {
		wireAPI = "chat_input"
	} else if wireAPI == "" {
		wireAPI = "responses"
	}
	baseURL := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if baseURL == "" {
		if strings.EqualFold(provider.Provider, "deepseek") {
			baseURL = "https://api.deepseek.com"
		} else {
			baseURL = "https://api.openai.com/v1"
		}
	}
	var endpoint string
	var payload map[string]interface{}
	switch wireAPI {
	case "responses":
		endpoint = endpointURL(baseURL, "responses")
		payload = map[string]interface{}{"model": provider.Model, "input": prompt}
		if strings.EqualFold(provider.Provider, "chatgpt") {
			payload["tools"] = []map[string]string{{"type": "web_search_preview"}}
		}
	case "chat":
		endpoint = endpointURL(baseURL, "chat/completions")
		payload = map[string]interface{}{
			"model":    provider.Model,
			"messages": []map[string]string{{"role": "user", "content": prompt}},
		}
	case "chat_input":
		endpoint = endpointURL(baseURL, "chat/completions")
		payload = map[string]interface{}{"model": provider.Model, "input": prompt}
	default:
		return "", nil, fmt.Errorf("unsupported provider wire API %q", provider.WireAPI)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	log.Printf("AI provider request: provider=%s wire_api=%s method=%s url=%s headers=%v body=%s", provider.Provider, wireAPI, req.Method, req.URL.String(), req.Header, string(body))
	resp, err := s.client.Do(req)
	if err != nil {
		log.Printf("AI provider request failed: provider=%s wire_api=%s error=%v", provider.Provider, wireAPI, err)
		return "", nil, err
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return "", nil, err
	}
	log.Printf("AI provider response: provider=%s wire_api=%s status=%d headers=%v body=%s", provider.Provider, wireAPI, resp.StatusCode, resp.Header, string(responseBody))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("provider returned HTTP %d: %s", resp.StatusCode, truncate(strings.TrimSpace(string(responseBody)), 500))
	}
	return parseProviderResponse(wireAPI, responseBody)
}

func endpointURL(baseURL, suffix string) string {
	if strings.HasSuffix(baseURL, "/"+suffix) {
		return baseURL
	}
	return baseURL + "/" + suffix
}

func parseProviderResponse(wireAPI string, body []byte) (string, []citationEvidence, error) {
	if wireAPI == "chat" || wireAPI == "chat_input" {
		var response struct {
			Choices []struct {
				Message struct {
					Content     string `json:"content"`
					Annotations []struct {
						URLCitation struct {
							URL   string `json:"url"`
							Title string `json:"title"`
						} `json:"url_citation"`
					} `json:"annotations"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return "", nil, err
		}
		if len(response.Choices) == 0 || strings.TrimSpace(response.Choices[0].Message.Content) == "" {
			return "", nil, fmt.Errorf("provider response did not contain answer text")
		}
		evidence := make([]citationEvidence, 0)
		for _, annotation := range response.Choices[0].Message.Annotations {
			evidence = appendEvidence(evidence, annotation.URLCitation.URL, annotation.URLCitation.Title)
		}
		return response.Choices[0].Message.Content, evidence, nil
	}

	var response struct {
		OutputText string `json:"output_text"`
		Output     []struct {
			Content []struct {
				Text        string `json:"text"`
				Annotations []struct {
					Type  string `json:"type"`
					URL   string `json:"url"`
					Title string `json:"title"`
				} `json:"annotations"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", nil, err
	}
	var textParts []string
	if strings.TrimSpace(response.OutputText) != "" {
		textParts = append(textParts, response.OutputText)
	}
	evidence := make([]citationEvidence, 0)
	for _, output := range response.Output {
		for _, content := range output.Content {
			if strings.TrimSpace(content.Text) != "" {
				textParts = append(textParts, content.Text)
			}
			for _, annotation := range content.Annotations {
				if annotation.Type == "url_citation" || annotation.URL != "" {
					evidence = appendEvidence(evidence, annotation.URL, annotation.Title)
				}
			}
		}
	}
	answer := strings.Join(textParts, "\n")
	if strings.TrimSpace(answer) == "" {
		return "", nil, fmt.Errorf("provider response did not contain answer text")
	}
	return answer, evidence, nil
}

func mergeAnswerURLs(evidence []citationEvidence, answer string) []citationEvidence {
	for _, raw := range answerURLPattern.FindAllString(answer, -1) {
		evidence = appendEvidence(evidence, strings.TrimRight(raw, ".,;:!?)]}"), "")
	}
	return evidence
}

func appendEvidence(items []citationEvidence, rawURL, title string) []citationEvidence {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return items
	}
	canonical := parsed.String()
	for _, item := range items {
		if item.URL == canonical {
			return items
		}
	}
	return append(items, citationEvidence{URL: canonical, Title: strings.TrimSpace(title)})
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}
