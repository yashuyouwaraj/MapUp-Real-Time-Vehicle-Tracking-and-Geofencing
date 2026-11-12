package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type ViolationRepository struct {
	pool *pgxpool.Pool
}

func NewViolationRepository(pool *pgxpool.Pool) *ViolationRepository {
	return &ViolationRepository{pool: pool}
}

func (r *ViolationRepository) ListHistory(ctx context.Context, filter models.ViolationHistoryFilter) (models.ViolationHistory, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return models.ViolationHistory{}, fmt.Errorf("begin violation history transaction: %w", err)
	}
	defer tx.Rollback(context.Background())

	const matching = `
		FROM violations AS violation
		JOIN vehicles AS vehicle ON vehicle.id = violation.vehicle_id
		JOIN geofences AS geofence ON geofence.id = violation.geofence_id
		WHERE ($1 = '' OR violation.vehicle_id = $1)
		  AND ($2 = '' OR violation.geofence_id = $2)
		  AND ($3::TIMESTAMPTZ IS NULL OR violation."timestamp" >= $3)
		  AND ($4::TIMESTAMPTZ IS NULL OR violation."timestamp" <= $4)
	`
	var history models.ViolationHistory
	history.Violations = make([]models.ViolationHistoryItem, 0)
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) `+matching,
		filter.VehicleID, filter.GeofenceID, filter.StartDate, filter.EndDate,
	).Scan(&history.TotalCount); err != nil {
		return models.ViolationHistory{}, fmt.Errorf("count violation history: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT violation.id, violation.vehicle_id, vehicle.vehicle_number,
		       violation.geofence_id, geofence.name, violation.event_type,
		       violation.latitude, violation.longitude, violation."timestamp"
	`+matching+`
		ORDER BY violation."timestamp" DESC, violation.id DESC
		LIMIT $5
		OFFSET $6
	`, filter.VehicleID, filter.GeofenceID, filter.StartDate, filter.EndDate, filter.Limit, filter.Offset)
	if err != nil {
		return models.ViolationHistory{}, fmt.Errorf("query violation history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item models.ViolationHistoryItem
		if err := rows.Scan(
			&item.ID,
			&item.VehicleID,
			&item.VehicleNumber,
			&item.GeofenceID,
			&item.GeofenceName,
			&item.EventType,
			&item.Latitude,
			&item.Longitude,
			&item.Timestamp,
		); err != nil {
			return models.ViolationHistory{}, fmt.Errorf("scan violation history: %w", err)
		}
		history.Violations = append(history.Violations, item)
	}
	if err := rows.Err(); err != nil {
		return models.ViolationHistory{}, fmt.Errorf("iterate violation history: %w", err)
	}
	rows.Close()

	if err := tx.Commit(ctx); err != nil {
		return models.ViolationHistory{}, fmt.Errorf("commit violation history transaction: %w", err)
	}
	return history, nil
}
