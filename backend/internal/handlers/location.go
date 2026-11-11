package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/vehicle"
)

type VehicleLocationService interface {
	Update(ctx context.Context, input models.UpdateVehicleLocationInput) (models.VehicleLocationUpdateResult, error)
	Get(ctx context.Context, vehicleID string) (models.VehicleLocationDetails, error)
}

type VehicleLocationHandler struct {
	service VehicleLocationService
	logger  *slog.Logger
}

func NewVehicleLocationHandler(service VehicleLocationService, logger *slog.Logger) *VehicleLocationHandler {
	return &VehicleLocationHandler{service: service, logger: logger}
}

type updateLocationRequest struct {
	VehicleID *string  `json:"vehicle_id"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Timestamp *string  `json:"timestamp"`
}

type updateLocationResponse struct {
	VehicleID        string                    `json:"vehicle_id"`
	LocationUpdated  bool                      `json:"location_updated"`
	CurrentGeofences []updatedLocationGeofence `json:"current_geofences"`
	TimeNS           string                    `json:"time_ns"`
}

type updatedLocationGeofence struct {
	GeofenceID   string `json:"geofence_id"`
	GeofenceName string `json:"geofence_name"`
	Status       string `json:"status"`
}

type currentLocationResponse struct {
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Timestamp time.Time `json:"timestamp"`
}

type currentVehicleGeofenceResponse struct {
	GeofenceID   string `json:"geofence_id"`
	GeofenceName string `json:"geofence_name"`
	Category     string `json:"category"`
}

type vehicleLocationResponse struct {
	VehicleID        string                           `json:"vehicle_id"`
	VehicleNumber    string                           `json:"vehicle_number"`
	CurrentLocation  *currentLocationResponse         `json:"current_location"`
	CurrentGeofences []currentVehicleGeofenceResponse `json:"current_geofences"`
	TimeNS           string                           `json:"time_ns"`
}

func (h *VehicleLocationHandler) Update(c *gin.Context) {
	start := time.Now()
	var request updateLocationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeGeofenceError(c, http.StatusBadRequest, "invalid JSON request body", start)
		return
	}
	if request.VehicleID == nil || request.Latitude == nil ||
		request.Longitude == nil || request.Timestamp == nil {
		writeGeofenceError(c, http.StatusBadRequest, "vehicle_id, latitude, longitude, and timestamp are required", start)
		return
	}

	timestamp, err := vehicle.ParseLocationTimestamp(*request.Timestamp)
	if err != nil {
		writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
		return
	}

	result, err := h.service.Update(c.Request.Context(), models.UpdateVehicleLocationInput{
		VehicleID: *request.VehicleID,
		Latitude:  *request.Latitude,
		Longitude: *request.Longitude,
		Timestamp: timestamp,
	})
	if err != nil {
		if vehicle.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		if errors.Is(err, models.ErrVehicleNotFound) {
			writeGeofenceError(c, http.StatusNotFound, "vehicle not found", start)
			return
		}
		h.logger.Error("update vehicle location failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to update vehicle location", start)
		return
	}

	currentGeofences := make([]updatedLocationGeofence, 0, len(result.CurrentGeofences))
	for _, current := range result.CurrentGeofences {
		currentGeofences = append(currentGeofences, updatedLocationGeofence{
			GeofenceID:   current.GeofenceID,
			GeofenceName: current.GeofenceName,
			Status:       current.Status,
		})
	}
	c.JSON(http.StatusOK, updateLocationResponse{
		VehicleID:        result.VehicleID,
		LocationUpdated:  result.LocationUpdated,
		CurrentGeofences: currentGeofences,
		TimeNS:           elapsedNanoseconds(start),
	})
}

func (h *VehicleLocationHandler) Get(c *gin.Context) {
	start := time.Now()
	details, err := h.service.Get(c.Request.Context(), c.Param("vehicle_id"))
	if err != nil {
		if vehicle.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		if errors.Is(err, models.ErrVehicleNotFound) {
			writeGeofenceError(c, http.StatusNotFound, "vehicle not found", start)
			return
		}
		h.logger.Error("get vehicle location failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to retrieve vehicle location", start)
		return
	}

	var currentLocation *currentLocationResponse
	if details.CurrentLocation != nil {
		currentLocation = &currentLocationResponse{
			Latitude:  details.CurrentLocation.Latitude,
			Longitude: details.CurrentLocation.Longitude,
			Timestamp: details.CurrentLocation.Timestamp,
		}
	}
	currentGeofences := make([]currentVehicleGeofenceResponse, 0, len(details.CurrentGeofences))
	for _, current := range details.CurrentGeofences {
		currentGeofences = append(currentGeofences, currentVehicleGeofenceResponse{
			GeofenceID:   current.GeofenceID,
			GeofenceName: current.GeofenceName,
			Category:     current.Category,
		})
	}

	c.JSON(http.StatusOK, vehicleLocationResponse{
		VehicleID:        details.VehicleID,
		VehicleNumber:    details.VehicleNumber,
		CurrentLocation:  currentLocation,
		CurrentGeofences: currentGeofences,
		TimeNS:           elapsedNanoseconds(start),
	})
}
