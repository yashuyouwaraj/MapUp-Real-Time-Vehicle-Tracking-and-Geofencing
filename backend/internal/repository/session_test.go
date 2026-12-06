package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
)

type fakeSessionDB struct {
	execQuery string
	execArgs  []any
	execErr   error
	rowQuery  string
	rowArgs   []any
	rowValues []any
	rowErr    error
}

func (db *fakeSessionDB) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	db.execQuery = query
	db.execArgs = args
	return pgconn.NewCommandTag("INSERT 0 1"), db.execErr
}

func (db *fakeSessionDB) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	db.rowQuery = query
	db.rowArgs = args
	err := db.rowErr
	if strings.Contains(query, "WHERE FALSE") && err == nil {
		err = pgx.ErrNoRows
	}
	return fakeSessionRow{values: db.rowValues, err: err}
}

type fakeSessionRow struct {
	values []any
	err    error
}

func (row fakeSessionRow) Scan(destinations ...any) error {
	if row.err != nil {
		return row.err
	}
	if len(row.values) != len(destinations) {
		return errors.New("unexpected scan arity")
	}
	for index, value := range row.values {
		switch destination := destinations[index].(type) {
		case *string:
			*destination = value.(string)
		case *time.Time:
			*destination = value.(time.Time)
		case *bool:
			*destination = value.(bool)
		case *int64:
			*destination = value.(int64)
		default:
			return errors.New("unsupported scan destination")
		}
	}
	return nil
}

func TestSessionRepositoryCreatesOnlyHashedTokenRecord(t *testing.T) {
	db := &fakeSessionDB{}
	repository := newSessionRepository(db)
	session := auth.Session{
		Fingerprint: [32]byte{1, 2, 3},
		CreatedAt:   time.Unix(1_800_000_000, 0).UTC(),
		ExpiresAt:   time.Unix(1_800_028_800, 0).UTC(),
	}

	if err := repository.Create(context.Background(), session); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if !strings.Contains(db.execQuery, "INSERT INTO public.auth_sessions") {
		t.Fatalf("Create() query = %q", db.execQuery)
	}
	if len(db.execArgs) != 3 {
		t.Fatalf("Create() argument count = %d, want 3", len(db.execArgs))
	}
	hash, ok := db.execArgs[0].([]byte)
	if !ok || !reflect.DeepEqual(hash, session.Fingerprint[:]) {
		t.Fatalf("Create() token hash = %v, want the 32-byte fingerprint", db.execArgs[0])
	}
	if db.execArgs[1] != session.CreatedAt || db.execArgs[2] != session.ExpiresAt {
		t.Fatal("Create() did not persist creation and expiry times")
	}
}

func TestSessionRepositoryFindActiveAndFailClosed(t *testing.T) {
	now := time.Unix(1_800_000_001, 0).UTC()
	session := auth.Session{
		Fingerprint: [32]byte{4, 5, 6},
		CreatedAt:   now.Add(-time.Second),
		ExpiresAt:   now.Add(time.Hour),
	}
	db := &fakeSessionDB{rowValues: []any{session.CreatedAt, session.ExpiresAt}}
	repository := newSessionRepository(db)

	got, active, err := repository.FindActive(context.Background(), session.Fingerprint, now)
	if err != nil || !active {
		t.Fatalf("FindActive() = (%v, %t, %v), want an active session", got, active, err)
	}
	if got != session {
		t.Fatalf("FindActive() session = %+v, want %+v", got, session)
	}
	if !strings.Contains(db.rowQuery, "revoked_at IS NULL") ||
		!strings.Contains(db.rowQuery, "expires_at > $2") ||
		!reflect.DeepEqual(db.rowArgs[0], session.Fingerprint[:]) {
		t.Fatalf("FindActive() query or hash arguments are incorrect: %q, %v", db.rowQuery, db.rowArgs)
	}

	db.rowErr = pgx.ErrNoRows
	if _, active, err := repository.FindActive(context.Background(), session.Fingerprint, now); err != nil || active {
		t.Fatalf("missing row = (active %t, error %v), want inactive without error", active, err)
	}

	db.rowErr = errors.New("database unavailable")
	if _, active, err := repository.FindActive(context.Background(), session.Fingerprint, now); err == nil || active {
		t.Fatalf("database failure = (active %t, error %v), want fail-closed error", active, err)
	}
}

func TestSessionRepositoryUsesNarrowDatabaseFunctions(t *testing.T) {
	db := &fakeSessionDB{rowValues: []any{true}}
	repository := newSessionRepository(db)
	fingerprint := [32]byte{7, 8, 9}

	if err := repository.Revoke(context.Background(), fingerprint); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	if !strings.Contains(db.rowQuery, "public.revoke_auth_session") ||
		!reflect.DeepEqual(db.rowArgs[0], fingerprint[:]) {
		t.Fatalf("Revoke() query = %q, arguments %v", db.rowQuery, db.rowArgs)
	}

	db.rowValues = []any{int64(0)}
	if err := repository.CleanupExpired(context.Background()); err != nil {
		t.Fatalf("CleanupExpired() error = %v", err)
	}
	if !strings.Contains(db.rowQuery, "public.cleanup_expired_auth_sessions()") {
		t.Fatalf("CleanupExpired() query = %q", db.rowQuery)
	}
}

func TestSessionRepositoryChecksSchemaAndCleansExpiredRows(t *testing.T) {
	db := &fakeSessionDB{
		rowValues: []any{int64(0)},
	}
	repository := newSessionRepository(db)
	if err := repository.CheckSchema(context.Background()); err != nil {
		t.Fatalf("CheckSchema() error = %v", err)
	}
	if !strings.Contains(db.rowQuery, "cleanup_expired_auth_sessions()") {
		t.Fatalf("CheckSchema() did not clean expired sessions: %q", db.rowQuery)
	}

	db.rowErr = errors.New("auth_sessions table is missing")
	if err := repository.CheckSchema(context.Background()); err == nil {
		t.Fatal("CheckSchema() succeeded without the session table")
	}
	if !strings.Contains(db.rowQuery, "FROM public.auth_sessions") {
		t.Fatalf("CheckSchema() query = %q", db.rowQuery)
	}
}

func newSessionRepository(db sessionDB) *SessionRepository {
	return &SessionRepository{db: db}
}
