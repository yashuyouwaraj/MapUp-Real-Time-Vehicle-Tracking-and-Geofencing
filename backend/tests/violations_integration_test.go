package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/repository"
)

func TestViolationHistoryFiltersOrderingAndLimits(t *testing.T) {
	fixture := newLocationFixture(t)
	ctx := context.Background()
	violationRepository := repository.NewViolationRepository(fixture.pool)

	empty, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		GeofenceID: fixture.geofenceID,
		Limit:      50,
	})
	if err != nil {
		t.Fatalf("list empty violation history: %v", err)
	}
	if len(empty.Violations) != 0 || empty.Violations == nil || empty.TotalCount != 0 {
		t.Fatalf("empty history = %+v, want empty array and zero count", empty)
	}

	secondVehicle, err := repository.NewVehicleRepository(fixture.pool).Create(ctx, models.CreateVehicleInput{
		VehicleNumber: fmt.Sprintf("TEST-VIOLATION-%d", time.Now().UnixNano()),
		DriverName:    "Violation Test",
		VehicleType:   "car",
		Phone:         "0000000000",
	})
	if err != nil {
		t.Fatalf("create second vehicle: %v", err)
	}
	var secondGeofenceID string
	if err := fixture.pool.QueryRow(ctx, `
		INSERT INTO geofences (name, category, polygon)
		VALUES (
			'Violation history second geofence',
			'delivery_zone',
			ST_GeomFromText('POLYGON((2 2, 3 2, 3 3, 2 3, 2 2))', 4326)
		)
		RETURNING id
	`).Scan(&secondGeofenceID); err != nil {
		t.Fatalf("create second geofence: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = fixture.adminPool.Exec(cleanupCtx, `
			DELETE FROM violations WHERE vehicle_id = $1 OR geofence_id = $2
		`, secondVehicle.ID, secondGeofenceID)
		_, _ = fixture.adminPool.Exec(cleanupCtx, `DELETE FROM vehicles WHERE id = $1`, secondVehicle.ID)
		_, _ = fixture.adminPool.Exec(cleanupCtx, `DELETE FROM geofences WHERE id = $1`, secondGeofenceID)
	})

	base := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 55; i++ {
		_, err := fixture.pool.Exec(ctx, `
			INSERT INTO violations (vehicle_id, geofence_id, event_type, latitude, longitude, "timestamp")
			VALUES ($1, $2, $3, 0.5, 0.5, $4)
		`, fixture.vehicleID, fixture.geofenceID, []string{"entry", "exit"}[i%2], base.Add(time.Duration(i)*time.Hour))
		if err != nil {
			t.Fatalf("insert violation %d: %v", i, err)
		}
	}
	postRange := base.Add(12*time.Hour + time.Microsecond)
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO violations (vehicle_id, geofence_id, event_type, latitude, longitude, "timestamp")
		VALUES ($1, $2, 'exit', 0.5, 0.5, $3)
	`, fixture.vehicleID, fixture.geofenceID, postRange); err != nil {
		t.Fatalf("insert post-range violation: %v", err)
	}
	tiedTimestamp := base.Add(55 * time.Hour)
	for _, id := range []string{"viol_history_tie_a", "viol_history_tie_z"} {
		if _, err := fixture.pool.Exec(ctx, `
			INSERT INTO violations (id, vehicle_id, geofence_id, event_type, latitude, longitude, "timestamp")
			VALUES ($1, $2, $3, 'entry', 0.5, 0.5, $4)
		`, id, fixture.vehicleID, fixture.geofenceID, tiedTimestamp); err != nil {
			t.Fatalf("insert tied violation %s: %v", id, err)
		}
	}
	if _, err := fixture.pool.Exec(ctx, `
		INSERT INTO violations (vehicle_id, geofence_id, event_type, latitude, longitude, "timestamp")
		VALUES ($1, $2, 'exit', 2.5, 2.5, $3)
	`, secondVehicle.ID, secondGeofenceID, base.Add(60*time.Hour)); err != nil {
		t.Fatalf("insert second-vehicle/geofence violation: %v", err)
	}

	defaultLimit, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		VehicleID: fixture.vehicleID, GeofenceID: fixture.geofenceID, Limit: 50,
	})
	if err != nil {
		t.Fatalf("query default-limit history: %v", err)
	}
	if len(defaultLimit.Violations) != 50 || defaultLimit.TotalCount != 58 {
		t.Fatalf("default-limit history rows/count = %d/%d, want 50/58",
			len(defaultLimit.Violations), defaultLimit.TotalCount)
	}
	if defaultLimit.Violations[0].ID != "viol_history_tie_z" ||
		defaultLimit.Violations[1].ID != "viol_history_tie_a" {
		t.Errorf("equal-timestamp order = %q, %q; want descending ID",
			defaultLimit.Violations[0].ID, defaultLimit.Violations[1].ID)
	}
	for i := 1; i < len(defaultLimit.Violations); i++ {
		if defaultLimit.Violations[i-1].Timestamp.Before(defaultLimit.Violations[i].Timestamp) {
			t.Errorf("history is not newest first at indices %d and %d", i-1, i)
		}
	}

	explicitLimit, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		VehicleID: fixture.vehicleID, GeofenceID: fixture.geofenceID, Limit: 3,
	})
	if err != nil {
		t.Fatalf("query explicit limit: %v", err)
	}
	if len(explicitLimit.Violations) != 3 || explicitLimit.TotalCount != 58 {
		t.Errorf("explicit-limit rows/count = %d/%d, want 3/58",
			len(explicitLimit.Violations), explicitLimit.TotalCount)
	}
	maxLimit, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		VehicleID: fixture.vehicleID, GeofenceID: fixture.geofenceID, Limit: 500,
	})
	if err != nil {
		t.Fatalf("query maximum limit: %v", err)
	}
	if len(maxLimit.Violations) != 58 || maxLimit.TotalCount != 58 {
		t.Errorf("maximum-limit rows/count = %d/%d, want 58/58", len(maxLimit.Violations), maxLimit.TotalCount)
	}

	byVehicle, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		VehicleID: secondVehicle.ID, Limit: 50,
	})
	if err != nil || byVehicle.TotalCount != 1 || byVehicle.Violations[0].VehicleID != secondVehicle.ID {
		t.Fatalf("vehicle filter result = %+v, error %v", byVehicle, err)
	}
	byGeofence, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		GeofenceID: secondGeofenceID, Limit: 50,
	})
	if err != nil || byGeofence.TotalCount != 1 || byGeofence.Violations[0].GeofenceID != secondGeofenceID {
		t.Fatalf("geofence filter result = %+v, error %v", byGeofence, err)
	}
	startDate := base.Add(10 * time.Hour)
	endDate := base.Add(12 * time.Hour)
	byDate, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		StartDate: &startDate, EndDate: &endDate, Limit: 50,
	})
	if err != nil || byDate.TotalCount != 3 {
		t.Fatalf("date filter count = %+v, error %v; want 3", byDate, err)
	}
	combined, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		VehicleID: fixture.vehicleID, GeofenceID: fixture.geofenceID,
		StartDate: &startDate, EndDate: &endDate, Limit: 50,
	})
	if err != nil || combined.TotalCount != 3 {
		t.Fatalf("combined filter count = %+v, error %v; want 3", combined, err)
	}
	for _, test := range []struct {
		name       string
		page       int
		wantRows   int
		wantFirst  string
		wantOffset int64
	}{
		{name: "first", page: 1, wantRows: 10, wantFirst: "viol_history_tie_z", wantOffset: 0},
		{name: "middle", page: 3, wantRows: 10, wantOffset: 20},
		{name: "last", page: 6, wantRows: 8, wantOffset: 50},
		{name: "empty", page: 7, wantRows: 0, wantOffset: 60},
	} {
		t.Run("page/"+test.name, func(t *testing.T) {
			page, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
				VehicleID: fixture.vehicleID, GeofenceID: fixture.geofenceID,
				Page: test.page, Limit: 10, Offset: test.wantOffset,
			})
			if err != nil {
				t.Fatalf("list page: %v", err)
			}
			if len(page.Violations) != test.wantRows || page.TotalCount != 58 {
				t.Fatalf("page %d rows/count = %d/%d, want %d/58",
					test.page, len(page.Violations), page.TotalCount, test.wantRows)
			}
			if test.wantFirst != "" && page.Violations[0].ID != test.wantFirst {
				t.Errorf("page %d first ID = %q, want %q", test.page, page.Violations[0].ID, test.wantFirst)
			}
		})
	}
	unknown, err := violationRepository.ListHistory(ctx, models.ViolationHistoryFilter{
		VehicleID: "veh_unknown", GeofenceID: "geo_unknown", Limit: 50,
	})
	if err != nil || unknown.TotalCount != 0 || len(unknown.Violations) != 0 {
		t.Fatalf("unknown filters result = %+v, error %v; want empty result", unknown, err)
	}
}
