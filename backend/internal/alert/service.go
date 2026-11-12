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
	ListRules(ctx context.Context, geofenceID, vehicleID, eventType string) ([]models.ConfiguredAlertRule, error)
	UpdateRuleStatus(ctx context.Context, alertID, status string) (models.AlertRule, error)
	ListHistory(ctx context.Context, filter models.AlertHistoryFilter) (models.AlertHistory, error)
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

func (s *Service) List(ctx context.Context, geofenceID, vehicleID, eventType string) ([]models.ConfiguredAlertRule, error) {
	if geofenceID != "" {
		if err := validateFilterID(geofenceID, "geofence_id"); err != nil {
			return nil, err
		}
	}
	if vehicleID != "" {
		if err := validateFilterID(vehicleID, "vehicle_id"); err != nil {
			return nil, err
		}
	}
	if eventType != "" && eventType != "entry" && eventType != "exit" && eventType != "both" {
		return nil, &ValidationError{Message: "event_type must be entry, exit, or both"}
	}
	rules, err := s.repository.ListRules(ctx, geofenceID, vehicleID, eventType)
	if err != nil {
		return nil, fmt.Errorf("list alert rules: %w", err)
	}
	return rules, nil
}

func (s *Service) UpdateStatus(ctx context.Context, alertID, status string) (models.AlertRule, error) {
	if !isValidAlertRuleID(alertID) {
		return models.AlertRule{}, &ValidationError{Message: "alert_id must be a valid rule ID"}
	}
	if status != "active" && status != "inactive" {
		return models.AlertRule{}, &ValidationError{Message: "status must be active or inactive"}
	}
	rule, err := s.repository.UpdateRuleStatus(ctx, alertID, status)
	if err != nil {
		return models.AlertRule{}, fmt.Errorf("update alert rule status: %w", err)
	}
	return rule, nil
}

func isValidAlertRuleID(alertID string) bool {
	const prefix = "rule_"
	if !strings.HasPrefix(alertID, prefix) {
		return false
	}
	uuid := alertID[len(prefix):]
	if len(uuid) != 36 {
		return false
	}
	for index := 0; index < len(uuid); index++ {
		value := uuid[index]
		switch index {
		case 8, 13, 18, 23:
			if value != '-' {
				return false
			}
		default:
			if !(value >= '0' && value <= '9') &&
				!(value >= 'a' && value <= 'f') &&
				!(value >= 'A' && value <= 'F') {
				return false
			}
		}
	}
	return true
}
