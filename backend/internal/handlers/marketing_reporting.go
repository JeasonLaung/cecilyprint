package handlers

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
)

type marketingSendLog struct {
	ID             uint       `json:"id"`
	Type           string     `json:"type"`
	SourceID       uint       `json:"source_id"`
	SourceName     string     `json:"source_name"`
	Subject        string     `json:"subject"`
	Email          string     `json:"email"`
	Status         string     `json:"status"`
	ErrorMessage   string     `json:"error_message,omitempty"`
	SentAt         *time.Time `json:"sent_at,omitempty"`
	FirstOpenedAt  *time.Time `json:"first_opened_at,omitempty"`
	LastOpenedAt   *time.Time `json:"last_opened_at,omitempty"`
	OpenCount      int        `json:"open_count"`
	FirstClickedAt *time.Time `json:"first_clicked_at,omitempty"`
	LastClickedAt  *time.Time `json:"last_clicked_at,omitempty"`
	ClickCount     int        `json:"click_count"`
}

type marketingOpenEvent struct {
	ID              uint      `json:"id"`
	OpenedAt        time.Time `json:"opened_at"`
	ClientIP        string    `json:"client_ip"`
	UserAgent       string    `json:"user_agent"`
	SourceContinent string    `json:"source_continent"`
	SourceCountry   string    `json:"source_country"`
	SourceCity      string    `json:"source_city"`
}

type marketingClickEvent struct {
	ID              uint      `json:"id"`
	ClickedAt       time.Time `json:"clicked_at"`
	ClientIP        string    `json:"client_ip"`
	UserAgent       string    `json:"user_agent"`
	SourceContinent string    `json:"source_continent"`
	SourceCountry   string    `json:"source_country"`
	SourceCity      string    `json:"source_city"`
	URL             string    `json:"url"`
}

func (h *MarketingHandler) ListSendLogs(c *gin.Context) {
	page, size := Page(c)
	tx := h.DB.Table("marketing_deliveries d").
		Joins("LEFT JOIN marketing_campaigns c ON d.type IN ? AND c.id = d.source_id", []string{models.MarketingCampaignKindMarketing, models.MarketingCampaignKindInventoryPrices}).
		Joins("LEFT JOIN email_messages ed ON d.type = ? AND ed.id = d.source_id", models.DeliveryTypeEmailDraft).
		Joins("LEFT JOIN marketing_templates t ON d.type = ? AND t.id = d.source_id", models.DeliveryTypeTemplateTest).
		Where("d.deleted_at IS NULL")
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		tx = tx.Where("d.email LIKE ? OR c.name LIKE ? OR c.subject LIKE ? OR ed.subject LIKE ? OR t.name LIKE ? OR t.subject LIKE ?", like, like, like, like, like, like)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		tx = tx.Where("d.status = ?", status)
	}
	switch c.Query("engagement") {
	case "opened":
		tx = tx.Where("d.open_count > 0")
	case "clicked":
		tx = tx.Where("d.click_count > 0")
	case "unopened":
		tx = tx.Where("d.status = 'sent' AND d.open_count = 0")
	}
	if deliveryType := strings.TrimSpace(c.Query("type")); deliveryType != "" {
		tx = tx.Where("d.type = ?", deliveryType)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	var rows []marketingSendLog
	if err := tx.Select(`d.id,d.type,d.source_id,COALESCE(c.name,ed.subject,t.name,CASE WHEN d.type = 'system_email' THEN '系统邮件' END,'') AS source_name,COALESCE(c.subject,ed.subject,t.subject,'') AS subject,d.email,d.status,d.error_message,
		d.sent_at,d.first_opened_at,d.last_opened_at,d.open_count,
		d.first_clicked_at,d.last_clicked_at,d.click_count`).
		Order("d.id DESC").Offset((page - 1) * size).Limit(size).Scan(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

func (h *MarketingHandler) ListOpenEvents(c *gin.Context) {
	page, size := Page(c)
	tx := h.DB.Model(&models.MarketingEvent{}).Where("delivery_id = ? AND type = ?", c.Param("id"), "open")
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	var rows []marketingOpenEvent
	if err := tx.Select("id, created_at AS opened_at, client_ip, user_agent, source_continent, source_country, source_city").
		Order("id DESC").Offset((page - 1) * size).Limit(size).Scan(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

func (h *MarketingHandler) ListClickEvents(c *gin.Context) {
	page, size := Page(c)
	tx := h.DB.Table("marketing_events e").
		Joins("LEFT JOIN marketing_delivery_links l ON l.id = e.link_id").
		Where("e.delivery_id = ? AND e.type = ?", c.Param("id"), "click")
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		Internal(c, err)
		return
	}
	var rows []marketingClickEvent
	if err := tx.Select("e.id, e.created_at AS clicked_at, e.client_ip, e.user_agent, e.source_continent, e.source_country, e.source_city, COALESCE(l.url, '') AS url").
		Order("e.id DESC").Offset((page - 1) * size).Limit(size).Scan(&rows).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: rows, Total: total, Page: page, Size: size})
}

type marketingStatsSummary struct {
	Sent        int64   `json:"sent"`
	Opened      int64   `json:"opened"`
	Clicked     int64   `json:"clicked"`
	OpenRate    float64 `json:"open_rate"`
	ClickRate   float64 `json:"click_rate"`
	TotalOpens  int64   `json:"total_opens"`
	TotalClicks int64   `json:"total_clicks"`
}

type marketingStatsPoint struct {
	Date    string `json:"date"`
	Sent    int64  `json:"sent"`
	Opened  int64  `json:"opened"`
	Clicked int64  `json:"clicked"`
}

func (h *MarketingHandler) Stats(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	if days != 7 && days != 30 && days != 90 {
		days = 30
	}
	location := time.Local
	today := time.Now().In(location)
	start := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, location).AddDate(0, 0, -(days - 1))
	base := h.DB.Model(&models.MarketingDelivery{}).Where("status = ? AND sent_at >= ?", "sent", start)
	if deliveryType := strings.TrimSpace(c.Query("type")); deliveryType != "" {
		base = base.Where("type = ?", deliveryType)
	}
	var summary marketingStatsSummary
	if err := base.Count(&summary.Sent).Error; err != nil {
		Internal(c, err)
		return
	}
	if err := base.Where("open_count > 0").Count(&summary.Opened).Error; err != nil {
		Internal(c, err)
		return
	}
	clicked := h.DB.Model(&models.MarketingDelivery{}).Where("status = ? AND sent_at >= ? AND click_count > 0", "sent", start)
	if deliveryType := strings.TrimSpace(c.Query("type")); deliveryType != "" {
		clicked = clicked.Where("type = ?", deliveryType)
	}
	if err := clicked.Count(&summary.Clicked).Error; err != nil {
		Internal(c, err)
		return
	}
	var totals struct{ Opens, Clicks int64 }
	totalsQuery := h.DB.Model(&models.MarketingDelivery{}).Select("COALESCE(SUM(open_count),0) AS opens, COALESCE(SUM(click_count),0) AS clicks").
		Where("status = ? AND sent_at >= ?", "sent", start)
	if deliveryType := strings.TrimSpace(c.Query("type")); deliveryType != "" {
		totalsQuery = totalsQuery.Where("type = ?", deliveryType)
	}
	if err := totalsQuery.Scan(&totals).Error; err != nil {
		Internal(c, err)
		return
	}
	summary.TotalOpens, summary.TotalClicks = totals.Opens, totals.Clicks
	if summary.Sent > 0 {
		summary.OpenRate = float64(summary.Opened) * 100 / float64(summary.Sent)
		summary.ClickRate = float64(summary.Clicked) * 100 / float64(summary.Sent)
	}

	points := make([]marketingStatsPoint, days)
	byDate := make(map[string]*marketingStatsPoint, days)
	for i := range points {
		points[i].Date = start.AddDate(0, 0, i).Format("2006-01-02")
		byDate[points[i].Date] = &points[i]
	}
	for column, target := range map[string]string{"sent_at": "sent", "first_opened_at": "opened", "first_clicked_at": "clicked"} {
		var rows []struct {
			Date  string
			Count int64
		}
		query := fmt.Sprintf("DATE(%s) AS date, COUNT(*) AS count", column)
		trendQuery := h.DB.Model(&models.MarketingDelivery{}).Select(query).
			Where("status = ? AND sent_at >= ? AND "+column+" IS NOT NULL", "sent", start)
		if deliveryType := strings.TrimSpace(c.Query("type")); deliveryType != "" {
			trendQuery = trendQuery.Where("type = ?", deliveryType)
		}
		if err := trendQuery.Group("DATE(" + column + ")").Scan(&rows).Error; err != nil {
			Internal(c, err)
			return
		}
		for _, row := range rows {
			point := byDate[row.Date]
			if point == nil {
				continue
			}
			switch target {
			case "sent":
				point.Sent = row.Count
			case "opened":
				point.Opened = row.Count
			case "clicked":
				point.Clicked = row.Count
			}
		}
	}
	OK(c, gin.H{"summary": summary, "trend": points, "days": days})
}
