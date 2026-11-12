package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/violation"
)

type ViolationHistoryService interface {
	ListHistory(ctx context.Context, query violation.HistoryQuery) (models.ViolationHistory, error)
}

type ViolationHandler struct {
	service ViolationHistoryService
	logger  *slog.Logger
}

func NewViolationHandler(service ViolationHistoryService, logger *slog.Logger) *ViolationHandler {
	return &ViolationHandler{service: service, logger: logger}
}

type violationHistoryResponse struct {
	Violations  []violationHistoryItem `json:"violations"`
	TotalCount  int                    `json:"total_count"`
	Page        int                    `json:"page"`
	Limit       int                    `json:"limit"`
	TotalPages  int                    `json:"total_pages"`
	HasPrevious bool                   `json:"has_previous"`
	HasNext     bool                   `json:"has_next"`
	TimeNS      string                 `json:"time_ns"`
}

type violationHistoryItem struct {
	ID            string    `json:"id"`
	VehicleID     string    `json:"vehicle_id"`
	VehicleNumber string    `json:"vehicle_number"`
	GeofenceID    string    `json:"geofence_id"`
	GeofenceName  string    `json:"geofence_name"`
	EventType     string    `json:"event_type"`
	Latitude      float64   `json:"latitude"`
	Longitude     float64   `json:"longitude"`
	Timestamp     time.Time `json:"timestamp"`
}

func (h *ViolationHandler) History(c *gin.Context) {
	start := time.Now()
	query := violation.HistoryQuery{}
	query.VehicleID, query.VehicleIDSet = c.GetQuery("vehicle_id")
	query.GeofenceID, query.GeofenceIDSet = c.GetQuery("geofence_id")
	query.StartDate, query.StartDateSet = c.GetQuery("start_date")
	query.EndDate, query.EndDateSet = c.GetQuery("end_date")
	query.Page, query.PageSet = c.GetQuery("page")
	query.Limit, query.LimitSet = c.GetQuery("limit")

	history, err := h.service.ListHistory(c.Request.Context(), query)
	if err != nil {
		if violation.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		h.logger.Error("get violation history failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to retrieve violation history", start)
		return
	}

	items := make([]violationHistoryItem, 0, len(history.Violations))
	for _, item := range history.Violations {
		items = append(items, violationHistoryItem{
			ID:            item.ID,
			VehicleID:     item.VehicleID,
			VehicleNumber: item.VehicleNumber,
			GeofenceID:    item.GeofenceID,
			GeofenceName:  item.GeofenceName,
			EventType:     item.EventType,
			Latitude:      item.Latitude,
			Longitude:     item.Longitude,
			Timestamp:     item.Timestamp,
		})
	}
	c.JSON(http.StatusOK, violationHistoryResponse{
		Violations:  items,
		TotalCount:  history.TotalCount,
		Page:        history.Page,
		Limit:       history.Limit,
		TotalPages:  history.TotalPages,
		HasPrevious: history.Page > 1,
		HasNext:     history.Page < history.TotalPages,
		TimeNS:      elapsedNanoseconds(start),
	})
}
