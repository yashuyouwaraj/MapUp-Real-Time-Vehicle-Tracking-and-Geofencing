package models

import (
	"errors"
	"time"
)

var ErrInvalidPolygon = errors.New("polygon is not geometrically valid")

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
