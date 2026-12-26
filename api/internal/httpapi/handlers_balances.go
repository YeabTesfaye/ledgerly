package httpapi

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"ledgerly/api/internal/audit"
	"ledgerly/api/internal/ledger"
	"ledgerly/api/internal/store"
)

func (s *Server) balances(ctx context.Context, q *store.Queries, householdID uuid.UUID) ([]balanceDTO, error) {
	nets, err := q.HouseholdNetBalances(ctx, householdID)
	if err != nil {
		return nil, err
	}
	members, err := q.ListMembers(ctx, householdID)
	if err != nil {
		return nil, err
	}
	out := []balanceDTO{}
	index := map[uuid.UUID]int{}
	for _, m := range members {
		index[m.ID] = len(out)
		out = append(out, balanceDTO{UserID: m.ID, DisplayName: m.DisplayName, IsMember: true})
	}
	for _, n := range nets {
		if i, ok := index[n.UserID]; ok {
			out[i].NetCents = n.NetCents
			continue
		}
		// Former members stay listed: history and debts do not vanish.
		out = append(out, balanceDTO{UserID: n.UserID, DisplayName: n.DisplayName, NetCents: n.NetCents})
	}
	return out, nil
}

func (s *Server) getBalances(w http.ResponseWriter, r *http.Request) error {
	h := household(r)
	list, err := s.balances(r.Context(), s.q, h.ID)
	if err != nil {
		return err
	}
	nets := make([]ledger.Balance, len(list))
	for i, b := range list {
		nets[i] = ledger.Balance{UserID: b.UserID, Cents: b.NetCents}
	}
	transfers := []transferDTO{}
	for _, t := range ledger.Simplify(nets) {
		transfers = append(transfers, transferDTO{t.From, t.To, t.Cents})
	}
	return s.respond(w, r, http.StatusOK, map[string]any{"currency": h.Currency, "balances": list, "transfers": transfers})
}

func (s *Server) listSettlements(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q.ListSettlements(r.Context(), household(r).ID)
	if err != nil {
		return err
	}
	out := make([]settlementDTO, len(rows))
	for i, row := range rows {
		out[i] = toSettlement(row)
	}
	return s.respond(w, r, http.StatusOK, map[string]any{"settlements": out})
}

// SEC: settlement-bounds
// A settlement is recorded by one side only, so it is limited to what is owed:
// the payer must be in debt, the receiver must be owed, and the amount cannot
// exceed either. Otherwise "I paid you 1,000,000" would create a debt.
func (s *Server) createSettlement(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		FromUserID  uuid.UUID `json:"fromUserId"`
		ToUserID    uuid.UUID `json:"toUserId"`
		AmountCents int64     `json:"amountCents"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var v validator
	v.check(in.FromUserID != uuid.Nil, "fromUserId", "is required")
	v.check(in.ToUserID != uuid.Nil, "toUserId", "is required")
	v.check(in.FromUserID != in.ToUserID, "toUserId", "must be a different person")
	v.check(in.AmountCents > 0 && in.AmountCents <= ledger.MaxAmountCents, "amountCents", "must be a positive amount within range")
	if err := v.err(); err != nil {
		return err
	}
	ctx, h := r.Context(), household(r)
	id, err := newID()
	if err != nil {
		return err
	}
	var out store.Settlement
	err = s.inTx(ctx, func(q *store.Queries) error {
		caller, err := lockHousehold(ctx, q, r)
		if err != nil {
			return err
		}
		if caller.Role != roleOwner && caller.UserID != in.FromUserID && caller.UserID != in.ToUserID {
			return errForbidden
		}
		list, err := s.balances(ctx, q, h.ID)
		if err != nil {
			return err
		}
		net := map[uuid.UUID]int64{}
		for _, b := range list {
			net[b.UserID] = b.NetCents
		}
		if in.AmountCents > min(-net[in.FromUserID], net[in.ToUserID]) {
			return newError(http.StatusConflict, "exceeds_balance", "That is more than is owed between these two people.")
		}
		out, err = q.CreateSettlement(ctx, store.CreateSettlementParams{
			ID: id, HouseholdID: h.ID, FromUser: in.FromUserID, ToUser: in.ToUserID,
			AmountCents: in.AmountCents, Currency: h.Currency, CreatedBy: caller.UserID,
		})
		if err != nil {
			return err
		}
		return audit.Write(ctx, q, s.event(r, audit.Settled, h.ID, id, ""))
	})
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusCreated, toSettlement(out))
}
