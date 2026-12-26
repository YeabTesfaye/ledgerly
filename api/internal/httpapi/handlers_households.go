package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"ledgerly/api/internal/audit"
	"ledgerly/api/internal/store"
)

// maxHouseholds stops one account from filling the database.
const maxHouseholds = 20

func (s *Server) event(r *http.Request, action audit.Action, householdID, targetID uuid.UUID, detail string) audit.Event {
	return audit.Event{Action: action, ActorID: identity(r).UserID, HouseholdID: householdID, TargetID: targetID, IP: clientIP(r), Detail: detail}
}

func (s *Server) createHousehold(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name     string `json:"name"`
		Currency string `json:"currency"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var v validator
	name := v.text("name", in.Name, 1, 60, false)
	v.currency("currency", in.Currency)
	if err := v.err(); err != nil {
		return err
	}
	ctx, userID := r.Context(), identity(r).UserID
	existing, err := s.q.ListHouseholdsForUser(ctx, userID)
	if err != nil {
		return err
	}
	if len(existing) >= maxHouseholds {
		return newError(http.StatusConflict, "limit_reached", "You have reached the household limit.")
	}
	id, err := newID()
	if err != nil {
		return err
	}
	var h store.Household
	err = s.inTx(ctx, func(q *store.Queries) error {
		if h, err = q.CreateHousehold(ctx, store.CreateHouseholdParams{ID: id, Name: name, Currency: in.Currency}); err != nil {
			return err
		}
		if err := q.AddMembership(ctx, store.AddMembershipParams{HouseholdID: id, UserID: userID, Role: roleOwner}); err != nil {
			return err
		}
		return audit.Write(ctx, q, s.event(r, audit.HouseholdCreated, id, id, ""))
	})
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusCreated, householdDTO{h.ID, h.Name, h.Currency, roleOwner, h.CreatedAt})
}

func (s *Server) listHouseholds(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q.ListHouseholdsForUser(r.Context(), identity(r).UserID)
	if err != nil {
		return err
	}
	out := make([]householdDTO, len(rows))
	for i, h := range rows {
		out[i] = householdDTO{h.ID, h.Name, h.Currency, h.Role, h.CreatedAt}
	}
	return s.respond(w, r, http.StatusOK, map[string]any{"households": out})
}

func (s *Server) getHousehold(w http.ResponseWriter, r *http.Request) error {
	return s.respond(w, r, http.StatusOK, toHousehold(household(r)))
}

func (s *Server) renameHousehold(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var v validator
	name := v.text("name", in.Name, 1, 60, false)
	if err := v.err(); err != nil {
		return err
	}
	ctx, h := r.Context(), household(r)
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := q.RenameHousehold(ctx, store.RenameHouseholdParams{ID: h.ID, Name: name}); err != nil {
			return err
		}
		return audit.Write(ctx, q, s.event(r, audit.HouseholdRenamed, h.ID, h.ID, ""))
	})
	if err != nil {
		return err
	}
	h.Name = name
	return s.respond(w, r, http.StatusOK, toHousehold(h))
}

func (s *Server) deleteHousehold(w http.ResponseWriter, r *http.Request) error {
	ctx, h := r.Context(), household(r)
	err := s.inTx(ctx, func(q *store.Queries) error {
		if err := q.DeleteHousehold(ctx, h.ID); err != nil {
			return err
		}
		return audit.Write(ctx, q, s.event(r, audit.HouseholdDeleted, h.ID, h.ID, ""))
	})
	if err != nil {
		return err
	}
	return noContent(w)
}
