package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/repository"
)

func TestAlertRuleStatusFilteringAndGeneratedHistory(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()
	alertRepository := repository.NewAlertRepository(fixture.pool)

	entryRule, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID,
		VehicleID:  &fixture.vehicleID,
		EventType:  "entry",
	})
	if err != nil {
		t.Fatalf("create entry rule: %v", err)
	}
	exitRule, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID,
		EventType:  "exit",
	})
	if err != nil {
		t.Fatalf("create exit rule: %v", err)
	}

	filtered, err := alertRepository.ListRules(ctx, fixture.geofenceID, "", "entry")
	if err != nil || len(filtered) != 1 || filtered[0].ID != entryRule.ID {
		t.Fatalf("event-filtered rules = %+v, error %v", filtered, err)
	}
	filtered, err = alertRepository.ListRules(ctx, fixture.geofenceID, "", "exit")
	if err != nil || len(filtered) != 1 || filtered[0].ID != exitRule.ID {
		t.Fatalf("exit-filtered rules = %+v, error %v", filtered, err)
	}

	inactiveEntryRule, err := alertRepository.UpdateRuleStatus(ctx, entryRule.ID, "inactive")
	if err != nil {
		t.Fatalf("deactivate entry rule: %v", err)
	}
	assertAlertRuleStatusOnly(t, entryRule, inactiveEntryRule, "inactive")
	inactiveRules, err := alertRepository.ListRules(ctx, fixture.geofenceID, "", "entry")
	if err != nil || len(inactiveRules) != 1 || inactiveRules[0].Status != "inactive" {
		t.Fatalf("inactive rule response = %+v, error %v", inactiveRules, err)
	}
	if _, err := alertRepository.UpdateRuleStatus(ctx, "rule_00000000-0000-0000-0000-000000000000", "active"); !errors.Is(err, models.ErrAlertRuleNotFound) {
		t.Fatalf("unknown rule error = %v, want ErrAlertRuleNotFound", err)
	}

	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(2, 2)); err != nil {
		t.Fatalf("initial outside update: %v", err)
	}
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0.5)); err != nil {
		t.Fatalf("entry with inactive rule: %v", err)
	}
	if count := fixture.alertCount(t); count != 0 {
		t.Fatalf("inactive rule generated %d alerts, want 0", count)
	}

	activeEntryRule, err := alertRepository.UpdateRuleStatus(ctx, entryRule.ID, "active")
	if err != nil {
		t.Fatalf("reactivate entry rule: %v", err)
	}
	assertAlertRuleStatusOnly(t, entryRule, activeEntryRule, "active")
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(2, 2)); err != nil {
		t.Fatalf("exit before active-rule entry: %v", err)
	}
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0.5)); err != nil {
		t.Fatalf("entry with active rule: %v", err)
	}
	if count := fixture.alertCount(t); count != 2 {
		t.Fatalf("active entry and exit rules generated %d alerts, want 2", count)
	}
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(2, 2)); err != nil {
		t.Fatalf("exit with active rule: %v", err)
	}
	if count := fixture.alertCount(t); count != 3 {
		t.Fatalf("active entry and exit rules generated %d alerts, want 3", count)
	}

	history, err := alertRepository.ListHistory(ctx, models.AlertHistoryFilter{
		VehicleID: fixture.vehicleID, GeofenceID: fixture.geofenceID,
		EventType: "entry", Page: 1, Limit: 10,
	})
	if err != nil {
		t.Fatalf("list generated alert history: %v", err)
	}
	if history.TotalCount != 1 || len(history.Events) != 1 {
		t.Fatalf("alert history count/rows = %d/%d, want 1/1", history.TotalCount, len(history.Events))
	}
	event := history.Events[0]
	if event.EventType != "entry" || event.VehicleID != fixture.vehicleID ||
		event.GeofenceID != fixture.geofenceID || event.Category != "delivery_zone" ||
		event.Latitude != 0.5 || event.Longitude != 0.5 || event.Timestamp.IsZero() {
		t.Fatalf("unexpected generated alert history event: %+v", event)
	}

	page, err := alertRepository.ListHistory(ctx, models.AlertHistoryFilter{
		VehicleID: fixture.vehicleID, GeofenceID: fixture.geofenceID, Page: 1, Limit: 1,
	})
	if err != nil || page.TotalCount != 3 || len(page.Events) != 1 || page.Events[0].EventType != "exit" {
		t.Fatalf("first history page = %+v, error %v; want newest exit event", page, err)
	}
	start, end := event.Timestamp, event.Timestamp
	inclusive, err := alertRepository.ListHistory(ctx, models.AlertHistoryFilter{
		VehicleID: fixture.vehicleID, GeofenceID: fixture.geofenceID,
		EventType: "entry", StartDate: &start, EndDate: &end, Page: 1, Limit: 10,
	})
	if err != nil || inclusive.TotalCount != 1 || len(inclusive.Events) != 1 {
		t.Fatalf("inclusive alert date filter = %+v, error %v; want one event", inclusive, err)
	}
}

func assertAlertRuleStatusOnly(t *testing.T, before, after models.AlertRule, wantStatus string) {
	t.Helper()
	if before.ID != after.ID ||
		before.GeofenceID != after.GeofenceID ||
		!equalOptionalString(before.VehicleID, after.VehicleID) ||
		before.EventType != after.EventType ||
		!before.CreatedAt.Equal(after.CreatedAt) ||
		after.Status != wantStatus {
		t.Fatalf("status update changed unrelated rule fields: before=%+v after=%+v", before, after)
	}
}

func equalOptionalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
