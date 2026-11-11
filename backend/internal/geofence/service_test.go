package geofence

import (
	"context"
	"errors"
	"testing"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type fakeRepository struct {
	createCalls int
	listCalls   int
	created     models.Geofence
	geofences   []models.Geofence
}

func (r *fakeRepository) Create(_ context.Context, _ models.CreateGeofenceInput) (models.Geofence, error) {
	r.createCalls++
	return r.created, nil
}

func (r *fakeRepository) List(_ context.Context, _ string) ([]models.Geofence, error) {
	r.listCalls++
	return r.geofences, nil
}

func TestValidateCoordinates(t *testing.T) {
	tests := []struct {
		name        string
		coordinates [][]float64
		wantErr     bool
	}{
		{
			name: "valid closed polygon",
			coordinates: [][]float64{
				{37.7749, -122.4194},
				{37.7849, -122.4194},
				{37.7849, -122.4094},
				{37.7749, -122.4194},
			},
		},
		{
			name: "coordinate has wrong number of values",
			coordinates: [][]float64{
				{37.7, -122.4}, {37.8, -122.4}, {37.8}, {37.7, -122.4},
			},
			wantErr: true,
		},
		{
			name: "too few points",
			coordinates: [][]float64{
				{37.7, -122.4}, {37.8, -122.4}, {37.7, -122.4},
			},
			wantErr: true,
		},
		{
			name: "polygon is not closed",
			coordinates: [][]float64{
				{37.7, -122.4}, {37.8, -122.4}, {37.8, -122.3}, {37.7, -122.3},
			},
			wantErr: true,
		},
		{
			name: "fewer than three unique vertices",
			coordinates: [][]float64{
				{37.7, -122.4}, {37.8, -122.4}, {37.7, -122.4}, {37.7, -122.4},
			},
			wantErr: true,
		},
		{
			name: "latitude below range",
			coordinates: [][]float64{
				{-90.1, 0}, {0, 0}, {0, 1}, {-90.1, 0},
			},
			wantErr: true,
		},
		{
			name: "latitude above range",
			coordinates: [][]float64{
				{90.1, 0}, {0, 0}, {0, 1}, {90.1, 0},
			},
			wantErr: true,
		},
		{
			name: "longitude below range",
			coordinates: [][]float64{
				{0, -180.1}, {1, 0}, {0, 1}, {0, -180.1},
			},
			wantErr: true,
		},
		{
			name: "longitude above range",
			coordinates: [][]float64{
				{0, 180.1}, {1, 0}, {0, 1}, {0, 180.1},
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateCoordinates(test.coordinates)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateCoordinates() error = %v, wantErr %t", err, test.wantErr)
			}
		})
	}
}

func TestServiceCreateValidatesRequiredFieldsAndCategory(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	validCoordinates := [][]float64{{0, 0}, {0, 1}, {1, 1}, {0, 0}}

	tests := []struct {
		name  string
		input models.CreateGeofenceInput
	}{
		{
			name: "missing name",
			input: models.CreateGeofenceInput{
				Category: "delivery_zone", Coordinates: validCoordinates,
			},
		},
		{
			name: "blank name",
			input: models.CreateGeofenceInput{
				Name: "  ", Category: "delivery_zone", Coordinates: validCoordinates,
			},
		},
		{
			name: "invalid category",
			input: models.CreateGeofenceInput{
				Name: "Test", Category: "unknown", Coordinates: validCoordinates,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Create(context.Background(), test.input)
			if !IsValidationError(err) {
				t.Fatalf("expected validation error, got %v", err)
			}
		})
	}

	if repository.createCalls != 0 {
		t.Errorf("repository called %d times for invalid input", repository.createCalls)
	}
}

func TestServiceListValidatesCategory(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)

	_, err := service.List(context.Background(), "unknown")
	if !IsValidationError(err) {
		t.Fatalf("expected validation error, got %v", err)
	}
	if repository.listCalls != 0 {
		t.Errorf("repository called %d times for invalid category", repository.listCalls)
	}
}

func TestServiceMapsInvalidDatabasePolygonToValidationError(t *testing.T) {
	service := NewService(invalidPolygonRepository{})
	_, err := service.Create(context.Background(), models.CreateGeofenceInput{
		Name:        "Self-intersecting polygon",
		Category:    "delivery_zone",
		Coordinates: [][]float64{{0, 0}, {1, 1}, {0, 1}, {1, 0}, {0, 0}},
	})
	if !IsValidationError(err) {
		t.Fatalf("expected validation error, got %v", err)
	}
}

type invalidPolygonRepository struct{}

func (invalidPolygonRepository) Create(context.Context, models.CreateGeofenceInput) (models.Geofence, error) {
	return models.Geofence{}, models.ErrInvalidPolygon
}

func (invalidPolygonRepository) List(context.Context, string) ([]models.Geofence, error) {
	return nil, errors.New("unexpected List call")
}
