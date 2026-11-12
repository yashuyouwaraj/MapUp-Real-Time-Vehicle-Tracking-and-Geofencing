package violation

import (
	"context"
	"testing"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type fakeRepository struct {
	filter models.ViolationHistoryFilter
	result models.ViolationHistory
}

func (r *fakeRepository) ListHistory(_ context.Context, filter models.ViolationHistoryFilter) (models.ViolationHistory, error) {
	r.filter = filter
	return r.result, nil
}

func TestHistoryQueryDefaultsAndParsesFilters(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	query := HistoryQuery{
		VehicleID: "veh_test", VehicleIDSet: true,
		GeofenceID: "geo_test", GeofenceIDSet: true,
		StartDate: "2025-01-01T00:00:00Z", StartDateSet: true,
		EndDate: "2025-01-02T00:00:00+00:00", EndDateSet: true,
	}
	if _, err := service.ListHistory(context.Background(), query); err != nil {
		t.Fatalf("ListHistory() error = %v", err)
	}
	if repository.filter.Limit != 50 || repository.filter.VehicleID != "veh_test" ||
		repository.filter.GeofenceID != "geo_test" || repository.filter.StartDate == nil ||
		repository.filter.EndDate == nil {
		t.Fatalf("filter = %+v, want parsed filters with default limit 50", repository.filter)
	}
	if !repository.filter.StartDate.Equal(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("start_date = %v", repository.filter.StartDate)
	}
}

func TestHistoryQueryValidation(t *testing.T) {
	service := NewService(&fakeRepository{})
	tests := []struct {
		name  string
		query HistoryQuery
	}{
		{name: "blank vehicle filter", query: HistoryQuery{VehicleIDSet: true}},
		{name: "blank geofence filter", query: HistoryQuery{GeofenceID: " ", GeofenceIDSet: true}},
		{name: "blank start date", query: HistoryQuery{StartDateSet: true}},
		{name: "malformed start date", query: HistoryQuery{StartDate: "2025-01-01", StartDateSet: true}},
		{name: "malformed end date", query: HistoryQuery{EndDate: "not-a-date", EndDateSet: true}},
		{name: "start after end", query: HistoryQuery{
			StartDate: "2025-01-02T00:00:00Z", StartDateSet: true,
			EndDate: "2025-01-01T00:00:00Z", EndDateSet: true,
		}},
		{name: "noninteger limit", query: HistoryQuery{Limit: "five", LimitSet: true}},
		{name: "zero limit", query: HistoryQuery{Limit: "0", LimitSet: true}},
		{name: "limit above maximum", query: HistoryQuery{Limit: "501", LimitSet: true}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.ListHistory(context.Background(), test.query)
			if !IsValidationError(err) {
				t.Fatalf("ListHistory() error = %v, want validation error", err)
			}
		})
	}
}

func TestHistoryQueryAcceptsExplicitLimitMaximum(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	for _, limit := range []string{"1", "500"} {
		if _, err := service.ListHistory(context.Background(), HistoryQuery{Limit: limit, LimitSet: true}); err != nil {
			t.Errorf("ListHistory(limit=%s) error = %v", limit, err)
		}
		if repository.filter.Limit != mustAtoi(t, limit) {
			t.Errorf("repository limit = %d, want %s", repository.filter.Limit, limit)
		}
	}
}

func TestHistoryQueryPaginationDefaultsAndOffsets(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	for _, test := range []struct {
		page       string
		pageSet    bool
		limit      string
		limitSet   bool
		wantPage   int
		wantLimit  int
		wantOffset int64
	}{
		{wantPage: 1, wantLimit: 50, wantOffset: 0},
		{page: "3", pageSet: true, limit: "10", limitSet: true, wantPage: 3, wantLimit: 10, wantOffset: 20},
	} {
		history, err := service.ListHistory(context.Background(), HistoryQuery{
			Page: test.page, PageSet: test.pageSet, Limit: test.limit, LimitSet: test.limitSet,
		})
		if err != nil {
			t.Fatalf("ListHistory() error = %v", err)
		}
		if repository.filter.Page != test.wantPage || repository.filter.Limit != test.wantLimit ||
			repository.filter.Offset != test.wantOffset || history.Page != test.wantPage ||
			history.Limit != test.wantLimit {
			t.Errorf("filter/result = %+v/%+v, want page=%d limit=%d offset=%d",
				repository.filter, history, test.wantPage, test.wantLimit, test.wantOffset)
		}
	}
}

func mustAtoi(t *testing.T, value string) int {
	t.Helper()
	var result int
	for _, digit := range value {
		result = result*10 + int(digit-'0')
	}
	return result
}
