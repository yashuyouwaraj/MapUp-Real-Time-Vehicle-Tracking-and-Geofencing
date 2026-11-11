package tests

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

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

func TestLocationTransactionRollsBackOnViolationFailure(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()
	if _, err := fixture.repository.UpdateLocation(ctx, fixture.location(2, 2)); err != nil {
		t.Fatalf("initial outside update: %v", err)
	}

	triggerSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	functionName := "test_fail_violation_" + triggerSuffix
	triggerName := "test_fail_violation_trigger_" + triggerSuffix
	fixture.t.Cleanup(func() {
		_, _ = fixture.pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS `+triggerName+` ON violations`)
		_, _ = fixture.pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS `+functionName+`()`)
	})
	_, err := fixture.pool.Exec(ctx, `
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
	if _, err := fixture.pool.Exec(ctx, `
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

type locationFixture struct {
	t           *testing.T
	pool        *pgxpool.Pool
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

	vehicleRepository := repository.NewVehicleRepository(pool)
	vehicle, err := vehicleRepository.Create(ctx, models.CreateVehicleInput{
		VehicleNumber: fmt.Sprintf("TEST-%d", time.Now().UnixNano()),
		DriverName:    "Integration Test",
		VehicleType:   "car",
		Phone:         "0000000000",
	})
	if err != nil {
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
		_, _ = pool.Exec(ctx, `DELETE FROM vehicles WHERE id = $1`, vehicle.ID)
		pool.Close()
		t.Fatalf("create test geofence: %v", err)
	}

	fixture := &locationFixture{
		t: t, pool: pool, repository: vehicleRepository,
		vehicleID: vehicle.ID, geofenceID: geofenceID,
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM violations WHERE vehicle_id = $1`, fixture.vehicleID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM vehicle_locations WHERE vehicle_id = $1`, fixture.vehicleID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM vehicles WHERE id = $1`, fixture.vehicleID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM geofences WHERE id = $1`, fixture.geofenceID)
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
