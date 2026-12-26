package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"ledgerly/api/internal/store"
)

const (
	roleOwner  = "owner"
	roleMember = "member"
)

// wrap builds the chain for one route: rate limit, authentication,
// authorization, handler.
func (s *Server) wrap(rt Route) http.Handler {
	h := rt.handler
	if rt.Access == Member || rt.Access == Owner {
		h = s.requireHousehold(rt.Access, h)
	}
	if rt.Access != Public {
		if rt.Limited {
			h = s.limitUser(h)
		}
		h = s.requireAuth(h)
	}
	if rt.Limited {
		h = s.limitIP(h)
	}
	return s.handle(h)
}

// SEC: authz-household
// This is the one place that decides whether a user may touch a household.
// The membership is read on every request, so removal takes effect at once.
// Outsiders get 404, exactly as for a household that does not exist, so IDs
// cannot be probed. Objects inside a household are then looked up with the
// household ID in the WHERE clause.
func (s *Server) requireHousehold(access Access, next handlerFunc) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		householdID, err := pathID(r, "householdID")
		if err != nil {
			return err
		}
		h, err := s.q.GetHouseholdForMember(r.Context(), store.GetHouseholdForMemberParams{
			HouseholdID: householdID, UserID: identity(r).UserID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return fmt.Errorf("load membership: %w", err)
		}
		// SEC: authz-owner
		if access == Owner && h.Role != roleOwner {
			return errForbidden
		}
		return next(w, r.WithContext(context.WithValue(r.Context(), householdKey, h)))
	}
}

// household is the caller's household and role; only valid behind requireHousehold.
func household(r *http.Request) store.GetHouseholdForMemberRow {
	h, _ := r.Context().Value(householdKey).(store.GetHouseholdForMemberRow)
	return h
}

// lockHousehold serialises writes that depend on who is a member, and checks
// again that the caller still is one (they may have been removed meanwhile).
func lockHousehold(ctx context.Context, q *store.Queries, r *http.Request) (store.Membership, error) {
	h := household(r)
	if _, err := q.LockHousehold(ctx, h.ID); errors.Is(err, pgx.ErrNoRows) {
		return store.Membership{}, errNotFound
	} else if err != nil {
		return store.Membership{}, fmt.Errorf("lock household: %w", err)
	}
	m, err := q.GetMembership(ctx, store.GetMembershipParams{HouseholdID: h.ID, UserID: identity(r).UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Membership{}, errNotFound
	}
	if err != nil {
		return store.Membership{}, fmt.Errorf("load membership: %w", err)
	}
	return m, nil
}
