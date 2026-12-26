package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValidator(t *testing.T) {
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	ok := func(f func(v *validator)) bool {
		var v validator
		f(&v)
		return v.err() == nil
	}
	cases := []struct {
		name string
		want bool
		f    func(v *validator)
	}{
		{"email", true, func(v *validator) { v.email("e", " Sam@Example.com ") }},
		{"email with name", false, func(v *validator) { v.email("e", "Sam <sam@example.com>") }},
		{"email header injection", false, func(v *validator) { v.email("e", "a@example.com\r\nBcc: b@example.com") }},
		{"password", true, func(v *validator) { v.newPassword("p", "correct-horse") }},
		{"short password", false, func(v *validator) { v.newPassword("p", "short") }},
		{"common password", false, func(v *validator) { v.newPassword("p", "Password123") }},
		{"huge password", false, func(v *validator) { v.newPassword("p", strings.Repeat("a", 129)) }},
		{"name", true, func(v *validator) { v.text("n", "Maple Street", 1, 60, false) }},
		{"blank name", false, func(v *validator) { v.text("n", "   ", 1, 60, false) }},
		{"newline in name", false, func(v *validator) { v.text("n", "a\nb", 1, 60, false) }},
		{"newline in note", true, func(v *validator) { v.text("n", "a\nb", 0, 500, true) }},
		{"null byte", false, func(v *validator) { v.text("n", "a\x00b", 0, 500, true) }},
		{"currency", true, func(v *validator) { v.currency("c", "EUR") }},
		{"unknown currency", false, func(v *validator) { v.currency("c", "XXX") }},
		{"date", true, func(v *validator) { v.date("d", "2026-05-30", now) }},
		{"bad date", false, func(v *validator) { v.date("d", "2026-02-30", now) }},
		{"far future", false, func(v *validator) { v.date("d", "2031-01-01", now) }},
	}
	for _, c := range cases {
		if got := ok(c.f); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestDecodeIsStrict(t *testing.T) {
	type body struct {
		Name string `json:"name"`
	}
	cases := []struct {
		name, contentType, body string
		status                  int
	}{
		{"ok", "application/json; charset=utf-8", `{"name":"a"}`, 0},
		{"unknown field", "application/json", `{"name":"a","role":"owner"}`, 400},
		{"duplicate key", "application/json", `{"name":"a","name":"b"}`, 400},
		{"wrong case is unknown", "application/json", `{"Name":"a"}`, 400},
		{"trailing data", "application/json", `{"name":"a"}{}`, 400},
		{"wrong type", "application/json", `{"name":1}`, 400},
		{"form post", "application/x-www-form-urlencoded", `name=a`, 415},
		{"too large", "application/json", `{"name":"` + strings.Repeat("a", maxBodyBytes) + `"}`, 413},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(c.body))
		r.Header.Set("Content-Type", c.contentType)
		var dst body
		err := decode(httptest.NewRecorder(), r, &dst)
		status := 0
		var e *apiError
		if errors.As(err, &e) {
			status = e.Status
		}
		if status != c.status {
			t.Errorf("%s: status %d, want %d (%v)", c.name, status, c.status, err)
		}
	}
}

func TestRateLimiter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := newRateLimiter(3, func() time.Time { return now })
	for range 3 {
		if !l.allow("a") {
			t.Fatal("burst should pass")
		}
	}
	if l.allow("a") {
		t.Fatal("fourth request should be limited")
	}
	if !l.allow("b") {
		t.Fatal("keys are independent")
	}
	now = now.Add(20 * time.Second)
	if !l.allow("a") {
		t.Fatal("bucket should refill")
	}
	now = now.Add(time.Hour)
	l.allow("c")
	if len(l.buckets) != 1 {
		t.Fatalf("idle buckets not swept: %d", len(l.buckets))
	}
}
