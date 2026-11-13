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
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/vehicle"
)

type fakeVehicleService struct {
	created   models.Vehicle
	vehicles  []models.Vehicle
	createErr error
	listErr   error
	updated   models.Vehicle
	updateErr error
}

func (s fakeVehicleService) Create(context.Context, models.CreateVehicleInput) (models.Vehicle, error) {
	return s.created, s.createErr
}

func (s fakeVehicleService) List(context.Context) ([]models.Vehicle, error) {
	return s.vehicles, s.listErr
}

func (s fakeVehicleService) UpdateStatus(_ context.Context, input models.UpdateVehicleStatusInput) (models.Vehicle, error) {
	if s.updated.ID == "" {
		s.updated.ID = input.VehicleID
	}
	if s.updated.Status == "" {
		s.updated.Status = input.Status
	}
	return s.updated, s.updateErr
}

func newVehicleTestHandler(service fakeVehicleService) *VehicleHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewVehicleHandler(service, logger)
}

func TestCreateVehicleResponseMatchesAssignmentShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := newVehicleTestHandler(fakeVehicleService{created: models.Vehicle{
		ID: "veh_test", VehicleNumber: "KA-01-AB-1234", Status: "active",
	}})
	router := gin.New()
	router.POST("/vehicles", handler.Create)

	body := `{"vehicle_number":"KA-01-AB-1234","driver_name":"John Doe","vehicle_type":"truck","phone":"+1234567890"}`
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/vehicles", strings.NewReader(body)))
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusCreated)
	}

	var result map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	for _, field := range []string{"id", "vehicle_number", "status", "time_ns"} {
		if _, ok := result[field]; !ok {
			t.Errorf("response missing %q", field)
		}
	}
	if len(result) != 4 {
		t.Errorf("response contains %d fields, want exactly four", len(result))
	}
}

func TestCreateVehicleMissingRequiredFieldIncludesTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/vehicles", newVehicleTestHandler(fakeVehicleService{}).Create)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(
		http.MethodPost,
		"/vehicles",
		strings.NewReader(`{"vehicle_number":"V-1","driver_name":"Driver","vehicle_type":"truck"}`),
	))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	assertErrorResponseHasTimeNS(t, response)
}

func TestCreateVehicleDuplicateReturnsConflictWithTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/vehicles", newVehicleTestHandler(fakeVehicleService{
		createErr: &vehicle.ConflictError{Message: "vehicle_number already exists"},
	}).Create)

	body := `{"vehicle_number":"V-1","driver_name":"Driver","vehicle_type":"truck","phone":"123"}`
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/vehicles", strings.NewReader(body)))
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusConflict)
	}
	assertErrorResponseHasTimeNS(t, response)
}

func TestListVehiclesReturnsFieldsAndEmptyArray(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name     string
		vehicles []models.Vehicle
	}{
		{
			name: "with vehicle",
			vehicles: []models.Vehicle{{
				ID: "veh_test", VehicleNumber: "V-1", DriverName: "Driver",
				VehicleType: "truck", Phone: "123", Status: "active",
				CreatedAt: time.Date(2025, 1, 15, 9, 0, 0, 0, time.UTC),
			}},
		},
		{name: "empty", vehicles: []models.Vehicle{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := gin.New()
			router.GET("/vehicles", newVehicleTestHandler(fakeVehicleService{vehicles: test.vehicles}).List)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/vehicles", nil))

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
			}
			var result struct {
				Vehicles []map[string]json.RawMessage `json:"vehicles"`
				TimeNS   string                       `json:"time_ns"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if len(result.Vehicles) != len(test.vehicles) || result.Vehicles == nil || result.TimeNS == "" {
				t.Fatalf("unexpected list response: %+v", result)
			}
			if len(result.Vehicles) > 0 {
				for _, field := range []string{
					"id", "vehicle_number", "driver_name", "vehicle_type",
					"phone", "status", "created_at",
				} {
					if _, ok := result.Vehicles[0][field]; !ok {
						t.Errorf("vehicle item missing %q", field)
					}
				}
			}
		})
	}
}

func TestListVehicleDatabaseErrorIsGenericAndIncludesTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/vehicles", newVehicleTestHandler(fakeVehicleService{
		listErr: errors.New("database internals must not be exposed"),
	}).List)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/vehicles", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	assertErrorResponseHasTimeNS(t, response)
	if strings.Contains(response.Body.String(), "database internals") {
		t.Error("response exposed internal database error")
	}
}

func TestUpdateVehicleStatusReturnsPersistedStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.PATCH("/vehicles/:vehicle_id/status", newVehicleTestHandler(fakeVehicleService{}).UpdateStatus)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/vehicles/veh_test/status", strings.NewReader(`{"status":"inactive"}`)))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var result struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		TimeNS string `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.ID != "veh_test" || result.Status != "inactive" || result.TimeNS == "" {
		t.Errorf("unexpected response: %+v", result)
	}
}

func assertErrorResponseHasTimeNS(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	var body struct {
		Message string `json:"message"`
		TimeNS  string `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body.Message == "" || body.TimeNS == "" {
		t.Errorf("error response missing message/time_ns: %+v", body)
	}
}
