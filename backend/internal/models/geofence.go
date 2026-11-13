package models

import (
	"errors"
	"time"
)

var ErrInvalidPolygon = errors.New("polygon is not geometrically valid")
var ErrDuplicateVehicleNumber = errors.New("vehicle number already exists")
var ErrVehicleNotFound = errors.New("vehicle not found")

type Coordinate [2]float64

type Geofence struct {
	ID          string
	Name        string
	Description string
	Coordinates []Coordinate
	Category    string
	CreatedAt   time.Time
	Status      string
}

type CreateGeofenceInput struct {
	Name        string
	Description string
	Category    string
	Coordinates [][]float64
}

type Vehicle struct {
	ID               string
	VehicleNumber    string
	DriverName       string
	VehicleType      string
	Phone            string
	Status           string
	CreatedAt        time.Time
	CurrentLocation  *VehicleLocation
	CurrentGeofences []CurrentGeofence
}

type CreateVehicleInput struct {
	VehicleNumber string
	DriverName    string
	VehicleType   string
	Phone         string
}

type UpdateVehicleStatusInput struct {
	VehicleID string
	Status    string
}

type UpdateVehicleLocationInput struct {
	VehicleID string
	Latitude  float64
	Longitude float64
	Timestamp time.Time
}

type CurrentGeofence struct {
	GeofenceID   string `json:"geofence_id"`
	GeofenceName string `json:"geofence_name"`
	Status       string `json:"status,omitempty"`
	Category     string `json:"category"`
}

type VehicleLocation struct {
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Timestamp time.Time `json:"timestamp"`
}

type VehicleLocationUpdateResult struct {
	VehicleID        string
	LocationUpdated  bool
	CurrentGeofences []CurrentGeofence
	AlertsGenerated  bool
}

type VehicleLocationDetails struct {
	VehicleID        string
	VehicleNumber    string
	CurrentLocation  *VehicleLocation
	CurrentGeofences []CurrentGeofence
}
