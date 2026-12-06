package migrations

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestLoadMigrationsReturnsNumberedFilesInOrder(t *testing.T) {
	got, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations() error = %v", err)
	}
	want := []string{
		"001_enable_postgis.sql",
		"002_application_schema.sql",
		"003_alert_rule_status_permission.sql",
		"004_auth_sessions.sql",
		"005_vehicle_status_permission.sql",
		"006_user_accounts.sql",
	}
	if len(got) != len(want) {
		t.Fatalf("loaded %d migrations, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].name != want[i] {
			t.Errorf("migration[%d] = %q, want %q", i, got[i].name, want[i])
		}
	}
}

func TestTransactionWrapperCanBeRunInsideMigrationTransaction(t *testing.T) {
	got, err := stripTransactionWrapper("BEGIN;\nCREATE TABLE example (id INT);\nCOMMIT;")
	if err != nil {
		t.Fatalf("stripTransactionWrapper() error = %v", err)
	}
	if got != "CREATE TABLE example (id INT);" {
		t.Fatalf("stripped SQL = %q", got)
	}
	if _, err := stripTransactionWrapper("BEGIN;\nCREATE TABLE example (id INT);"); err == nil {
		t.Fatal("expected an incomplete wrapper to fail")
	}
}

func TestRunAppliesAllMigrationsInOrderAndTracksThem(t *testing.T) {
	tx := newFakeTransaction()
	if err := run(context.Background(), fakeBeginner{tx: tx}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(tx.recorded) != len(migrations) {
		t.Fatalf("recorded %d migrations, want %d", len(tx.recorded), len(migrations))
	}
	for i, current := range migrations {
		if tx.recorded[i] != current.name {
			t.Errorf("recorded migration[%d] = %q, want %q", i, tx.recorded[i], current.name)
		}
		if tx.applied[current.name] != checksum(current.sql) {
			t.Errorf("migration %s was not recorded with its checksum", current.name)
		}
	}
	if !tx.committed {
		t.Fatal("migration transaction was not committed")
	}
	if tx.rolledBack {
		t.Fatal("successful migration transaction was rolled back")
	}
	if !tx.lockAcquired || !tx.ledgerCreated {
		t.Fatal("migration runner did not acquire the advisory lock and create the ledger")
	}
	if len(tx.migrationSQL) != len(migrations) {
		t.Fatalf("executed %d migration SQL files, want %d", len(tx.migrationSQL), len(migrations))
	}
}

func TestRunSkipsMigrationsAlreadyRecordedWithMatchingChecksums(t *testing.T) {
	tx := newFakeTransaction()
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range migrations {
		tx.applied[current.name] = checksum(current.sql)
	}

	if err := run(context.Background(), fakeBeginner{tx: tx}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if len(tx.migrationSQL) != 0 || len(tx.recorded) != 0 {
		t.Fatalf("reapplied or rerecorded existing migrations: SQL=%d records=%d", len(tx.migrationSQL), len(tx.recorded))
	}
	if !tx.committed {
		t.Fatal("existing migration transaction was not committed")
	}
}

func TestRunAdoptsLegacySchemaAndAppliesNewAccountMigration(t *testing.T) {
	tx := newFakeTransaction()
	tx.legacyApplied = map[string]bool{
		"001_enable_postgis.sql":               true,
		"002_application_schema.sql":           true,
		"003_alert_rule_status_permission.sql": true,
		"004_auth_sessions.sql":                true,
		"005_vehicle_status_permission.sql":    true,
	}
	if err := run(context.Background(), fakeBeginner{tx: tx}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if len(tx.migrationSQL) != 1 || !strings.Contains(tx.migrationSQL[0], "CREATE TABLE public.user_accounts") {
		t.Fatalf("applied migration SQL = %d, want only the user account migration", len(tx.migrationSQL))
	}
	if len(tx.recorded) != len(tx.legacyApplied)+1 {
		t.Fatalf("recorded %d migrations, want all legacy migrations plus the new account migration", len(tx.recorded))
	}
	if !tx.committed {
		t.Fatal("legacy migration records were not committed")
	}
}

func TestRunDoesNotAdoptIncompleteLegacySchema(t *testing.T) {
	tx := newFakeTransaction()
	tx.legacyApplied["001_enable_postgis.sql"] = true
	tx.failOn = "CREATE TABLE geofences"

	err := run(context.Background(), fakeBeginner{tx: tx}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err == nil || !strings.Contains(err.Error(), "002_application_schema.sql") {
		t.Fatalf("run() error = %v, want incomplete schema migration failure", err)
	}
	if tx.committed || !tx.rolledBack {
		t.Fatal("incomplete legacy schema was not rolled back")
	}
}

func TestRunLogsMigrationFailureAndRollsBack(t *testing.T) {
	tx := newFakeTransaction()
	tx.failOn = "CREATE TABLE public.auth_sessions"
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	err := run(context.Background(), fakeBeginner{tx: tx}, logger)
	if err == nil || !strings.Contains(err.Error(), "004_auth_sessions.sql") {
		t.Fatalf("run() error = %v, want migration name", err)
	}
	if !strings.Contains(logs.String(), "004_auth_sessions.sql") ||
		!strings.Contains(logs.String(), "simulated migration error") {
		t.Fatalf("failure log lacks migration name or error details: %s", logs.String())
	}
	if tx.committed {
		t.Fatal("failed migrations were committed")
	}
	if !tx.rolledBack {
		t.Fatal("failed migration transaction was not rolled back")
	}
}

func TestRunRejectsChangedAppliedMigration(t *testing.T) {
	tx := newFakeTransaction()
	tx.applied["001_enable_postgis.sql"] = "old-checksum"
	err := run(context.Background(), fakeBeginner{tx: tx}, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err == nil || !strings.Contains(err.Error(), "001_enable_postgis.sql") {
		t.Fatalf("run() error = %v, want changed migration failure", err)
	}
	if tx.committed || !tx.rolledBack {
		t.Fatal("changed migration did not fail atomically")
	}
}

type fakeBeginner struct {
	tx *fakeTransaction
}

func (db fakeBeginner) Begin(context.Context) (transaction, error) {
	return db.tx, nil
}

type fakeTransaction struct {
	applied       map[string]string
	legacyApplied map[string]bool
	recorded      []string
	migrationSQL  []string
	failOn        string
	lockAcquired  bool
	ledgerCreated bool
	committed     bool
	rolledBack    bool
}

func newFakeTransaction() *fakeTransaction {
	return &fakeTransaction{
		applied:       make(map[string]string),
		legacyApplied: make(map[string]bool),
	}
}

func (tx *fakeTransaction) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	if tx.failOn != "" && strings.Contains(query, tx.failOn) {
		return pgconn.CommandTag{}, errors.New("simulated migration error")
	}
	if strings.Contains(query, "pg_advisory_xact_lock") {
		tx.lockAcquired = true
	} else if strings.Contains(query, "CREATE TABLE IF NOT EXISTS public.schema_migrations") {
		tx.ledgerCreated = true
	} else if strings.Contains(query, "INSERT INTO public.schema_migrations") {
		name := args[0].(string)
		tx.applied[name] = args[1].(string)
		tx.recorded = append(tx.recorded, name)
	} else if strings.Contains(query, "CREATE EXTENSION") ||
		strings.Contains(query, "CREATE TABLE geofences") ||
		strings.Contains(query, "GRANT UPDATE (status)") ||
		strings.Contains(query, "CREATE TABLE public.auth_sessions") ||
		strings.Contains(query, "CREATE TABLE public.user_accounts") ||
		strings.Contains(query, "GRANT UPDATE (status) ON TABLE public.vehicles") {
		tx.migrationSQL = append(tx.migrationSQL, query)
	}
	return pgconn.NewCommandTag("SELECT 1"), nil
}

func (tx *fakeTransaction) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	switch {
	case strings.Contains(query, "SELECT checksum FROM public.schema_migrations"):
		checksum, ok := tx.applied[args[0].(string)]
		if !ok {
			return fakeMigrationRow{err: pgx.ErrNoRows}
		}
		return fakeMigrationRow{values: []any{checksum}}
	case strings.Contains(query, "SELECT current_user"):
		return fakeMigrationRow{values: []any{"mapup_app", ""}}
	case strings.Contains(query, "pg_extension"):
		return fakeMigrationRow{values: []any{tx.legacyApplied["001_enable_postgis.sql"]}}
	case strings.Contains(query, "pg_indexes"):
		return fakeMigrationRow{values: []any{tx.legacyApplied["002_application_schema.sql"]}}
	case strings.Contains(query, "public.alert_rules"):
		return fakeMigrationRow{values: []any{tx.legacyApplied["003_alert_rule_status_permission.sql"]}}
	case strings.Contains(query, "to_regprocedure"):
		return fakeMigrationRow{values: []any{tx.legacyApplied["004_auth_sessions.sql"]}}
	case strings.Contains(query, "public.vehicles"):
		return fakeMigrationRow{values: []any{tx.legacyApplied["005_vehicle_status_permission.sql"]}}
	default:
		return fakeMigrationRow{err: errors.New("unexpected fake query")}
	}
}

func (tx *fakeTransaction) Commit(context.Context) error {
	tx.committed = true
	return nil
}

func (tx *fakeTransaction) Rollback(context.Context) error {
	if !tx.committed {
		tx.rolledBack = true
	}
	return nil
}

type fakeMigrationRow struct {
	values []any
	err    error
}

func (row fakeMigrationRow) Scan(destinations ...any) error {
	if row.err != nil {
		return row.err
	}
	if len(row.values) != len(destinations) {
		return errors.New("unexpected scan arity")
	}
	for i, value := range row.values {
		switch destination := destinations[i].(type) {
		case *string:
			*destination = value.(string)
		case *bool:
			*destination = value.(bool)
		default:
			return errors.New("unsupported scan destination")
		}
	}
	return nil
}
