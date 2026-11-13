package vehicle

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type fakeRepository struct {
	createCalls int
	listCalls   int
	createErr   error
	created     models.Vehicle
	vehicles    []models.Vehicle
	updated     models.Vehicle
	updateErr   error
	updateCalls int
}

func (r *fakeRepository) Create(_ context.Context, _ models.CreateVehicleInput) (models.Vehicle, error) {
	r.createCalls++
	return r.created, r.createErr
}

func (r *fakeRepository) List(context.Context) ([]models.Vehicle, error) {
	r.listCalls++
	return r.vehicles, nil
}

func (r *fakeRepository) UpdateStatus(_ context.Context, input models.UpdateVehicleStatusInput) (models.Vehicle, error) {
	r.updateCalls++
	if r.updated.ID == "" {
		r.updated.ID = input.VehicleID
	}
	if r.updated.Status == "" {
		r.updated.Status = input.Status
	}
	return r.updated, r.updateErr
}

func TestCreateRequiresEveryField(t *testing.T) {
	tests := []struct {
		name  string
		input models.CreateVehicleInput
	}{
		{name: "vehicle number", input: models.CreateVehicleInput{DriverName: "Driver", VehicleType: "truck", Phone: "123"}},
		{name: "driver name", input: models.CreateVehicleInput{VehicleNumber: "V-1", VehicleType: "truck", Phone: "123"}},
		{name: "vehicle type", input: models.CreateVehicleInput{VehicleNumber: "V-1", DriverName: "Driver", Phone: "123"}},
		{name: "phone", input: models.CreateVehicleInput{VehicleNumber: "V-1", DriverName: "Driver", VehicleType: "truck"}},
		{name: "blank field", input: models.CreateVehicleInput{VehicleNumber: "V-1", DriverName: " ", VehicleType: "truck", Phone: "123"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeRepository{}
			service := NewService(repository)
			_, err := service.Create(context.Background(), test.input)
			if !IsValidationError(err) {
				t.Fatalf("expected validation error, got %v", err)
			}
			if repository.createCalls != 0 {
				t.Error("repository should not be called for invalid input")
			}
		})
	}
}

func TestCreateSuccess(t *testing.T) {
	want := models.Vehicle{
		ID: "veh_test", VehicleNumber: "KA-01-AB-1234", DriverName: "John Doe",
		VehicleType: "truck", Phone: "+1234567890", Status: "active",
	}
	repository := &fakeRepository{created: want}
	service := NewService(repository)
	got, err := service.Create(context.Background(), models.CreateVehicleInput{
		VehicleNumber: want.VehicleNumber,
		DriverName:    want.DriverName,
		VehicleType:   want.VehicleType,
		Phone:         want.Phone,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Create() = %+v, want %+v", got, want)
	}
}

func TestCreateMapsDuplicateVehicleNumberToConflict(t *testing.T) {
	repository := &fakeRepository{createErr: models.ErrDuplicateVehicleNumber}
	service := NewService(repository)
	_, err := service.Create(context.Background(), models.CreateVehicleInput{
		VehicleNumber: "KA-01-AB-1234", DriverName: "John Doe",
		VehicleType: "truck", Phone: "+1234567890",
	})
	if !IsConflictError(err) {
		t.Fatalf("expected conflict error, got %v", err)
	}
}

func TestListReturnsVehiclesAndEmptyList(t *testing.T) {
	tests := []struct {
		name     string
		vehicles []models.Vehicle
	}{
		{name: "with vehicles", vehicles: []models.Vehicle{{ID: "veh_test", VehicleNumber: "V-1"}}},
		{name: "empty", vehicles: []models.Vehicle{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &fakeRepository{vehicles: test.vehicles}
			got, err := NewService(repository).List(context.Background())
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			if len(got) != len(test.vehicles) {
				t.Fatalf("List() returned %d vehicles, want %d", len(got), len(test.vehicles))
			}
			if repository.listCalls != 1 {
				t.Errorf("List() called repository %d times, want 1", repository.listCalls)
			}
		})
	}
}

func TestListPropagatesRepositoryError(t *testing.T) {
	repository := &errorListRepository{err: errors.New("database unavailable")}
	_, err := NewService(repository).List(context.Background())
	if err == nil {
		t.Fatal("expected repository error")
	}
}

func TestUpdateStatusValidatesAndPersistsStatus(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	if _, err := service.UpdateStatus(context.Background(), models.UpdateVehicleStatusInput{
		VehicleID: "veh_test", Status: "disabled",
	}); !IsValidationError(err) {
		t.Fatalf("invalid status error = %v, want validation error", err)
	}
	if repository.updateCalls != 0 {
		t.Fatal("repository called for invalid status")
	}

	got, err := service.UpdateStatus(context.Background(), models.UpdateVehicleStatusInput{
		VehicleID: "veh_test", Status: "inactive",
	})
	if err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if got.ID != "veh_test" || got.Status != "inactive" || repository.updateCalls != 1 {
		t.Errorf("UpdateStatus() = %+v, calls = %d", got, repository.updateCalls)
	}
}

type errorListRepository struct {
	err error
}

func (*errorListRepository) Create(context.Context, models.CreateVehicleInput) (models.Vehicle, error) {
	return models.Vehicle{}, nil
}

func (r *errorListRepository) List(context.Context) ([]models.Vehicle, error) {
	return nil, r.err
}

func (*errorListRepository) UpdateStatus(context.Context, models.UpdateVehicleStatusInput) (models.Vehicle, error) {
	return models.Vehicle{}, nil
}
