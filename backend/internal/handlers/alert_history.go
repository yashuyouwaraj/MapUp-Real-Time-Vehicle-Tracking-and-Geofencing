package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/alert"
)

type alertHistoryResponse struct {
	Alerts      []alertHistoryItem `json:"alerts"`
	TotalCount  int                `json:"total_count"`
	Page        int                `json:"page"`
	Limit       int                `json:"limit"`
	TotalPages  int                `json:"total_pages"`
	HasPrevious bool               `json:"has_previous"`
	HasNext     bool               `json:"has_next"`
	TimeNS      string             `json:"time_ns"`
}

type alertHistoryItem struct {
	EventID   string               `json:"event_id"`
	EventType string               `json:"event_type"`
	Timestamp time.Time            `json:"timestamp"`
	Vehicle   alertHistoryVehicle  `json:"vehicle"`
	Geofence  alertHistoryGeofence `json:"geofence"`
	Location  alertHistoryLocation `json:"location"`
}

type alertHistoryVehicle struct {
	VehicleID     string `json:"vehicle_id"`
	VehicleNumber string `json:"vehicle_number"`
	DriverName    string `json:"driver_name"`
}

type alertHistoryGeofence struct {
	GeofenceID   string `json:"geofence_id"`
	GeofenceName string `json:"geofence_name"`
	Category     string `json:"category"`
}

type alertHistoryLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (h *AlertHandler) History(c *gin.Context) {
	start := time.Now()
	query := alert.HistoryQuery{}
	query.VehicleID, query.VehicleIDSet = c.GetQuery("vehicle_id")
	query.GeofenceID, query.GeofenceIDSet = c.GetQuery("geofence_id")
	query.EventType, query.EventTypeSet = c.GetQuery("event_type")
	query.StartDate, query.StartDateSet = c.GetQuery("start_date")
	query.EndDate, query.EndDateSet = c.GetQuery("end_date")
	query.Page, query.PageSet = c.GetQuery("page")
	query.Limit, query.LimitSet = c.GetQuery("limit")

	history, err := h.service.ListHistory(c.Request.Context(), query)
	if err != nil {
		if alert.IsValidationError(err) {
			writeGeofenceError(c, http.StatusBadRequest, err.Error(), start)
			return
		}
		h.logger.Error("list alert history failed", "error", err)
		writeGeofenceError(c, http.StatusInternalServerError, "unable to retrieve alert history", start)
		return
	}

	items := make([]alertHistoryItem, 0, len(history.Events))
	for _, event := range history.Events {
		items = append(items, alertHistoryItem{
			EventID:   event.ID,
			EventType: event.EventType,
			Timestamp: event.Timestamp,
			Vehicle: alertHistoryVehicle{
				VehicleID:     event.VehicleID,
				VehicleNumber: event.VehicleNumber,
				DriverName:    event.DriverName,
			},
			Geofence: alertHistoryGeofence{
				GeofenceID:   event.GeofenceID,
				GeofenceName: event.GeofenceName,
				Category:     event.Category,
			},
			Location: alertHistoryLocation{
				Latitude:  event.Latitude,
				Longitude: event.Longitude,
			},
		})
	}
	c.JSON(http.StatusOK, alertHistoryResponse{
		Alerts:      items,
		TotalCount:  history.TotalCount,
		Page:        history.Page,
		Limit:       history.Limit,
		TotalPages:  history.TotalPages,
		HasPrevious: history.Page > 1,
		HasNext:     history.Page < history.TotalPages,
		TimeNS:      elapsedNanoseconds(start),
	})
}
