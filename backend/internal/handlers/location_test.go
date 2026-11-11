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

type fakeVehicleLocationService struct {
	updateResult models.VehicleLocationUpdateResult
	updateErr    error
	getResult    models.VehicleLocationDetails
	getErr       error
}

func (s fakeVehicleLocationService) Update(context.Context, models.UpdateVehicleLocationInput) (models.VehicleLocationUpdateResult, error) {
	return s.updateResult, s.updateErr
}

func (s fakeVehicleLocationService) Get(context.Context, string) (models.VehicleLocationDetails, error) {
	return s.getResult, s.getErr
}

func newLocationTestHandler(service fakeVehicleLocationService) *VehicleLocationHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewVehicleLocationHandler(service, logger)
}

func TestUpdateLocationResponseMatchesAssignmentShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/vehicles/location", newLocationTestHandler(fakeVehicleLocationService{
		updateResult: models.VehicleLocationUpdateResult{
			VehicleID: "veh_test", LocationUpdated: true,
			CurrentGeofences: []models.CurrentGeofence{{
				GeofenceID: "geo_test", GeofenceName: "Test", Status: "inside",
			}},
		},
	}).Update)

	body := `{"vehicle_id":"veh_test","latitude":37.7,"longitude":-122.4,"timestamp":"2025-01-15T10:35:00Z"}`
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/vehicles/location", strings.NewReader(body)))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	var result struct {
		VehicleID        string `json:"vehicle_id"`
		LocationUpdated  bool   `json:"location_updated"`
		CurrentGeofences []struct {
			GeofenceID   string `json:"geofence_id"`
			GeofenceName string `json:"geofence_name"`
			Status       string `json:"status"`
		} `json:"current_geofences"`
		TimeNS string `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.VehicleID != "veh_test" || !result.LocationUpdated || len(result.CurrentGeofences) != 1 || result.TimeNS == "" {
		t.Fatalf("unexpected response: %+v", result)
	}
}

func TestUpdateLocationValidationErrorsIncludeTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name string
		body string
	}{
		{
			name: "missing field",
			body: `{"vehicle_id":"veh_test","latitude":0,"longitude":0}`,
		},
		{
			name: "invalid timestamp",
			body: `{"vehicle_id":"veh_test","latitude":0,"longitude":0,"timestamp":"2025-01-15T10:35:00"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.POST("/vehicles/location", newLocationTestHandler(fakeVehicleLocationService{}).Update)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/vehicles/location", strings.NewReader(test.body)))
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
			}
			assertErrorResponseHasTimeNS(t, response)
		})
	}
}

func TestUpdateLocationUnknownVehicleReturnsNotFoundWithTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/vehicles/location", newLocationTestHandler(fakeVehicleLocationService{
		updateErr: models.ErrVehicleNotFound,
	}).Update)
	body := `{"vehicle_id":"veh_missing","latitude":0,"longitude":0,"timestamp":"2025-01-15T10:35:00Z"}`
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/vehicles/location", strings.NewReader(body)))

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
	assertErrorResponseHasTimeNS(t, response)
}

func TestGetLocationUnknownVehicleReturnsNotFoundWithTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/vehicles/location/:vehicle_id", newLocationTestHandler(fakeVehicleLocationService{
		getErr: models.ErrVehicleNotFound,
	}).Get)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/vehicles/location/veh_missing", nil))

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
	assertErrorResponseHasTimeNS(t, response)
}

func TestGetLocationResponseMatchesAssignmentShapeAndEmptyHistory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/vehicles/location/:vehicle_id", newLocationTestHandler(fakeVehicleLocationService{
		getResult: models.VehicleLocationDetails{
			VehicleID: "veh_test", VehicleNumber: "V-1",
			CurrentLocation:  nil,
			CurrentGeofences: []models.CurrentGeofence{},
		},
	}).Get)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/vehicles/location/veh_test", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var result struct {
		VehicleID        string            `json:"vehicle_id"`
		VehicleNumber    string            `json:"vehicle_number"`
		CurrentLocation  json.RawMessage   `json:"current_location"`
		CurrentGeofences []json.RawMessage `json:"current_geofences"`
		TimeNS           string            `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.VehicleID != "veh_test" || result.VehicleNumber != "V-1" ||
		string(result.CurrentLocation) != "null" || result.CurrentGeofences == nil || len(result.CurrentGeofences) != 0 ||
		result.TimeNS == "" {
		t.Fatalf("unexpected response: %+v", result)
	}
}

func TestGetLocationDatabaseErrorIsGenericAndIncludesTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/vehicles/location/:vehicle_id", newLocationTestHandler(fakeVehicleLocationService{
		getErr: errors.New("private database detail"),
	}).Get)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/vehicles/location/veh_test", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	assertErrorResponseHasTimeNS(t, response)
	if strings.Contains(response.Body.String(), "private database detail") {
		t.Error("response exposed internal database error")
	}
}

func TestGetLocationReturnsLocationTimestamp(t *testing.T) {
	gin.SetMode(gin.TestMode)
	timestamp := time.Date(2025, 1, 15, 10, 35, 0, 0, time.UTC)
	router := gin.New()
	router.GET("/vehicles/location/:vehicle_id", newLocationTestHandler(fakeVehicleLocationService{
		getResult: models.VehicleLocationDetails{
			VehicleID: "veh_test", VehicleNumber: "V-1",
			CurrentLocation: &models.VehicleLocation{
				Latitude: 37.7, Longitude: -122.4, Timestamp: timestamp,
			},
			CurrentGeofences: []models.CurrentGeofence{},
		},
	}).Get)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/vehicles/location/veh_test", nil))

	var result struct {
		CurrentLocation currentLocationResponse `json:"current_location"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !result.CurrentLocation.Timestamp.Equal(timestamp) {
		t.Errorf("timestamp = %s, want %s", result.CurrentLocation.Timestamp, timestamp)
	}
	if result.CurrentLocation.Latitude != 37.7 || result.CurrentLocation.Longitude != -122.4 {
		t.Errorf("coordinates = (%v, %v), want (37.7, -122.4)",
			result.CurrentLocation.Latitude, result.CurrentLocation.Longitude)
	}
}
