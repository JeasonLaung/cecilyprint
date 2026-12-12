package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

const (
	buildScheduleEnabledKey = "build.schedule.enabled"
	buildScheduleHourKey    = "build.schedule.hour"
	buildScheduleMinuteKey  = "build.schedule.minute"
	buildScheduleTargetKey  = "build.schedule.target"
)

type BuildSchedule struct {
	Enabled   bool   `json:"enabled"`
	Hour      int    `json:"hour"`
	Minute    int    `json:"minute"`
	Target    string `json:"target"`
	Timezone  string `json:"timezone"`
	NextRunAt *int64 `json:"next_run_at,omitempty"`
}

func (h *BuildHandler) GetSchedule(c *gin.Context) {
	schedule, err := h.loadSchedule(c.Request.Context())
	if err != nil {
		Internal(c, err)
		return
	}
	h.setNextRun(&schedule, time.Now())
	OK(c, schedule)
}

func (h *BuildHandler) UpdateSchedule(c *gin.Context) {
	var input BuildSchedule
	if err := c.ShouldBindJSON(&input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := validateBuildSchedule(input); err != nil {
		BadRequest(c, err.Error())
		return
	}
	values := map[string]string{
		buildScheduleEnabledKey: strconv.FormatBool(input.Enabled),
		buildScheduleHourKey:    strconv.Itoa(input.Hour),
		buildScheduleMinuteKey:  strconv.Itoa(input.Minute),
		buildScheduleTargetKey:  input.Target,
	}
	if err := h.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		for key, value := range values {
			var row models.SEOSetting
			result := tx.Unscoped().Where("`key` = ?", key).First(&row)
			if errors.Is(result.Error, gorm.ErrRecordNotFound) {
				if err := tx.Create(&models.SEOSetting{Key: key, Value: value, Group: "build"}).Error; err != nil {
					return err
				}
				continue
			}
			if result.Error != nil {
				return result.Error
			}
			if err := tx.Unscoped().Model(&row).Updates(map[string]interface{}{
				"value": value, "group_name": "build", "deleted_at": nil,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		Internal(c, err)
		return
	}
	input.Timezone = h.Loc.String()
	h.setNextRun(&input, time.Now())
	OK(c, input)
}

func (h *BuildHandler) loadSchedule(ctx context.Context) (BuildSchedule, error) {
	schedule := BuildSchedule{Enabled: false, Hour: 2, Minute: 0, Target: TargetFront, Timezone: h.Loc.String()}
	var rows []models.SEOSetting
	keys := []string{buildScheduleEnabledKey, buildScheduleHourKey, buildScheduleMinuteKey, buildScheduleTargetKey}
	if err := h.DB.WithContext(ctx).Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return schedule, err
	}
	for _, row := range rows {
		switch row.Key {
		case buildScheduleEnabledKey:
			schedule.Enabled = row.Value == "true" || row.Value == "1"
		case buildScheduleHourKey:
			if value, err := strconv.Atoi(row.Value); err == nil {
				schedule.Hour = value
			}
		case buildScheduleMinuteKey:
			if value, err := strconv.Atoi(row.Value); err == nil {
				schedule.Minute = value
			}
		case buildScheduleTargetKey:
			schedule.Target = row.Value
		}
	}
	if err := validateBuildSchedule(schedule); err != nil {
		return BuildSchedule{}, err
	}
	return schedule, nil
}

func validateBuildSchedule(schedule BuildSchedule) error {
	if schedule.Hour < 0 || schedule.Hour > 23 || schedule.Minute < 0 || schedule.Minute > 59 {
		return fmt.Errorf("time must be between 00:00 and 23:59")
	}
	if schedule.Target != TargetFront && schedule.Target != TargetAdmin {
		return fmt.Errorf("target must be frontend or admin")
	}
	return nil
}

func (h *BuildHandler) setNextRun(schedule *BuildSchedule, reference time.Time) {
	if !schedule.Enabled {
		schedule.NextRunAt = nil
		return
	}
	now := reference.In(h.Loc)
	next := time.Date(now.Year(), now.Month(), now.Day(), schedule.Hour, schedule.Minute, 0, 0, h.Loc)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	value := next.Unix()
	schedule.NextRunAt = &value
}

// RunDailyBuild checks editable settings twice a minute, so saved changes apply
// without restarting the backend. A database check prevents a restart within the
// same minute from launching the same scheduled build twice.
func (h *BuildHandler) RunDailyBuild(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			schedule, err := h.loadSchedule(ctx)
			if err != nil || !schedule.Enabled {
				continue
			}
			now := time.Now().In(h.Loc)
			if now.Hour() != schedule.Hour || now.Minute() != schedule.Minute {
				continue
			}
			start := now.Truncate(time.Minute)
			var count int64
			if err := h.DB.WithContext(ctx).Model(&models.BuildRecord{}).
				Where("source_type = ? AND created_at >= ? AND created_at < ?", SourceTimer, start, start.Add(time.Minute)).
				Count(&count).Error; err != nil || count > 0 {
				continue
			}
			if _, err := h.startBuild(schedule.Target, SourceTimer, schedule.Target, 0, "定时任务"); err != nil {
				log.Printf("scheduled build failed to start: %v", err)
			}
		}
	}
}
