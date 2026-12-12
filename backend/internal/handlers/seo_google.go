package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
)

type googleOAuthCredential struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
}

type googleTokenResponse struct {
	AccessToken      string `json:"access_token"`
	ExpiresIn        int    `json:"expires_in"`
	Scope            string `json:"scope"`
	TokenType        string `json:"token_type"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

type googleValue struct {
	Value string `json:"value"`
}

type googleDailyMetric struct {
	Date        string  `json:"date"`
	ActiveUsers int64   `json:"active_users,omitempty"`
	NewUsers    int64   `json:"new_users,omitempty"`
	Sessions    int64   `json:"sessions,omitempty"`
	KeyEvents   float64 `json:"key_events,omitempty"`
	Clicks      float64 `json:"clicks,omitempty"`
	Impressions float64 `json:"impressions,omitempty"`
	CTR         float64 `json:"ctr,omitempty"`
	Position    float64 `json:"position,omitempty"`
}

type googleGA4Overview struct {
	Connected   bool                `json:"connected"`
	Error       string              `json:"error,omitempty"`
	ActiveUsers int64               `json:"active_users"`
	NewUsers    int64               `json:"new_users"`
	Sessions    int64               `json:"sessions"`
	KeyEvents   float64             `json:"key_events"`
	Trend       []googleDailyMetric `json:"trend"`
}

type googleGSCOverview struct {
	Connected   bool                `json:"connected"`
	Error       string              `json:"error,omitempty"`
	Clicks      float64             `json:"clicks"`
	Impressions float64             `json:"impressions"`
	CTR         float64             `json:"ctr"`
	Position    float64             `json:"position"`
	Trend       []googleDailyMetric `json:"trend"`
}

// GoogleOverview returns live GA4 and Search Console metrics. Each source has
// its own error so one unavailable Google API does not hide the other source.
func (h *SEOHandler) GoogleOverview(c *gin.Context) {
	days := 31
	if value, err := strconv.Atoi(c.DefaultQuery("days", "31")); err == nil && value >= 1 && value <= 90 {
		days = value
	}
	// Keep the server deadline below the admin client's 30-second timeout so
	// connection failures are returned as actionable per-source errors.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
	defer cancel()

	result := struct {
		Days int               `json:"days"`
		GA4  googleGA4Overview `json:"ga4"`
		GSC  googleGSCOverview `json:"gsc"`
	}{Days: days}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		result.GA4 = h.fetchGA4Overview(ctx, days)
	}()
	go func() {
		defer wg.Done()
		result.GSC = h.fetchGSCOverview(ctx, days)
	}()
	wg.Wait()
	OK(c, result)
}

func (h *SEOHandler) fetchGA4Overview(ctx context.Context, days int) googleGA4Overview {
	result := googleGA4Overview{Trend: make([]googleDailyMetric, 0)}
	credential, err := h.loadGoogleOAuthCredential("ga4")
	if err != nil {
		result.Error = err.Error()
		return result
	}
	propertyID, err := h.loadGoogleSetting("ga4.property_id")
	if err != nil || propertyID == "" {
		result.Error = "GA4 Property ID is missing"
		return result
	}
	token, err := h.refreshGoogleAccessToken(ctx, credential)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	payload := map[string]any{
		"dateRanges":         []map[string]string{{"startDate": fmt.Sprintf("%ddaysAgo", days), "endDate": "yesterday"}},
		"dimensions":         []map[string]string{{"name": "date"}},
		"metrics":            []map[string]string{{"name": "activeUsers"}, {"name": "newUsers"}, {"name": "sessions"}, {"name": "keyEvents"}},
		"metricAggregations": []string{"TOTAL"},
		"limit":              "100",
	}
	var response struct {
		Rows []struct {
			DimensionValues []googleValue `json:"dimensionValues"`
			MetricValues    []googleValue `json:"metricValues"`
		} `json:"rows"`
		Totals []struct {
			MetricValues []googleValue `json:"metricValues"`
		} `json:"totals"`
	}
	endpoint := strings.TrimRight(h.GoogleAnalyticsBaseURL, "/") + "/properties/" + url.PathEscape(strings.TrimPrefix(propertyID, "properties/")) + ":runReport"
	if err := h.googleJSON(ctx, http.MethodPost, endpoint, token.AccessToken, payload, &response); err != nil {
		result.Error = err.Error()
		return result
	}
	if len(response.Totals) > 0 {
		values := response.Totals[0].MetricValues
		result.ActiveUsers = metricInt(values, 0)
		result.NewUsers = metricInt(values, 1)
		result.Sessions = metricInt(values, 2)
		result.KeyEvents = metricFloat(values, 3)
	}
	for _, row := range response.Rows {
		if len(row.DimensionValues) == 0 {
			continue
		}
		result.Trend = append(result.Trend, googleDailyMetric{
			Date: formatGoogleDate(row.DimensionValues[0].Value), ActiveUsers: metricInt(row.MetricValues, 0), NewUsers: metricInt(row.MetricValues, 1), Sessions: metricInt(row.MetricValues, 2), KeyEvents: metricFloat(row.MetricValues, 3),
		})
	}
	result.Connected = true
	return result
}

func (h *SEOHandler) fetchGSCOverview(ctx context.Context, days int) googleGSCOverview {
	result := googleGSCOverview{Trend: make([]googleDailyMetric, 0)}
	credential, err := h.loadGoogleOAuthCredential("gsc")
	if err != nil {
		result.Error = err.Error()
		return result
	}
	resource, err := h.loadGoogleSetting("gsc.resource")
	if err != nil || resource == "" {
		result.Error = "Search Console resource is missing"
		return result
	}
	token, err := h.refreshGoogleAccessToken(ctx, credential)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	end := time.Now().UTC().AddDate(0, 0, -3)
	start := end.AddDate(0, 0, -(days - 1))
	payload := map[string]any{
		"startDate": start.Format("2006-01-02"), "endDate": end.Format("2006-01-02"), "dimensions": []string{"date"}, "rowLimit": 100,
	}
	var response struct {
		Rows []struct {
			Keys        []string `json:"keys"`
			Clicks      float64  `json:"clicks"`
			Impressions float64  `json:"impressions"`
			CTR         float64  `json:"ctr"`
			Position    float64  `json:"position"`
		} `json:"rows"`
	}
	endpoint := strings.TrimRight(h.GoogleSearchConsoleBaseURL, "/") + "/sites/" + url.PathEscape(resource) + "/searchAnalytics/query"
	if err := h.googleJSON(ctx, http.MethodPost, endpoint, token.AccessToken, payload, &response); err != nil {
		result.Error = err.Error()
		return result
	}
	var weightedPosition float64
	for _, row := range response.Rows {
		date := ""
		if len(row.Keys) > 0 {
			date = row.Keys[0]
		}
		result.Clicks += row.Clicks
		result.Impressions += row.Impressions
		weightedPosition += row.Position * row.Impressions
		result.Trend = append(result.Trend, googleDailyMetric{Date: date, Clicks: row.Clicks, Impressions: row.Impressions, CTR: row.CTR, Position: row.Position})
	}
	if result.Impressions > 0 {
		result.CTR = result.Clicks / result.Impressions
		result.Position = weightedPosition / result.Impressions
	}
	result.Connected = true
	return result
}

func (h *SEOHandler) loadGoogleSetting(key string) (string, error) {
	var row models.SEOSetting
	if err := h.DB.Where("`key` = ?", key).First(&row).Error; err != nil {
		return "", err
	}
	return strings.TrimSpace(row.Value), nil
}

// TestGoogleConnection verifies the stored OAuth credential without exposing
// the access token to the browser or logs.
func (h *SEOHandler) TestGoogleConnection(c *gin.Context) {
	provider := strings.ToLower(strings.TrimSpace(c.Param("provider")))
	if provider != "ga4" && provider != "gsc" {
		BadRequest(c, "provider must be ga4 or gsc")
		return
	}
	credential, err := h.loadGoogleOAuthCredential(provider)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	result, err := h.refreshGoogleAccessToken(c.Request.Context(), credential)
	if err != nil {
		Err(c, http.StatusBadGateway, http.StatusBadGateway, err.Error())
		return
	}
	OK(c, gin.H{
		"provider":   provider,
		"connected":  true,
		"expires_in": result.ExpiresIn,
		"scope":      result.Scope,
		"token_type": result.TokenType,
	})
}

func (h *SEOHandler) loadGoogleOAuthCredential(provider string) (googleOAuthCredential, error) {
	prefix := provider + ".oauth."
	keys := []string{prefix + "client_id", prefix + "client_secret", prefix + "refresh_token"}
	var rows []models.SEOSetting
	if err := h.DB.Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return googleOAuthCredential{}, fmt.Errorf("read %s OAuth settings: %w", provider, err)
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = strings.TrimSpace(row.Value)
	}
	credential := googleOAuthCredential{
		ClientID:     values[prefix+"client_id"],
		ClientSecret: values[prefix+"client_secret"],
		RefreshToken: values[prefix+"refresh_token"],
	}
	if credential.ClientID == "" || credential.ClientSecret == "" || credential.RefreshToken == "" {
		return googleOAuthCredential{}, fmt.Errorf("%s OAuth configuration is incomplete", strings.ToUpper(provider))
	}
	return credential, nil
}

func (h *SEOHandler) refreshGoogleAccessToken(ctx context.Context, credential googleOAuthCredential) (googleTokenResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, h.GoogleTokenURL, strings.NewReader(googleTokenForm(credential).Encode()))
	if err != nil {
		return googleTokenResponse{}, fmt.Errorf("create Google OAuth request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return h.requestGoogleAccessToken(request)
}

func (h *SEOHandler) requestGoogleAccessToken(request *http.Request) (googleTokenResponse, error) {
	response, err := h.HTTPClient.Do(request)
	if err != nil {
		return googleTokenResponse{}, fmt.Errorf("Google OAuth request failed: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return googleTokenResponse{}, fmt.Errorf("read Google OAuth response: %w", err)
	}
	var result googleTokenResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return googleTokenResponse{}, fmt.Errorf("Google OAuth returned an invalid response")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices || result.AccessToken == "" {
		message := strings.Trim(strings.TrimSpace(result.Error+": "+result.ErrorDescription), ": ")
		if message == "" {
			message = response.Status
		}
		return googleTokenResponse{}, fmt.Errorf("Google OAuth rejected the credential: %s", message)
	}
	return result, nil
}

func googleTokenForm(credential googleOAuthCredential) url.Values {
	return url.Values{
		"client_id":     {credential.ClientID},
		"client_secret": {credential.ClientSecret},
		"refresh_token": {credential.RefreshToken},
		"grant_type":    {"refresh_token"},
	}
}

func (h *SEOHandler) googleJSON(ctx context.Context, method, endpoint, accessToken string, payload any, target any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode Google API request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create Google API request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	request.Header.Set("Content-Type", "application/json")
	response, err := h.HTTPClient.Do(request)
	if err != nil {
		return fmt.Errorf("Google API request failed: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read Google API response: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		var apiError struct {
			Error struct {
				Status  string `json:"status"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &apiError)
		message := strings.TrimSpace(apiError.Error.Status + ": " + apiError.Error.Message)
		if message == ":" || message == "" {
			message = response.Status
		}
		return fmt.Errorf("Google API rejected the request: %s", strings.Trim(message, ": "))
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("Google API returned an invalid response")
	}
	return nil
}

func metricInt(values []googleValue, index int) int64 {
	if index >= len(values) {
		return 0
	}
	value, _ := strconv.ParseFloat(values[index].Value, 64)
	return int64(value)
}

func metricFloat(values []googleValue, index int) float64 {
	if index >= len(values) {
		return 0
	}
	value, _ := strconv.ParseFloat(values[index].Value, 64)
	return value
}

func formatGoogleDate(value string) string {
	if len(value) != 8 {
		return value
	}
	return value[:4] + "-" + value[4:6] + "-" + value[6:]
}
