package migrations

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var migrationFiles embed.FS

const (
	migrationTable = "public.schema_migrations"
	advisoryLockID = int64(728194630571)
)

var migrationFilePattern = regexp.MustCompile(`^\d{3}_[a-z0-9_]+\.sql$`)

type transaction interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Commit(context.Context) error
	Rollback(context.Context) error
}

type beginner interface {
	Begin(context.Context) (transaction, error)
}

type poolBeginner struct {
	pool *pgxpool.Pool
}

func (p poolBeginner) Begin(ctx context.Context) (transaction, error) {
	return p.pool.Begin(ctx)
}

type migration struct {
	name        string
	sql         string
	legacyCheck string
}

// Run applies embedded migrations in order under one transaction-scoped
// advisory lock. The transaction makes each migration and its ledger entry
// atomic, and the lock works with transaction-pooling PostgreSQL proxies.
func Run(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	if pool == nil {
		return fmt.Errorf("database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return run(ctx, poolBeginner{pool: pool}, logger)
}

func run(ctx context.Context, db beginner, logger *slog.Logger) error {
	migrations, err := loadMigrations()
	if err != nil {
		return err
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin schema migration transaction: %w", err)
	}
	defer tx.Rollback(context.Background())

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", advisoryLockID); err != nil {
		return fmt.Errorf("acquire schema migration advisory lock: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS public.schema_migrations (
			version TEXT PRIMARY KEY,
			checksum TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`); err != nil {
		return fmt.Errorf("create schema migration tracking table: %w", err)
	}

	for _, current := range migrations {
		sum := checksum(current.sql)
		var appliedChecksum string
		err := tx.QueryRow(ctx,
			"SELECT checksum FROM "+migrationTable+" WHERE version = $1",
			current.name,
		).Scan(&appliedChecksum)
		if err == nil {
			if appliedChecksum != sum {
				return fmt.Errorf(
					"migration %s checksum differs from the version already recorded; restore the original migration or review a new migration",
					current.name,
				)
			}
			continue
		}
		if err != pgx.ErrNoRows {
			return fmt.Errorf("read migration record for %s: %w", current.name, err)
		}

		legacyApplied, err := legacyMigrationApplied(ctx, tx, current)
		if err != nil {
			return fmt.Errorf("inspect existing schema for migration %s: %w", current.name, err)
		}
		if legacyApplied {
			logger.Info("adopting existing database migration", "migration", current.name)
		} else {
			sql, err := stripTransactionWrapper(current.sql)
			if err != nil {
				return fmt.Errorf("migration %s: %w", current.name, err)
			}
			if _, err := tx.Exec(ctx, sql); err != nil {
				logger.Error("database migration failed", "migration", current.name, "error", err)
				return fmt.Errorf("migration %s: %w", current.name, err)
			}
			logger.Info("applied database migration", "migration", current.name)
		}

		if _, err := tx.Exec(ctx,
			"INSERT INTO "+migrationTable+" (version, checksum) VALUES ($1, $2)",
			current.name,
			sum,
		); err != nil {
			logger.Error("record database migration failed", "migration", current.name, "error", err)
			return fmt.Errorf("record migration %s: %w", current.name, err)
		}
	}

	if err := verifyRuntimePrivileges(ctx, tx); err != nil {
		return fmt.Errorf("verify database migration and runtime privileges: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit schema migration transaction: %w", err)
	}
	return nil
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, ".")
	if err != nil {
		return nil, fmt.Errorf("read embedded migrations: %w", err)
	}

	var result []migration
	for _, entry := range entries {
		if entry.IsDir() || !migrationFilePattern.MatchString(entry.Name()) {
			continue
		}
		sql, err := migrationFiles.ReadFile(entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		current := migration{name: entry.Name(), sql: string(sql)}
		switch current.name {
		case "001_enable_postgis.sql":
			current.legacyCheck = `
				SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'postgis')`
		case "002_application_schema.sql":
			current.legacyCheck = `
				SELECT
					(SELECT count(*) FROM (VALUES
						('geofences'), ('vehicles'), ('vehicle_locations'),
						('vehicle_geofence_states'), ('alert_rules'), ('violations'), ('alerts')
					) AS expected(name)
					WHERE to_regclass('public.' || expected.name) IS NOT NULL) = 7
					AND
					(SELECT count(*) FROM pg_indexes
					 WHERE schemaname = 'public'
					   AND indexname = ANY(ARRAY[
						'geofences_polygon_gist_idx', 'geofences_category_idx',
						'vehicle_locations_vehicle_timestamp_idx', 'vehicle_geofence_states_geofence_idx',
						'alert_rules_all_vehicles_unique_idx', 'alert_rules_specific_vehicle_unique_idx',
						'alert_rules_vehicle_idx', 'violations_vehicle_timestamp_idx',
						'violations_geofence_timestamp_idx', 'alerts_alert_rule_idx',
						'alerts_vehicle_created_idx', 'alerts_geofence_created_idx'
					   ])) = 12
					AND
					(SELECT count(*) FROM (VALUES
						('geofences', 'id'), ('geofences', 'name'), ('geofences', 'description'),
						('geofences', 'category'), ('geofences', 'polygon'), ('geofences', 'created_at'),
						('geofences', 'status'),
						('vehicles', 'id'), ('vehicles', 'vehicle_number'), ('vehicles', 'driver_name'),
						('vehicles', 'vehicle_type'), ('vehicles', 'phone'), ('vehicles', 'status'),
						('vehicles', 'created_at'),
						('vehicle_locations', 'id'), ('vehicle_locations', 'vehicle_id'),
						('vehicle_locations', 'latitude'), ('vehicle_locations', 'longitude'),
						('vehicle_locations', 'timestamp'), ('vehicle_locations', 'created_at'),
						('vehicle_geofence_states', 'vehicle_id'), ('vehicle_geofence_states', 'geofence_id'),
						('vehicle_geofence_states', 'is_inside'), ('vehicle_geofence_states', 'updated_at'),
						('alert_rules', 'id'), ('alert_rules', 'geofence_id'), ('alert_rules', 'vehicle_id'),
						('alert_rules', 'event_type'), ('alert_rules', 'status'), ('alert_rules', 'created_at'),
						('violations', 'id'), ('violations', 'vehicle_id'), ('violations', 'geofence_id'),
						('violations', 'event_type'), ('violations', 'latitude'), ('violations', 'longitude'),
						('violations', 'timestamp'), ('violations', 'created_at'),
						('alerts', 'id'), ('alerts', 'alert_rule_id'), ('alerts', 'vehicle_id'),
						('alerts', 'geofence_id'), ('alerts', 'event_type'), ('alerts', 'payload_json'),
						('alerts', 'delivered_at'), ('alerts', 'created_at')
					) AS expected(table_name, column_name)
					JOIN information_schema.columns AS actual
					  ON actual.table_schema = 'public'
					 AND actual.table_name = expected.table_name
					 AND actual.column_name = expected.column_name) = 46
					AND (SELECT count(*) FROM pg_constraint
					 WHERE contype = 'f'
					   AND conrelid IN (
						to_regclass('public.vehicle_locations'),
						to_regclass('public.vehicle_geofence_states'),
						to_regclass('public.alert_rules'),
						to_regclass('public.violations'),
						to_regclass('public.alerts')
					   )) = 10
					AND EXISTS (
						SELECT 1 FROM pg_constraint
						WHERE conrelid = to_regclass('public.geofences')
						  AND conname = 'geofences_polygon_valid'
						  AND contype = 'c'
					)
					AND EXISTS (
						SELECT 1 FROM public.geometry_columns
						WHERE f_table_schema = 'public'
						  AND f_table_name = 'geofences'
						  AND f_geometry_column = 'polygon'
						  AND type = 'POLYGON'
						  AND srid = 4326
					)`
		case "003_alert_rule_status_permission.sql":
			current.legacyCheck = `
				SELECT CASE
					WHEN EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mapup_app')
					THEN has_column_privilege('mapup_app', 'public.alert_rules', 'status', 'UPDATE')
					ELSE FALSE
				END`
		case "004_auth_sessions.sql":
			current.legacyCheck = `
				SELECT to_regclass('public.auth_sessions') IS NOT NULL
					AND to_regclass('public.auth_sessions_expires_at_idx') IS NOT NULL
					AND to_regprocedure('public.revoke_auth_session(bytea)') IS NOT NULL
					AND to_regprocedure('public.cleanup_expired_auth_sessions()') IS NOT NULL`
		case "005_vehicle_status_permission.sql":
			current.legacyCheck = `
				SELECT CASE
					WHEN EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mapup_app')
					THEN has_column_privilege('mapup_app', 'public.vehicles', 'status', 'UPDATE')
					ELSE FALSE
				END`
		}
		result = append(result, current)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].name < result[j].name
	})
	if len(result) == 0 {
		return nil, fmt.Errorf("no numbered SQL migrations found")
	}
	return result, nil
}

func legacyMigrationApplied(ctx context.Context, tx transaction, current migration) (bool, error) {
	if current.legacyCheck == "" {
		return false, nil
	}
	var applied bool
	if err := tx.QueryRow(ctx, current.legacyCheck).Scan(&applied); err != nil {
		return false, err
	}
	return applied, nil
}

func stripTransactionWrapper(sql string) (string, error) {
	lines := strings.Split(strings.TrimSpace(sql), "\n")
	if len(lines) < 2 {
		return strings.TrimSpace(sql), nil
	}
	first := strings.TrimSpace(lines[0])
	last := strings.TrimSpace(lines[len(lines)-1])
	if strings.EqualFold(first, "BEGIN;") && strings.EqualFold(last, "COMMIT;") {
		return strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n")), nil
	}
	if strings.EqualFold(first, "BEGIN;") || strings.EqualFold(last, "COMMIT;") {
		return "", fmt.Errorf("transaction wrapper is incomplete")
	}
	return strings.TrimSpace(sql), nil
}

func checksum(sql string) string {
	sum := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(sum[:])
}

func verifyRuntimePrivileges(ctx context.Context, tx transaction) error {
	const query = `
		WITH required(privilege_name, allowed) AS (
			VALUES
				('public schema USAGE', has_schema_privilege(current_user, 'public', 'USAGE')),
				('public schema CREATE for future migrations', has_schema_privilege(current_user, 'public', 'CREATE')),
				('geofences SELECT', has_table_privilege(current_user, 'public.geofences', 'SELECT')),
				('geofences INSERT', has_table_privilege(current_user, 'public.geofences', 'INSERT')),
				('vehicles SELECT', has_table_privilege(current_user, 'public.vehicles', 'SELECT')),
				('vehicles INSERT', has_table_privilege(current_user, 'public.vehicles', 'INSERT')),
				('vehicles.status UPDATE', has_column_privilege(current_user, 'public.vehicles', 'status', 'UPDATE')),
				('vehicle_locations SELECT', has_table_privilege(current_user, 'public.vehicle_locations', 'SELECT')),
				('vehicle_locations INSERT', has_table_privilege(current_user, 'public.vehicle_locations', 'INSERT')),
				('vehicle_geofence_states SELECT', has_table_privilege(current_user, 'public.vehicle_geofence_states', 'SELECT')),
				('vehicle_geofence_states INSERT', has_table_privilege(current_user, 'public.vehicle_geofence_states', 'INSERT')),
				('vehicle_geofence_states UPDATE', has_table_privilege(current_user, 'public.vehicle_geofence_states', 'UPDATE')),
				('alert_rules SELECT', has_table_privilege(current_user, 'public.alert_rules', 'SELECT')),
				('alert_rules INSERT', has_table_privilege(current_user, 'public.alert_rules', 'INSERT')),
				('alert_rules.status UPDATE', has_column_privilege(current_user, 'public.alert_rules', 'status', 'UPDATE')),
				('violations SELECT', has_table_privilege(current_user, 'public.violations', 'SELECT')),
				('violations INSERT', has_table_privilege(current_user, 'public.violations', 'INSERT')),
				('alerts SELECT', has_table_privilege(current_user, 'public.alerts', 'SELECT')),
				('alerts INSERT', has_table_privilege(current_user, 'public.alerts', 'INSERT')),
				('alerts UPDATE', has_table_privilege(current_user, 'public.alerts', 'UPDATE')),
				('auth_sessions SELECT', has_table_privilege(current_user, 'public.auth_sessions', 'SELECT')),
				('auth_sessions INSERT', has_table_privilege(current_user, 'public.auth_sessions', 'INSERT')),
				('user_accounts SELECT', has_table_privilege(current_user, 'public.user_accounts', 'SELECT')),
				('user_accounts INSERT', has_table_privilege(current_user, 'public.user_accounts', 'INSERT')),
				('revoke_auth_session EXECUTE', has_function_privilege(current_user, 'public.revoke_auth_session(bytea)', 'EXECUTE')),
				('cleanup_expired_auth_sessions EXECUTE', has_function_privilege(current_user, 'public.cleanup_expired_auth_sessions()', 'EXECUTE'))
		)
		SELECT current_user,
			COALESCE(string_agg(privilege_name, ', ' ORDER BY privilege_name), '')
		FROM required
		WHERE NOT allowed`

	var role, missing string
	if err := tx.QueryRow(ctx, query).Scan(&role, &missing); err != nil {
		return fmt.Errorf("check required application privileges: %w", err)
	}
	if missing != "" {
		return fmt.Errorf("database role %q is missing privileges: %s", role, missing)
	}
	return nil
}
