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
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/alert"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type fakeAlertService struct {
	rule          models.AlertRule
	rules         []models.ConfiguredAlertRule
	configErr     error
	listErr       error
	listGeofence  string
	listVehicle   string
	eventType     string
	statusErr     error
	updateCalls   int
	updatedID     string
	updatedStatus string
	history       models.AlertHistory
}

type alertTestSessionStore struct {
	sessions map[[32]byte]auth.Session
}

func (store *alertTestSessionStore) Create(_ context.Context, session auth.Session) error {
	store.sessions[session.Fingerprint] = session
	return nil
}

func (store *alertTestSessionStore) FindActive(
	_ context.Context,
	fingerprint [32]byte,
	now time.Time,
) (auth.Session, bool, error) {
	session, exists := store.sessions[fingerprint]
	return session, exists && now.Before(session.ExpiresAt), nil
}

func (store *alertTestSessionStore) Revoke(_ context.Context, fingerprint [32]byte) error {
	delete(store.sessions, fingerprint)
	return nil
}

func (store *alertTestSessionStore) CleanupExpired(context.Context) error {
	return nil
}

func (s fakeAlertService) Configure(context.Context, models.ConfigureAlertRuleInput) (models.AlertRule, error) {
	return s.rule, s.configErr
}

func (s *fakeAlertService) List(_ context.Context, geofenceID, vehicleID, eventType string) ([]models.ConfiguredAlertRule, error) {
	s.listGeofence = geofenceID
	s.listVehicle = vehicleID
	s.eventType = eventType
	return s.rules, s.listErr
}

func (s *fakeAlertService) UpdateStatus(_ context.Context, alertID, status string) (models.AlertRule, error) {
	s.updateCalls++
	s.updatedID = alertID
	s.updatedStatus = status
	return models.AlertRule{ID: alertID, Status: status}, s.statusErr
}

func (s *fakeAlertService) ListHistory(context.Context, alert.HistoryQuery) (models.AlertHistory, error) {
	if s.history.Events == nil {
		s.history.Events = []models.AlertHistoryEvent{}
	}
	return s.history, nil
}

func newAlertTestHandler(service *fakeAlertService) *AlertHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAlertHandler(service, logger)
}

func TestConfigureAlertResponseMatchesAssignmentAndGlobalRule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/alerts/configure", newAlertTestHandler(&fakeAlertService{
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
		service    *fakeAlertService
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
			service:    &fakeAlertService{configErr: errors.New("private database detail")},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "missing referenced record",
			register: func(router *gin.Engine, handler *AlertHandler) {
				router.POST("/alerts/configure", handler.Configure)
			},
			request: httptest.NewRequest(http.MethodPost, "/alerts/configure",
				strings.NewReader(`{"geofence_id":"missing","event_type":"entry"}`)),
			service:    &fakeAlertService{configErr: models.ErrGeofenceNotFound},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "list internal error",
			register: func(router *gin.Engine, handler *AlertHandler) {
				router.GET("/alerts", handler.List)
			},
			request:    httptest.NewRequest(http.MethodGet, "/alerts", nil),
			service:    &fakeAlertService{listErr: errors.New("private database detail")},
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

func TestListConfiguredAlertsReturnsEmptyArray(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/alerts", newAlertTestHandler(&fakeAlertService{rules: []models.ConfiguredAlertRule{}}).List)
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

func TestListConfiguredAlertsReturnsRuleFieldsAndQueryFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	createdAt := time.Date(2025, 1, 15, 9, 15, 0, 0, time.UTC)
	vehicleID := "veh_test"
	vehicleNumber := "V-1"
	service := &fakeAlertService{
		rules: []models.ConfiguredAlertRule{{
			ID: "rule_test", GeofenceID: "geo_test", GeofenceName: "Delivery",
			VehicleID: &vehicleID, VehicleNumber: &vehicleNumber, EventType: "entry",
			Status: "active", CreatedAt: createdAt,
		}},
	}
	router := gin.New()
	router.GET("/alerts", newAlertTestHandler(service).List)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/alerts?geofence_id=geo_test&vehicle_id=veh_test&event_type=entry", nil))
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
	if len(result.Alerts) != 1 || result.Alerts[0].AlertID != "rule_test" ||
		result.Alerts[0].GeofenceName != "Delivery" || result.Alerts[0].VehicleID == nil ||
		*result.Alerts[0].VehicleID != vehicleID || result.Alerts[0].VehicleNumber == nil ||
		*result.Alerts[0].VehicleNumber != vehicleNumber || result.TimeNS == "" {
		t.Fatalf("unexpected response: %+v", result)
	}
	if service.listGeofence != "geo_test" || service.listVehicle != "veh_test" || service.eventType != "entry" {
		t.Errorf("query filters = (%q, %q, %q), want (geo_test, veh_test, entry)", service.listGeofence, service.listVehicle, service.eventType)
	}
}

func TestListConfiguredGlobalRuleReturnsNullVehicleFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/alerts", newAlertTestHandler(&fakeAlertService{
		rules: []models.ConfiguredAlertRule{{
			ID: "rule_global", GeofenceID: "geo_test", GeofenceName: "Delivery",
			EventType: "both", Status: "active",
		}},
	}).List)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/alerts", nil))

	var result struct {
		Alerts []map[string]json.RawMessage `json:"alerts"`
		TimeNS string                       `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result.Alerts) != 1 || string(result.Alerts[0]["vehicle_id"]) != "null" ||
		string(result.Alerts[0]["vehicle_number"]) != "null" || result.TimeNS == "" {
		t.Fatalf("unexpected global-rule response: %+v", result)
	}
}

func TestUpdateAlertStatusIncludesStandardResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeAlertService{}
	router := gin.New()
	router.PATCH("/alerts/:alert_id/status", newAlertTestHandler(service).UpdateStatus)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/alerts/rule_00000000-0000-0000-0000-000000000001/status",
		strings.NewReader(`{"status":"inactive"}`)))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if string(result["alert_id"]) != `"rule_00000000-0000-0000-0000-000000000001"` ||
		string(result["status"]) != `"inactive"` || len(result["time_ns"]) == 0 ||
		len(result) != 3 || service.updateCalls != 1 || service.updatedStatus != "inactive" {
		t.Fatalf("unexpected status response: %s", response.Body.String())
	}
}

func TestUpdateAlertStatusRejectsMalformedAndMissingStatusBodies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name string
		body string
	}{
		{name: "malformed JSON", body: `{"status":"active"`},
		{name: "missing status", body: `{}`},
		{name: "null status", body: `{"status":null}`},
		{name: "wrong status type", body: `{"status":1}`},
		{name: "unknown field", body: `{"status":"active","enabled":true}`},
		{name: "trailing JSON", body: `{"status":"active"}{}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeAlertService{}
			router := gin.New()
			router.PATCH("/alerts/:alert_id/status", newAlertTestHandler(service).UpdateStatus)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(
				http.MethodPatch,
				"/alerts/rule_00000000-0000-0000-0000-000000000001/status",
				strings.NewReader(test.body),
			))
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body.String())
			}
			assertErrorResponseHasTimeNS(t, response)
			if service.updateCalls != 0 {
				t.Fatal("invalid request reached the alert service")
			}
		})
	}
}

func TestUpdateAlertStatusMapsValidationAndNotFoundErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, test := range []struct {
		name       string
		serviceErr error
		wantStatus int
	}{
		{
			name:       "invalid status",
			serviceErr: &alert.ValidationError{Message: "status must be active or inactive"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing rule",
			serviceErr: models.ErrAlertRuleNotFound,
			wantStatus: http.StatusNotFound,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.PATCH("/alerts/:alert_id/status", newAlertTestHandler(&fakeAlertService{
				statusErr: test.serviceErr,
			}).UpdateStatus)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(
				http.MethodPatch,
				"/alerts/rule_00000000-0000-0000-0000-000000000001/status",
				strings.NewReader(`{"status":"active"}`),
			))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.wantStatus, response.Body.String())
			}
			assertErrorResponseHasTimeNS(t, response)
		})
	}
}

func TestUpdateAlertStatusRequiresAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, err := auth.New(
		"test-user",
		"test-password",
		[]byte(strings.Repeat("s", 32)),
		false,
		&alertTestSessionStore{sessions: make(map[[32]byte]auth.Session)},
	)
	if err != nil {
		t.Fatalf("create test authenticator: %v", err)
	}
	service := &fakeAlertService{}
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	business := router.Group("")
	business.Use(authenticator.Middleware())
	business.PATCH("/alerts/:alert_id/status", newAlertTestHandler(service).UpdateStatus)

	request := httptest.NewRequest(http.MethodPatch,
		"/alerts/rule_00000000-0000-0000-0000-000000000001/status",
		strings.NewReader(`{"status":"inactive"}`))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status update = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	assertErrorResponseHasTimeNS(t, response)
	if service.updateCalls != 0 {
		t.Fatal("unauthenticated request reached the alert service")
	}

	loginResponse := httptest.NewRecorder()
	router.ServeHTTP(loginResponse, httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"test-user","password":"test-password"}`)))
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("test login status = %d, want %d", loginResponse.Code, http.StatusOK)
	}
	cookies := loginResponse.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("login returned %d cookies, want one session cookie", len(cookies))
	}

	authorizedRequest := httptest.NewRequest(http.MethodPatch,
		"/alerts/rule_00000000-0000-0000-0000-000000000001/status",
		strings.NewReader(`{"status":"active"}`))
	authorizedRequest.AddCookie(cookies[0])
	authorizedResponse := httptest.NewRecorder()
	router.ServeHTTP(authorizedResponse, authorizedRequest)
	if authorizedResponse.Code != http.StatusOK {
		t.Fatalf("authenticated status update = %d, want %d: %s",
			authorizedResponse.Code, http.StatusOK, authorizedResponse.Body.String())
	}
	if service.updateCalls != 1 || service.updatedStatus != "active" {
		t.Fatalf("authenticated request reached service %d times with status %q",
			service.updateCalls, service.updatedStatus)
	}
}

func TestAlertHistoryResponseHasDetailsAndPagination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	timestamp := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	service := &fakeAlertService{history: models.AlertHistory{
		Events: []models.AlertHistoryEvent{{
			ID: "alert_test", EventType: "entry", Timestamp: timestamp,
			VehicleID: "veh_test", VehicleNumber: "V-1", DriverName: "Driver",
			GeofenceID: "geo_test", GeofenceName: "Zone", Category: "delivery_zone",
			Latitude: 37.5, Longitude: -122.5,
		}},
		TotalCount: 6, Page: 2, Limit: 5, TotalPages: 2,
	}}
	router := gin.New()
	router.GET("/alerts/history", newAlertTestHandler(service).History)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet,
		"/alerts/history?vehicle_id=veh_test&geofence_id=geo_test&event_type=entry&page=2&limit=5", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var result struct {
		Alerts     []map[string]json.RawMessage `json:"alerts"`
		TotalCount int                          `json:"total_count"`
		Page       int                          `json:"page"`
		Limit      int                          `json:"limit"`
		TotalPages int                          `json:"total_pages"`
		HasNext    bool                         `json:"has_next"`
		TimeNS     string                       `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result.Alerts) != 1 || result.TotalCount != 6 || result.Page != 2 ||
		result.Limit != 5 || result.TotalPages != 2 || result.HasNext || result.TimeNS == "" {
		t.Fatalf("unexpected alert history response: %+v", result)
	}
	if !json.Valid(result.Alerts[0]["vehicle"]) || !json.Valid(result.Alerts[0]["geofence"]) ||
		!json.Valid(result.Alerts[0]["location"]) {
		t.Fatalf("nested alert details missing: %+v", result.Alerts[0])
	}
}
