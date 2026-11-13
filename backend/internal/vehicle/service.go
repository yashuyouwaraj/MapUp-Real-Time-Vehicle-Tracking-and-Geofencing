package vehicle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type ConflictError struct {
	Message string
}

func (e *ConflictError) Error() string {
	return e.Message
}

func IsValidationError(err error) bool {
	var validationError *ValidationError
	return errors.As(err, &validationError)
}

func IsConflictError(err error) bool {
	var conflictError *ConflictError
	return errors.As(err, &conflictError)
}

type Repository interface {
	Create(ctx context.Context, input models.CreateVehicleInput) (models.Vehicle, error)
	List(ctx context.Context) ([]models.Vehicle, error)
	UpdateStatus(ctx context.Context, input models.UpdateVehicleStatusInput) (models.Vehicle, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Create(ctx context.Context, input models.CreateVehicleInput) (models.Vehicle, error) {
	if strings.TrimSpace(input.VehicleNumber) == "" {
		return models.Vehicle{}, &ValidationError{Message: "vehicle_number is required"}
	}
	if strings.TrimSpace(input.DriverName) == "" {
		return models.Vehicle{}, &ValidationError{Message: "driver_name is required"}
	}
	if strings.TrimSpace(input.VehicleType) == "" {
		return models.Vehicle{}, &ValidationError{Message: "vehicle_type is required"}
	}
	if strings.TrimSpace(input.Phone) == "" {
		return models.Vehicle{}, &ValidationError{Message: "phone is required"}
	}

	created, err := s.repository.Create(ctx, input)
	if errors.Is(err, models.ErrDuplicateVehicleNumber) {
		return models.Vehicle{}, &ConflictError{Message: "vehicle_number already exists"}
	}
	return created, err
}

func (s *Service) List(ctx context.Context) ([]models.Vehicle, error) {
	vehicles, err := s.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list vehicles: %w", err)
	}
	return vehicles, nil
}

func (s *Service) UpdateStatus(ctx context.Context, input models.UpdateVehicleStatusInput) (models.Vehicle, error) {
	if input.Status != "active" && input.Status != "inactive" {
		return models.Vehicle{}, &ValidationError{Message: "status must be active or inactive"}
	}
	updated, err := s.repository.UpdateStatus(ctx, input)
	if err != nil {
		return models.Vehicle{}, fmt.Errorf("update vehicle status: %w", err)
	}
	return updated, nil
}
