package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"ledgerly/api/internal/audit"
)

const (
	refreshTokenTTL = 30 * 24 * time.Hour // sliding: each rotation starts a new one
	sessionMaxAge   = 90 * 24 * time.Hour // absolute: then you log in again

	lockThreshold = 5
	lockBase      = time.Minute
	lockMax       = 15 * time.Minute
	failureWindow = time.Hour
)

// Errors callers are expected to handle.
var (
	ErrEmailTaken          = errors.New("email already registered")
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrInvalidRefreshToken = errors.New("invalid refresh token")
	ErrRefreshTokenReused  = errors.New("refresh token reused")
	ErrNotFound            = errors.New("not found")
)

// LockedError is returned while an email is locked out.
type LockedError struct{ RetryAfter time.Duration }

func (e *LockedError) Error() string { return "too many failed logins" }

// User is an account.
type User struct {
	ID           uuid.UUID
	Email        string
	DisplayName  string
	PasswordHash string
	CreatedAt    time.Time
}

// NewSession is a login about to be stored.
type NewSession struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
}

// NewRefresh is a refresh token about to be stored (hash only).
type NewRefresh struct {
	ID        uuid.UUID
	SessionID uuid.UUID
	Hash      []byte
	ExpiresAt time.Time
}

// RefreshState is what the database knows about a presented refresh token.
type RefreshState struct {
	ID               uuid.UUID
	SessionID        uuid.UUID
	UserID           uuid.UUID
	ExpiresAt        time.Time
	Used             bool
	SessionRevoked   bool
	SessionExpiresAt time.Time
}

// TokenTx is the set of operations that must happen atomically during rotation.
type TokenTx interface {
	// RefreshForUpdate locks the token row. It returns ErrNotFound if unknown.
	RefreshForUpdate(ctx context.Context, hash []byte) (RefreshState, error)
	MarkRefreshUsed(ctx context.Context, id uuid.UUID) error
	InsertRefresh(ctx context.Context, t NewRefresh) error
	RevokeSession(ctx context.Context, sessionID uuid.UUID, reason string) error
}

// Repository is what the service needs from storage. It is declared here, by
// the consumer, so tests can supply an in-memory version.
type Repository interface {
	CreateUser(ctx context.Context, u User) (User, error)
	UserByEmail(ctx context.Context, email string) (User, error)

	LockedUntil(ctx context.Context, email string) (time.Time, error)
	RecordFailure(ctx context.Context, email string, windowStart time.Time) (int, error)
	Lock(ctx context.Context, email string, until time.Time) error
	ClearFailures(ctx context.Context, email string) error

	CreateSession(ctx context.Context, s NewSession, t NewRefresh) error
	InTokenTx(ctx context.Context, fn func(TokenTx) error) error
	RevokeUserSessions(ctx context.Context, userID uuid.UUID, reason string) error
	SessionActive(ctx context.Context, sessionID, userID uuid.UUID) (bool, error)

	Audit(ctx context.Context, e audit.Event) error
}

// Tokens is what the client receives.
type Tokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    time.Duration
}

// Service implements registration, login and session handling.
type Service struct {
	repo      Repository
	hasher    *Hasher
	issuer    *TokenIssuer
	now       func() time.Time
	dummyHash string
}

// NewService wires the service together.
func NewService(ctx context.Context, repo Repository, secret []byte, now func() time.Time) (*Service, error) {
	h := NewHasher()
	// Used to spend the same time on unknown emails as on known ones.
	dummy, err := h.Hash(ctx, "placeholder-used-only-for-timing")
	if err != nil {
		return nil, fmt.Errorf("create dummy hash: %w", err)
	}
	return &Service{repo: repo, hasher: h, issuer: NewTokenIssuer(secret, now), now: now, dummyHash: dummy}, nil
}

// Register creates an account and logs it in.
func (s *Service) Register(ctx context.Context, email, displayName, password, ip string) (User, Tokens, error) {
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return User{}, Tokens{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return User{}, Tokens{}, fmt.Errorf("new id: %w", err)
	}
	user, err := s.repo.CreateUser(ctx, User{ID: id, Email: email, DisplayName: displayName, PasswordHash: hash})
	if err != nil {
		return User{}, Tokens{}, err
	}
	tokens, err := s.startSession(ctx, user.ID)
	if err != nil {
		return User{}, Tokens{}, err
	}
	err = s.repo.Audit(ctx, audit.Event{Action: audit.Register, ActorID: user.ID, IP: ip})
	return user, tokens, err
}

// Login checks the password. After lockThreshold failures the email is locked
// for 1 minute, doubling with each further failure up to 15 minutes.
//
// SEC: login-lockout
func (s *Service) Login(ctx context.Context, email, password, ip string) (User, Tokens, error) {
	lockedUntil, err := s.repo.LockedUntil(ctx, email)
	if err != nil {
		return User{}, Tokens{}, err
	}
	if wait := lockedUntil.Sub(s.now()); wait > 0 {
		return User{}, Tokens{}, &LockedError{RetryAfter: wait}
	}

	user, err := s.repo.UserByEmail(ctx, email)
	known := err == nil
	if err != nil && !errors.Is(err, ErrNotFound) {
		return User{}, Tokens{}, err
	}
	hash := s.dummyHash
	if known {
		hash = user.PasswordHash
	}
	// SEC: login-timing
	ok, err := s.hasher.Verify(ctx, password, hash)
	if err != nil {
		return User{}, Tokens{}, err
	}
	if !ok || !known {
		return User{}, Tokens{}, s.recordFailure(ctx, email, user.ID, ip)
	}

	if err := s.repo.ClearFailures(ctx, email); err != nil {
		return User{}, Tokens{}, err
	}
	tokens, err := s.startSession(ctx, user.ID)
	if err != nil {
		return User{}, Tokens{}, err
	}
	err = s.repo.Audit(ctx, audit.Event{Action: audit.Login, ActorID: user.ID, IP: ip})
	return user, tokens, err
}

// recordFailure always returns a non-nil error for Login to pass on.
func (s *Service) recordFailure(ctx context.Context, email string, userID uuid.UUID, ip string) error {
	failures, err := s.repo.RecordFailure(ctx, email, s.now().Add(-failureWindow))
	if err != nil {
		return err
	}
	event := audit.Event{Action: audit.LoginFailed, TargetID: userID, IP: ip}
	if lock := lockDuration(failures); lock > 0 {
		if err := s.repo.Lock(ctx, email, s.now().Add(lock)); err != nil {
			return err
		}
		event.Action = audit.LoginLocked
	}
	if err := s.repo.Audit(ctx, event); err != nil {
		return err
	}
	return ErrInvalidCredentials
}

func lockDuration(failures int) time.Duration {
	if failures < lockThreshold {
		return 0
	}
	d := lockBase
	for i := lockThreshold; i < failures && d < lockMax; i++ {
		d *= 2
	}
	return min(d, lockMax)
}

func (s *Service) startSession(ctx context.Context, userID uuid.UUID) (Tokens, error) {
	sessionID, err := uuid.NewV7()
	if err != nil {
		return Tokens{}, fmt.Errorf("new id: %w", err)
	}
	session := NewSession{ID: sessionID, UserID: userID, ExpiresAt: s.now().Add(sessionMaxAge)}
	raw, refresh, err := s.newRefresh(sessionID, session.ExpiresAt)
	if err != nil {
		return Tokens{}, err
	}
	if err := s.repo.CreateSession(ctx, session, refresh); err != nil {
		return Tokens{}, err
	}
	return s.tokens(Identity{UserID: userID, SessionID: sessionID}, raw)
}

func (s *Service) newRefresh(sessionID uuid.UUID, sessionExpires time.Time) (string, NewRefresh, error) {
	raw, err := newRefreshToken()
	if err != nil {
		return "", NewRefresh{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", NewRefresh{}, fmt.Errorf("new id: %w", err)
	}
	expires := s.now().Add(refreshTokenTTL)
	if sessionExpires.Before(expires) {
		expires = sessionExpires
	}
	// SEC: refresh-hashed: only the hash is ever stored.
	return raw, NewRefresh{ID: id, SessionID: sessionID, Hash: HashSecret(raw), ExpiresAt: expires}, nil
}

func (s *Service) tokens(id Identity, refresh string) (Tokens, error) {
	access, err := s.issuer.Issue(id)
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{AccessToken: access, RefreshToken: refresh, ExpiresIn: AccessTokenTTL}, nil
}

// Refresh exchanges a refresh token for a new pair. Each token works once.
//
// SEC: refresh-rotation
//
// SEC: refresh-reuse-detection
// A second use means two parties hold the token, and we cannot tell which one
// is the thief, so the whole session is revoked.
func (s *Service) Refresh(ctx context.Context, raw, ip string) (Tokens, error) {
	var (
		tokens Tokens
		state  RefreshState
		reused bool
	)
	err := s.repo.InTokenTx(ctx, func(tx TokenTx) error {
		var err error
		state, err = tx.RefreshForUpdate(ctx, HashSecret(raw))
		if errors.Is(err, ErrNotFound) {
			return ErrInvalidRefreshToken
		}
		if err != nil {
			return err
		}
		now := s.now()
		if state.SessionRevoked || !now.Before(state.SessionExpiresAt) {
			return ErrInvalidRefreshToken
		}
		if state.Used {
			reused = true
			// Return nil so the revocation commits.
			return tx.RevokeSession(ctx, state.SessionID, "refresh_reuse")
		}
		if !now.Before(state.ExpiresAt) {
			return ErrInvalidRefreshToken
		}
		if err := tx.MarkRefreshUsed(ctx, state.ID); err != nil {
			return err
		}
		next, record, err := s.newRefresh(state.SessionID, state.SessionExpiresAt)
		if err != nil {
			return err
		}
		if err := tx.InsertRefresh(ctx, record); err != nil {
			return err
		}
		tokens, err = s.tokens(Identity{UserID: state.UserID, SessionID: state.SessionID}, next)
		return err
	})
	if err != nil {
		return Tokens{}, err
	}
	if reused {
		if err := s.repo.Audit(ctx, audit.Event{Action: audit.RefreshReused, ActorID: state.UserID, TargetID: state.SessionID, IP: ip}); err != nil {
			return Tokens{}, err
		}
		return Tokens{}, ErrRefreshTokenReused
	}
	return tokens, nil
}

// Logout revokes the session behind a refresh token. It takes the refresh token
// (not the access token) so it works after the access token has expired.
// Unknown tokens are ignored, so the call is safe to repeat.
func (s *Service) Logout(ctx context.Context, raw, ip string) error {
	var state RefreshState
	err := s.repo.InTokenTx(ctx, func(tx TokenTx) error {
		var err error
		state, err = tx.RefreshForUpdate(ctx, HashSecret(raw))
		if err != nil {
			return err
		}
		return tx.RevokeSession(ctx, state.SessionID, "logout")
	})
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.repo.Audit(ctx, audit.Event{Action: audit.Logout, ActorID: state.UserID, TargetID: state.SessionID, IP: ip})
}

// LogoutAll revokes every session the user has.
func (s *Service) LogoutAll(ctx context.Context, userID uuid.UUID, ip string) error {
	if err := s.repo.RevokeUserSessions(ctx, userID, "logout_all"); err != nil {
		return err
	}
	return s.repo.Audit(ctx, audit.Event{Action: audit.LogoutAll, ActorID: userID, IP: ip})
}

// Authenticate verifies an access token and that its session is still active,
// so logout and reuse detection take effect at once, not 15 minutes later.
//
// SEC: session-check
func (s *Service) Authenticate(ctx context.Context, accessToken string) (Identity, error) {
	id, err := s.issuer.Parse(accessToken)
	if err != nil {
		return Identity{}, err
	}
	active, err := s.repo.SessionActive(ctx, id.SessionID, id.UserID)
	if err != nil {
		return Identity{}, err
	}
	if !active {
		return Identity{}, ErrInvalidAccessToken
	}
	return id, nil
}
