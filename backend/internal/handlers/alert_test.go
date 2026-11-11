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
)

type fakeAlertService struct {
	rule      models.AlertRule
	alerts    []models.AlertRecord
	configErr error
	listErr   error
}

func (s fakeAlertService) Configure(context.Context, models.ConfigureAlertRuleInput) (models.AlertRule, error) {
	return s.rule, s.configErr
}

func (s fakeAlertService) List(context.Context, string, string) ([]models.AlertRecord, error) {
	return s.alerts, s.listErr
}

func newAlertTestHandler(service fakeAlertService) *AlertHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAlertHandler(service, logger)
}

func TestConfigureAlertResponseMatchesAssignmentAndGlobalRule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/alerts/configure", newAlertTestHandler(fakeAlertService{
		rule: models.AlertRule{
			ID: "rule_test", GeofenceID: "geo_test", VehicleID: nil,
			EventType: "both", Status: "active",
		},
	}).Configure)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/alerts/configure",
		strings.NewReader(`{"geofence_id":"geo_test","event_type":"both"}`)))
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusCreated)
	}

	var result struct {
		AlertID    string  `json:"alert_id"`
		GeofenceID string  `json:"geofence_id"`
		VehicleID  *string `json:"vehicle_id"`
		EventType  string  `json:"event_type"`
		Status     string  `json:"status"`
		TimeNS     string  `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.AlertID != "rule_test" || result.GeofenceID != "geo_test" || result.VehicleID != nil ||
		result.EventType != "both" || result.Status != "active" || result.TimeNS == "" {
		t.Fatalf("unexpected response: %+v", result)
	}
}

func TestAlertErrorResponsesIncludeTimeNSAndHideInternalErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name       string
		register   func(*gin.Engine, *AlertHandler)
		request    *http.Request
		service    fakeAlertService
		wantStatus int
	}{
		{
			name: "invalid configuration",
			register: func(router *gin.Engine, handler *AlertHandler) {
				router.POST("/alerts/configure", handler.Configure)
			},
			request:    httptest.NewRequest(http.MethodPost, "/alerts/configure", strings.NewReader(`{"geofence_id":"geo_test"}`)),
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "configuration internal error",
			register: func(router *gin.Engine, handler *AlertHandler) {
				router.POST("/alerts/configure", handler.Configure)
			},
			request:    httptest.NewRequest(http.MethodPost, "/alerts/configure", strings.NewReader(`{"geofence_id":"geo_test","event_type":"entry"}`)),
			service:    fakeAlertService{configErr: errors.New("private database detail")},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "missing referenced record",
			register: func(router *gin.Engine, handler *AlertHandler) {
				router.POST("/alerts/configure", handler.Configure)
			},
			request: httptest.NewRequest(http.MethodPost, "/alerts/configure",
				strings.NewReader(`{"geofence_id":"missing","event_type":"entry"}`)),
			service:    fakeAlertService{configErr: models.ErrGeofenceNotFound},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "list internal error",
			register: func(router *gin.Engine, handler *AlertHandler) {
				router.GET("/alerts", handler.List)
			},
			request:    httptest.NewRequest(http.MethodGet, "/alerts", nil),
			service:    fakeAlertService{listErr: errors.New("private database detail")},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			test.register(router, newAlertTestHandler(test.service))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, test.request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			assertErrorResponseHasTimeNS(t, response)
			if strings.Contains(response.Body.String(), "private database detail") {
				t.Fatal("response exposed internal database error")
			}
		})
	}
}

func TestListAlertsReturnsEmptyArray(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/alerts", newAlertTestHandler(fakeAlertService{alerts: []models.AlertRecord{}}).List)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/alerts", nil))

	var result struct {
		Alerts []json.RawMessage `json:"alerts"`
		TimeNS string            `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Alerts == nil || len(result.Alerts) != 0 || result.TimeNS == "" {
		t.Fatalf("unexpected empty response: %+v", result)
	}
}

func TestListAlertsReturnsEmptyArrayAndExpectedFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	createdAt := time.Date(2025, 1, 15, 9, 15, 0, 0, time.UTC)
	router := gin.New()
	router.GET("/alerts", newAlertTestHandler(fakeAlertService{
		alerts: []models.AlertRecord{{
			ID: "alert_test", GeofenceID: "geo_test", GeofenceName: "Delivery",
			VehicleID: "veh_test", VehicleNumber: "V-1", EventType: "entry",
			Status: "active", CreatedAt: createdAt,
		}},
	}).List)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/alerts?geofence_id=geo_test&vehicle_id=veh_test", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	var result struct {
		Alerts []alertListItem `json:"alerts"`
		TimeNS string          `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result.Alerts) != 1 || result.Alerts[0].AlertID != "alert_test" ||
		result.Alerts[0].GeofenceName != "Delivery" || result.TimeNS == "" {
		t.Fatalf("unexpected response: %+v", result)
	}
}
