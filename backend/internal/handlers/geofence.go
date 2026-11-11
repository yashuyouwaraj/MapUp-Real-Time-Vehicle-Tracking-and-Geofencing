package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/geofence"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type GeofenceService interface {
	Create(ctx context.Context, input models.CreateGeofenceInput) (models.Geofence, error)
	List(ctx context.Context, category string) ([]models.Geofence, error)
}

type GeofenceHandler struct {
	service GeofenceService
	logger  *slog.Logger
}

func NewGeofenceHandler(service GeofenceService, logger *slog.Logger) *GeofenceHandler {
	return &GeofenceHandler{service: service, logger: logger}
}

type createGeofenceRequest struct {
	Name        *string      `json:"name"`
	Description string       `json:"description"`
	Coordinates *[][]float64 `json:"coordinates"`
	Category    *string      `json:"category"`
}

type createGeofenceResponse struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	TimeNS string `json:"time_ns"`
}

type listGeofencesResponse struct {
	Geofences []geofenceListItem `json:"geofences"`
	TimeNS    string             `json:"time_ns"`
}

type geofenceListItem struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Coordinates []models.Coordinate `json:"coordinates"`
	Category    string              `json:"category"`
	CreatedAt   time.Time           `json:"created_at"`
}

type errorResponse struct {
	Message string `json:"message"`
	TimeNS  string `json:"time_ns"`
}

func (h *GeofenceHandler) Create(c *gin.Context) {
	start := time.Now()
	var request createGeofenceRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		writeGeofenceError(c, http.StatusBadRequest, "invalid JSON request body", start)
		return
	}
	if request.Name == nil || request.Category == nil || request.Coordinates == nil {
		writeGeofenceError(c, http.StatusBadRequest, "name, category, and coordinates are required", start)
		return
	}

	created, err := h.service.Create(c.Request.Context(), models.CreateGeofenceInput{
		Name:        *request.Name,
		Description: request.Description,
		Category:    *request.Category,
		Coordinates: *request.Coordinates,
	})
	if err != nil {
		if geofence.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		h.logger.Error("create geofence failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to create geofence", start)
		return
	}

	c.JSON(http.StatusCreated, createGeofenceResponse{
		ID:     created.ID,
		Name:   created.Name,
		Status: created.Status,
		TimeNS: elapsedNanoseconds(start),
	})
}

func (h *GeofenceHandler) List(c *gin.Context) {
	start := time.Now()
	geofences, err := h.service.List(c.Request.Context(), c.Query("category"))
	if err != nil {
		if geofence.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		h.logger.Error("list geofences failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to retrieve geofences", start)
		return
	}

	items := make([]geofenceListItem, 0, len(geofences))
	for _, item := range geofences {
		items = append(items, geofenceListItem{
			ID:          item.ID,
			Name:        item.Name,
			Description: item.Description,
			Coordinates: item.Coordinates,
			Category:    item.Category,
			CreatedAt:   item.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, listGeofencesResponse{
		Geofences: items,
		TimeNS:    elapsedNanoseconds(start),
	})
}

func writeGeofenceError(c *gin.Context, status int, message string, start time.Time) {
	WriteAPIError(c, status, message, start)
}

func WriteAPIError(c *gin.Context, status int, message string, start time.Time) {
	c.JSON(status, errorResponse{
		Message: message,
		TimeNS:  elapsedNanoseconds(start),
	})
}

func elapsedNanoseconds(start time.Time) string {
	return strconv.FormatInt(time.Since(start).Nanoseconds(), 10)
}
