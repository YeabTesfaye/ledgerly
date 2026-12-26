package auth_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"ledgerly/api/internal/audit"
	"ledgerly/api/internal/auth"
)

// memRepo is an in-memory auth.Repository for unit tests.
type memRepo struct {
	mu       sync.Mutex
	users    map[string]auth.User
	failures map[string]int
	locks    map[string]time.Time
	sessions map[uuid.UUID]*memSession
	tokens   map[string]*auth.RefreshState
	events   []audit.Action
}

type memSession struct {
	userID  uuid.UUID
	expires time.Time
	revoked bool
}

func newMemRepo() *memRepo {
	return &memRepo{
		users: map[string]auth.User{}, failures: map[string]int{}, locks: map[string]time.Time{},
		sessions: map[uuid.UUID]*memSession{}, tokens: map[string]*auth.RefreshState{},
	}
}

func (m *memRepo) CreateUser(_ context.Context, u auth.User) (auth.User, error) {
	if _, ok := m.users[u.Email]; ok {
		return auth.User{}, auth.ErrEmailTaken
	}
	m.users[u.Email] = u
	return u, nil
}

func (m *memRepo) UserByEmail(_ context.Context, email string) (auth.User, error) {
	u, ok := m.users[email]
	if !ok {
		return auth.User{}, auth.ErrNotFound
	}
	return u, nil
}

func (m *memRepo) LockedUntil(_ context.Context, e string) (time.Time, error) { return m.locks[e], nil }

func (m *memRepo) RecordFailure(_ context.Context, e string, _ time.Time) (int, error) {
	m.failures[e]++
	return m.failures[e], nil
}

func (m *memRepo) Lock(_ context.Context, e string, until time.Time) error {
	m.locks[e] = until
	return nil
}

func (m *memRepo) ClearFailures(_ context.Context, e string) error {
	delete(m.failures, e)
	delete(m.locks, e)
	return nil
}

func (m *memRepo) CreateSession(ctx context.Context, s auth.NewSession, t auth.NewRefresh) error {
	m.sessions[s.ID] = &memSession{userID: s.UserID, expires: s.ExpiresAt}
	return m.InsertRefresh(ctx, t)
}

func (m *memRepo) InTokenTx(_ context.Context, fn func(auth.TokenTx) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fn(m)
}

func (m *memRepo) RefreshForUpdate(_ context.Context, hash []byte) (auth.RefreshState, error) {
	t, ok := m.tokens[string(hash)]
	if !ok {
		return auth.RefreshState{}, auth.ErrNotFound
	}
	out := *t
	s := m.sessions[t.SessionID]
	out.UserID, out.SessionRevoked, out.SessionExpiresAt = s.userID, s.revoked, s.expires
	return out, nil
}

func (m *memRepo) MarkRefreshUsed(_ context.Context, id uuid.UUID) error {
	for _, t := range m.tokens {
		if t.ID == id {
			t.Used = true
		}
	}
	return nil
}

func (m *memRepo) InsertRefresh(_ context.Context, t auth.NewRefresh) error {
	m.tokens[string(t.Hash)] = &auth.RefreshState{ID: t.ID, SessionID: t.SessionID, ExpiresAt: t.ExpiresAt}
	return nil
}

func (m *memRepo) RevokeSession(_ context.Context, id uuid.UUID, _ string) error {
	m.sessions[id].revoked = true
	return nil
}

func (m *memRepo) RevokeUserSessions(_ context.Context, userID uuid.UUID, _ string) error {
	for _, s := range m.sessions {
		if s.userID == userID {
			s.revoked = true
		}
	}
	return nil
}

func (m *memRepo) SessionActive(_ context.Context, id, userID uuid.UUID) (bool, error) {
	s, ok := m.sessions[id]
	return ok && s.userID == userID && !s.revoked, nil
}

func (m *memRepo) Audit(_ context.Context, e audit.Event) error {
	m.events = append(m.events, e.Action)
	return nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

const (
	email    = "sam@example.com"
	password = "correct-horse-battery"
)

func setup(t *testing.T) (*auth.Service, *memRepo, *clock, auth.Tokens, auth.User) {
	t.Helper()
	repo := newMemRepo()
	c := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	svc, err := auth.NewService(t.Context(), repo, []byte("test-secret-test-secret-test-secret"), c.now)
	if err != nil {
		t.Fatal(err)
	}
	user, tokens, err := svc.Register(t.Context(), email, "Sam", password, "")
	if err != nil {
		t.Fatal(err)
	}
	return svc, repo, c, tokens, user
}

func TestRegisterStoresOnlyHashes(t *testing.T) {
	_, repo, _, tokens, user := setup(t)
	if user.PasswordHash == password || user.PasswordHash == "" {
		t.Fatal("password was not hashed")
	}
	for hash := range repo.tokens {
		if hash == tokens.RefreshToken {
			t.Fatal("refresh token stored in clear text")
		}
	}
}

func TestRegisterDuplicateEmail(t *testing.T) {
	svc, _, _, _, _ := setup(t)
	if _, _, err := svc.Register(t.Context(), email, "Other", password, ""); !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("got %v", err)
	}
}

func TestLogin(t *testing.T) {
	svc, _, _, _, user := setup(t)
	got, tokens, err := svc.Login(t.Context(), email, password, "")
	if err != nil || got.ID != user.ID || tokens.AccessToken == "" || tokens.ExpiresIn != 15*time.Minute {
		t.Fatalf("login: %v %+v", err, tokens)
	}
	// Wrong password and unknown email must be indistinguishable.
	for _, c := range [][2]string{{email, "wrong-password"}, {"nobody@example.com", password}} {
		if _, _, err := svc.Login(t.Context(), c[0], c[1], ""); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("%s: got %v", c[0], err)
		}
	}
}

func TestLockoutBacksOff(t *testing.T) {
	svc, repo, c, _, _ := setup(t)
	fail := func() error {
		_, _, err := svc.Login(t.Context(), email, "wrong-password", "")
		return err
	}
	for range 5 {
		if err := fail(); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("got %v", err)
		}
	}
	// Locked: even the right password is refused.
	var locked *auth.LockedError
	if _, _, err := svc.Login(t.Context(), email, password, ""); !errors.As(err, &locked) || locked.RetryAfter != time.Minute {
		t.Fatalf("want 1m lock, got %v", err)
	}
	for _, want := range []time.Duration{2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute} {
		c.advance(16 * time.Minute)
		_ = fail()
		if err := fail(); !errors.As(err, &locked) || locked.RetryAfter != want {
			t.Fatalf("want %v, got %v (%v)", want, locked.RetryAfter, err)
		}
	}
	c.advance(16 * time.Minute)
	if _, _, err := svc.Login(t.Context(), email, password, ""); err != nil {
		t.Fatalf("after the lock: %v", err)
	}
	if repo.failures[email] != 0 {
		t.Fatal("success should reset the counter")
	}
}

func TestRefreshRotates(t *testing.T) {
	svc, _, _, first, _ := setup(t)
	second, err := svc.Refresh(t.Context(), first.RefreshToken, "")
	if err != nil {
		t.Fatal(err)
	}
	if second.RefreshToken == first.RefreshToken {
		t.Fatal("token was not rotated")
	}
	if _, err := svc.Refresh(t.Context(), second.RefreshToken, ""); err != nil {
		t.Fatalf("new token should work: %v", err)
	}
}

func TestRefreshReuseRevokesFamily(t *testing.T) {
	svc, repo, _, first, _ := setup(t)
	second, err := svc.Refresh(t.Context(), first.RefreshToken, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(t.Context(), first.RefreshToken, ""); !errors.Is(err, auth.ErrRefreshTokenReused) {
		t.Fatalf("got %v", err)
	}
	// The newest token in the family is dead too, and so is the access token.
	if _, err := svc.Refresh(t.Context(), second.RefreshToken, ""); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Fatalf("got %v", err)
	}
	if _, err := svc.Authenticate(t.Context(), second.AccessToken); !errors.Is(err, auth.ErrInvalidAccessToken) {
		t.Fatalf("got %v", err)
	}
	if !slices.Contains(repo.events, audit.RefreshReused) {
		t.Fatal("reuse was not audited")
	}
}

func TestReuseLeavesOtherSessionsAlone(t *testing.T) {
	svc, _, _, phone, _ := setup(t)
	_, laptop, err := svc.Login(t.Context(), email, password, "")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.Refresh(t.Context(), phone.RefreshToken, "")
	_, _ = svc.Refresh(t.Context(), phone.RefreshToken, "")
	if _, err := svc.Refresh(t.Context(), laptop.RefreshToken, ""); err != nil {
		t.Fatalf("other session: %v", err)
	}
}

func TestRefreshExpiry(t *testing.T) {
	svc, _, c, tokens, _ := setup(t)
	c.advance(31 * 24 * time.Hour)
	if _, err := svc.Refresh(t.Context(), tokens.RefreshToken, ""); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Fatalf("got %v", err)
	}
}

func TestSessionHasAbsoluteLifetime(t *testing.T) {
	svc, _, c, tokens, _ := setup(t)
	var err error
	for range 3 { // refreshing every 29 days reaches day 87
		c.advance(29 * 24 * time.Hour)
		if tokens, err = svc.Refresh(t.Context(), tokens.RefreshToken, ""); err != nil {
			t.Fatal(err)
		}
	}
	c.advance(4 * 24 * time.Hour) // day 91
	if _, err := svc.Refresh(t.Context(), tokens.RefreshToken, ""); !errors.Is(err, auth.ErrInvalidRefreshToken) {
		t.Fatalf("got %v", err)
	}
}

func TestLogoutAndLogoutAll(t *testing.T) {
	svc, _, _, phone, user := setup(t)
	_, laptop, _ := svc.Login(t.Context(), email, password, "")

	if err := svc.Logout(t.Context(), phone.RefreshToken, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(t.Context(), phone.AccessToken); err == nil {
		t.Fatal("phone should be signed out")
	}
	if _, err := svc.Authenticate(t.Context(), laptop.AccessToken); err != nil {
		t.Fatal("laptop should still work")
	}
	if err := svc.LogoutAll(t.Context(), user.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(t.Context(), laptop.AccessToken); err == nil {
		t.Fatal("laptop should be signed out")
	}
	if err := svc.Logout(t.Context(), "never-issued", ""); err != nil {
		t.Fatalf("logout should be idempotent: %v", err)
	}
}
