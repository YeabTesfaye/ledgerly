package httpapi

import (
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// SEC: input-validation
// validator collects one message per field so a form can show them all.
type validator struct{ fields map[string]string }

func (v *validator) check(ok bool, field, message string) {
	if ok {
		return
	}
	if v.fields == nil {
		v.fields = map[string]string{}
	}
	if _, exists := v.fields[field]; !exists {
		v.fields[field] = message
	}
}

func (v *validator) err() error {
	if len(v.fields) == 0 {
		return nil
	}
	e := newError(http.StatusUnprocessableEntity, "validation_failed", "Some fields are not valid.")
	e.Fields = v.fields
	return e
}

// text trims s and requires min..max characters with no control characters
// (multiline allows newlines).
func (v *validator) text(field, s string, minLen, maxLen int, multiline bool) string {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	v.check(n >= minLen && n <= maxLen, field, lengthMessage(minLen, maxLen))
	bad := strings.ContainsFunc(s, func(r rune) bool {
		if multiline && r == '\n' {
			return false
		}
		return unicode.IsControl(r)
	})
	v.check(!bad, field, "contains characters that are not allowed")
	return s
}

func (v *validator) email(field, s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	addr, err := mail.ParseAddress(s)
	// addr.Address == s rejects display-name forms such as "A <a@b.com>".
	v.check(err == nil && addr.Address == s && len(s) <= 254, field, "must be a valid email address")
	return s
}

// SEC: password-policy
// Length matters more than composition rules (NIST SP 800-63B), plus a small
// list of passwords that attackers try first.
func (v *validator) newPassword(field, s string) {
	n := utf8.RuneCountInString(s)
	v.check(n >= 10 && n <= 128, field, lengthMessage(10, 128))
	common := []string{"1234567890", "0123456789", "password123", "qwertyuiop", "passwordpassword", "iloveyou123"}
	v.check(!slices.Contains(common, strings.ToLower(s)), field, "is too common")
}

// Only currencies with two decimal places, so "cents" always means 1/100.
var currencies = []string{"AUD", "CAD", "CHF", "CNY", "DKK", "ETB", "EUR", "GBP", "INR", "KES", "NGN", "NOK", "NZD", "SEK", "USD", "ZAR"}

func (v *validator) currency(field, s string) {
	v.check(slices.Contains(currencies, s), field, "is not a supported currency")
}

var categories = []string{"groceries", "rent", "utilities", "transport", "dining", "household", "entertainment", "other"}

func (v *validator) category(field, s string) {
	v.check(slices.Contains(categories, s), field, "is not a supported category")
}

func (v *validator) date(field, s string, now time.Time) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	ok := err == nil && d.Year() >= 2000 && d.Before(now.AddDate(1, 0, 0))
	v.check(ok, field, "must be a date (YYYY-MM-DD) between 2000 and one year from now")
	return d
}

func lengthMessage(minLen, maxLen int) string {
	if minLen == 0 {
		return "must be at most " + itoa(maxLen) + " characters"
	}
	return "must be " + itoa(minLen) + " to " + itoa(maxLen) + " characters"
}
