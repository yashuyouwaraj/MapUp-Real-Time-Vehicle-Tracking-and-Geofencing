package geofence

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

var allowedCategories = map[string]struct{}{
	"delivery_zone":   {},
	"restricted_zone": {},
	"toll_zone":       {},
	"customer_area":   {},
}

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func IsValidationError(err error) bool {
	var validationError *ValidationError
	return errors.As(err, &validationError)
}

type Repository interface {
	Create(ctx context.Context, input models.CreateGeofenceInput) (models.Geofence, error)
	List(ctx context.Context, category string) ([]models.Geofence, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Create(ctx context.Context, input models.CreateGeofenceInput) (models.Geofence, error) {
	if strings.TrimSpace(input.Name) == "" {
		return models.Geofence{}, &ValidationError{Message: "name is required"}
	}
	if _, ok := allowedCategories[input.Category]; !ok {
		return models.Geofence{}, &ValidationError{Message: "category must be delivery_zone, restricted_zone, toll_zone, or customer_area"}
	}
	if err := ValidateCoordinates(input.Coordinates); err != nil {
		return models.Geofence{}, err
	}
	created, err := s.repository.Create(ctx, input)
	if errors.Is(err, models.ErrInvalidPolygon) {
		return models.Geofence{}, &ValidationError{Message: "polygon must form a valid, non-empty shape"}
	}
	return created, err
}

func (s *Service) List(ctx context.Context, category string) ([]models.Geofence, error) {
	if category != "" {
		if _, ok := allowedCategories[category]; !ok {
			return nil, &ValidationError{Message: "category must be delivery_zone, restricted_zone, toll_zone, or customer_area"}
		}
	}
	return s.repository.List(ctx, category)
}

func ValidateCoordinates(coordinates [][]float64) error {
	if len(coordinates) < 4 {
		return &ValidationError{Message: "coordinates must contain at least four points"}
	}

	for i, coordinate := range coordinates {
		if len(coordinate) != 2 {
			return &ValidationError{Message: fmt.Sprintf("coordinate %d must contain latitude and longitude", i)}
		}
		latitude, longitude := coordinate[0], coordinate[1]
		if math.IsNaN(latitude) || math.IsInf(latitude, 0) || latitude < -90 || latitude > 90 {
			return &ValidationError{Message: fmt.Sprintf("coordinate %d latitude must be between -90 and 90", i)}
		}
		if math.IsNaN(longitude) || math.IsInf(longitude, 0) || longitude < -180 || longitude > 180 {
			return &ValidationError{Message: fmt.Sprintf("coordinate %d longitude must be between -180 and 180", i)}
		}
	}

	first := coordinates[0]
	last := coordinates[len(coordinates)-1]
	if first[0] != last[0] || first[1] != last[1] {
		return &ValidationError{Message: "polygon must be closed: first and last coordinates must match"}
	}

	uniqueVertices := make(map[models.Coordinate]struct{}, len(coordinates)-1)
	for _, coordinate := range coordinates[:len(coordinates)-1] {
		uniqueVertices[models.Coordinate{coordinate[0], coordinate[1]}] = struct{}{}
	}
	if len(uniqueVertices) < 3 {
		return &ValidationError{Message: "polygon must contain at least three unique vertices"}
	}

	return nil
}
