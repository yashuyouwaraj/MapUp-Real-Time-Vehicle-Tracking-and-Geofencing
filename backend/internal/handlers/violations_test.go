package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/violation"
)

type fakeViolationHistoryService struct {
	query  violation.HistoryQuery
	result models.ViolationHistory
	err    error
}

func (s *fakeViolationHistoryService) ListHistory(_ context.Context, query violation.HistoryQuery) (models.ViolationHistory, error) {
	s.query = query
	return s.result, s.err
}

func newViolationTestHandler(service *fakeViolationHistoryService) *ViolationHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewViolationHandler(service, logger)
}

func TestViolationHistoryResponseMatchesREADME(t *testing.T) {
	gin.SetMode(gin.TestMode)
	created := time.Date(2025, 1, 15, 10, 35, 0, 0, time.UTC)
	service := &fakeViolationHistoryService{result: models.ViolationHistory{
		TotalCount: 8, Page: 1, Limit: 100, TotalPages: 1,
		Violations: []models.ViolationHistoryItem{{
			ID: "viol_111", VehicleID: "veh_456", VehicleNumber: "KA-01-AB-1234",
			GeofenceID: "geo_123", GeofenceName: "Downtown Delivery Zone",
			EventType: "entry", Latitude: 37.7849, Longitude: -122.4194, Timestamp: created,
		}},
	}}
	router := gin.New()
	router.GET("/violations/history", newViolationTestHandler(service).History)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet,
		"/violations/history?vehicle_id=veh_456&geofence_id=geo_123&start_date=2025-01-01T00:00:00Z&end_date=2025-02-01T00:00:00Z&page=1&limit=100", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	var result struct {
		Violations []violationHistoryItem `json:"violations"`
		TotalCount int                    `json:"total_count"`
		Page       int                    `json:"page"`
		Limit      int                    `json:"limit"`
		TotalPages int                    `json:"total_pages"`
		HasPrevious bool                  `json:"has_previous"`
		HasNext     bool                  `json:"has_next"`
		TimeNS     string                 `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result.Violations) != 1 || result.TotalCount != 8 || result.Page != 1 ||
		result.Limit != 100 || result.TotalPages != 1 || result.HasPrevious || result.HasNext || result.TimeNS == "" {
		t.Fatalf("unexpected response: %+v", result)
	}
	item := result.Violations[0]
	if item.ID != "viol_111" || item.VehicleID != "veh_456" || item.VehicleNumber != "KA-01-AB-1234" ||
		item.GeofenceID != "geo_123" || item.GeofenceName != "Downtown Delivery Zone" ||
		item.EventType != "entry" || item.Latitude != 37.7849 || item.Longitude != -122.4194 ||
		!item.Timestamp.Equal(created) {
		t.Errorf("violation fields = %+v", item)
	}
	if !service.query.VehicleIDSet || !service.query.GeofenceIDSet ||
		!service.query.StartDateSet || !service.query.EndDateSet ||
		!service.query.PageSet || service.query.Page != "1" ||
		!service.query.LimitSet || service.query.Limit != "100" {
		t.Errorf("query parameters not passed: %+v", service.query)
	}
}

func TestViolationHistoryValidationErrorsIncludeTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/violations/history", newViolationTestHandler(&fakeViolationHistoryService{
		err: &violation.ValidationError{Message: "limit must be an integer between 1 and 500"},
	}).History)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/violations/history?limit=invalid", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	assertErrorResponseHasTimeNS(t, response)
}

func TestViolationHistoryInternalErrorIsGenericAndIncludesTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/violations/history", newViolationTestHandler(&fakeViolationHistoryService{
		err: errors.New("private database detail"),
	}).History)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/violations/history", nil))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	assertErrorResponseHasTimeNS(t, response)
	if response.Body.String() == "" || json.Valid(response.Body.Bytes()) == false {
		t.Fatal("expected JSON error response")
	}
	if strings.Contains(response.Body.String(), "private database detail") {
		t.Fatal("response exposed internal error")
	}
}
