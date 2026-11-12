package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
)

type sessionDB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type SessionRepository struct {
	db sessionDB
}

func NewSessionRepository(pool *pgxpool.Pool) *SessionRepository {
	return &SessionRepository{db: pool}
}

func (r *SessionRepository) Create(ctx context.Context, session auth.Session) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO public.auth_sessions (token_hash, created_at, expires_at)
		VALUES ($1, $2, $3)`,
		session.Fingerprint[:], session.CreatedAt, session.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("create authentication session: %w", err)
	}
	return nil
}

func (r *SessionRepository) FindActive(
	ctx context.Context,
	fingerprint [32]byte,
	now time.Time,
) (auth.Session, bool, error) {
	var session auth.Session
	err := r.db.QueryRow(ctx, `
		SELECT created_at, expires_at
		FROM public.auth_sessions
		WHERE token_hash = $1
		  AND revoked_at IS NULL
		  AND created_at <= $2
		  AND expires_at > $2`,
		fingerprint[:], now,
	).Scan(&session.CreatedAt, &session.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Session{}, false, nil
	}
	if err != nil {
		return auth.Session{}, false, fmt.Errorf("find active authentication session: %w", err)
	}
	session.Fingerprint = fingerprint
	return session, true, nil
}

func (r *SessionRepository) Revoke(
	ctx context.Context,
	fingerprint [32]byte,
) error {
	var revoked bool
	err := r.db.QueryRow(ctx,
		`SELECT public.revoke_auth_session($1)`,
		fingerprint[:],
	).Scan(&revoked)
	if err != nil {
		return fmt.Errorf("revoke authentication session: %w", err)
	}
	return nil
}

func (r *SessionRepository) CleanupExpired(ctx context.Context) error {
	var deleted int64
	if err := r.db.QueryRow(ctx,
		`SELECT public.cleanup_expired_auth_sessions()`,
	).Scan(&deleted); err != nil {
		return fmt.Errorf("clean expired authentication sessions: %w", err)
	}
	return nil
}

func (r *SessionRepository) CheckSchema(ctx context.Context) error {
	var tokenHash []byte
	err := r.db.QueryRow(ctx,
		`SELECT token_hash FROM public.auth_sessions WHERE FALSE`,
	).Scan(&tokenHash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("check authentication session table: %w", err)
	}
	if err := r.CleanupExpired(ctx); err != nil {
		return err
	}
	return nil
}
