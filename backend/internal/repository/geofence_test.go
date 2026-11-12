package repository

import (
	"testing"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

func TestPolygonWKTConvertsAPICoordinatesToLongitudeLatitude(t *testing.T) {
	coordinates := [][]float64{
		{37.7749, -122.4194},
		{37.7849, -122.4194},
		{37.7849, -122.4094},
		{37.7749, -122.4194},
	}
	want := "POLYGON((-122.4194 37.7749, -122.4194 37.7849, -122.4094 37.7849, -122.4194 37.7749))"

	if got := polygonWKT(coordinates); got != want {
		t.Errorf("polygonWKT() = %q, want %q", got, want)
	}
}

func TestAPICoordinatesConvertsGeoJSONLongitudeLatitude(t *testing.T) {
	geoJSON := `{"type":"LineString","coordinates":[[-122.4194,37.7749],[-122.4194,37.7849],[-122.4094,37.7849],[-122.4194,37.7749]]}`
	got, err := apiCoordinates(geoJSON)
	if err != nil {
		t.Fatalf("apiCoordinates() error = %v", err)
	}

	want := []models.Coordinate{
		{37.7749, -122.4194},
		{37.7849, -122.4194},
		{37.7849, -122.4094},
		{37.7749, -122.4194},
	}
	if len(got) != len(want) {
		t.Fatalf("apiCoordinates() returned %d points, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("coordinate %d = %v, want %v", i, got[i], want[i])
		}
	}
}
