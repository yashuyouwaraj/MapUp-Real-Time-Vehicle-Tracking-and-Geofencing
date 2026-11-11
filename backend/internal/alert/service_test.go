package alert

import (
	"context"
	"errors"
	"testing"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type fakeRepository struct {
	createErr error
}

func (r fakeRepository) CreateRule(context.Context, models.ConfigureAlertRuleInput) (models.AlertRule, error) {
	return models.AlertRule{}, r.createErr
}

func (fakeRepository) ListRules(context.Context, string, string) ([]models.ConfiguredAlertRule, error) {
	return []models.ConfiguredAlertRule{}, nil
}

func TestConfigureValidatesRequiredFieldsAndEventType(t *testing.T) {
	service := NewService(fakeRepository{})
	vehicleID := "veh_test"
	tests := []struct {
		name      string
		input     models.ConfigureAlertRuleInput
		wantValid bool
	}{
		{name: "missing geofence"},
		{name: "blank geofence", input: models.ConfigureAlertRuleInput{GeofenceID: "  ", EventType: "entry"}},
		{name: "blank vehicle", input: models.ConfigureAlertRuleInput{GeofenceID: "geo_test", VehicleID: stringPointer(" "), EventType: "entry"}},
		{name: "missing event", input: models.ConfigureAlertRuleInput{GeofenceID: "geo_test"}},
		{name: "invalid event", input: models.ConfigureAlertRuleInput{GeofenceID: "geo_test", EventType: "update"}},
		{name: "entry event", input: models.ConfigureAlertRuleInput{GeofenceID: "geo_test", EventType: "entry"}, wantValid: true},
		{name: "exit event", input: models.ConfigureAlertRuleInput{GeofenceID: "geo_test", EventType: "exit"}, wantValid: true},
		{name: "both event", input: models.ConfigureAlertRuleInput{GeofenceID: "geo_test", VehicleID: &vehicleID, EventType: "both"}, wantValid: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Configure(context.Background(), test.input)
			if test.wantValid && err != nil {
				t.Fatalf("Configure() error = %v", err)
			}
			if !test.wantValid && !IsValidationError(err) {
				t.Fatalf("Configure() error = %v, want validation error", err)
			}
			if test.wantValid {
				return
			}
		})
	}
}

func TestConfigureMapsDuplicateRuleToConflict(t *testing.T) {
	service := NewService(fakeRepository{createErr: models.ErrAlertRuleDuplicate})
	_, err := service.Configure(context.Background(), models.ConfigureAlertRuleInput{
		GeofenceID: "geo_test",
		EventType:  "entry",
	})
	if !IsConflictError(err) {
		t.Fatalf("Configure() error = %v, want conflict error", err)
	}
	if errors.Is(err, models.ErrAlertRuleDuplicate) {
		t.Fatal("duplicate database error should be mapped to service conflict")
	}
}

func stringPointer(value string) *string {
	return &value
}
