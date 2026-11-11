package alert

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
	CreateRule(ctx context.Context, input models.ConfigureAlertRuleInput) (models.AlertRule, error)
	ListRules(ctx context.Context, geofenceID, vehicleID string) ([]models.ConfiguredAlertRule, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Configure(ctx context.Context, input models.ConfigureAlertRuleInput) (models.AlertRule, error) {
	if strings.TrimSpace(input.GeofenceID) == "" {
		return models.AlertRule{}, &ValidationError{Message: "geofence_id is required"}
	}
	if input.VehicleID != nil && strings.TrimSpace(*input.VehicleID) == "" {
		return models.AlertRule{}, &ValidationError{Message: "vehicle_id must not be empty"}
	}
	switch input.EventType {
	case "entry", "exit", "both":
	default:
		return models.AlertRule{}, &ValidationError{Message: "event_type must be entry, exit, or both"}
	}

	rule, err := s.repository.CreateRule(ctx, input)
	if errors.Is(err, models.ErrAlertRuleDuplicate) {
		return models.AlertRule{}, &ConflictError{Message: "alert rule already exists"}
	}
	if err != nil {
		return models.AlertRule{}, fmt.Errorf("configure alert rule: %w", err)
	}
	return rule, nil
}

func (s *Service) List(ctx context.Context, geofenceID, vehicleID string) ([]models.ConfiguredAlertRule, error) {
	rules, err := s.repository.ListRules(ctx, geofenceID, vehicleID)
	if err != nil {
		return nil, fmt.Errorf("list alert rules: %w", err)
	}
	return rules, nil
}
