package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
)

type AccountRepository struct {
	db sessionDB
}

func NewAccountRepository(pool *pgxpool.Pool) *AccountRepository {
	return &AccountRepository{db: pool}
}

func (r *AccountRepository) CreateAccount(
	ctx context.Context,
	username, email, passwordHash string,
) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO public.user_accounts (username, email, password_hash)
		VALUES ($1, $2, $3)`,
		username, email, passwordHash,
	)
	if err == nil {
		return nil
	}
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) && postgresError.Code == "23505" {
		return auth.ErrAccountAlreadyExists
	}
	return fmt.Errorf("create account: %w", err)
}

func (r *AccountRepository) FindAccountByUsername(
	ctx context.Context,
	username string,
) (auth.AccountCredential, bool, error) {
	var account auth.AccountCredential
	err := r.db.QueryRow(ctx, `
		SELECT username, password_hash
		FROM public.user_accounts
		WHERE username_normalized = $1`,
		username,
	).Scan(&account.Username, &account.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.AccountCredential{}, false, nil
	}
	if err != nil {
		return auth.AccountCredential{}, false, fmt.Errorf("find account by username: %w", err)
	}
	return account, true, nil
}
