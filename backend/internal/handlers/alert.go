package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/alert"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type AlertService interface {
	Configure(ctx context.Context, input models.ConfigureAlertRuleInput) (models.AlertRule, error)
	List(ctx context.Context, geofenceID, vehicleID, eventType string) ([]models.ConfiguredAlertRule, error)
	UpdateStatus(ctx context.Context, alertID, status string) (models.AlertRule, error)
	ListHistory(ctx context.Context, query alert.HistoryQuery) (models.AlertHistory, error)
}

type AlertHandler struct {
	service AlertService
	logger  *slog.Logger
}

func NewAlertHandler(service AlertService, logger *slog.Logger) *AlertHandler {
	return &AlertHandler{service: service, logger: logger}
}

type configureAlertRequest struct {
	GeofenceID *string `json:"geofence_id"`
	VehicleID  *string `json:"vehicle_id"`
	EventType  *string `json:"event_type"`
}

type configureAlertResponse struct {
	AlertID    string  `json:"alert_id"`
	GeofenceID string  `json:"geofence_id"`
	VehicleID  *string `json:"vehicle_id"`
	EventType  string  `json:"event_type"`
	Status     string  `json:"status"`
	TimeNS     string  `json:"time_ns"`
}

type listAlertsResponse struct {
	Alerts []alertListItem `json:"alerts"`
	TimeNS string          `json:"time_ns"`
}

type updateAlertStatusRequest struct {
	Status *string `json:"status"`
}

type updateAlertStatusResponse struct {
	AlertID string `json:"alert_id"`
	Status  string `json:"status"`
	TimeNS  string `json:"time_ns"`
}

type alertListItem struct {
	AlertID       string    `json:"alert_id"`
	GeofenceID    string    `json:"geofence_id"`
	GeofenceName  string    `json:"geofence_name"`
	VehicleID     *string   `json:"vehicle_id"`
	VehicleNumber *string   `json:"vehicle_number"`
	EventType     string    `json:"event_type"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

func (h *AlertHandler) Configure(c *gin.Context) {
	start := time.Now()
	var request configureAlertRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeGeofenceError(c, http.StatusBadRequest, "invalid JSON request body", start)
		return
	}
	if request.GeofenceID == nil || request.EventType == nil {
		writeGeofenceError(c, http.StatusBadRequest, "geofence_id and event_type are required", start)
		return
	}

	rule, err := h.service.Configure(c.Request.Context(), models.ConfigureAlertRuleInput{
		GeofenceID: *request.GeofenceID,
		VehicleID:  request.VehicleID,
		EventType:  *request.EventType,
	})
	if err != nil {
		if alert.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		if errors.Is(err, models.ErrGeofenceNotFound) || errors.Is(err, models.ErrVehicleNotFound) {
			writeGeofenceError(c, http.StatusNotFound, "referenced geofence or vehicle not found", start)
			return
		}
		if alert.IsConflictError(err) {
			writeGeofenceError(c, http.StatusConflict, err.Error(), start)
			return
		}
		h.logger.Error("configure alert rule failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to configure alert rule", start)
		return
	}

	c.JSON(http.StatusCreated, configureAlertResponse{
		AlertID:    rule.ID,
		GeofenceID: rule.GeofenceID,
		VehicleID:  rule.VehicleID,
		EventType:  rule.EventType,
		Status:     rule.Status,
		TimeNS:     elapsedNanoseconds(start),
	})
}

func (h *AlertHandler) List(c *gin.Context) {
	start := time.Now()
	rules, err := h.service.List(
		c.Request.Context(),
		c.Query("geofence_id"),
		c.Query("vehicle_id"),
		c.Query("event_type"),
	)
	if err != nil {
		if alert.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		h.logger.Error("list alerts failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to retrieve alerts", start)
		return
	}

	items := make([]alertListItem, 0, len(rules))
	for _, item := range rules {
		items = append(items, alertListItem{
			AlertID:       item.ID,
			GeofenceID:    item.GeofenceID,
			GeofenceName:  item.GeofenceName,
			VehicleID:     item.VehicleID,
			VehicleNumber: item.VehicleNumber,
			EventType:     item.EventType,
			Status:        item.Status,
			CreatedAt:     item.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, listAlertsResponse{
		Alerts: items,
		TimeNS: elapsedNanoseconds(start),
	})
}

func (h *AlertHandler) UpdateStatus(c *gin.Context) {
	start := time.Now()
	var request updateAlertStatusRequest
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeGeofenceError(c, http.StatusBadRequest, "invalid JSON request body", start)
		return
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeGeofenceError(c, http.StatusBadRequest, "invalid JSON request body", start)
		return
	}
	if request.Status == nil {
		writeGeofenceError(c, http.StatusBadRequest, "status is required", start)
		return
	}
	rule, err := h.service.UpdateStatus(c.Request.Context(), c.Param("alert_id"), *request.Status)
	if err != nil {
		if alert.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		if errors.Is(err, models.ErrAlertRuleNotFound) {
			writeGeofenceError(c, http.StatusNotFound, "alert rule not found", start)
			return
		}
		h.logger.Error("update alert rule status failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to update alert rule status", start)
		return
	}
	c.JSON(http.StatusOK, updateAlertStatusResponse{
		AlertID: rule.ID,
		Status:  rule.Status,
		TimeNS:  elapsedNanoseconds(start),
	})
}
