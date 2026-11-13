package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type VehicleRepository struct {
	pool *pgxpool.Pool
}

func NewVehicleRepository(pool *pgxpool.Pool) *VehicleRepository {
	return &VehicleRepository{pool: pool}
}

func (r *VehicleRepository) Create(ctx context.Context, input models.CreateVehicleInput) (models.Vehicle, error) {
	var vehicle models.Vehicle
	err := r.pool.QueryRow(ctx, `
		INSERT INTO vehicles (vehicle_number, driver_name, vehicle_type, phone)
		VALUES ($1, $2, $3, $4)
		RETURNING id, vehicle_number, driver_name, vehicle_type, phone, status, created_at
	`, input.VehicleNumber, input.DriverName, input.VehicleType, input.Phone).Scan(
		&vehicle.ID,
		&vehicle.VehicleNumber,
		&vehicle.DriverName,
		&vehicle.VehicleType,
		&vehicle.Phone,
		&vehicle.Status,
		&vehicle.CreatedAt,
	)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) &&
			postgresError.Code == "23505" &&
			postgresError.ConstraintName == "vehicles_vehicle_number_key" {
			return models.Vehicle{}, models.ErrDuplicateVehicleNumber
		}
		return models.Vehicle{}, fmt.Errorf("insert vehicle: %w", err)
	}
	return vehicle, nil
}

func (r *VehicleRepository) List(ctx context.Context) ([]models.Vehicle, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT vehicle.id, vehicle.vehicle_number, vehicle.driver_name, vehicle.vehicle_type,
		       vehicle.phone, vehicle.status, vehicle.created_at,
		       latest.location,
		       COALESCE(membership.geofences, '[]'::JSONB)
		FROM vehicles AS vehicle
		LEFT JOIN LATERAL (
			SELECT jsonb_build_object(
				'latitude', location.latitude,
				'longitude', location.longitude,
				'timestamp', location."timestamp"
			) AS location
			FROM vehicle_locations AS location
			WHERE location.vehicle_id = vehicle.id
			ORDER BY location.created_at DESC, location.id DESC
			LIMIT 1
		) AS latest ON TRUE
		LEFT JOIN LATERAL (
			SELECT jsonb_agg(jsonb_build_object(
				'geofence_id', geofence.id,
				'geofence_name', geofence.name,
				'category', geofence.category
			) ORDER BY geofence.name, geofence.id) AS geofences
			FROM vehicle_geofence_states AS state
			JOIN geofences AS geofence ON geofence.id = state.geofence_id
			WHERE state.vehicle_id = vehicle.id
			  AND state.is_inside
			  AND geofence.status = 'active'
		) AS membership ON TRUE
		ORDER BY vehicle.created_at DESC, vehicle.id
	`)
	if err != nil {
		return nil, fmt.Errorf("query vehicles: %w", err)
	}
	defer rows.Close()

	vehicles := make([]models.Vehicle, 0)
	for rows.Next() {
		var vehicle models.Vehicle
		var locationJSON []byte
		var geofencesJSON []byte
		if err := rows.Scan(
			&vehicle.ID,
			&vehicle.VehicleNumber,
			&vehicle.DriverName,
			&vehicle.VehicleType,
			&vehicle.Phone,
			&vehicle.Status,
			&vehicle.CreatedAt,
			&locationJSON,
			&geofencesJSON,
		); err != nil {
			return nil, fmt.Errorf("scan vehicle: %w", err)
		}
		if len(locationJSON) > 0 {
			vehicle.CurrentLocation = &models.VehicleLocation{}
			if err := json.Unmarshal(locationJSON, vehicle.CurrentLocation); err != nil {
				return nil, fmt.Errorf("decode current vehicle location: %w", err)
			}
		}
		vehicle.CurrentGeofences = make([]models.CurrentGeofence, 0)
		if err := json.Unmarshal(geofencesJSON, &vehicle.CurrentGeofences); err != nil {
			return nil, fmt.Errorf("decode current vehicle geofences: %w", err)
		}
		vehicles = append(vehicles, vehicle)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate vehicles: %w", err)
	}

	return vehicles, nil
}

func (r *VehicleRepository) UpdateStatus(ctx context.Context, input models.UpdateVehicleStatusInput) (models.Vehicle, error) {
	var vehicle models.Vehicle
	err := r.pool.QueryRow(ctx, `
		UPDATE vehicles
		SET status = $2
		WHERE id = $1
		RETURNING id, status
	`, input.VehicleID, input.Status).Scan(&vehicle.ID, &vehicle.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Vehicle{}, models.ErrVehicleNotFound
	}
	if err != nil {
		return models.Vehicle{}, fmt.Errorf("update vehicle status: %w", err)
	}
	return vehicle, nil
}

type geofenceMembership struct {
	id       string
	name     string
	category string
	isInside bool
}

func (r *VehicleRepository) UpdateLocation(ctx context.Context, input models.UpdateVehicleLocationInput) (models.VehicleLocationUpdateResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("begin location transaction: %w", err)
	}
	defer tx.Rollback(context.Background())

	var vehicleID, vehicleNumber, driverName string
	// A fixed-seed 64-bit hash gives each ID a stable key; transaction end releases it.
	// A hash collision only serializes unrelated vehicles and cannot weaken the lock.
	if _, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, 0))
	`, input.VehicleID); err != nil {
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("lock vehicle location updates: %w", err)
	}

	// The advisory lock serializes updates in transaction-arrival order. The supplied
	// timestamp is retained as event time; older events are not rejected by the assignment contract.
	if err := tx.QueryRow(ctx, `
		SELECT id, vehicle_number, driver_name
		FROM vehicles
		WHERE id = $1
	`, input.VehicleID).Scan(&vehicleID, &vehicleNumber, &driverName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.VehicleLocationUpdateResult{}, models.ErrVehicleNotFound
		}
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("lock vehicle: %w", err)
	}

	var hasPreviousLocation bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM vehicle_locations WHERE vehicle_id = $1
		)
	`, vehicleID).Scan(&hasPreviousLocation); err != nil {
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("check previous vehicle location: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO vehicle_locations (vehicle_id, latitude, longitude, "timestamp", created_at)
		VALUES ($1, $2, $3, $4, clock_timestamp())
	`, vehicleID, input.Latitude, input.Longitude, input.Timestamp); err != nil {
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("insert vehicle location: %w", err)
	}

	pointGeofences, err := tx.Query(ctx, `
		SELECT id, name, category,
		       ST_Covers(
		           polygon,
		           ST_SetSRID(ST_MakePoint($1, $2), 4326)
		       )
		FROM geofences
		WHERE status = 'active'
		ORDER BY id
	`, input.Longitude, input.Latitude)
	if err != nil {
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("find containing geofences: %w", err)
	}

	activeGeofences := make([]geofenceMembership, 0)
	for pointGeofences.Next() {
		var geofence geofenceMembership
		if err := pointGeofences.Scan(&geofence.id, &geofence.name, &geofence.category, &geofence.isInside); err != nil {
			pointGeofences.Close()
			return models.VehicleLocationUpdateResult{}, fmt.Errorf("scan geofence membership: %w", err)
		}
		activeGeofences = append(activeGeofences, geofence)
	}
	if err := pointGeofences.Err(); err != nil {
		pointGeofences.Close()
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("iterate geofence membership: %w", err)
	}
	pointGeofences.Close()

	previousInside := make(map[string]struct{})
	if hasPreviousLocation {
		rows, err := tx.Query(ctx, `
			SELECT state.geofence_id
			FROM vehicle_geofence_states AS state
			JOIN geofences ON geofences.id = state.geofence_id
			WHERE state.vehicle_id = $1
			  AND state.is_inside = TRUE
			  AND geofences.status = 'active'
			FOR UPDATE OF state
		`, vehicleID)
		if err != nil {
			return models.VehicleLocationUpdateResult{}, fmt.Errorf("read previous geofence states: %w", err)
		}
		for rows.Next() {
			var geofenceID string
			if err := rows.Scan(&geofenceID); err != nil {
				rows.Close()
				return models.VehicleLocationUpdateResult{}, fmt.Errorf("scan previous geofence state: %w", err)
			}
			previousInside[geofenceID] = struct{}{}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return models.VehicleLocationUpdateResult{}, fmt.Errorf("iterate previous geofence states: %w", err)
		}
		rows.Close()
	}

	currentInside := make(map[string]struct{})
	geofencesByID := make(map[string]geofenceMembership, len(activeGeofences))
	currentGeofences := make([]models.CurrentGeofence, 0)
	alertsGenerated := false
	for _, current := range activeGeofences {
		geofencesByID[current.id] = current
		if current.isInside {
			currentInside[current.id] = struct{}{}
			currentGeofences = append(currentGeofences, models.CurrentGeofence{
				GeofenceID:   current.id,
				GeofenceName: current.name,
				Status:       "inside",
				Category:     current.category,
			})
		}

		if hasPreviousLocation && current.isInside {
			if _, wasInside := previousInside[current.id]; !wasInside {
				if err := insertViolation(ctx, tx, vehicleID, current.id, "entry", input); err != nil {
					return models.VehicleLocationUpdateResult{}, err
				}
				inserted, err := insertMatchingAlerts(ctx, tx, vehicleID, vehicleNumber, driverName, current, "entry", input)
				if err != nil {
					return models.VehicleLocationUpdateResult{}, err
				}
				alertsGenerated = alertsGenerated || inserted
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO vehicle_geofence_states (vehicle_id, geofence_id, is_inside, updated_at)
			VALUES ($1, $2, $3, clock_timestamp())
			ON CONFLICT (vehicle_id, geofence_id)
			DO UPDATE SET is_inside = EXCLUDED.is_inside, updated_at = EXCLUDED.updated_at
		`, vehicleID, current.id, current.isInside); err != nil {
			return models.VehicleLocationUpdateResult{}, fmt.Errorf("save vehicle geofence state: %w", err)
		}
	}

	if hasPreviousLocation {
		exitedGeofences := make([]string, 0)
		for geofenceID := range previousInside {
			if _, stillInside := currentInside[geofenceID]; !stillInside {
				exitedGeofences = append(exitedGeofences, geofenceID)
			}
		}
		sort.Strings(exitedGeofences)
		for _, geofenceID := range exitedGeofences {
			if err := insertViolation(ctx, tx, vehicleID, geofenceID, "exit", input); err != nil {
				return models.VehicleLocationUpdateResult{}, err
			}
			geofence, ok := geofencesByID[geofenceID]
			if !ok {
				return models.VehicleLocationUpdateResult{}, fmt.Errorf("load exited geofence %s: missing active geofence metadata", geofenceID)
			}
			inserted, err := insertMatchingAlerts(ctx, tx, vehicleID, vehicleNumber, driverName, geofence, "exit", input)
			if err != nil {
				return models.VehicleLocationUpdateResult{}, err
			}
			alertsGenerated = alertsGenerated || inserted
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return models.VehicleLocationUpdateResult{}, fmt.Errorf("commit location transaction: %w", err)
	}
	return models.VehicleLocationUpdateResult{
		VehicleID:        vehicleID,
		LocationUpdated:  true,
		CurrentGeofences: currentGeofences,
		AlertsGenerated:  alertsGenerated,
	}, nil
}

func insertMatchingAlerts(
	ctx context.Context,
	tx pgx.Tx,
	vehicleID string,
	vehicleNumber string,
	driverName string,
	geofence geofenceMembership,
	eventType string,
	input models.UpdateVehicleLocationInput,
) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO alerts (id, alert_rule_id, vehicle_id, geofence_id, event_type, payload_json)
		SELECT generated.id, rule.id, $1, $2, $3,
		       jsonb_build_object(
		           'event_id', generated.id,
		           'event_type', $3::TEXT,
		           'timestamp', $4::TIMESTAMPTZ,
		           'vehicle', jsonb_build_object(
		               'vehicle_id', $1::TEXT,
		               'vehicle_number', $5::TEXT,
		               'driver_name', $6::TEXT
		           ),
		           'geofence', jsonb_build_object(
		               'geofence_id', $2::TEXT,
		               'geofence_name', $7::TEXT,
		               'category', $8::TEXT
		           ),
		           'location', jsonb_build_object(
		               'latitude', $9::DOUBLE PRECISION,
		               'longitude', $10::DOUBLE PRECISION
		           )
		       )
		FROM alert_rules AS rule
		CROSS JOIN LATERAL (
			SELECT 'alert_' || gen_random_uuid()::TEXT AS id
		) AS generated
		WHERE rule.geofence_id = $2
		  AND rule.status = 'active'
		  AND (rule.event_type = $3 OR rule.event_type = 'both')
		  AND (rule.vehicle_id IS NULL OR rule.vehicle_id = $1)
		ORDER BY rule.id
	`, vehicleID, geofence.id, eventType, input.Timestamp, vehicleNumber, driverName,
		geofence.name, geofence.category, input.Latitude, input.Longitude)
	if err != nil {
		return false, fmt.Errorf("insert matching %s alerts: %w", eventType, err)
	}
	return tag.RowsAffected() > 0, nil
}

func insertViolation(
	ctx context.Context,
	tx pgx.Tx,
	vehicleID string,
	geofenceID string,
	eventType string,
	input models.UpdateVehicleLocationInput,
) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO violations (vehicle_id, geofence_id, event_type, latitude, longitude, "timestamp")
		VALUES ($1, $2, $3, $4, $5, $6)
	`, vehicleID, geofenceID, eventType, input.Latitude, input.Longitude, input.Timestamp); err != nil {
		return fmt.Errorf("insert %s violation: %w", eventType, err)
	}
	return nil
}

func (r *VehicleRepository) GetLocation(ctx context.Context, vehicleID string) (models.VehicleLocationDetails, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return models.VehicleLocationDetails{}, fmt.Errorf("begin location read transaction: %w", err)
	}
	defer tx.Rollback(context.Background())

	details := models.VehicleLocationDetails{
		CurrentGeofences: make([]models.CurrentGeofence, 0),
	}
	var latitude pgtype.Float8
	var longitude pgtype.Float8
	var timestamp pgtype.Timestamptz
	err = tx.QueryRow(ctx, `
		SELECT vehicle.id, vehicle.vehicle_number,
		       location.latitude, location.longitude, location."timestamp"
		FROM vehicles AS vehicle
		LEFT JOIN LATERAL (
			SELECT latitude, longitude, "timestamp"
			FROM vehicle_locations
			WHERE vehicle_id = vehicle.id
			ORDER BY created_at DESC, id DESC
			LIMIT 1
		) AS location ON TRUE
		WHERE vehicle.id = $1
	`, vehicleID).Scan(
		&details.VehicleID,
		&details.VehicleNumber,
		&latitude,
		&longitude,
		&timestamp,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.VehicleLocationDetails{}, models.ErrVehicleNotFound
		}
		return models.VehicleLocationDetails{}, fmt.Errorf("query current vehicle location: %w", err)
	}
	if latitude.Valid && longitude.Valid && timestamp.Valid {
		details.CurrentLocation = &models.VehicleLocation{
			Latitude:  latitude.Float64,
			Longitude: longitude.Float64,
			Timestamp: timestamp.Time,
		}
	}

	rows, err := tx.Query(ctx, `
		SELECT state.geofence_id, geofence.name, geofence.category
		FROM vehicle_geofence_states AS state
		JOIN geofences AS geofence ON geofence.id = state.geofence_id
		WHERE state.vehicle_id = $1
		  AND state.is_inside = TRUE
		  AND geofence.status = 'active'
		ORDER BY geofence.id
	`, vehicleID)
	if err != nil {
		return models.VehicleLocationDetails{}, fmt.Errorf("query current vehicle geofences: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var current models.CurrentGeofence
		if err := rows.Scan(&current.GeofenceID, &current.GeofenceName, &current.Category); err != nil {
			return models.VehicleLocationDetails{}, fmt.Errorf("scan current vehicle geofence: %w", err)
		}
		details.CurrentGeofences = append(details.CurrentGeofences, current)
	}
	if err := rows.Err(); err != nil {
		return models.VehicleLocationDetails{}, fmt.Errorf("iterate current vehicle geofences: %w", err)
	}
	rows.Close()

	if err := tx.Commit(ctx); err != nil {
		return models.VehicleLocationDetails{}, fmt.Errorf("commit location read transaction: %w", err)
	}
	return details, nil
}
