package alert

import (
	"context"
	"errors"
	"testing"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type fakeRepository struct {
	createErr  error
	updateErr  error
	history    models.AlertHistory
	historyErr error
}

func (r fakeRepository) CreateRule(context.Context, models.ConfigureAlertRuleInput) (models.AlertRule, error) {
	return models.AlertRule{}, r.createErr
}

func (fakeRepository) ListRules(context.Context, string, string, string) ([]models.ConfiguredAlertRule, error) {
	return []models.ConfiguredAlertRule{}, nil
}

func (r fakeRepository) UpdateRuleStatus(_ context.Context, alertID, status string) (models.AlertRule, error) {
	return models.AlertRule{ID: alertID, Status: status}, r.updateErr
}

func (r fakeRepository) ListHistory(context.Context, models.AlertHistoryFilter) (models.AlertHistory, error) {
	return r.history, r.historyErr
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

func TestUpdateStatusValidatesStatusAndPreservesNotFound(t *testing.T) {
	service := NewService(fakeRepository{updateErr: models.ErrAlertRuleNotFound})
	validMissingID := "rule_00000000-0000-0000-0000-000000000000"
	if _, err := service.UpdateStatus(context.Background(), validMissingID, "inactive"); !errors.Is(err, models.ErrAlertRuleNotFound) {
		t.Fatalf("UpdateStatus() error = %v, want not-found error", err)
	}
	for _, test := range []struct {
		alertID string
		status  string
	}{
		{alertID: "", status: "inactive"},
		{alertID: "rule_test", status: "active"},
		{alertID: "rule_00000000-0000-0000-0000-00000000000g", status: "active"},
		{alertID: "rule_00000000-0000-0000-0000-000000000000 ", status: "active"},
		{alertID: validMissingID, status: "deleted"},
		{alertID: validMissingID, status: "ACTIVE"},
		{alertID: validMissingID, status: " active"},
		{alertID: validMissingID, status: "inactive "},
	} {
		if _, err := service.UpdateStatus(context.Background(), test.alertID, test.status); !IsValidationError(err) {
			t.Errorf("UpdateStatus(%q, %q) error = %v, want validation error", test.alertID, test.status, err)
		}
	}
}

func TestUpdateStatusAcceptsActivationAndDeactivationValues(t *testing.T) {
	service := NewService(fakeRepository{})
	alertID := "rule_00000000-0000-0000-0000-000000000001"
	for _, status := range []string{"active", "inactive"} {
		rule, err := service.UpdateStatus(context.Background(), alertID, status)
		if err != nil || rule.ID != alertID || rule.Status != status {
			t.Errorf("UpdateStatus(%q) = %+v, error %v", status, rule, err)
		}
	}
}

func stringPointer(value string) *string {
	return &value
}
