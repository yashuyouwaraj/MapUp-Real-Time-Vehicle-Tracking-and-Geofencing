package models

import (
	"errors"
	"time"
)

var (
	ErrAlertRuleDuplicate = errors.New("alert rule already exists")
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
