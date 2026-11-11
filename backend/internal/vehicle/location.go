package vehicle

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type LocationRepository interface {
	UpdateLocation(ctx context.Context, input models.UpdateVehicleLocationInput) (models.VehicleLocationUpdateResult, error)
	GetLocation(ctx context.Context, vehicleID string) (models.VehicleLocationDetails, error)
}

type AlertPublisher interface {
	Notify()
}

type LocationService struct {
	repository LocationRepository
	publisher  AlertPublisher
}

func NewLocationService(repository LocationRepository, publishers ...AlertPublisher) *LocationService {
	service := &LocationService{repository: repository}
	if len(publishers) > 0 {
		service.publisher = publishers[0]
	}
	return service
}

func (s *LocationService) Update(ctx context.Context, input models.UpdateVehicleLocationInput) (models.VehicleLocationUpdateResult, error) {
	if strings.TrimSpace(input.VehicleID) == "" {
		return models.VehicleLocationUpdateResult{}, &ValidationError{Message: "vehicle_id is required"}
	}
	if math.IsNaN(input.Latitude) || math.IsInf(input.Latitude, 0) || input.Latitude < -90 || input.Latitude > 90 {
		return models.VehicleLocationUpdateResult{}, &ValidationError{Message: "latitude must be between -90 and 90"}
	}
	if math.IsNaN(input.Longitude) || math.IsInf(input.Longitude, 0) || input.Longitude < -180 || input.Longitude > 180 {
		return models.VehicleLocationUpdateResult{}, &ValidationError{Message: "longitude must be between -180 and 180"}
	}
	if input.Timestamp.IsZero() {
		return models.VehicleLocationUpdateResult{}, &ValidationError{Message: "timestamp is required"}
	}

	result, err := s.repository.UpdateLocation(ctx, input)
	if errors.Is(err, models.ErrVehicleNotFound) {
		return models.VehicleLocationUpdateResult{}, err
	}
	if err != nil {
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("update vehicle location: %w", err)
	}
	if result.AlertsGenerated && s.publisher != nil {
		s.publisher.Notify()
	}
	return result, nil
}

func (s *LocationService) Get(ctx context.Context, vehicleID string) (models.VehicleLocationDetails, error) {
	if strings.TrimSpace(vehicleID) == "" {
		return models.VehicleLocationDetails{}, &ValidationError{Message: "vehicle_id is required"}
	}
	details, err := s.repository.GetLocation(ctx, vehicleID)
	if errors.Is(err, models.ErrVehicleNotFound) {
		return models.VehicleLocationDetails{}, err
	}
	if err != nil {
		return models.VehicleLocationDetails{}, fmt.Errorf("get vehicle location: %w", err)
	}
	return details, nil
}

func ParseLocationTimestamp(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, &ValidationError{Message: "timestamp is required"}
	}
	timestamp, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, &ValidationError{Message: "timestamp must be an ISO 8601 timestamp with a timezone"}
	}
	return timestamp, nil
}
