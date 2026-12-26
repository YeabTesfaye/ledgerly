package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var testSecret = []byte("test-secret-test-secret-test-secret")

func TestAccessTokenRoundTripAndExpiry(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	issuer := NewTokenIssuer(testSecret, func() time.Time { return now })
	want := Identity{UserID: uuid.New(), SessionID: uuid.New()}
	token, err := issuer.Issue(want)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := issuer.Parse(token); err != nil || got != want {
		t.Fatalf("got %v %v", got, err)
	}
	now = now.Add(AccessTokenTTL + time.Second)
	if _, err := issuer.Parse(token); err == nil {
		t.Fatal("expired token accepted")
	}
}

func TestParseRejectsForgedTokens(t *testing.T) {
	issuer := NewTokenIssuer(testSecret, time.Now)
	good := jwt.MapClaims{
		"iss": tokenIssuer, "aud": tokenAudience, "sub": uuid.NewString(), "sid": uuid.NewString(),
		"exp": time.Now().Add(time.Minute).Unix(),
	}
	with := func(key string, value any) jwt.MapClaims {
		c := jwt.MapClaims{}
		for k, v := range good {
			c[k] = v
		}
		if value == nil {
			delete(c, key)
		} else {
			c[key] = value
		}
		return c
	}
	sign := func(method jwt.SigningMethod, claims jwt.MapClaims, key any) string {
		s, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	cases := map[string]string{
		"alg none":       sign(jwt.SigningMethodNone, good, jwt.UnsafeAllowNoneSignatureType),
		"wrong alg":      sign(jwt.SigningMethodHS512, good, testSecret),
		"wrong key":      sign(jwt.SigningMethodHS256, good, []byte(strings.Repeat("x", 32))),
		"wrong audience": sign(jwt.SigningMethodHS256, with("aud", "other"), testSecret),
		"wrong issuer":   sign(jwt.SigningMethodHS256, with("iss", "other"), testSecret),
		"no expiry":      sign(jwt.SigningMethodHS256, with("exp", nil), testSecret),
		"no session":     sign(jwt.SigningMethodHS256, with("sid", nil), testSecret),
		"garbage":        "not.a.token",
	}
	if _, err := issuer.Parse(sign(jwt.SigningMethodHS256, good, testSecret)); err != nil {
		t.Fatalf("control token rejected: %v", err)
	}
	for name, token := range cases {
		if _, err := issuer.Parse(token); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPasswordHashing(t *testing.T) {
	h := NewHasher()
	a, err := h.Hash(t.Context(), "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := h.Hash(t.Context(), "correct-horse-battery")
	if a == b {
		t.Fatal("salts must differ")
	}
	if !strings.HasPrefix(a, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected format %s", a)
	}
	if ok, err := h.Verify(t.Context(), "correct-horse-battery", a); !ok || err != nil {
		t.Fatal("right password rejected")
	}
	if ok, _ := h.Verify(t.Context(), "wrong", a); ok {
		t.Fatal("wrong password accepted")
	}
	for _, bad := range []string{"", "plaintext", "$argon2i$v=19$m=1,t=1,p=1$a$b", "$argon2id$v=19$m=19456,t=0,p=1$c2FsdA$a2V5"} {
		if _, err := h.Verify(t.Context(), "x", bad); err == nil {
			t.Errorf("accepted malformed hash %q", bad)
		}
	}
}

func TestInviteCodes(t *testing.T) {
	code, err := NewInviteCode()
	if err != nil {
		t.Fatal(err)
	}
	n, ok := NormalizeInviteCode(code)
	if !ok || len(n) != 16 || len(code) != 19 {
		t.Fatalf("bad code %q", code)
	}
	if typed, ok := NormalizeInviteCode(" " + strings.ToLower(code) + " "); !ok || typed != n {
		t.Fatal("lower case and spaces should be accepted")
	}
	for _, bad := range []string{"", "ABC", strings.Repeat("U", 16), strings.Repeat("A", 17)} {
		if _, ok := NormalizeInviteCode(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}
