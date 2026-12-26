package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"ledgerly/api/internal/audit"
	"ledgerly/api/internal/store"
)

var errLastOwner = newError(http.StatusConflict, "last_owner", "A household needs at least one owner.")

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q.ListMembers(r.Context(), household(r).ID)
	if err != nil {
		return err
	}
	out := make([]memberDTO, len(rows))
	for i, m := range rows {
		out[i] = memberDTO{m.ID, m.DisplayName, m.Email, m.Role, m.JoinedAt}
	}
	return s.respond(w, r, http.StatusOK, map[string]any{"members": out})
}

// changeMembership locks the household, checks the caller still has the needed
// role, loads the target and refuses to leave the household without an owner.
// newRole is empty when the membership is being removed.
func (s *Server) changeMembership(r *http.Request, targetID uuid.UUID, newRole string, apply func(ctx context.Context, q *store.Queries, target store.Membership) error) error {
	ctx, h := r.Context(), household(r)
	return s.inTx(ctx, func(q *store.Queries) error {
		caller, err := lockHousehold(ctx, q, r)
		if err != nil {
			return err
		}
		if caller.UserID != targetID && caller.Role != roleOwner {
			return errForbidden
		}
		target, err := q.GetMembership(ctx, store.GetMembershipParams{HouseholdID: h.ID, UserID: targetID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if target.Role == roleOwner && newRole != roleOwner {
			owners, err := q.CountOwners(ctx, h.ID)
			if err != nil {
				return err
			}
			if owners <= 1 {
				return errLastOwner
			}
			if err := q.RevokeInvitesByCreator(ctx, store.RevokeInvitesByCreatorParams{HouseholdID: h.ID, CreatedBy: targetID}); err != nil {
				return err
			}
		}
		return apply(ctx, q, target)
	})
}

func (s *Server) changeRole(w http.ResponseWriter, r *http.Request) error {
	targetID, err := pathID(r, "userID")
	if err != nil {
		return err
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var v validator
	v.check(in.Role == roleOwner || in.Role == roleMember, "role", "must be owner or member")
	if err := v.err(); err != nil {
		return err
	}
	h := household(r)
	err = s.changeMembership(r, targetID, in.Role, func(ctx context.Context, q *store.Queries, target store.Membership) error {
		if target.Role == in.Role {
			return nil
		}
		if err := q.SetMemberRole(ctx, store.SetMemberRoleParams{HouseholdID: h.ID, UserID: targetID, Role: in.Role}); err != nil {
			return err
		}
		return audit.Write(ctx, q, s.event(r, audit.RoleChanged, h.ID, targetID, target.Role+" -> "+in.Role))
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request, targetID uuid.UUID, action audit.Action) error {
	h := household(r)
	err := s.changeMembership(r, targetID, "", func(ctx context.Context, q *store.Queries, _ store.Membership) error {
		if err := q.RemoveMembership(ctx, store.RemoveMembershipParams{HouseholdID: h.ID, UserID: targetID}); err != nil {
			return err
		}
		return audit.Write(ctx, q, s.event(r, action, h.ID, targetID, ""))
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// SEC: member-removal
// Access ends immediately because membership is checked on every request.
func (s *Server) removeMember(w http.ResponseWriter, r *http.Request) error {
	targetID, err := pathID(r, "userID")
	if err != nil {
		return err
	}
	return s.remove(w, r, targetID, audit.MemberRemoved)
}

func (s *Server) leaveHousehold(w http.ResponseWriter, r *http.Request) error {
	return s.remove(w, r, identity(r).UserID, audit.MemberLeft)
}
