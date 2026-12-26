package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	// AccessTokenTTL is short because an access token cannot be rotated.
	AccessTokenTTL = 15 * time.Minute

	tokenIssuer   = "ledgerly-api"
	tokenAudience = "ledgerly-mobile"
)

// ErrInvalidAccessToken covers every reason an access token is refused.
var ErrInvalidAccessToken = errors.New("invalid access token")

// Identity is who an access token speaks for.
type Identity struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
}

type claims struct {
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

// TokenIssuer signs and verifies access tokens.
type TokenIssuer struct {
	secret []byte
	now    func() time.Time
}

// NewTokenIssuer uses now as its clock so tests can control time.
func NewTokenIssuer(secret []byte, now func() time.Time) *TokenIssuer {
	return &TokenIssuer{secret: secret, now: now}
}

// Issue signs an access token for id.
//
// SEC: jwt-sign
func (t *TokenIssuer) Issue(id Identity) (string, error) {
	now := t.now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		SessionID: id.SessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Audience:  jwt.ClaimStrings{tokenAudience},
			Subject:   id.UserID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL)),
		},
	})
	signed, err := token.SignedString(t.secret)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}
	return signed, nil
}

// Parse verifies a token. Only HS256 is accepted, whatever the token header
// claims. This blocks "alg: none" and algorithm-confusion attacks.
//
// SEC: jwt-verify-pinned-alg
func (t *TokenIssuer) Parse(raw string) (Identity, error) {
	var c claims
	_, err := jwt.ParseWithClaims(raw, &c,
		func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now),
	)
	if err != nil {
		return Identity{}, ErrInvalidAccessToken
	}
	userID, err := uuid.Parse(c.Subject)
	if err != nil {
		return Identity{}, ErrInvalidAccessToken
	}
	sessionID, err := uuid.Parse(c.SessionID)
	if err != nil {
		return Identity{}, ErrInvalidAccessToken
	}
	return Identity{UserID: userID, SessionID: sessionID}, nil
}

// HashSecret is how refresh tokens and invite codes are stored. A fast hash is
// enough here: these values are random, so they cannot be guessed from a
// dictionary the way passwords can.
func HashSecret(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// SEC: refresh-opaque
// A refresh token is 256 random bits with no meaning of its own.
func newRefreshToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Crockford base32: no I, L, O or U, so codes survive being read aloud.
const inviteAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

const inviteCodeLen = 16

// NewInviteCode returns a code like 7KQ2-M9XF-4TBD-0HRA (80 random bits).
//
// SEC: invite-code-random
func NewInviteCode() (string, error) {
	b := make([]byte, inviteCodeLen)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random: %w", err)
	}
	var sb strings.Builder
	for i, v := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		// 256 is a multiple of 32, so the modulo introduces no bias.
		sb.WriteByte(inviteAlphabet[int(v)%len(inviteAlphabet)])
	}
	return sb.String(), nil
}

// NormalizeInviteCode undoes formatting differences before hashing. It returns
// false if the input cannot be a code.
func NormalizeInviteCode(in string) (string, bool) {
	s := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(in))
	s = strings.NewReplacer("I", "1", "L", "1", "O", "0").Replace(s)
	if len(s) != inviteCodeLen {
		return "", false
	}
	for _, r := range s {
		if !strings.ContainsRune(inviteAlphabet, r) {
			return "", false
		}
	}
	return s, true
}
