// Package auth handles passwords, tokens and login sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// SEC: password-argon2id
// Parameters follow the OWASP Password Storage Cheat Sheet minimum for
// argon2id: 19 MiB of memory, 2 iterations, 1 thread. They are stored inside
// each hash, so they can be raised later without breaking existing accounts.
const (
	argonMemoryKiB  = 19 * 1024
	argonIterations = 2
	argonThreads    = 1
	argonSaltLen    = 16
	argonKeyLen     = 32

	// Each hash holds 19 MiB, so cap how many run at once.
	maxConcurrentHashes = 8
)

var errBadHash = errors.New("malformed password hash")

// Hasher creates and checks argon2id hashes.
type Hasher struct {
	slots chan struct{}
}

// NewHasher returns a Hasher that is safe for concurrent use.
func NewHasher() *Hasher {
	return &Hasher{slots: make(chan struct{}, maxConcurrentHashes)}
}

func (h *Hasher) derive(ctx context.Context, password string, salt []byte, iter, mem uint32, threads uint8, keyLen uint32) ([]byte, error) {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return argon2.IDKey([]byte(password), salt, iter, mem, threads, keyLen), nil
}

// Hash returns a PHC-format string: $argon2id$v=19$m=..,t=..,p=..$salt$key
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("read salt: %w", err)
	}
	key, err := h.derive(ctx, password, salt, argonIterations, argonMemoryKiB, argonThreads, argonKeyLen)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonIterations, argonThreads, b64(salt), b64(key)), nil
}

// Verify reports whether password matches the encoded hash.
func (h *Hasher) Verify(ctx context.Context, password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	var mem, iter uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &threads); err != nil || iter == 0 || threads == 0 {
		return false, errBadHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) != argonKeyLen {
		return false, errBadHash
	}
	got, err := h.derive(ctx, password, salt, iter, mem, threads, argonKeyLen)
	if err != nil {
		return false, err
	}
	// Constant time, so response timing does not leak how much matched.
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
