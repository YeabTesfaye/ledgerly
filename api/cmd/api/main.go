// Command api runs the Ledgerly HTTP server. "api healthcheck" probes a
// running server, for container health checks in images with no shell.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"ledgerly/api/internal/auth"
	"ledgerly/api/internal/config"
	"ledgerly/api/internal/database"
	"ledgerly/api/internal/httpapi"
	"ledgerly/api/internal/mail"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := healthcheck(); err != nil {
			log.Error("unhealthy", "error", err)
			os.Exit(1)
		}
		return
	}
	if err := run(log); err != nil {
		log.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if cfg.MigrateOnStart {
		if err := database.Migrate(ctx, pool); err != nil {
			return err
		}
	}
	if cfg.EphemeralSecret {
		log.Warn("JWT_SECRET is not set; using a random development key")
	}

	authService, err := auth.NewService(ctx, auth.NewPostgresRepository(pool), cfg.JWTSecret, time.Now)
	if err != nil {
		return err
	}
	api := httpapi.New(httpapi.Options{
		Pool:          pool,
		Auth:          authService,
		Mailer:        mail.Sender{Addr: cfg.SMTPAddr, From: cfg.MailFrom},
		Logger:        log,
		Now:           time.Now,
		RatePerMinute: cfg.AuthRatePerMinute,
	})

	// SEC: server-timeouts: slow clients cannot hold connections open forever.
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	failed := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		failed <- srv.ListenAndServe()
	}()

	select {
	case err := <-failed:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}

func healthcheck() error {
	port := 8088
	if _, p, err := net.SplitHostPort(os.Getenv("HTTP_ADDR")); err == nil {
		// Parsing to a number means the URL below cannot be redirected elsewhere.
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return fmt.Errorf("bad port in HTTP_ADDR: %w", err)
		}
		port = int(n)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/v1/health", port), nil) // #nosec G704 -- fixed loopback host, numeric port
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req) // #nosec G704 -- same request as above
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}
