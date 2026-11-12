package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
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

func (r *AlertRepository) ListRules(ctx context.Context, geofenceID, vehicleID, eventType string) ([]models.ConfiguredAlertRule, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT rule.id, rule.geofence_id, geofence.name, rule.vehicle_id,
		       vehicle.vehicle_number, rule.event_type, rule.status, rule.created_at
		FROM alert_rules AS rule
		JOIN geofences AS geofence ON geofence.id = rule.geofence_id
		LEFT JOIN vehicles AS vehicle ON vehicle.id = rule.vehicle_id
		WHERE ($1 = '' OR rule.geofence_id = $1)
		  AND ($2 = '' OR rule.vehicle_id = $2)
		  AND ($3 = '' OR rule.event_type = $3)
		ORDER BY rule.created_at DESC, rule.id DESC
	`, geofenceID, vehicleID, eventType)
	if err != nil {
		return nil, fmt.Errorf("query alert rules: %w", err)
	}
	defer rows.Close()

	rules := make([]models.ConfiguredAlertRule, 0)
	for rows.Next() {
		var rule models.ConfiguredAlertRule
		if err := rows.Scan(
			&rule.ID,
			&rule.GeofenceID,
			&rule.GeofenceName,
			&rule.VehicleID,
			&rule.VehicleNumber,
			&rule.EventType,
			&rule.Status,
			&rule.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan alert rule: %w", err)
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate alert rules: %w", err)
	}
	return rules, nil
}

func (r *AlertRepository) UpdateRuleStatus(ctx context.Context, alertID, status string) (models.AlertRule, error) {
	var rule models.AlertRule
	err := r.pool.QueryRow(ctx, `
		UPDATE alert_rules
		SET status = $2
		WHERE id = $1
		RETURNING id, geofence_id, vehicle_id, event_type, status, created_at
	`, alertID, status).Scan(
		&rule.ID,
		&rule.GeofenceID,
		&rule.VehicleID,
		&rule.EventType,
		&rule.Status,
		&rule.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.AlertRule{}, models.ErrAlertRuleNotFound
	}
	if err != nil {
		return models.AlertRule{}, fmt.Errorf("update alert rule status: %w", err)
	}
	return rule, nil
}

func (r *AlertRepository) ListHistory(ctx context.Context, filter models.AlertHistoryFilter) (models.AlertHistory, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return models.AlertHistory{}, fmt.Errorf("begin alert history transaction: %w", err)
	}
	defer tx.Rollback(context.Background())

	const matching = `
		FROM alerts AS alert
		JOIN vehicles AS vehicle ON vehicle.id = alert.vehicle_id
		JOIN geofences AS geofence ON geofence.id = alert.geofence_id
		WHERE ($1 = '' OR alert.vehicle_id = $1)
		  AND ($2 = '' OR alert.geofence_id = $2)
		  AND ($3 = '' OR alert.event_type = $3)
		  AND ($4::TIMESTAMPTZ IS NULL OR (alert.payload_json->>'timestamp')::TIMESTAMPTZ >= $4)
		  AND ($5::TIMESTAMPTZ IS NULL OR (alert.payload_json->>'timestamp')::TIMESTAMPTZ <= $5)
	`
	var history models.AlertHistory
	history.Events = make([]models.AlertHistoryEvent, 0)
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) `+matching,
		filter.VehicleID, filter.GeofenceID, filter.EventType, filter.StartDate, filter.EndDate,
	).Scan(&history.TotalCount); err != nil {
		return models.AlertHistory{}, fmt.Errorf("count alert history: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT alert.id, alert.event_type, (alert.payload_json->>'timestamp')::TIMESTAMPTZ,
		       alert.vehicle_id, vehicle.vehicle_number, vehicle.driver_name,
		       alert.geofence_id, geofence.name, geofence.category,
		       (alert.payload_json #>> '{location,latitude}')::DOUBLE PRECISION,
		       (alert.payload_json #>> '{location,longitude}')::DOUBLE PRECISION
	`+matching+`
		ORDER BY (alert.payload_json->>'timestamp')::TIMESTAMPTZ DESC, alert.id DESC
		LIMIT $6 OFFSET $7
	`, filter.VehicleID, filter.GeofenceID, filter.EventType, filter.StartDate, filter.EndDate,
		filter.Limit, filter.Offset)
	if err != nil {
		return models.AlertHistory{}, fmt.Errorf("query alert history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var event models.AlertHistoryEvent
		if err := rows.Scan(
			&event.ID,
			&event.EventType,
			&event.Timestamp,
			&event.VehicleID,
			&event.VehicleNumber,
			&event.DriverName,
			&event.GeofenceID,
			&event.GeofenceName,
			&event.Category,
			&event.Latitude,
			&event.Longitude,
		); err != nil {
			return models.AlertHistory{}, fmt.Errorf("scan alert history: %w", err)
		}
		history.Events = append(history.Events, event)
	}
	if err := rows.Err(); err != nil {
		return models.AlertHistory{}, fmt.Errorf("iterate alert history: %w", err)
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return models.AlertHistory{}, fmt.Errorf("commit alert history transaction: %w", err)
	}
	return history, nil
}

func (r *AlertRepository) ListPendingAlerts(ctx context.Context, limit int) ([]models.PendingAlert, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, payload_json
		FROM alerts
		WHERE delivered_at IS NULL
		ORDER BY created_at, id
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("query pending alerts: %w", err)
	}
	defer rows.Close()

	alerts := make([]models.PendingAlert, 0)
	for rows.Next() {
		var alert models.PendingAlert
		if err := rows.Scan(&alert.ID, &alert.Payload); err != nil {
			return nil, fmt.Errorf("scan pending alert: %w", err)
		}
		alerts = append(alerts, alert)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending alerts: %w", err)
	}
	return alerts, nil
}

func (r *AlertRepository) MarkAlertDelivered(ctx context.Context, alertID string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE alerts
		SET delivered_at = clock_timestamp()
		WHERE id = $1 AND delivered_at IS NULL
	`, alertID)
	if err != nil {
		return fmt.Errorf("mark alert delivered: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("mark alert delivered: alert %s no longer pending", alertID)
	}
	return nil
}
