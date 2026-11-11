package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type AlertRepository struct {
	pool *pgxpool.Pool
}

func NewAlertRepository(pool *pgxpool.Pool) *AlertRepository {
	return &AlertRepository{pool: pool}
}

func (r *AlertRepository) CreateRule(ctx context.Context, input models.ConfigureAlertRuleInput) (models.AlertRule, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.AlertRule{}, fmt.Errorf("begin alert rule transaction: %w", err)
	}
	defer tx.Rollback(context.Background())

	var geofenceExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM geofences WHERE id = $1)`, input.GeofenceID).Scan(&geofenceExists); err != nil {
		return models.AlertRule{}, fmt.Errorf("check geofence: %w", err)
	}
	if !geofenceExists {
		return models.AlertRule{}, models.ErrGeofenceNotFound
	}

	if input.VehicleID != nil {
		var vehicleExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM vehicles WHERE id = $1)`, *input.VehicleID).Scan(&vehicleExists); err != nil {
			return models.AlertRule{}, fmt.Errorf("check vehicle: %w", err)
		}
		if !vehicleExists {
			return models.AlertRule{}, models.ErrVehicleNotFound
		}
	}

	var rule models.AlertRule
	err = tx.QueryRow(ctx, `
		INSERT INTO alert_rules (geofence_id, vehicle_id, event_type)
		VALUES ($1, $2, $3)
		RETURNING id, geofence_id, vehicle_id, event_type, status, created_at
	`, input.GeofenceID, input.VehicleID, input.EventType).Scan(
		&rule.ID,
		&rule.GeofenceID,
		&rule.VehicleID,
		&rule.EventType,
		&rule.Status,
		&rule.CreatedAt,
	)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) {
			switch {
			case postgresError.Code == "23505" &&
				(postgresError.ConstraintName == "alert_rules_all_vehicles_unique_idx" ||
					postgresError.ConstraintName == "alert_rules_specific_vehicle_unique_idx"):
				return models.AlertRule{}, models.ErrAlertRuleDuplicate
			case postgresError.Code == "23503":
				switch postgresError.ConstraintName {
				case "alert_rules_geofence_id_fkey":
					return models.AlertRule{}, models.ErrGeofenceNotFound
				case "alert_rules_vehicle_id_fkey":
					return models.AlertRule{}, models.ErrVehicleNotFound
				}
			}
		}
		return models.AlertRule{}, fmt.Errorf("insert alert rule: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.AlertRule{}, fmt.Errorf("commit alert rule transaction: %w", err)
	}
	return rule, nil
}

func (r *AlertRepository) ListAlerts(ctx context.Context, geofenceID, vehicleID string) ([]models.AlertRecord, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT alert.id, alert.geofence_id, geofence.name, alert.vehicle_id,
		       vehicle.vehicle_number, alert.event_type, rule.status, alert.created_at
		FROM alerts AS alert
		JOIN alert_rules AS rule ON rule.id = alert.alert_rule_id
		JOIN geofences AS geofence ON geofence.id = alert.geofence_id
		JOIN vehicles AS vehicle ON vehicle.id = alert.vehicle_id
		WHERE ($1 = '' OR alert.geofence_id = $1)
		  AND ($2 = '' OR alert.vehicle_id = $2)
		ORDER BY alert.created_at DESC, alert.id DESC
	`, geofenceID, vehicleID)
	if err != nil {
		return nil, fmt.Errorf("query alerts: %w", err)
	}
	defer rows.Close()

	alerts := make([]models.AlertRecord, 0)
	for rows.Next() {
		var alert models.AlertRecord
		if err := rows.Scan(
			&alert.ID,
			&alert.GeofenceID,
			&alert.GeofenceName,
			&alert.VehicleID,
			&alert.VehicleNumber,
			&alert.EventType,
			&alert.Status,
			&alert.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan alert: %w", err)
		}
		alerts = append(alerts, alert)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate alerts: %w", err)
	}
	return alerts, nil
}
