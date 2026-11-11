package handlers

import (
	"context"
	"encoding/json"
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

type fakeGeofenceService struct {
	created models.Geofence
	listed  []models.Geofence
}

func (s fakeGeofenceService) Create(context.Context, models.CreateGeofenceInput) (models.Geofence, error) {
	return s.created, nil
}

func (s fakeGeofenceService) List(context.Context, string) ([]models.Geofence, error) {
	return s.listed, nil
}

func TestCreateGeofenceResponseMatchesAssignmentShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewGeofenceHandler(fakeGeofenceService{
		created: models.Geofence{ID: "geo_test", Name: "Test", Status: "active"},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := gin.New()
	router.POST("/geofences", handler.Create)

	body := `{"name":"Test","category":"delivery_zone","coordinates":[[1,2],[1,3],[2,3],[1,2]]}`
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/geofences", strings.NewReader(body)))

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusCreated, response.Body)
	}

	var result map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	for _, field := range []string{"id", "name", "status", "time_ns"} {
		if _, ok := result[field]; !ok {
			t.Errorf("response is missing %q", field)
		}
	}
	if len(result) != 4 {
		t.Errorf("response contains %d fields, want exactly four", len(result))
	}
}

func TestCreateGeofenceValidationErrorIncludesTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewGeofenceHandler(fakeGeofenceService{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := gin.New()
	router.POST("/geofences", handler.Create)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodPost,
		"/geofences",
		strings.NewReader(`{"name":"Test","category":"delivery_zone"}`),
	))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	var result errorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if result.Message == "" || result.TimeNS == "" {
		t.Errorf("expected message and time_ns in error response, got %+v", result)
	}
}

func TestListGeofencesReturnsCoordinatesInAPIFormat(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewGeofenceHandler(fakeGeofenceService{
		listed: []models.Geofence{{
			ID: "geo_test", Name: "Test", Description: "Description",
			Coordinates: []models.Coordinate{{37.7749, -122.4194}},
			Category:    "delivery_zone", CreatedAt: time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC),
			Status: "active",
		}},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	router := gin.New()
	router.GET("/geofences", handler.List)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/geofences", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var result struct {
		Geofences []map[string]json.RawMessage `json:"geofences"`
		TimeNS    string                       `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result.Geofences) != 1 || result.TimeNS == "" {
		t.Fatalf("unexpected response: %+v", result)
	}
	if _, ok := result.Geofences[0]["status"]; ok {
		t.Error("GET geofence item unexpectedly includes status")
	}
	var coordinates [][]float64
	if err := json.Unmarshal(result.Geofences[0]["coordinates"], &coordinates); err != nil {
		t.Fatalf("decode coordinates: %v", err)
	}
	if len(coordinates) != 1 || coordinates[0][0] != 37.7749 || coordinates[0][1] != -122.4194 {
		t.Errorf("coordinates = %v, want API [latitude, longitude] order", coordinates)
	}
}
