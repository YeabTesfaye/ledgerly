package httpapi

import (
	"context"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"

	"ledgerly/api/internal/auth"
)

type contextKey int

const (
	requestInfoKey contextKey = iota
	identityKey
	householdKey
)

// requestInfo is shared by pointer so inner middleware can add the user ID
// for the outer logging middleware to read.
type requestInfo struct {
	id     string
	userID string
}

func infoFrom(ctx context.Context) *requestInfo {
	if info, ok := ctx.Value(requestInfoKey).(*requestInfo); ok {
		return info
	}
	return &requestInfo{}
}

func requestIDFrom(ctx context.Context) string { return infoFrom(ctx).id }

// requestID always generates its own ID; a client-supplied one could forge logs.
func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := &requestInfo{id: uuid.NewString()}
		w.Header().Set("X-Request-ID", info.id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestInfoKey, info)))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.MaxBytesReader and friends reach the real writer.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// SEC: safe-logging
// Logs the route pattern, not the URL, and never headers or bodies, so tokens,
// passwords, invite codes and notes cannot end up in logs.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := s.now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.log.InfoContext(r.Context(), "request",
			"requestId", requestIDFrom(r.Context()),
			"method", r.Method,
			"route", r.Pattern, // set by the router on this same request
			"status", rec.status,
			"durationMs", s.now().Sub(start)/time.Millisecond,
			"userId", infoFrom(r.Context()).userID,
		)
	})
}

func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.log.ErrorContext(r.Context(), "panic", "requestId", requestIDFrom(r.Context()), "panic", v, "stack", string(debug.Stack()))
				s.writeError(w, r, newError(http.StatusInternalServerError, "internal", "Something went wrong."))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// SEC: security-headers
// SEC: cors
// No Access-Control-* header is ever sent, so browsers refuse cross-origin
// reads. The mobile app is not a browser and does not need CORS at all.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		next.ServeHTTP(w, r)
	})
}

// clientIP uses the connection address only. X-Forwarded-For is sent by the
// client and can be faked to dodge rate limits. Behind a reverse proxy this
// needs a trusted-proxy setting (see docs/SECURITY.md).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// SEC: authn
func (s *Server) requireAuth(next handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			return errUnauthorized
		}
		id, err := s.auth.Authenticate(r.Context(), token)
		if err != nil {
			return err
		}
		infoFrom(r.Context()).userID = id.UserID.String()
		return next(w, r.WithContext(context.WithValue(r.Context(), identityKey, id)))
	}
}

// identity is only valid behind requireAuth.
func identity(r *http.Request) auth.Identity {
	id, _ := r.Context().Value(identityKey).(auth.Identity)
	return id
}
