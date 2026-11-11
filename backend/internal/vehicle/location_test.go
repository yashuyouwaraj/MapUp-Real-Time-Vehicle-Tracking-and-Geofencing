package vehicle

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type fakeLocationRepository struct {
	updateResult models.VehicleLocationUpdateResult
	updateErr    error
	getResult    models.VehicleLocationDetails
	getErr       error
}

type fakeAlertPublisher struct {
	notifications int
}

func (p *fakeAlertPublisher) Notify() {
	p.notifications++
}

func (r fakeLocationRepository) UpdateLocation(context.Context, models.UpdateVehicleLocationInput) (models.VehicleLocationUpdateResult, error) {
	return r.updateResult, r.updateErr
}

func (r fakeLocationRepository) GetLocation(context.Context, string) (models.VehicleLocationDetails, error) {
	return r.getResult, r.getErr
}

func TestParseLocationTimestamp(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "UTC timestamp", value: "2025-01-15T10:35:00Z"},
		{name: "timestamp with fractional seconds and offset", value: "2025-01-15T10:35:00.123456+05:30"},
		{name: "missing", wantErr: true},
		{name: "missing timezone", value: "2025-01-15T10:35:00", wantErr: true},
		{name: "invalid date", value: "not-a-timestamp", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseLocationTimestamp(test.value)
			if IsValidationError(err) != test.wantErr {
				t.Fatalf("ParseLocationTimestamp() error = %v, wantErr %t", err, test.wantErr)
			}
		})
	}
}

func TestLocationServiceValidatesCoordinatesAndTimestamp(t *testing.T) {
	service := NewLocationService(fakeLocationRepository{})
	base := models.UpdateVehicleLocationInput{
		VehicleID: "veh_test",
		Latitude:  0,
		Longitude: 0,
		Timestamp: time.Date(2025, 1, 15, 10, 35, 0, 0, time.UTC),
	}

	tests := []struct {
		name  string
		input models.UpdateVehicleLocationInput
	}{
		{name: "missing vehicle ID", input: models.UpdateVehicleLocationInput{Latitude: 0, Longitude: 0, Timestamp: base.Timestamp}},
		{name: "latitude below range", input: models.UpdateVehicleLocationInput{VehicleID: base.VehicleID, Latitude: -90.1, Longitude: 0, Timestamp: base.Timestamp}},
		{name: "latitude above range", input: models.UpdateVehicleLocationInput{VehicleID: base.VehicleID, Latitude: 90.1, Longitude: 0, Timestamp: base.Timestamp}},
		{name: "longitude below range", input: models.UpdateVehicleLocationInput{VehicleID: base.VehicleID, Latitude: 0, Longitude: -180.1, Timestamp: base.Timestamp}},
		{name: "longitude above range", input: models.UpdateVehicleLocationInput{VehicleID: base.VehicleID, Latitude: 0, Longitude: 180.1, Timestamp: base.Timestamp}},
		{name: "non-finite latitude", input: models.UpdateVehicleLocationInput{VehicleID: base.VehicleID, Latitude: math.NaN(), Longitude: 0, Timestamp: base.Timestamp}},
		{name: "missing timestamp", input: models.UpdateVehicleLocationInput{VehicleID: base.VehicleID, Latitude: 0, Longitude: 0}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Update(context.Background(), test.input)
			if !IsValidationError(err) {
				t.Fatalf("expected validation error, got %v", err)
			}
		})
	}
}

func TestLocationServicePassesRepositoryResults(t *testing.T) {
	want := models.VehicleLocationUpdateResult{
		VehicleID: "veh_test", LocationUpdated: true,
		CurrentGeofences: []models.CurrentGeofence{},
	}
	service := NewLocationService(fakeLocationRepository{updateResult: want})
	got, err := service.Update(context.Background(), models.UpdateVehicleLocationInput{
		VehicleID: "veh_test", Latitude: 0, Longitude: 0,
		Timestamp: time.Date(2025, 1, 15, 10, 35, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if got.VehicleID != want.VehicleID || !got.LocationUpdated {
		t.Errorf("Update() = %+v, want %+v", got, want)
	}
}

func TestLocationServicePreservesNotFound(t *testing.T) {
	service := NewLocationService(fakeLocationRepository{updateErr: models.ErrVehicleNotFound})
	_, err := service.Update(context.Background(), models.UpdateVehicleLocationInput{
		VehicleID: "missing", Latitude: 0, Longitude: 0, Timestamp: time.Now(),
	})
	if !errors.Is(err, models.ErrVehicleNotFound) {
		t.Fatalf("expected vehicle-not-found error, got %v", err)
	}
}

func TestLocationServiceNotifiesPublisherOnlyWhenAlertsWerePersisted(t *testing.T) {
	tests := []struct {
		name              string
		alertsGenerated   bool
		wantNotifications int
	}{
		{name: "matching rule generated alert", alertsGenerated: true, wantNotifications: 1},
		{name: "no matching alert", alertsGenerated: false, wantNotifications: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := fakeLocationRepository{
				updateResult: models.VehicleLocationUpdateResult{
					VehicleID: "veh_test", LocationUpdated: true,
					AlertsGenerated: test.alertsGenerated,
				},
			}
			publisher := &fakeAlertPublisher{}
			service := NewLocationService(repository, publisher)
			_, err := service.Update(context.Background(), models.UpdateVehicleLocationInput{
				VehicleID: "veh_test", Latitude: 0, Longitude: 0, Timestamp: time.Now(),
			})
			if err != nil {
				t.Fatalf("Update() error = %v", err)
			}
			if publisher.notifications != test.wantNotifications {
				t.Errorf("publisher notifications = %d, want %d",
					publisher.notifications, test.wantNotifications)
			}
		})
	}
}
