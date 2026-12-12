package marketing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jeason/starpleats/internal/models"
	"github.com/jeason/starpleats/internal/priceupdates"
)

// StartEmailDraft atomically claims a manually addressed draft for delivery.
func (s *Service) StartEmailDraft(ctx context.Context, id uint) (*models.EmailDraft, error) {
	var draft models.EmailDraft
	if err := s.DB.WithContext(ctx).First(&draft, id).Error; err != nil {
		return nil, err
	}
	if draft.Status != "draft" && draft.Status != "failed" && draft.Status != "partial" {
		return nil, ErrCampaignNotSendable
	}
	now := time.Now()
	result := s.DB.WithContext(ctx).Model(&models.EmailDraft{}).
		Where("id = ? AND status IN ?", id, []string{"draft", "failed", "partial"}).
		Updates(map[string]interface{}{"status": "sending", "started_at": now, "finished_at": nil, "error_message": ""})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrCampaignNotSendable
	}
	draft.Status, draft.StartedAt, draft.FinishedAt, draft.ErrorMessage = "sending", &now, nil, ""
	return &draft, nil
}

// DeliverEmailDraft sends a manually addressed draft without changing
// subscriber preferences or adding marketing unsubscribe content.
func (s *Service) DeliverEmailDraft(ctx context.Context, id uint) error {
	var draft models.EmailDraft
	if err := s.DB.WithContext(ctx).First(&draft, id).Error; err != nil {
		return err
	}
	if draft.Status != "sending" {
		return ErrCampaignNotSendable
	}
	var recipients []string
	if err := json.Unmarshal([]byte(draft.Recipients), &recipients); err != nil || len(recipients) == 0 {
		return s.finishEmailDraft(ctx, &draft, fmt.Errorf("draft has no valid recipients"))
	}
	if err := s.DB.WithContext(ctx).Model(&draft).Update("recipient_count", len(recipients)).Error; err != nil {
		return s.finishEmailDraft(ctx, &draft, err)
	}

	for _, recipient := range recipients {
		if ctx.Err() != nil {
			return s.finishEmailDraft(ctx, &draft, ctx.Err())
		}
		delivery := models.MarketingDelivery{Type: models.DeliveryTypeEmailDraft, SourceID: draft.ID, Email: recipient, Status: "sending", Attempts: 1}
		if err := s.DB.WithContext(ctx).Create(&delivery).Error; err != nil {
			return s.finishEmailDraft(ctx, &draft, err)
		}
		if err := s.Mailer.Send(priceupdates.Message{To: recipient, Subject: draft.Subject, HTML: draft.Body}); err != nil {
			_ = s.DB.WithContext(context.WithoutCancel(ctx)).Model(&delivery).Updates(map[string]interface{}{"status": "failed", "error_message": truncate(err.Error(), 1000)}).Error
			continue
		}
		sentAt := time.Now()
		_ = s.DB.WithContext(context.WithoutCancel(ctx)).Model(&delivery).Updates(map[string]interface{}{"status": "sent", "sent_at": sentAt}).Error
	}
	return s.finishEmailDraft(ctx, &draft, nil)
}

func (s *Service) finishEmailDraft(ctx context.Context, draft *models.EmailDraft, runErr error) error {
	var counts []struct {
		Status string
		Count  int
	}
	if err := s.DB.WithContext(context.WithoutCancel(ctx)).Model(&models.MarketingDelivery{}).
		Select("status, COUNT(*) AS count").Where("type = ? AND source_id = ?", models.DeliveryTypeEmailDraft, draft.ID).Group("status").Scan(&counts).Error; err != nil && runErr == nil {
		runErr = err
	}
	var success, failed int
	for _, row := range counts {
		switch row.Status {
		case "sent":
			success += row.Count
		default:
			failed += row.Count
		}
	}
	status, errorMessage := "completed", ""
	if runErr != nil {
		status, errorMessage = "failed", truncate(runErr.Error(), 1000)
	} else if failed > 0 {
		status = "partial"
	}
	now := time.Now()
	err := s.DB.WithContext(context.WithoutCancel(ctx)).Model(draft).Updates(map[string]interface{}{
		"status": status, "success_count": success, "failure_count": failed, "error_message": errorMessage, "finished_at": now,
	}).Error
	if runErr != nil && !errors.Is(runErr, context.Canceled) {
		return runErr
	}
	return err
}
