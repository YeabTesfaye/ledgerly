package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"ledgerly/api/internal/audit"
	"ledgerly/api/internal/store"
)

// PostgresRepository implements Repository with sqlc-generated queries.
type PostgresRepository struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

// NewPostgresRepository returns a Repository backed by pool.
func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool, q: store.New(pool)}
}

func fromRow(u store.User) User {
	return User{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, PasswordHash: u.PasswordHash, CreatedAt: u.CreatedAt}
}

// CreateUser implements Repository.
func (r *PostgresRepository) CreateUser(ctx context.Context, u User) (User, error) {
	row, err := r.q.CreateUser(ctx, store.CreateUserParams{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, PasswordHash: u.PasswordHash})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return fromRow(row), nil
}

// UserByEmail implements Repository.
func (r *PostgresRepository) UserByEmail(ctx context.Context, email string) (User, error) {
	row, err := r.q.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user: %w", err)
	}
	return fromRow(row), nil
}

// LockedUntil implements Repository. The zero time means not locked.
func (r *PostgresRepository) LockedUntil(ctx context.Context, email string) (time.Time, error) {
	row, err := r.q.GetLoginThrottle(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.LockedUntil == nil) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("get login throttle: %w", err)
	}
	return *row.LockedUntil, nil
}

// RecordFailure implements Repository.
func (r *PostgresRepository) RecordFailure(ctx context.Context, email string, windowStart time.Time) (int, error) {
	n, err := r.q.RecordLoginFailure(ctx, store.RecordLoginFailureParams{Email: email, WindowStart: windowStart})
	return int(n), err
}

// Lock implements Repository.
func (r *PostgresRepository) Lock(ctx context.Context, email string, until time.Time) error {
	return r.q.SetLoginLock(ctx, store.SetLoginLockParams{Email: email, LockedUntil: &until})
}

// ClearFailures implements Repository.
func (r *PostgresRepository) ClearFailures(ctx context.Context, email string) error {
	return r.q.ClearLoginThrottle(ctx, email)
}

// CreateSession implements Repository.
func (r *PostgresRepository) CreateSession(ctx context.Context, s NewSession, t NewRefresh) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)
		if err := q.CreateSession(ctx, store.CreateSessionParams{ID: s.ID, UserID: s.UserID, ExpiresAt: s.ExpiresAt}); err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		return pgTokenTx{q}.InsertRefresh(ctx, t)
	})
}

// InTokenTx implements Repository.
func (r *PostgresRepository) InTokenTx(ctx context.Context, fn func(TokenTx) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(pgTokenTx{r.q.WithTx(tx)})
	})
}

// RevokeUserSessions implements Repository.
func (r *PostgresRepository) RevokeUserSessions(ctx context.Context, userID uuid.UUID, reason string) error {
	return r.q.RevokeUserSessions(ctx, store.RevokeUserSessionsParams{UserID: userID, RevokeReason: &reason})
}

// SessionActive implements Repository.
func (r *PostgresRepository) SessionActive(ctx context.Context, sessionID, userID uuid.UUID) (bool, error) {
	return r.q.SessionIsActive(ctx, store.SessionIsActiveParams{ID: sessionID, UserID: userID})
}

// Audit implements Repository.
func (r *PostgresRepository) Audit(ctx context.Context, e audit.Event) error {
	return audit.Write(ctx, r.q, e)
}

type pgTokenTx struct{ q *store.Queries }

func (t pgTokenTx) RefreshForUpdate(ctx context.Context, hash []byte) (RefreshState, error) {
	row, err := t.q.GetRefreshTokenForUpdate(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshState{}, ErrNotFound
	}
	if err != nil {
		return RefreshState{}, fmt.Errorf("get refresh token: %w", err)
	}
	return RefreshState{
		ID:               row.ID,
		SessionID:        row.SessionID,
		UserID:           row.UserID,
		ExpiresAt:        row.ExpiresAt,
		Used:             row.UsedAt != nil,
		SessionRevoked:   row.RevokedAt != nil,
		SessionExpiresAt: row.SessionExpiresAt,
	}, nil
}

func (t pgTokenTx) MarkRefreshUsed(ctx context.Context, id uuid.UUID) error {
	return t.q.MarkRefreshTokenUsed(ctx, id)
}

func (t pgTokenTx) InsertRefresh(ctx context.Context, n NewRefresh) error {
	err := t.q.CreateRefreshToken(ctx, store.CreateRefreshTokenParams{ID: n.ID, SessionID: n.SessionID, TokenHash: n.Hash, ExpiresAt: n.ExpiresAt})
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

func (t pgTokenTx) RevokeSession(ctx context.Context, id uuid.UUID, reason string) error {
	return t.q.RevokeSession(ctx, store.RevokeSessionParams{ID: id, RevokeReason: &reason})
}
