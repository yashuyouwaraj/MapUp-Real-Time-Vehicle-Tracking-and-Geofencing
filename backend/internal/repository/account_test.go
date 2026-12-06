package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
)

func TestAccountRepositoryCreatesNormalizedAccountFields(t *testing.T) {
	db := &fakeSessionDB{}
	repository := &AccountRepository{db: db}
	if err := repository.CreateAccount(context.Background(), "fleet_one", "one@example.com", "bcrypt-hash"); err != nil {
		t.Fatalf("CreateAccount() error = %v", err)
	}
	if !strings.Contains(db.execQuery, "INSERT INTO public.user_accounts") {
		t.Fatalf("CreateAccount() query = %q", db.execQuery)
	}
	if len(db.execArgs) != 3 || db.execArgs[0] != "fleet_one" ||
		db.execArgs[1] != "one@example.com" || db.execArgs[2] != "bcrypt-hash" {
		t.Fatalf("CreateAccount() arguments = %v", db.execArgs)
	}
}

func TestAccountRepositoryMapsUniqueViolationAndFindsByNormalizedUsername(t *testing.T) {
	db := &fakeSessionDB{execErr: &pgconn.PgError{Code: "23505"}}
	repository := &AccountRepository{db: db}
	if err := repository.CreateAccount(context.Background(), "fleet_one", "one@example.com", "hash"); !errors.Is(err, auth.ErrAccountAlreadyExists) {
		t.Fatalf("CreateAccount() duplicate error = %v, want account conflict", err)
	}

	db.execErr = nil
	db.rowValues = []any{"fleet_one", "bcrypt-hash"}
	account, found, err := repository.FindAccountByUsername(context.Background(), "fleet_one")
	if err != nil || !found {
		t.Fatalf("FindAccountByUsername() = (%+v, %t, %v)", account, found, err)
	}
	if account.Username != "fleet_one" || account.PasswordHash != "bcrypt-hash" ||
		!strings.Contains(db.rowQuery, "username_normalized = $1") || db.rowArgs[0] != "fleet_one" {
		t.Fatalf("FindAccountByUsername() returned unexpected account/query: %+v, %q, %v", account, db.rowQuery, db.rowArgs)
	}

	db.rowErr = pgx.ErrNoRows
	if _, found, err := repository.FindAccountByUsername(context.Background(), "missing"); err != nil || found {
		t.Fatalf("missing account = (found %t, error %v), want not found without error", found, err)
	}
}
