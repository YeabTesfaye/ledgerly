package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"math"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"ledgerly/api/internal/auth"
)

// SEC: body-limit
const maxBodyBytes = 64 << 10

// apiError is an error that is safe to show to the client.
type apiError struct {
	Status     int
	Code       string
	Message    string
	Fields     map[string]string
	RetryAfter time.Duration
}

func (e *apiError) Error() string { return e.Code }

func newError(status int, code, message string) *apiError {
	return &apiError{Status: status, Code: code, Message: message}
}

var (
	errNotFound     = newError(http.StatusNotFound, "not_found", "Not found.")
	errUnauthorized = newError(http.StatusUnauthorized, "unauthorized", "Please sign in again.")
	errForbidden    = newError(http.StatusForbidden, "forbidden", "You are not allowed to do that.")
)

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"requestId"`
}

// handlerFunc returns an error instead of writing it, so that every error
// leaves the server through writeError in the same shape.
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

func (s *Server) handle(h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			s.writeError(w, r, err)
		}
	})
}

// SEC: error-handling
// Only apiError values reach the client. Anything unexpected is logged with
// details and answered with a generic message: no SQL, no stack traces.
func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var locked *auth.LockedError
	var apiErr *apiError
	switch {
	case errors.As(err, &apiErr):
	case errors.As(err, &locked):
		apiErr = &apiError{Status: http.StatusTooManyRequests, Code: "account_locked",
			Message: "Too many failed attempts. Try again later.", RetryAfter: locked.RetryAfter}
	case errors.Is(err, auth.ErrEmailTaken):
		apiErr = newError(http.StatusConflict, "email_taken", "That email is already registered.")
	case errors.Is(err, auth.ErrInvalidCredentials):
		apiErr = newError(http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.")
	case errors.Is(err, auth.ErrRefreshTokenReused):
		apiErr = newError(http.StatusUnauthorized, "refresh_token_reused", "Your session was ended for safety. Please sign in again.")
	case errors.Is(err, auth.ErrInvalidRefreshToken):
		apiErr = newError(http.StatusUnauthorized, "invalid_refresh_token", "Please sign in again.")
	case errors.Is(err, auth.ErrInvalidAccessToken):
		apiErr = errUnauthorized
	case errors.Is(err, context.Canceled):
		return // the client went away
	default:
		s.log.ErrorContext(r.Context(), "request failed", "requestId", requestIDFrom(r.Context()), "route", r.Pattern, "error", err)
		apiErr = newError(http.StatusInternalServerError, "internal", "Something went wrong.")
	}

	if apiErr.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(apiErr.RetryAfter.Seconds()))))
	}
	s.writeJSON(w, r, apiErr.Status, errorBody{errorDetail{
		Code: apiErr.Code, Message: apiErr.Message, Fields: apiErr.Fields, RequestID: requestIDFrom(r.Context()),
	}})
}

func (s *Server) writeJSON(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.MarshalWrite(w, body, json.Deterministic(true)); err != nil {
		s.log.WarnContext(r.Context(), "write response", "error", err)
	}
}

func (s *Server) respond(w http.ResponseWriter, r *http.Request, status int, body any) error {
	s.writeJSON(w, r, status, body)
	return nil
}

func noContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// SEC: strict-json
// decode reads one JSON object. encoding/json/v2 rejects duplicate keys and
// trailing data and matches names case-sensitively; unknown fields are refused
// too, so a client cannot slip in something like "role" and hope it is used.
func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return newError(http.StatusUnsupportedMediaType, "unsupported_media_type", "Send application/json.")
	}
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.UnmarshalRead(body, dst, json.RejectUnknownMembers(true)); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return newError(http.StatusRequestEntityTooLarge, "body_too_large", "The request is too large.")
		}
		return newError(http.StatusBadRequest, "invalid_json", "The request body is not valid.")
	}
	return nil
}

// pathID parses a UUID path value. A malformed ID is simply not found.
func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, errNotFound
	}
	return id, nil
}

// SEC: random-ids
// IDs are UUIDv7: unguessable, never sequential.
func newID() (uuid.UUID, error) { return uuid.NewV7() }
