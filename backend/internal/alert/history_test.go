package alert

import (
	"context"
	"testing"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

func TestHistoryDefaultsAndUTCDateFilters(t *testing.T) {
	repository := fakeHistoryRepository{}
	service := NewService(repository)
	history, err := service.ListHistory(context.Background(), HistoryQuery{
		StartDate: "2026-11-12T00:00:00Z", StartDateSet: true,
		EndDate: "2026-11-12T23:59:59.999999Z", EndDateSet: true,
	})
	if err != nil {
		t.Fatalf("ListHistory() error = %v", err)
	}
	if history.Page != 1 || history.Limit != 50 || history.TotalPages != 0 {
		t.Fatalf("pagination defaults = page %d, limit %d, total pages %d", history.Page, history.Limit, history.TotalPages)
	}
}

func TestHistoryRejectsInvalidFiltersAndPagination(t *testing.T) {
	service := NewService(fakeHistoryRepository{})
	tests := []HistoryQuery{
		{EventType: "both", EventTypeSet: true},
		{StartDate: "2026-11-12", StartDateSet: true},
		{StartDate: "2026-11-13T00:00:00Z", StartDateSet: true, EndDate: "2026-11-12T00:00:00Z", EndDateSet: true},
		{Page: "0", PageSet: true},
		{Page: "not-an-integer", PageSet: true},
		{Limit: "501", LimitSet: true},
	}
	for _, query := range tests {
		if _, err := service.ListHistory(context.Background(), query); !IsValidationError(err) {
			t.Errorf("ListHistory(%+v) error = %v, want validation error", query, err)
		}
	}
}

type fakeHistoryRepository struct{}

func (fakeHistoryRepository) CreateRule(context.Context, models.ConfigureAlertRuleInput) (models.AlertRule, error) {
	return models.AlertRule{}, nil
}

func (fakeHistoryRepository) ListRules(context.Context, string, string, string) ([]models.ConfiguredAlertRule, error) {
	return []models.ConfiguredAlertRule{}, nil
}

func (fakeHistoryRepository) UpdateRuleStatus(context.Context, string, string) (models.AlertRule, error) {
	return models.AlertRule{}, nil
}

func (fakeHistoryRepository) ListHistory(_ context.Context, filter models.AlertHistoryFilter) (models.AlertHistory, error) {
	if filter.Page != 1 || filter.Limit != 50 || filter.Offset != 0 ||
		filter.StartDate == nil || filter.EndDate == nil ||
		!filter.StartDate.Equal(time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)) ||
		!filter.EndDate.Equal(time.Date(2026, 11, 12, 23, 59, 59, 999999000, time.UTC)) {
		return models.AlertHistory{}, &ValidationError{Message: "unexpected alert history filter"}
	}
	return models.AlertHistory{Events: []models.AlertHistoryEvent{}}, nil
}
