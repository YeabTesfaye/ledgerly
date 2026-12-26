package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"ledgerly/api/internal/audit"
	"ledgerly/api/internal/auth"
	"ledgerly/api/internal/store"
)

// SEC: invite-expiry
const inviteTTL = 48 * time.Hour

const maxPendingInvites = 20

type createdInviteDTO struct {
	Invite    inviteDTO `json:"invite"`
	Code      string    `json:"code"`
	EmailSent bool      `json:"emailSent"`
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email string `json:"email,omitempty"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var v validator
	var email *string
	if in.Email != "" {
		e := v.email("email", in.Email)
		email = &e
	}
	if err := v.err(); err != nil {
		return err
	}
	ctx, h := r.Context(), household(r)
	pending, err := s.q.ListPendingInvites(ctx, h.ID)
	if err != nil {
		return err
	}
	if len(pending) >= maxPendingInvites {
		return newError(http.StatusConflict, "limit_reached", "Revoke an unused invite first.")
	}
	code, err := auth.NewInviteCode()
	if err != nil {
		return err
	}
	normalized, _ := auth.NormalizeInviteCode(code)
	id, err := newID()
	if err != nil {
		return err
	}
	var invite store.Invite
	err = s.inTx(ctx, func(q *store.Queries) error {
		// SEC: invite-hashed: the code itself is never stored.
		invite, err = q.CreateInvite(ctx, store.CreateInviteParams{
			ID: id, HouseholdID: h.ID, CodeHash: auth.HashSecret(normalized), Email: email,
			CreatedBy: identity(r).UserID, ExpiresAt: s.now().Add(inviteTTL),
		})
		if err != nil {
			return err
		}
		return audit.Write(ctx, q, s.event(r, audit.InviteCreated, h.ID, id, ""))
	})
	if err != nil {
		return err
	}

	// The invite exists even if email fails; the owner can share the code.
	sent := false
	if email != nil && s.mailer.Enabled() {
		inviter, err := s.q.GetUserByID(ctx, identity(r).UserID)
		if err != nil {
			return err
		}
		if err := s.mailer.SendInvite(ctx, *email, h.Name, inviter.DisplayName, code); err != nil {
			s.log.WarnContext(ctx, "send invite email", "requestId", requestIDFrom(ctx), "error", err)
		} else {
			sent = true
		}
	}
	return s.respond(w, r, http.StatusCreated, createdInviteDTO{
		Invite: inviteDTO{invite.ID, invite.Email, invite.CreatedAt, invite.ExpiresAt},
		Code:   code, EmailSent: sent,
	})
}

func (s *Server) listInvites(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q.ListPendingInvites(r.Context(), household(r).ID)
	if err != nil {
		return err
	}
	out := make([]inviteDTO, len(rows))
	for i, v := range rows {
		out[i] = inviteDTO{v.ID, v.Email, v.CreatedAt, v.ExpiresAt}
	}
	return s.respond(w, r, http.StatusOK, map[string]any{"invites": out})
}

func (s *Server) revokeInvite(w http.ResponseWriter, r *http.Request) error {
	inviteID, err := pathID(r, "inviteID")
	if err != nil {
		return err
	}
	ctx, h := r.Context(), household(r)
	err = s.inTx(ctx, func(q *store.Queries) error {
		n, err := q.RevokeInvite(ctx, store.RevokeInviteParams{ID: inviteID, HouseholdID: h.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotFound
		}
		return audit.Write(ctx, q, s.event(r, audit.InviteRevoked, h.ID, inviteID, ""))
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// One answer for unknown, used, expired and revoked codes.
var errInvalidInvite = newError(http.StatusNotFound, "invalid_invite", "That code is not valid. Ask for a new one.")

func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Code string `json:"code"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	code, ok := auth.NormalizeInviteCode(in.Code)
	if !ok {
		return errInvalidInvite
	}
	ctx, userID := r.Context(), identity(r).UserID
	var row store.GetHouseholdForMemberRow
	err := s.inTx(ctx, func(q *store.Queries) error {
		claimed, err := q.ClaimInvite(ctx, store.ClaimInviteParams{UserID: &userID, CodeHash: auth.HashSecret(code)})
		if errors.Is(err, pgx.ErrNoRows) {
			return errInvalidInvite
		}
		if err != nil {
			return err
		}
		if _, err := q.LockHousehold(ctx, claimed.HouseholdID); err != nil {
			return err
		}
		_, err = q.GetMembership(ctx, store.GetMembershipParams{HouseholdID: claimed.HouseholdID, UserID: userID})
		if err == nil {
			// Rolls back the claim, so the code stays usable by someone else.
			return newError(http.StatusConflict, "already_member", "You are already in that household.")
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := q.AddMembership(ctx, store.AddMembershipParams{HouseholdID: claimed.HouseholdID, UserID: userID, Role: roleMember}); err != nil {
			return err
		}
		if err := audit.Write(ctx, q, s.event(r, audit.InviteAccepted, claimed.HouseholdID, claimed.ID, "")); err != nil {
			return err
		}
		row, err = q.GetHouseholdForMember(ctx, store.GetHouseholdForMemberParams{HouseholdID: claimed.HouseholdID, UserID: userID})
		return err
	})
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusOK, toHousehold(row))
}
