// Package config reads settings from environment variables.
package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strconv"
)

const (
	envDevelopment = "development"
	envProduction  = "production"
	minSecretBytes = 32
)

// Config is everything the server needs to start.
type Config struct {
	Env            string
	HTTPAddr       string
	DatabaseURL    string
	JWTSecret      []byte
	SMTPAddr       string // empty disables email
	MailFrom       string
	MigrateOnStart bool
	// AuthRatePerMinute limits auth and invite requests per IP and per user.
	AuthRatePerMinute int
	// EphemeralSecret is true when the JWT secret was generated at startup.
	EphemeralSecret bool
}

// Load reads the environment. Local development needs no variables at all;
// production refuses to start without real secrets.
func Load() (Config, error) {
	c := Config{
		Env:      get("APP_ENV", envDevelopment),
		HTTPAddr: get("HTTP_ADDR", ":8088"),
		SMTPAddr: os.Getenv("SMTP_ADDR"),
		MailFrom: get("MAIL_FROM", "no-reply@ledgerly.example.com"),
	}
	if c.Env != envDevelopment && c.Env != envProduction {
		return Config{}, fmt.Errorf("APP_ENV must be %q or %q", envDevelopment, envProduction)
	}
	dev := c.Env == envDevelopment

	c.DatabaseURL = os.Getenv("DATABASE_URL")
	if c.DatabaseURL == "" {
		if !dev {
			return Config{}, errors.New("DATABASE_URL is required in production")
		}
		// Matches the throwaway database in docker-compose.yml.
		c.DatabaseURL = "postgres://ledgerly:ledgerly_dev@localhost:5433/ledgerly?sslmode=disable" // #nosec G101 -- throwaway local database, never used in production
	}

	// SEC: secrets-config
	// There is no default signing key in the source. Development gets a random
	// one per start (access tokens die on restart, refresh tokens still work).
	secret := os.Getenv("JWT_SECRET")
	switch {
	case secret == "" && dev:
		c.JWTSecret = make([]byte, minSecretBytes)
		if _, err := rand.Read(c.JWTSecret); err != nil {
			return Config{}, fmt.Errorf("generate secret: %w", err)
		}
		c.EphemeralSecret = true
	case len(secret) < minSecretBytes:
		return Config{}, fmt.Errorf("JWT_SECRET must be at least %d bytes", minSecretBytes)
	default:
		c.JWTSecret = []byte(secret)
	}

	var err error
	if c.MigrateOnStart, err = strconv.ParseBool(get("MIGRATE_ON_START", strconv.FormatBool(dev))); err != nil {
		return Config{}, errors.New("MIGRATE_ON_START must be true or false")
	}
	if c.AuthRatePerMinute, err = strconv.Atoi(get("AUTH_RATE_PER_MINUTE", "20")); err != nil || c.AuthRatePerMinute < 1 {
		return Config{}, errors.New("AUTH_RATE_PER_MINUTE must be a positive number")
	}
	return c, nil
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
