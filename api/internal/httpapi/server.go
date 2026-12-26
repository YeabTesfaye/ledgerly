// Package httpapi exposes Ledgerly over REST.
//
// A request passes through: request ID, logging, panic recovery, security
// headers, the router, then per route rate limiting, authentication,
// authorization and finally the handler.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ledgerly/api/internal/auth"
	"ledgerly/api/internal/mail"
	"ledgerly/api/internal/store"
)

// Server holds the dependencies shared by all handlers.
type Server struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	auth    *auth.Service
	mailer  mail.Sender
	log     *slog.Logger
	now     func() time.Time
	limiter *rateLimiter
}

// Options are the dependencies New needs.
type Options struct {
	Pool   *pgxpool.Pool
	Auth   *auth.Service
	Mailer mail.Sender
	Logger *slog.Logger
	Now    func() time.Time
	// RatePerMinute is the limit per IP and per user on sensitive routes.
	RatePerMinute int
}

// New returns a Server.
func New(o Options) *Server {
	return &Server{
		pool:    o.Pool,
		q:       store.New(o.Pool),
		auth:    o.Auth,
		mailer:  o.Mailer,
		log:     o.Logger,
		now:     o.Now,
		limiter: newRateLimiter(o.RatePerMinute, o.Now),
	}
}

// Handler builds the router with all middleware applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, rt := range s.routes() {
		mux.Handle(rt.Method+" "+rt.Path, s.wrap(rt))
	}
	mux.Handle("/", s.handle(func(http.ResponseWriter, *http.Request) error { return errNotFound }))

	return s.requestID(s.logRequests(s.recoverPanics(securityHeaders(mux))))
}

// inTx runs fn in a transaction, committing only if it returns nil.
func (s *Server) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(s.q.WithTx(tx))
	})
}
