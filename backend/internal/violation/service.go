package violation

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

const (
	defaultLimit = 50
	maximumLimit = 500
	defaultPage  = 1
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func IsValidationError(err error) bool {
	var validationError *ValidationError
	return errors.As(err, &validationError)
}

type HistoryQuery struct {
	VehicleID     string
	VehicleIDSet  bool
	GeofenceID    string
	GeofenceIDSet bool
	StartDate     string
	StartDateSet  bool
	EndDate       string
	EndDateSet    bool
	Page          string
	PageSet       bool
	Limit         string
	LimitSet      bool
}

type Repository interface {
	ListHistory(ctx context.Context, filter models.ViolationHistoryFilter) (models.ViolationHistory, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) ListHistory(ctx context.Context, query HistoryQuery) (models.ViolationHistory, error) {
	filter := models.ViolationHistoryFilter{Page: defaultPage, Limit: defaultLimit}
	if query.VehicleIDSet {
		if err := validateFilterID(query.VehicleID, "vehicle_id"); err != nil {
			return models.ViolationHistory{}, err
		}
		filter.VehicleID = query.VehicleID
	}
	if query.GeofenceIDSet {
		if err := validateFilterID(query.GeofenceID, "geofence_id"); err != nil {
			return models.ViolationHistory{}, err
		}
		filter.GeofenceID = query.GeofenceID
	}
	if query.StartDateSet {
		startDate, err := parseDate(query.StartDate, "start_date")
		if err != nil {
			return models.ViolationHistory{}, err
		}
		filter.StartDate = &startDate
	}
	if query.EndDateSet {
		endDate, err := parseDate(query.EndDate, "end_date")
		if err != nil {
			return models.ViolationHistory{}, err
		}
		filter.EndDate = &endDate
	}
	if filter.StartDate != nil && filter.EndDate != nil && filter.StartDate.After(*filter.EndDate) {
		return models.ViolationHistory{}, &ValidationError{Message: "start_date must not be after end_date"}
	}
	if query.LimitSet {
		limit, err := strconv.Atoi(query.Limit)
		if err != nil || limit < 1 || limit > maximumLimit {
			return models.ViolationHistory{}, &ValidationError{Message: "limit must be an integer between 1 and 500"}
		}
		filter.Limit = limit
	}
	if query.PageSet {
		page, err := strconv.Atoi(query.Page)
		if err != nil || page < 1 || page > int(^uint(0)>>1)/filter.Limit {
			return models.ViolationHistory{}, &ValidationError{Message: "page must be a positive integer"}
		}
		filter.Page = page
	}
	filter.Offset = int64(filter.Page-1) * int64(filter.Limit)

	history, err := s.repository.ListHistory(ctx, filter)
	if err != nil {
		return models.ViolationHistory{}, fmt.Errorf("list violation history: %w", err)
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

func parseDate(value, name string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, &ValidationError{Message: name + " must be an ISO 8601 timestamp with a timezone"}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, &ValidationError{Message: name + " must be an ISO 8601 timestamp with a timezone"}
	}
	return parsed, nil
}
