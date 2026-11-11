package models

import "time"

type ViolationHistoryFilter struct {
	VehicleID  string
	GeofenceID string
	StartDate  *time.Time
	EndDate    *time.Time
	Limit      int
}

type ViolationHistoryItem struct {
	ID            string
	VehicleID     string
	VehicleNumber string
	GeofenceID    string
	GeofenceName  string
	EventType     string
	Latitude      float64
	Longitude     float64
	Timestamp     time.Time
}

type ViolationHistory struct {
	Violations []ViolationHistoryItem
	TotalCount int
}
