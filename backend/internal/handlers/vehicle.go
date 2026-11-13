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

type VehicleService interface {
	Create(ctx context.Context, input models.CreateVehicleInput) (models.Vehicle, error)
	List(ctx context.Context) ([]models.Vehicle, error)
	UpdateStatus(ctx context.Context, input models.UpdateVehicleStatusInput) (models.Vehicle, error)
}

type VehicleHandler struct {
	service VehicleService
	logger  *slog.Logger
}

func NewVehicleHandler(service VehicleService, logger *slog.Logger) *VehicleHandler {
	return &VehicleHandler{service: service, logger: logger}
}

type createVehicleRequest struct {
	VehicleNumber *string `json:"vehicle_number"`
	DriverName    *string `json:"driver_name"`
	VehicleType   *string `json:"vehicle_type"`
	Phone         *string `json:"phone"`
}

type createVehicleResponse struct {
	ID            string `json:"id"`
	VehicleNumber string `json:"vehicle_number"`
	Status        string `json:"status"`
	TimeNS        string `json:"time_ns"`
}

type listVehiclesResponse struct {
	Vehicles []vehicleListItem `json:"vehicles"`
	TimeNS   string            `json:"time_ns"`
}

type updateVehicleStatusRequest struct {
	Status *string `json:"status"`
}

type updateVehicleStatusResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	TimeNS string `json:"time_ns"`
}

type vehicleListItem struct {
	ID               string                   `json:"id"`
	VehicleNumber    string                   `json:"vehicle_number"`
	DriverName       string                   `json:"driver_name"`
	VehicleType      string                   `json:"vehicle_type"`
	Phone            string                   `json:"phone"`
	Status           string                   `json:"status"`
	CreatedAt        time.Time                `json:"created_at"`
	CurrentLocation  *models.VehicleLocation  `json:"current_location"`
	CurrentGeofences []models.CurrentGeofence `json:"current_geofences"`
}

func (h *VehicleHandler) Create(c *gin.Context) {
	start := time.Now()
	var request createVehicleRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeGeofenceError(c, http.StatusBadRequest, "invalid JSON request body", start)
		return
	}
	if request.VehicleNumber == nil || request.DriverName == nil ||
		request.VehicleType == nil || request.Phone == nil {
		writeGeofenceError(c, http.StatusBadRequest, "vehicle_number, driver_name, vehicle_type, and phone are required", start)
		return
	}

	created, err := h.service.Create(c.Request.Context(), models.CreateVehicleInput{
		VehicleNumber: *request.VehicleNumber,
		DriverName:    *request.DriverName,
		VehicleType:   *request.VehicleType,
		Phone:         *request.Phone,
	})
	if err != nil {
		if vehicle.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		if vehicle.IsConflictError(err) {
			writeGeofenceError(c, http.StatusConflict, err.Error(), start)
			return
		}
		h.logger.Error("create vehicle failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to create vehicle", start)
		return
	}

	c.JSON(http.StatusCreated, createVehicleResponse{
		ID:            created.ID,
		VehicleNumber: created.VehicleNumber,
		Status:        created.Status,
		TimeNS:        elapsedNanoseconds(start),
	})
}

func (h *VehicleHandler) List(c *gin.Context) {
	start := time.Now()
	vehicles, err := h.service.List(c.Request.Context())
	if err != nil {
		h.logger.Error("list vehicles failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to retrieve vehicles", start)
		return
	}

	items := make([]vehicleListItem, 0, len(vehicles))
	for _, item := range vehicles {
		currentGeofences := item.CurrentGeofences
		if currentGeofences == nil {
			currentGeofences = make([]models.CurrentGeofence, 0)
		}
		items = append(items, vehicleListItem{
			ID:               item.ID,
			VehicleNumber:    item.VehicleNumber,
			DriverName:       item.DriverName,
			VehicleType:      item.VehicleType,
			Phone:            item.Phone,
			Status:           item.Status,
			CreatedAt:        item.CreatedAt,
			CurrentLocation:  item.CurrentLocation,
			CurrentGeofences: currentGeofences,
		})
	}

	c.JSON(http.StatusOK, listVehiclesResponse{
		Vehicles: items,
		TimeNS:   elapsedNanoseconds(start),
	})
}

func (h *VehicleHandler) UpdateStatus(c *gin.Context) {
	start := time.Now()
	var request updateVehicleStatusRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeGeofenceError(c, http.StatusBadRequest, "invalid JSON request body", start)
		return
	}
	if request.Status == nil {
		writeGeofenceError(c, http.StatusBadRequest, "status is required", start)
		return
	}
	updated, err := h.service.UpdateStatus(c.Request.Context(), models.UpdateVehicleStatusInput{
		VehicleID: c.Param("vehicle_id"),
		Status:    *request.Status,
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
		h.logger.Error("update vehicle status failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to update vehicle status", start)
		return
	}
	c.JSON(http.StatusOK, updateVehicleStatusResponse{
		ID:     updated.ID,
		Status: updated.Status,
		TimeNS: elapsedNanoseconds(start),
	})
}
