package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/models"
)

type GeofenceRepository struct {
	pool *pgxpool.Pool
}

func NewGeofenceRepository(pool *pgxpool.Pool) *GeofenceRepository {
	return &GeofenceRepository{pool: pool}
}

func (r *GeofenceRepository) Create(ctx context.Context, input models.CreateGeofenceInput) (models.Geofence, error) {
	wkt := polygonWKT(input.Coordinates)

	var geofence models.Geofence
	var exteriorRingJSON string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO geofences (name, description, category, polygon)
		VALUES ($1, NULLIF($2, ''), $3, ST_GeomFromText($4, 4326))
		RETURNING id, name, COALESCE(description, ''), category,
		          ST_AsGeoJSON(ST_ExteriorRing(polygon), 15), created_at, status
	`, input.Name, input.Description, input.Category, wkt).Scan(
		&geofence.ID,
		&geofence.Name,
		&geofence.Description,
		&geofence.Category,
		&exteriorRingJSON,
		&geofence.CreatedAt,
		&geofence.Status,
	)
	if err != nil {
		var postgresError *pgconn.PgError
		if errors.As(err, &postgresError) &&
			postgresError.Code == "23514" &&
			postgresError.ConstraintName == "geofences_polygon_valid" {
			return models.Geofence{}, models.ErrInvalidPolygon
		}
		return models.Geofence{}, fmt.Errorf("insert geofence: %w", err)
	}

	geofence.Coordinates, err = apiCoordinates(exteriorRingJSON)
	if err != nil {
		return models.Geofence{}, fmt.Errorf("decode saved geofence coordinates: %w", err)
	}
	return geofence, nil
}

func (r *GeofenceRepository) List(ctx context.Context, category string) ([]models.Geofence, error) {
	query := `
		SELECT id, name, COALESCE(description, ''), category,
		       ST_AsGeoJSON(ST_ExteriorRing(polygon), 15), created_at, status
		FROM geofences
	`
	args := []any{}
	if category != "" {
		query += " WHERE category = $1"
		args = append(args, category)
	}
	query += " ORDER BY created_at DESC, id"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query geofences: %w", err)
	}
	defer rows.Close()

	geofences := make([]models.Geofence, 0)
	for rows.Next() {
		var geofence models.Geofence
		var exteriorRingJSON string
		if err := rows.Scan(
			&geofence.ID,
			&geofence.Name,
			&geofence.Description,
			&geofence.Category,
			&exteriorRingJSON,
			&geofence.CreatedAt,
			&geofence.Status,
		); err != nil {
			return nil, fmt.Errorf("scan geofence: %w", err)
		}
		geofence.Coordinates, err = apiCoordinates(exteriorRingJSON)
		if err != nil {
			return nil, fmt.Errorf("decode geofence coordinates: %w", err)
		}
		geofences = append(geofences, geofence)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate geofences: %w", err)
	}

	return geofences, nil
}

func polygonWKT(coordinates [][]float64) string {
	var wkt strings.Builder
	wkt.WriteString("POLYGON((")
	for i, coordinate := range coordinates {
		if i > 0 {
			wkt.WriteString(", ")
		}
		// The API is [latitude, longitude]; WKT uses X/Y = longitude/latitude.
		wkt.WriteString(strconv.FormatFloat(coordinate[1], 'f', -1, 64))
		wkt.WriteByte(' ')
		wkt.WriteString(strconv.FormatFloat(coordinate[0], 'f', -1, 64))
	}
	wkt.WriteString("))")
	return wkt.String()
}

func apiCoordinates(geoJSON string) ([]models.Coordinate, error) {
	var geometry struct {
		Coordinates [][]float64 `json:"coordinates"`
	}
	if err := json.Unmarshal([]byte(geoJSON), &geometry); err != nil {
		return nil, err
	}

	coordinates := make([]models.Coordinate, 0, len(geometry.Coordinates))
	for _, coordinate := range geometry.Coordinates {
		if len(coordinate) < 2 {
			return nil, fmt.Errorf("geometry coordinate has fewer than two values")
		}
		coordinates = append(coordinates, models.Coordinate{coordinate[1], coordinate[0]})
	}
	return coordinates, nil
}
