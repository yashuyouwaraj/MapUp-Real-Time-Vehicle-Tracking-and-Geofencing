package main

import "testing"

func TestEnsureNoOtherGeofenceOverlap(t *testing.T) {
	otherZone := geofence{
		ID:   "other-zone",
		Name: "Existing zone",
		Coordinates: []coordinate{
			{37.7748, -122.4202},
			{37.7748, -122.4198},
			{37.7759, -122.4198},
			{37.7759, -122.4202},
			{37.7748, -122.4202},
		},
	}
	if err := ensureNoOtherGeofenceOverlap([]geofence{otherZone}, "demo-zone"); err == nil {
		t.Fatal("expected a conflicting route to be rejected")
	}

	demoZone := geofence{ID: "demo-zone", Coordinates: demoPolygon}
	if err := ensureNoOtherGeofenceOverlap([]geofence{demoZone}, demoZone.ID); err != nil {
		t.Fatalf("the demo geofence should be excluded from collision checks: %v", err)
	}
}

func TestRuleCoversOnlyItsGeofenceAndVehicleScope(t *testing.T) {
	vehicleID := "demo-vehicle"
	rule := alertRule{
		GeofenceID: "demo-zone",
		VehicleID:  &vehicleID,
		EventType:  "both",
		Status:     "active",
	}

	if !ruleCovers(rule, "demo-zone", vehicleID, "entry") ||
		!ruleCovers(rule, "demo-zone", vehicleID, "exit") {
		t.Fatal("active both rule should cover entry and exit for its vehicle and geofence")
	}
	if ruleCovers(rule, "other-zone", vehicleID, "entry") ||
		ruleCovers(rule, "demo-zone", "other-vehicle", "entry") {
		t.Fatal("rule must not cover a different geofence or vehicle")
	}
}
