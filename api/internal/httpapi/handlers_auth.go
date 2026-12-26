package httpapi

import (
	"context"
	"net/http"
	"time"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		s.log.ErrorContext(ctx, "health check", "error", err)
		return newError(http.StatusServiceUnavailable, "unavailable", "The database is not reachable.")
	}
	return s.respond(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

type authResponse struct {
	User   userDTO   `json:"user"`
	Tokens tokensDTO `json:"tokens"`
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var v validator
	email := v.email("email", in.Email)
	name := v.text("displayName", in.DisplayName, 1, 50, false)
	v.newPassword("password", in.Password)
	if err := v.err(); err != nil {
		return err
	}
	user, tokens, err := s.auth.Register(r.Context(), email, name, in.Password, clientIP(r))
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusCreated, authResponse{toUser(user), toTokens(tokens)})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var v validator
	email := v.email("email", in.Email)
	v.check(in.Password != "" && len(in.Password) <= 512, "password", "is required")
	if err := v.err(); err != nil {
		return err
	}
	// Per-account limit, on top of the per-IP one, for attacks from many IPs.
	if err := s.checkRate("login|" + email); err != nil {
		return err
	}
	user, tokens, err := s.auth.Login(r.Context(), email, in.Password, clientIP(r))
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusOK, authResponse{toUser(user), toTokens(tokens)})
}

type refreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

func readRefreshToken(w http.ResponseWriter, r *http.Request) (string, error) {
	var in refreshRequest
	if err := decode(w, r, &in); err != nil {
		return "", err
	}
	var v validator
	v.check(in.RefreshToken != "" && len(in.RefreshToken) <= 200, "refreshToken", "is required")
	return in.RefreshToken, v.err()
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) error {
	token, err := readRefreshToken(w, r)
	if err != nil {
		return err
	}
	tokens, err := s.auth.Refresh(r.Context(), token, clientIP(r))
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusOK, toTokens(tokens))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	token, err := readRefreshToken(w, r)
	if err != nil {
		return err
	}
	if err := s.auth.Logout(r.Context(), token, clientIP(r)); err != nil {
		return err
	}
	return noContent(w)
}

func (s *Server) logoutAll(w http.ResponseWriter, r *http.Request) error {
	if err := s.auth.LogoutAll(r.Context(), identity(r).UserID, clientIP(r)); err != nil {
		return err
	}
	return noContent(w)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) error {
	u, err := s.q.GetUserByID(r.Context(), identity(r).UserID)
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusOK, userDTO{u.ID, u.Email, u.DisplayName, u.CreatedAt})
}
