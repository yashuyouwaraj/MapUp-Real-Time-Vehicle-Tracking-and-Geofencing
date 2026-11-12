package models

import (
	"errors"
	"time"
)

var (
	ErrAlertRuleDuplicate = errors.New("alert rule already exists")
	ErrAlertRuleNotFound  = errors.New("alert rule not found")
	ErrGeofenceNotFound   = errors.New("geofence not found")
)

type ConfigureAlertRuleInput struct {
	GeofenceID string
	VehicleID  *string
	EventType  string
}

type AlertRule struct {
	ID         string
	GeofenceID string
	VehicleID  *string
	EventType  string
	Status     string
	CreatedAt  time.Time
}

type ConfiguredAlertRule struct {
	ID            string
	GeofenceID    string
	GeofenceName  string
	VehicleID     *string
	VehicleNumber *string
	EventType     string
	Status        string
	CreatedAt     time.Time
}

type PendingAlert struct {
	ID      string
	Payload []byte
}

type AlertHistoryFilter struct {
	VehicleID  string
	GeofenceID string
	EventType  string
	StartDate  *time.Time
	EndDate    *time.Time
	Page       int
	Limit      int
	Offset     int64
}

type AlertHistoryEvent struct {
	ID            string
	EventType     string
	Timestamp     time.Time
	VehicleID     string
	VehicleNumber string
	DriverName    string
	GeofenceID    string
	GeofenceName  string
	Category      string
	Latitude      float64
	Longitude     float64
}

type AlertHistory struct {
	Events     []AlertHistoryEvent
	TotalCount int
	Page       int
	Limit      int
	TotalPages int
}
