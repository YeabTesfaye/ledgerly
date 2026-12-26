// Package testdb gives each test package its own throwaway PostgreSQL database.
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ledgerly/api/internal/database"
)

// URL returns TEST_DATABASE_URL, the server on which to create test databases.
func URL() string { return os.Getenv("TEST_DATABASE_URL") }

// New creates a migrated database and returns a function that drops it.
func New(ctx context.Context) (*pgxpool.Pool, func(), error) {
	admin, err := pgx.Connect(ctx, URL())
	if err != nil {
		return nil, nil, fmt.Errorf("connect to TEST_DATABASE_URL: %w", err)
	}
	id := uuid.New()
	name := fmt.Sprintf("ledgerly_test_%x", id[:8])
	quoted := pgx.Identifier{name}.Sanitize()
	// Database names cannot be query parameters. quoted comes from random bytes
	// and pgx.Identifier.Sanitize, never from input.
	// nosemgrep: go.lang.security.audit.sqli.pgx-sqli.pgx-sqli
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		return nil, nil, fmt.Errorf("create test database: %w", err)
	}
	drop := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// nosemgrep: go.lang.security.audit.sqli.pgx-sqli.pgx-sqli
		_, _ = admin.Exec(ctx, "DROP DATABASE "+quoted+" WITH (FORCE)")
		_ = admin.Close(ctx)
	}

	u, err := url.Parse(URL())
	if err != nil {
		drop()
		return nil, nil, fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}
	u.Path = "/" + name
	pool, err := database.Open(ctx, u.String())
	if err != nil {
		drop()
		return nil, nil, err
	}
	if err := database.Migrate(ctx, pool); err != nil {
		pool.Close()
		drop()
		return nil, nil, err
	}
	return pool, func() { pool.Close(); drop() }, nil
}
