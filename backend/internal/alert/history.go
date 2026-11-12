package alert

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

const (
	defaultHistoryPage  = 1
	defaultHistoryLimit = 50
	maximumHistoryLimit = 500
)

type HistoryQuery struct {
	VehicleID     string
	VehicleIDSet  bool
	GeofenceID    string
	GeofenceIDSet bool
	EventType     string
	EventTypeSet  bool
	StartDate     string
	StartDateSet  bool
	EndDate       string
	EndDateSet    bool
	Page          string
	PageSet       bool
	Limit         string
	LimitSet      bool
}

func (s *Service) ListHistory(ctx context.Context, query HistoryQuery) (models.AlertHistory, error) {
	filter := models.AlertHistoryFilter{Page: defaultHistoryPage, Limit: defaultHistoryLimit}
	if query.VehicleIDSet {
		if err := validateFilterID(query.VehicleID, "vehicle_id"); err != nil {
			return models.AlertHistory{}, err
		}
		filter.VehicleID = query.VehicleID
	}
	if query.GeofenceIDSet {
		if err := validateFilterID(query.GeofenceID, "geofence_id"); err != nil {
			return models.AlertHistory{}, err
		}
		filter.GeofenceID = query.GeofenceID
	}
	if query.EventTypeSet {
		if query.EventType != "entry" && query.EventType != "exit" {
			return models.AlertHistory{}, &ValidationError{Message: "event_type must be entry or exit"}
		}
		filter.EventType = query.EventType
	}
	if query.StartDateSet {
		startDate, err := parseHistoryDate(query.StartDate, "start_date")
		if err != nil {
			return models.AlertHistory{}, err
		}
		filter.StartDate = &startDate
	}
	if query.EndDateSet {
		endDate, err := parseHistoryDate(query.EndDate, "end_date")
		if err != nil {
			return models.AlertHistory{}, err
		}
		filter.EndDate = &endDate
	}
	if filter.StartDate != nil && filter.EndDate != nil && filter.StartDate.After(*filter.EndDate) {
		return models.AlertHistory{}, &ValidationError{Message: "start_date must not be after end_date"}
	}
	if query.LimitSet {
		limit, err := strconv.Atoi(query.Limit)
		if err != nil || limit < 1 || limit > maximumHistoryLimit {
			return models.AlertHistory{}, &ValidationError{Message: "limit must be an integer between 1 and 500"}
		}
		filter.Limit = limit
	}
	if query.PageSet {
		page, err := strconv.Atoi(query.Page)
		if err != nil || page < 1 || page > int(^uint(0)>>1)/filter.Limit {
			return models.AlertHistory{}, &ValidationError{Message: "page must be a positive integer"}
		}
		filter.Page = page
	}
	filter.Offset = int64(filter.Page-1) * int64(filter.Limit)

	history, err := s.repository.ListHistory(ctx, filter)
	if err != nil {
		return models.AlertHistory{}, fmt.Errorf("list alert history: %w", err)
	}
	history.Page = filter.Page
	history.Limit = filter.Limit
	history.TotalPages = (history.TotalCount + filter.Limit - 1) / filter.Limit
	return history, nil
}

func validateFilterID(value, name string) error {
	if strings.TrimSpace(value) == "" || value != strings.TrimSpace(value) {
		return &ValidationError{Message: name + " must be a non-empty ID"}
	}
	return nil
}

func parseHistoryDate(value, name string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, &ValidationError{Message: name + " must be an ISO 8601 timestamp with a timezone"}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, &ValidationError{Message: name + " must be an ISO 8601 timestamp with a timezone"}
	}
	return parsed, nil
}
