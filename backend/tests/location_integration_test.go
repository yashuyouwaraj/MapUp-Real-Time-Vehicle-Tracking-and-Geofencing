package tests

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/repository"
)

func TestLocationTransitionsAndBoundary(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()

	first, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0))
	if err != nil {
		t.Fatalf("first boundary update: %v", err)
	}
	if len(first.CurrentGeofences) != 1 || first.CurrentGeofences[0].GeofenceID != fixture.geofenceID {
		t.Fatalf("boundary point should be inside: %+v", first.CurrentGeofences)
	}
	if count := fixture.violationCount(t); count != 0 {
		t.Fatalf("first update created %d violations, want 0", count)
	}

	second, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0.5))
	if err != nil {
		t.Fatalf("second inside update: %v", err)
	}
	if len(second.CurrentGeofences) != 1 {
		t.Fatalf("inside-to-inside should stay inside: %+v", second.CurrentGeofences)
	}
	if count := fixture.violationCount(t); count != 0 {
		t.Fatalf("inside-to-inside created %d violations, want 0", count)
	}

	outside, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 2))
	if err != nil {
		t.Fatalf("outside update: %v", err)
	}
	if len(outside.CurrentGeofences) != 0 {
		t.Fatalf("outside location returned geofences: %+v", outside.CurrentGeofences)
	}

	inside, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0.5))
	if err != nil {
		t.Fatalf("re-entry update: %v", err)
	}
	if len(inside.CurrentGeofences) != 1 {
		t.Fatalf("re-entry location should be inside: %+v", inside.CurrentGeofences)
	}

	events := fixture.violationTypes(t)
	if len(events) != 2 || events[0] != "exit" || events[1] != "entry" {
		t.Fatalf("violations = %v, want [exit entry]", events)
	}
}

func TestLocationTransitionsAcrossMultipleGeofences(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()

	var secondGeofenceID string
	if err := fixture.pool.QueryRow(ctx, `
		INSERT INTO geofences (name, category, polygon)
		VALUES (
			'Second location integration test zone',
			'delivery_zone',
			ST_GeomFromText('POLYGON((2 2, 3 2, 3 3, 2 3, 2 2))', 4326)
		)
		RETURNING id
	`).Scan(&secondGeofenceID); err != nil {
		t.Fatalf("create second geofence: %v", err)
	}
	t.Cleanup(func() {
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM alerts WHERE geofence_id = $1`, secondGeofenceID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM alert_rules WHERE geofence_id = $1`, secondGeofenceID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM violations WHERE geofence_id = $1`, secondGeofenceID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM vehicle_geofence_states WHERE geofence_id = $1`, secondGeofenceID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM geofences WHERE id = $1`, secondGeofenceID)
	})

	alertRepository := repository.NewAlertRepository(fixture.pool)
	for _, geofenceID := range []string{fixture.geofenceID, secondGeofenceID} {
		if _, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
			GeofenceID: geofenceID,
			EventType:  "both",
		}); err != nil {
			t.Fatalf("configure both-events rule for %s: %v", geofenceID, err)
		}
	}

	assertMembership := func(geofenceID string, want bool) {
		t.Helper()
		var got bool
		if err := fixture.pool.QueryRow(ctx, `
			SELECT is_inside FROM vehicle_geofence_states
			WHERE vehicle_id = $1 AND geofence_id = $2
		`, fixture.vehicleID, geofenceID).Scan(&got); err != nil {
			t.Fatalf("read membership for %s: %v", geofenceID, err)
		}
		if got != want {
			t.Errorf("membership for %s = %t, want %t", geofenceID, got, want)
		}
	}
	assertEvents := func(geofenceID string, want map[string]int) {
		t.Helper()
		rows, err := fixture.pool.Query(ctx, `
			SELECT event_type, COUNT(*)
			FROM violations
			WHERE vehicle_id = $1 AND geofence_id = $2
			GROUP BY event_type
		`, fixture.vehicleID, geofenceID)
		if err != nil {
			t.Fatalf("query violations for %s: %v", geofenceID, err)
		}
		got := make(map[string]int)
		for rows.Next() {
			var eventType string
			var count int
			if err := rows.Scan(&eventType, &count); err != nil {
				rows.Close()
				t.Fatalf("scan violation for %s: %v", geofenceID, err)
			}
			got[eventType] = count
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("iterate violations for %s: %v", geofenceID, err)
		}
		rows.Close()
		for _, eventType := range []string{"entry", "exit"} {
			if got[eventType] != want[eventType] {
				t.Errorf("%s violations for %s = %d, want %d",
					eventType, geofenceID, got[eventType], want[eventType])
			}
		}

		var alertCount int
		if err := fixture.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM alerts
			WHERE vehicle_id = $1 AND geofence_id = $2
		`, fixture.vehicleID, geofenceID).Scan(&alertCount); err != nil {
			t.Fatalf("count alerts for %s: %v", geofenceID, err)
		}
		if wantCount := want["entry"] + want["exit"]; alertCount != wantCount {
			t.Errorf("alerts for %s = %d, want %d", geofenceID, alertCount, wantCount)
		}
	}
	assertCurrentGeofences := func(result models.VehicleLocationUpdateResult, want ...string) {
		t.Helper()
		got := make(map[string]bool, len(result.CurrentGeofences))
		for _, geofence := range result.CurrentGeofences {
			got[geofence.GeofenceID] = true
		}
		if len(got) != len(want) {
			t.Fatalf("current geofence IDs = %v, want %v", got, want)
		}
		for _, geofenceID := range want {
			if !got[geofenceID] {
				t.Errorf("current geofence IDs = %v, missing %s", got, geofenceID)
			}
		}
	}

	outside, err := fixture.repository.UpdateLocation(ctx, fixture.location(4, 4))
	if err != nil {
		t.Fatalf("initial outside update: %v", err)
	}
	assertCurrentGeofences(outside)
	assertMembership(fixture.geofenceID, false)
	assertMembership(secondGeofenceID, false)
	assertEvents(fixture.geofenceID, map[string]int{})
	assertEvents(secondGeofenceID, map[string]int{})

	firstEntry, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0.5))
	if err != nil {
		t.Fatalf("enter first geofence: %v", err)
	}
	assertCurrentGeofences(firstEntry, fixture.geofenceID)
	assertMembership(fixture.geofenceID, true)
	assertMembership(secondGeofenceID, false)
	assertEvents(fixture.geofenceID, map[string]int{"entry": 1})
	assertEvents(secondGeofenceID, map[string]int{})

	secondEntry, err := fixture.repository.UpdateLocation(ctx, fixture.location(2.5, 2.5))
	if err != nil {
		t.Fatalf("leave first and enter second geofence: %v", err)
	}
	assertCurrentGeofences(secondEntry, secondGeofenceID)
	assertMembership(fixture.geofenceID, false)
	assertMembership(secondGeofenceID, true)
	assertEvents(fixture.geofenceID, map[string]int{"entry": 1, "exit": 1})
	assertEvents(secondGeofenceID, map[string]int{"entry": 1})

	remainInside, err := fixture.repository.UpdateLocation(ctx, fixture.location(2.6, 2.6))
	if err != nil {
		t.Fatalf("repeat location inside second geofence: %v", err)
	}
	assertCurrentGeofences(remainInside, secondGeofenceID)
	assertEvents(fixture.geofenceID, map[string]int{"entry": 1, "exit": 1})
	assertEvents(secondGeofenceID, map[string]int{"entry": 1})

	finalOutside, err := fixture.repository.UpdateLocation(ctx, fixture.location(4, 4))
	if err != nil {
		t.Fatalf("leave second geofence: %v", err)
	}
	assertCurrentGeofences(finalOutside)
	assertMembership(fixture.geofenceID, false)
	assertMembership(secondGeofenceID, false)
	assertEvents(fixture.geofenceID, map[string]int{"entry": 1, "exit": 1})
	assertEvents(secondGeofenceID, map[string]int{"entry": 1, "exit": 1})
	if got := fixture.locationCount(t); got != 5 {
		t.Errorf("location rows = %d, want 5", got)
	}
}

func TestFirstOutsideUpdateThenEntry(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()

	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(2, 2)); err != nil {
		t.Fatalf("first outside update: %v", err)
	}
	if count := fixture.violationCount(t); count != 0 {
		t.Fatalf("first outside update created %d violations, want 0", count)
	}
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(3, 3)); err != nil {
		t.Fatalf("second outside update: %v", err)
	}
	if count := fixture.violationCount(t); count != 0 {
		t.Fatalf("outside-to-outside created %d violations, want 0", count)
	}
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0.5)); err != nil {
		t.Fatalf("entry update: %v", err)
	}
	events := fixture.violationTypes(t)
	if len(events) != 1 || events[0] != "entry" {
		t.Fatalf("violations = %v, want [entry]", events)
	}
}

func TestLocationTransactionRollsBackAndReleasesAdvisoryLock(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(2, 2)); err != nil {
		t.Fatalf("initial outside update: %v", err)
	}

	triggerSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	functionName := "test_fail_violation_" + triggerSuffix
	triggerName := "test_fail_violation_trigger_" + triggerSuffix
	fixture.t.Cleanup(func() {
		_, _ = fixture.adminPool.Exec(context.Background(), `DROP TRIGGER IF EXISTS `+triggerName+` ON violations`)
		_, _ = fixture.adminPool.Exec(context.Background(), `DROP FUNCTION IF EXISTS `+functionName+`()`)
	})
	_, err := fixture.adminPool.Exec(ctx, `
		CREATE FUNCTION `+functionName+`() RETURNS trigger
		LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'intentional test failure';
		END;
		$$
	`)
	if err != nil {
		t.Fatalf("create failure function: %v", err)
	}
	if _, err := fixture.adminPool.Exec(ctx, `
		CREATE TRIGGER `+triggerName+`
		BEFORE INSERT ON violations
		FOR EACH ROW EXECUTE FUNCTION `+functionName+`()
	`); err != nil {
		t.Fatalf("create failure trigger: %v", err)
	}

	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0.5)); err == nil {
		t.Fatal("expected violation failure")
	}
	if got := fixture.locationCount(t); got != 1 {
		t.Errorf("location rows = %d after failed transaction, want 1", got)
	}
	if got := fixture.violationCount(t); got != 0 {
		t.Errorf("violation rows = %d after failed transaction, want 0", got)
	}
	var isInside bool
	if err := fixture.pool.QueryRow(ctx, `
		SELECT is_inside FROM vehicle_geofence_states
		WHERE vehicle_id = $1 AND geofence_id = $2
	`, fixture.vehicleID, fixture.geofenceID).Scan(&isInside); err != nil {
		t.Fatalf("read rolled-back state: %v", err)
	}
	if isInside {
		t.Error("geofence state changed despite transaction rollback")
	}

	if _, err := fixture.adminPool.Exec(ctx, `DROP TRIGGER `+triggerName+` ON violations`); err != nil {
		t.Fatalf("remove failure trigger: %v", err)
	}
	if _, err := fixture.adminPool.Exec(ctx, `DROP FUNCTION `+functionName+`()`); err != nil {
		t.Fatalf("remove failure function: %v", err)
	}
	retryCtx, retryCancel := context.WithTimeout(ctx, 2*time.Second)
	defer retryCancel()
	if _, err := fixture.repository.UpdateLocation(retryCtx, fixture.location(0.5, 0.5)); err != nil {
		t.Fatalf("location update after rollback: %v", err)
	}
	if got := fixture.violationCount(t); got != 1 {
		t.Errorf("violation rows after retry = %d, want 1", got)
	}
}

func TestConcurrentLocationUpdatesSerializeTransitions(t *testing.T) {
	fixture := newLocationFixture(t)
	inputs := []models.UpdateVehicleLocationInput{
		fixture.location(0.5, 0.5),
		fixture.location(2, 2),
	}
	start := make(chan struct{})
	errorsByUpdate := make([]error, len(inputs))
	var wait sync.WaitGroup
	for i := range inputs {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			_, errorsByUpdate[index] = fixture.repository.UpdateLocation(context.Background(), inputs[index])
		}(i)
	}
	close(start)
	wait.Wait()
	for i, err := range errorsByUpdate {
		if err != nil {
			t.Fatalf("concurrent update %d failed: %v", i, err)
		}
	}

	if got := fixture.locationCount(t); got != 2 {
		t.Fatalf("location rows = %d, want 2", got)
	}
	events := fixture.violationTypes(t)
	if len(events) != 1 || (events[0] != "entry" && events[0] != "exit") {
		t.Fatalf("concurrent updates produced violations %v, want exactly one transition", events)
	}
	var isInside bool
	if err := fixture.pool.QueryRow(context.Background(), `
		SELECT is_inside FROM vehicle_geofence_states
		WHERE vehicle_id = $1 AND geofence_id = $2
	`, fixture.vehicleID, fixture.geofenceID).Scan(&isInside); err != nil {
		t.Fatalf("read final concurrent state: %v", err)
	}
	if (events[0] == "entry") != isInside {
		t.Errorf("final state is_inside=%t inconsistent with sole %s transition", isInside, events[0])
	}
}

func TestLocationUpdateWaitsForSameVehicleAdvisoryLock(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()

	lockTx, err := fixture.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin lock transaction: %v", err)
	}
	defer lockTx.Rollback(context.Background())
	if _, err := lockTx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, 0))
	`, fixture.vehicleID); err != nil {
		t.Fatalf("acquire vehicle advisory lock: %v", err)
	}

	started := make(chan struct{})
	updateDone := make(chan error, 1)
	go func() {
		close(started)
		updateCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := fixture.repository.UpdateLocation(updateCtx, fixture.location(2, 2))
		updateDone <- err
	}()
	<-started

	select {
	case err := <-updateDone:
		t.Fatalf("update completed while same vehicle lock was held: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	if err := lockTx.Commit(ctx); err != nil {
		t.Fatalf("release vehicle advisory lock: %v", err)
	}
	select {
	case err := <-updateDone:
		if err != nil {
			t.Fatalf("location update after lock release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("location update did not proceed after lock release")
	}
}

func TestDifferentVehiclesUseIndependentAdvisoryLocks(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()

	otherVehicle, err := fixture.repository.Create(ctx, models.CreateVehicleInput{
		VehicleNumber: fmt.Sprintf("TEST-%d", time.Now().UnixNano()),
		DriverName:    "Second Integration Test",
		VehicleType:   "car",
		Phone:         "0000000000",
	})
	if err != nil {
		t.Fatalf("create second vehicle: %v", err)
	}
	t.Cleanup(func() {
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM vehicle_locations WHERE vehicle_id = $1`, otherVehicle.ID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM vehicles WHERE id = $1`, otherVehicle.ID)
	})

	lockTx, err := fixture.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin lock transaction: %v", err)
	}
	defer lockTx.Rollback(context.Background())
	if _, err := lockTx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, 0))
	`, fixture.vehicleID); err != nil {
		t.Fatalf("acquire first vehicle advisory lock: %v", err)
	}

	updateCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, err = fixture.repository.UpdateLocation(updateCtx, models.UpdateVehicleLocationInput{
		VehicleID: otherVehicle.ID,
		Latitude:  2,
		Longitude: 2,
		Timestamp: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("update different vehicle while first vehicle lock is held: %v", err)
	}
}

func TestGetVehicleLocationHistoryAndUnknownVehicle(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()

	empty, err := fixture.repository.GetLocation(ctx, fixture.vehicleID)
	if err != nil {
		t.Fatalf("get location with empty history: %v", err)
	}
	if empty.CurrentLocation != nil || len(empty.CurrentGeofences) != 0 {
		t.Fatalf("empty history should have null location and empty fences: %+v", empty)
	}

	if _, err := fixture.repository.GetLocation(ctx, "veh_does_not_exist"); !errors.Is(err, models.ErrVehicleNotFound) {
		t.Fatalf("unknown vehicle error = %v, want ErrVehicleNotFound", err)
	}
	if _, err := fixture.repository.UpdateLocation(ctx, models.UpdateVehicleLocationInput{
		VehicleID: "veh_does_not_exist", Latitude: 0, Longitude: 0, Timestamp: time.Now(),
	}); !errors.Is(err, models.ErrVehicleNotFound) {
		t.Fatalf("unknown vehicle update error = %v, want ErrVehicleNotFound", err)
	}

	input := fixture.location(0.5, 0.5)
	if _, err := fixture.repository.UpdateLocation(ctx, input); err != nil {
		t.Fatalf("save location: %v", err)
	}
	details, err := fixture.repository.GetLocation(ctx, fixture.vehicleID)
	if err != nil {
		t.Fatalf("get saved location: %v", err)
	}
	if details.CurrentLocation == nil {
		t.Fatal("expected current location after update")
	}
	if details.CurrentLocation.Latitude != input.Latitude || details.CurrentLocation.Longitude != input.Longitude ||
		!details.CurrentLocation.Timestamp.Equal(input.Timestamp) {
		t.Errorf("current location = %+v, want %+v", details.CurrentLocation, input)
	}
	if len(details.CurrentGeofences) != 1 || details.CurrentGeofences[0].GeofenceID != fixture.geofenceID {
		t.Errorf("current geofences = %+v, want fixture geofence", details.CurrentGeofences)
	}
}

func TestAlertRulesMatchTransitionsAndVehicleScope(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()
	alertRepository := repository.NewAlertRepository(fixture.pool)

	if _, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: "geo_missing_test", EventType: "entry",
	}); !errors.Is(err, models.ErrGeofenceNotFound) {
		t.Fatalf("missing geofence error = %v, want ErrGeofenceNotFound", err)
	}
	missingVehicleID := "veh_missing_test"
	if _, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID, VehicleID: &missingVehicleID, EventType: "entry",
	}); !errors.Is(err, models.ErrVehicleNotFound) {
		t.Fatalf("missing vehicle error = %v, want ErrVehicleNotFound", err)
	}

	secondVehicle, err := repository.NewVehicleRepository(fixture.pool).Create(ctx, models.CreateVehicleInput{
		VehicleNumber: fmt.Sprintf("TEST-ALERT-%d", time.Now().UnixNano()),
		DriverName:    "Second Integration Test",
		VehicleType:   "car",
		Phone:         "0000000000",
	})
	if err != nil {
		t.Fatalf("create second vehicle: %v", err)
	}
	t.Cleanup(func() {
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM alerts WHERE vehicle_id = $1`, secondVehicle.ID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM alert_rules WHERE vehicle_id = $1`, secondVehicle.ID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM vehicle_geofence_states WHERE vehicle_id = $1`, secondVehicle.ID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM vehicle_locations WHERE vehicle_id = $1`, secondVehicle.ID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM violations WHERE vehicle_id = $1`, secondVehicle.ID)
		_, _ = fixture.adminPool.Exec(context.Background(), `DELETE FROM vehicles WHERE id = $1`, secondVehicle.ID)
	})

	rules := make(map[string]string)
	for name, input := range map[string]models.ConfigureAlertRuleInput{
		"global-entry":   {GeofenceID: fixture.geofenceID, EventType: "entry"},
		"global-exit":    {GeofenceID: fixture.geofenceID, EventType: "exit"},
		"global-both":    {GeofenceID: fixture.geofenceID, EventType: "both"},
		"first-vehicle":  {GeofenceID: fixture.geofenceID, VehicleID: &fixture.vehicleID, EventType: "entry"},
		"second-vehicle": {GeofenceID: fixture.geofenceID, VehicleID: &secondVehicle.ID, EventType: "entry"},
	} {
		rule, err := alertRepository.CreateRule(ctx, input)
		if err != nil {
			t.Fatalf("create %s alert rule: %v", name, err)
		}
		rules[name] = rule.ID
	}
	if _, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID, EventType: "entry",
	}); !errors.Is(err, models.ErrAlertRuleDuplicate) {
		t.Fatalf("duplicate global rule error = %v, want ErrAlertRuleDuplicate", err)
	}
	configuredRules, err := alertRepository.ListRules(ctx, fixture.geofenceID, "", "")
	if err != nil {
		t.Fatalf("list configured rules before transitions: %v", err)
	}
	if len(configuredRules) != 5 {
		t.Fatalf("configured rules before transitions = %d, want 5", len(configuredRules))
	}
	foundGlobal, foundSpecific := false, false
	for _, rule := range configuredRules {
		switch rule.ID {
		case rules["global-entry"], rules["global-exit"], rules["global-both"]:
			foundGlobal = foundGlobal || rule.VehicleID == nil && rule.VehicleNumber == nil
		case rules["first-vehicle"]:
			foundSpecific = rule.VehicleID != nil && *rule.VehicleID == fixture.vehicleID &&
				rule.VehicleNumber != nil && *rule.VehicleNumber != ""
		}
	}
	if !foundGlobal || !foundSpecific {
		t.Fatalf("configured global/specific rule fields missing: %+v", configuredRules)
	}
	filteredByVehicle, err := alertRepository.ListRules(ctx, "", fixture.vehicleID, "")
	if err != nil {
		t.Fatalf("filter configured rules by vehicle: %v", err)
	}
	if len(filteredByVehicle) != 1 || filteredByVehicle[0].ID != rules["first-vehicle"] {
		t.Fatalf("vehicle-filtered rules = %+v, want only vehicle-specific rule", filteredByVehicle)
	}
	emptyRules, err := alertRepository.ListRules(ctx, "geo_missing_test", "", "")
	if err != nil {
		t.Fatalf("list missing-geofence rules: %v", err)
	}
	if len(emptyRules) != 0 {
		t.Fatalf("missing-geofence filter returned %d rules, want empty", len(emptyRules))
	}

	for _, coordinates := range [][2]float64{{0.5, 0.5}, {0.5, 0.4}, {0.5, 2}, {0.5, 0.5}} {
		if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(coordinates[0], coordinates[1])); err != nil {
			t.Fatalf("update first vehicle at %v: %v", coordinates, err)
		}
	}
	if got := fixture.alertCount(t); got != 5 {
		t.Fatalf("first vehicle generated %d alerts, want 5", got)
	}

	secondRepository := repository.NewVehicleRepository(fixture.pool)
	for _, coordinates := range [][2]float64{{2, 2}, {0.5, 0.5}} {
		if _, err := secondRepository.UpdateLocation(ctx, models.UpdateVehicleLocationInput{
			VehicleID: secondVehicle.ID,
			Latitude:  coordinates[0],
			Longitude: coordinates[1],
			Timestamp: time.Date(2025, 1, 15, 11, 0, len(coordinates), 0, time.UTC),
		}); err != nil {
			t.Fatalf("update second vehicle at %v: %v", coordinates, err)
		}
	}
	var totalAlerts int
	if err := fixture.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM alerts WHERE geofence_id = $1
	`, fixture.geofenceID).Scan(&totalAlerts); err != nil {
		t.Fatalf("count all geofence alerts: %v", err)
	}
	if totalAlerts != 8 {
		t.Fatalf("total alerts after second vehicle entry = %d, want 8", totalAlerts)
	}

	counts := make(map[string]int)
	rows, err := fixture.pool.Query(ctx, `
		SELECT alert.alert_rule_id, COUNT(*)
		FROM alerts AS alert
		WHERE alert.geofence_id = $1
		GROUP BY alert.alert_rule_id
	`, fixture.geofenceID)
	if err != nil {
		t.Fatalf("query alerts by rule: %v", err)
	}
	for rows.Next() {
		var ruleID string
		var count int
		if err := rows.Scan(&ruleID, &count); err != nil {
			rows.Close()
			t.Fatalf("scan alert count: %v", err)
		}
		counts[ruleID] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatalf("iterate alert counts: %v", err)
	}
	rows.Close()
	for _, test := range []struct {
		rule string
		want int
	}{
		{rules["global-entry"], 2},
		{rules["global-exit"], 1},
		{rules["global-both"], 3},
		{rules["first-vehicle"], 1},
		{rules["second-vehicle"], 1},
	} {
		if counts[test.rule] != test.want {
			t.Errorf("rule %s generated %d alerts, want %d", test.rule, counts[test.rule], test.want)
		}
	}

	configuredAfterTransitions, err := alertRepository.ListRules(ctx, fixture.geofenceID, "", "")
	if err != nil {
		t.Fatalf("list configured rules after transitions: %v", err)
	}
	if len(configuredAfterTransitions) != 5 {
		t.Fatalf("configured rule count after generated alerts = %d, want 5", len(configuredAfterTransitions))
	}
	for i := 1; i < len(configuredAfterTransitions); i++ {
		if configuredAfterTransitions[i-1].CreatedAt.Before(configuredAfterTransitions[i].CreatedAt) {
			t.Errorf("configured rules are not newest-first: %v before %v",
				configuredAfterTransitions[i-1].CreatedAt, configuredAfterTransitions[i].CreatedAt)
		} else if configuredAfterTransitions[i-1].CreatedAt.Equal(configuredAfterTransitions[i].CreatedAt) &&
			configuredAfterTransitions[i-1].ID < configuredAfterTransitions[i].ID {
			t.Errorf("rules with equal timestamps are not ordered by descending ID: %q before %q",
				configuredAfterTransitions[i-1].ID, configuredAfterTransitions[i].ID)
		}
	}

	var payloadEventID, alertID string
	if err := fixture.pool.QueryRow(ctx, `
		SELECT id, payload_json->>'event_id'
		FROM alerts
		WHERE vehicle_id = $1
		ORDER BY created_at, id
		LIMIT 1
	`, fixture.vehicleID).Scan(&alertID, &payloadEventID); err != nil {
		t.Fatalf("read alert payload: %v", err)
	}
	if payloadEventID != alertID {
		t.Errorf("payload event_id = %q, want alert id %q", payloadEventID, alertID)
	}
}

func TestAlertPersistenceFailureRollsBackLocationTransition(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()
	alertRepository := repository.NewAlertRepository(fixture.pool)
	if _, err := alertRepository.CreateRule(ctx, models.ConfigureAlertRuleInput{
		GeofenceID: fixture.geofenceID, EventType: "entry",
	}); err != nil {
		t.Fatalf("create alert rule: %v", err)
	}
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(2, 2)); err != nil {
		t.Fatalf("initial outside update: %v", err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	functionName := "test_fail_alert_" + suffix
	triggerName := "test_fail_alert_trigger_" + suffix
	fixture.t.Cleanup(func() {
		_, _ = fixture.adminPool.Exec(context.Background(), `DROP TRIGGER IF EXISTS `+triggerName+` ON alerts`)
		_, _ = fixture.adminPool.Exec(context.Background(), `DROP FUNCTION IF EXISTS `+functionName+`()`)
	})
	if _, err := fixture.adminPool.Exec(ctx, `
		CREATE FUNCTION `+functionName+`() RETURNS trigger
		LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'intentional alert failure';
		END;
		$$
	`); err != nil {
		t.Fatalf("create alert failure function: %v", err)
	}
	if _, err := fixture.adminPool.Exec(ctx, `
		CREATE TRIGGER `+triggerName+`
		BEFORE INSERT ON alerts
		FOR EACH ROW EXECUTE FUNCTION `+functionName+`()
	`); err != nil {
		t.Fatalf("create alert failure trigger: %v", err)
	}

	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(0.5, 0.5)); err == nil {
		t.Fatal("expected alert persistence failure")
	}
	if got := fixture.locationCount(t); got != 1 {
		t.Errorf("location rows = %d after rollback, want 1", got)
	}
	if got := fixture.violationCount(t); got != 0 {
		t.Errorf("violation rows = %d after rollback, want 0", got)
	}
	if got := fixture.alertCount(t); got != 0 {
		t.Errorf("alert rows = %d after rollback, want 0", got)
	}
	var inside bool
	if err := fixture.pool.QueryRow(ctx, `
		SELECT is_inside FROM vehicle_geofence_states
		WHERE vehicle_id = $1 AND geofence_id = $2
	`, fixture.vehicleID, fixture.geofenceID).Scan(&inside); err != nil {
		t.Fatalf("read rolled-back membership state: %v", err)
	}
	if inside {
		t.Error("membership state changed despite alert transaction rollback")
	}
}

func TestOutOfOrderLocationTimestampUsesArrivalOrderForState(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()

	first := fixture.location(2, 2)
	first.Timestamp = time.Date(2025, 1, 15, 10, 0, 2, 0, time.UTC)
	if _, err := fixture.repository.UpdateLocation(ctx, first); err != nil {
		t.Fatalf("save first outside location: %v", err)
	}
	older := fixture.location(0.5, 0.5)
	older.Timestamp = first.Timestamp.Add(-time.Minute)
	if _, err := fixture.repository.UpdateLocation(ctx, older); err != nil {
		t.Fatalf("save older inside location: %v", err)
	}

	events := fixture.violationTypes(t)
	if len(events) != 1 || events[0] != "entry" {
		t.Fatalf("out-of-order update transitions = %v, want arrival-order entry", events)
	}
	details, err := fixture.repository.GetLocation(ctx, fixture.vehicleID)
	if err != nil {
		t.Fatalf("get current location after older event: %v", err)
	}
	if details.CurrentLocation == nil || !details.CurrentLocation.Timestamp.Equal(older.Timestamp) {
		t.Fatalf("current location timestamp = %+v, want older event timestamp %s",
			details.CurrentLocation, older.Timestamp)
	}

	vehicles, err := repository.NewVehicleRepository(fixture.pool).List(ctx)
	if err != nil {
		t.Fatalf("list vehicles after older event: %v", err)
	}
	for _, listedVehicle := range vehicles {
		if listedVehicle.ID != fixture.vehicleID {
			continue
		}
		if listedVehicle.CurrentLocation == nil ||
			!listedVehicle.CurrentLocation.Timestamp.Equal(older.Timestamp) {
			t.Fatalf("listed current location = %+v, want latest-arrival timestamp %s",
				listedVehicle.CurrentLocation, older.Timestamp)
		}
		return
	}
	t.Fatalf("vehicle %s missing from vehicle list", fixture.vehicleID)
}

func TestRuntimeRoleHasOnlyRequiredPrivileges(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()

	var roleName string
	var canLogin, isSuperuser, canCreateDB, canCreateRole, canReplicate, canBypassRLS, inherits bool
	if err := fixture.pool.QueryRow(ctx, `
		SELECT rolname, rolcanlogin, rolsuper, rolcreatedb, rolcreaterole,
		       rolreplication, rolbypassrls, rolinherit
		FROM pg_roles
		WHERE rolname = current_user
	`).Scan(&roleName, &canLogin, &isSuperuser, &canCreateDB, &canCreateRole,
		&canReplicate, &canBypassRLS, &inherits); err != nil {
		t.Fatalf("read runtime role attributes: %v", err)
	}
	if roleName != "mapup_app" || !canLogin || isSuperuser || canCreateDB ||
		canCreateRole || canReplicate || canBypassRLS || inherits {
		t.Fatalf("unexpected runtime role attributes: name=%q login=%t superuser=%t createdb=%t createrole=%t replication=%t bypassrls=%t inherit=%t",
			roleName, canLogin, isSuperuser, canCreateDB, canCreateRole, canReplicate, canBypassRLS, inherits)
	}

	var ownsDatabase, ownsSchema bool
	var ownedApplicationTables int
	if err := fixture.pool.QueryRow(ctx, `
		SELECT pg_get_userbyid(database.datdba) = current_user
		FROM pg_database AS database
		WHERE database.datname = current_database()
	`).Scan(&ownsDatabase); err != nil {
		t.Fatalf("check database ownership: %v", err)
	}
	if err := fixture.pool.QueryRow(ctx, `
		SELECT pg_get_userbyid(namespace.nspowner) = current_user
		FROM pg_namespace AS namespace
		WHERE namespace.nspname = 'public'
	`).Scan(&ownsSchema); err != nil {
		t.Fatalf("check schema ownership: %v", err)
	}
	if err := fixture.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM pg_class AS relation
		JOIN pg_namespace AS namespace ON namespace.oid = relation.relnamespace
		WHERE namespace.nspname = 'public'
		  AND relation.relkind IN ('r', 'p', 'S')
		  AND pg_get_userbyid(relation.relowner) = current_user
	`).Scan(&ownedApplicationTables); err != nil {
		t.Fatalf("check application table ownership: %v", err)
	}
	if ownsDatabase || ownsSchema || ownedApplicationTables != 0 {
		t.Fatalf("runtime role owns database=%t schema=%t application tables=%d",
			ownsDatabase, ownsSchema, ownedApplicationTables)
	}

	var hasAlertTableUpdate bool
	var hasAlertStatusUpdate, hasAlertEventTypeUpdate bool
	var hasAlertVehicleUpdate, hasAlertGeofenceUpdate, hasAlertCreatedAtUpdate bool
	if err := fixture.pool.QueryRow(ctx, `
		SELECT has_table_privilege(current_user, 'public.alert_rules', 'UPDATE'),
		       has_column_privilege(current_user, 'public.alert_rules', 'status', 'UPDATE'),
		       has_column_privilege(current_user, 'public.alert_rules', 'event_type', 'UPDATE'),
		       has_column_privilege(current_user, 'public.alert_rules', 'vehicle_id', 'UPDATE'),
		       has_column_privilege(current_user, 'public.alert_rules', 'geofence_id', 'UPDATE'),
		       has_column_privilege(current_user, 'public.alert_rules', 'created_at', 'UPDATE')
	`).Scan(&hasAlertTableUpdate, &hasAlertStatusUpdate, &hasAlertEventTypeUpdate,
		&hasAlertVehicleUpdate, &hasAlertGeofenceUpdate, &hasAlertCreatedAtUpdate); err != nil {
		t.Fatalf("check alert-rule column privileges: %v", err)
	}
	if hasAlertTableUpdate || !hasAlertStatusUpdate || hasAlertEventTypeUpdate ||
		hasAlertVehicleUpdate || hasAlertGeofenceUpdate || hasAlertCreatedAtUpdate {
		t.Fatalf("alert_rules UPDATE privileges table/status/event_type/vehicle_id/geofence_id/created_at = %t/%t/%t/%t/%t/%t, want false/true/false/false/false/false",
			hasAlertTableUpdate, hasAlertStatusUpdate, hasAlertEventTypeUpdate,
			hasAlertVehicleUpdate, hasAlertGeofenceUpdate, hasAlertCreatedAtUpdate)
	}

	roleNameForTest := fmt.Sprintf("mapup_app_privcheck_%d", time.Now().UnixNano())
	databaseNameForTest := fmt.Sprintf("mapup_app_privcheck_%d", time.Now().UnixNano())
	assertRuntimePermissionDenied(t, fixture, `
		CREATE TABLE public.mapup_app_privilege_probe (id INTEGER)
	`)
	assertRuntimePermissionDenied(t, fixture, `DELETE FROM vehicles WHERE id = $1`, fixture.vehicleID)
	assertRuntimePermissionDenied(t, fixture, `TRUNCATE TABLE vehicles`)
	assertRuntimePermissionDenied(t, fixture, `UPDATE vehicles SET vehicle_number = vehicle_number WHERE id = $1`, fixture.vehicleID)
	assertRuntimePermissionDenied(t, fixture, `UPDATE alert_rules SET event_type = event_type WHERE id = $1`, "rule_missing")
	assertRuntimePermissionDenied(t, fixture, `UPDATE alert_rules SET geofence_id = geofence_id WHERE id = $1`, "rule_missing")
	assertRuntimePermissionDenied(t, fixture, `UPDATE alert_rules SET status = status, event_type = event_type WHERE id = $1`, "rule_missing")
	assertRuntimePermissionDenied(t, fixture, `CREATE ROLE `+roleNameForTest+` LOGIN`)

	if _, err := fixture.pool.Exec(ctx, `CREATE DATABASE `+databaseNameForTest); err == nil {
		_, cleanupErr := fixture.adminPool.Exec(ctx, `DROP DATABASE `+databaseNameForTest)
		if cleanupErr != nil {
			t.Errorf("clean up unexpectedly created database: %v", cleanupErr)
		}
		t.Fatal("runtime role unexpectedly created a database")
	} else {
		var postgresError *pgconn.PgError
		if !errors.As(err, &postgresError) || postgresError.Code != "42501" {
			t.Fatalf("CREATE DATABASE error = %v, want permission denied (SQLSTATE 42501)", err)
		}
	}
}

func assertRuntimePermissionDenied(t *testing.T, fixture *locationFixture, statement string, args ...any) {
	t.Helper()
	tx, err := fixture.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin privilege check transaction: %v", err)
	}
	defer tx.Rollback(context.Background())

	if _, err := tx.Exec(context.Background(), statement, args...); err == nil {
		t.Errorf("runtime role unexpectedly executed %q", statement)
		return
	} else {
		var postgresError *pgconn.PgError
		if !errors.As(err, &postgresError) || postgresError.Code != "42501" {
			t.Errorf("statement %q error = %v, want permission denied (SQLSTATE 42501)", statement, err)
		}
	}
}

type locationFixture struct {
	t           *testing.T
	pool        *pgxpool.Pool
	adminPool   *pgxpool.Pool
	repository  *repository.VehicleRepository
	vehicleID   string
	geofenceID  string
	nextSeconds int
}

func newLocationFixture(t *testing.T) *locationFixture {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostGIS integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create test database pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping test database: %v", err)
	}

	adminPool := pool
	if adminURL := os.Getenv("TEST_DATABASE_ADMIN_URL"); adminURL != "" {
		adminPool, err = pgxpool.New(ctx, adminURL)
		if err != nil {
			pool.Close()
			t.Fatalf("create test database admin pool: %v", err)
		}
		if err := adminPool.Ping(ctx); err != nil {
			adminPool.Close()
			pool.Close()
			t.Fatalf("ping test database admin connection: %v", err)
		}
	}

	// The admin connection is reserved for test fixture cleanup and intentional DDL fault injection.
	vehicleRepository := repository.NewVehicleRepository(pool)
	vehicle, err := vehicleRepository.Create(ctx, models.CreateVehicleInput{
		VehicleNumber: fmt.Sprintf("TEST-%d", time.Now().UnixNano()),
		DriverName:    "Integration Test",
		VehicleType:   "car",
		Phone:         "0000000000",
	})
	if err != nil {
		if adminPool != pool {
			adminPool.Close()
		}
		pool.Close()
		t.Fatalf("create test vehicle: %v", err)
	}

	var geofenceID string
	err = pool.QueryRow(ctx, `
		INSERT INTO geofences (name, category, polygon)
		VALUES (
			'Location integration test',
			'delivery_zone',
			ST_GeomFromText('POLYGON((0 0, 1 0, 1 1, 0 1, 0 0))', 4326)
		)
		RETURNING id
	`).Scan(&geofenceID)
	if err != nil {
		_, _ = adminPool.Exec(ctx, `DELETE FROM vehicles WHERE id = $1`, vehicle.ID)
		if adminPool != pool {
			adminPool.Close()
		}
		pool.Close()
		t.Fatalf("create test geofence: %v", err)
	}

	fixture := &locationFixture{
		t: t, pool: pool, adminPool: adminPool, repository: vehicleRepository,
		vehicleID: vehicle.ID, geofenceID: geofenceID,
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = adminPool.Exec(cleanupCtx, `DELETE FROM alerts WHERE vehicle_id = $1 OR geofence_id = $2`, fixture.vehicleID, fixture.geofenceID)
		_, _ = adminPool.Exec(cleanupCtx, `DELETE FROM alert_rules WHERE vehicle_id = $1 OR geofence_id = $2`, fixture.vehicleID, fixture.geofenceID)
		_, _ = adminPool.Exec(cleanupCtx, `DELETE FROM violations WHERE vehicle_id = $1`, fixture.vehicleID)
		_, _ = adminPool.Exec(cleanupCtx, `DELETE FROM vehicle_geofence_states WHERE vehicle_id = $1`, fixture.vehicleID)
		_, _ = adminPool.Exec(cleanupCtx, `DELETE FROM vehicle_locations WHERE vehicle_id = $1`, fixture.vehicleID)
		_, _ = adminPool.Exec(cleanupCtx, `DELETE FROM vehicles WHERE id = $1`, fixture.vehicleID)
		_, _ = adminPool.Exec(cleanupCtx, `DELETE FROM geofences WHERE id = $1`, fixture.geofenceID)
		if adminPool != pool {
			adminPool.Close()
		}
		pool.Close()
	})
	return fixture
}

func (f *locationFixture) location(latitude, longitude float64) models.UpdateVehicleLocationInput {
	f.nextSeconds++
	return models.UpdateVehicleLocationInput{
		VehicleID: f.vehicleID,
		Latitude:  latitude,
		Longitude: longitude,
		Timestamp: time.Date(2025, 1, 15, 10, 0, f.nextSeconds, 0, time.UTC),
	}
}

func (f *locationFixture) violationCount(t *testing.T) int {
	t.Helper()
	var count int
	if err := f.pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM violations WHERE vehicle_id = $1
	`, f.vehicleID).Scan(&count); err != nil {
		t.Fatalf("count violations: %v", err)
	}
	return count
}

func (f *locationFixture) alertCount(t *testing.T) int {
	t.Helper()
	var count int
	if err := f.pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM alerts WHERE vehicle_id = $1
	`, f.vehicleID).Scan(&count); err != nil {
		t.Fatalf("count alerts: %v", err)
	}
	return count
}

func (f *locationFixture) violationTypes(t *testing.T) []string {
	t.Helper()
	rows, err := f.pool.Query(context.Background(), `
		SELECT event_type FROM violations
		WHERE vehicle_id = $1
		ORDER BY created_at, id
	`, f.vehicleID)
	if err != nil {
		t.Fatalf("query violations: %v", err)
	}
	defer rows.Close()
	events := make([]string, 0)
	for rows.Next() {
		var eventType string
		if err := rows.Scan(&eventType); err != nil {
			t.Fatalf("scan violation: %v", err)
		}
		events = append(events, eventType)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate violations: %v", err)
	}
	return events
}

func (f *locationFixture) locationCount(t *testing.T) int {
	t.Helper()
	var count int
	if err := f.pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM vehicle_locations WHERE vehicle_id = $1
	`, f.vehicleID).Scan(&count); err != nil {
		t.Fatalf("count locations: %v", err)
	}
	return count
}
