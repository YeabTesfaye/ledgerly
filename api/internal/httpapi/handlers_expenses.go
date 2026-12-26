package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"ledgerly/api/internal/audit"
	"ledgerly/api/internal/ledger"
	"ledgerly/api/internal/store"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	splitEqual      = "equal"
	splitExact      = "exact"
)

type expenseRequest struct {
	Description string    `json:"description"`
	Note        string    `json:"note,omitempty"`
	Category    string    `json:"category"`
	AmountCents int64     `json:"amountCents"`
	Currency    string    `json:"currency"`
	PaidBy      uuid.UUID `json:"paidBy"`
	SpentOn     string    `json:"spentOn"`
	Split       struct {
		Type    string      `json:"type"`
		UserIDs []uuid.UUID `json:"userIds,omitempty"`
		Shares  []shareDTO  `json:"shares,omitempty"`
	} `json:"split"`
}

type validExpense struct {
	description, note, category, splitType string
	amount                                 int64
	paidBy                                 uuid.UUID
	spentOn                                time.Time
	shares                                 []ledger.Share
}

func (s *Server) parseExpense(w http.ResponseWriter, r *http.Request) (validExpense, error) {
	var in expenseRequest
	if err := decode(w, r, &in); err != nil {
		return validExpense{}, err
	}
	var v validator
	e := validExpense{
		description: v.text("description", in.Description, 1, 120, false),
		note:        v.text("note", strings.ReplaceAll(in.Note, "\r\n", "\n"), 0, 500, true),
		category:    in.Category,
		amount:      in.AmountCents,
		paidBy:      in.PaidBy,
		spentOn:     v.date("spentOn", in.SpentOn, s.now()),
		splitType:   in.Split.Type,
	}
	v.category("category", in.Category)
	// SEC: amount-range
	v.check(in.AmountCents > 0 && in.AmountCents <= ledger.MaxAmountCents, "amountCents", "must be a positive amount within range")
	v.check(in.Currency == household(r).Currency, "currency", "must match the household currency")
	v.check(in.PaidBy != uuid.Nil, "paidBy", "is required")

	var splitErr error
	switch in.Split.Type {
	case splitEqual:
		v.check(len(in.Split.Shares) == 0, "split", "an equal split takes userIds, not shares")
		e.shares, splitErr = ledger.SplitEqual(in.AmountCents, in.Split.UserIDs)
	case splitExact:
		v.check(len(in.Split.UserIDs) == 0, "split", "an exact split takes shares, not userIds")
		shares := make([]ledger.Share, len(in.Split.Shares))
		for i, sh := range in.Split.Shares {
			shares[i] = ledger.Share{UserID: sh.UserID, Cents: sh.AmountCents}
		}
		e.shares, splitErr = ledger.SplitExact(in.AmountCents, shares)
	default:
		v.check(false, "split", "type must be equal or exact")
	}
	if splitErr != nil {
		v.check(false, "split", splitErr.Error())
	}
	return e, v.err()
}

// SEC: authz-participants
// Everyone on an expense must be a current member, so nobody can attach a debt
// to a stranger. When editing, people already on it may stay even if they left.
func checkParticipants(ctx context.Context, q *store.Queries, householdID uuid.UUID, e validExpense, already []uuid.UUID) error {
	members, err := q.ListMembers(ctx, householdID)
	if err != nil {
		return err
	}
	allowed := slices.Clone(already)
	for _, m := range members {
		allowed = append(allowed, m.ID)
	}
	var v validator
	v.check(slices.Contains(allowed, e.paidBy), "paidBy", "must be a member of this household")
	for _, sh := range e.shares {
		v.check(slices.Contains(allowed, sh.UserID), "split", "everyone must be a member of this household")
	}
	return v.err()
}

func addShares(ctx context.Context, q *store.Queries, expenseID uuid.UUID, shares []ledger.Share) ([]store.ExpenseShare, error) {
	out := make([]store.ExpenseShare, len(shares))
	for i, sh := range shares {
		if err := q.AddExpenseShare(ctx, store.AddExpenseShareParams{ExpenseID: expenseID, UserID: sh.UserID, ShareCents: sh.Cents}); err != nil {
			return nil, err
		}
		out[i] = store.ExpenseShare{ExpenseID: expenseID, UserID: sh.UserID, ShareCents: sh.Cents}
	}
	return out, nil
}

func (s *Server) createExpense(w http.ResponseWriter, r *http.Request) error {
	in, err := s.parseExpense(w, r)
	if err != nil {
		return err
	}
	ctx, h := r.Context(), household(r)
	id, err := newID()
	if err != nil {
		return err
	}
	var out expenseDTO
	err = s.inTx(ctx, func(q *store.Queries) error {
		if _, err := lockHousehold(ctx, q, r); err != nil {
			return err
		}
		if err := checkParticipants(ctx, q, h.ID, in, nil); err != nil {
			return err
		}
		e, err := q.CreateExpense(ctx, store.CreateExpenseParams{
			ID: id, HouseholdID: h.ID, Description: in.description, Note: in.note, Category: in.category,
			AmountCents: in.amount, Currency: h.Currency, PaidBy: in.paidBy, SplitType: in.splitType,
			SpentOn: in.spentOn, CreatedBy: identity(r).UserID,
		})
		if err != nil {
			return err
		}
		shares, err := addShares(ctx, q, id, in.shares)
		out = toExpense(e, shares)
		return err
	})
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusCreated, out)
}

func (s *Server) getExpense(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "expenseID")
	if err != nil {
		return err
	}
	ctx := r.Context()
	e, err := s.q.GetExpense(ctx, store.GetExpenseParams{ID: id, HouseholdID: household(r).ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	shares, err := s.q.ListSharesForExpenses(ctx, []uuid.UUID{id})
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusOK, toExpense(e, shares))
}

// SEC: authz-expense-owner
// Only the person who created an expense, or a household owner, may change it.
func lockOwnExpense(ctx context.Context, q *store.Queries, r *http.Request, id uuid.UUID) (store.Expense, error) {
	caller, err := lockHousehold(ctx, q, r)
	if err != nil {
		return store.Expense{}, err
	}
	e, err := q.GetExpenseForUpdate(ctx, store.GetExpenseForUpdateParams{ID: id, HouseholdID: household(r).ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Expense{}, errNotFound
	}
	if err != nil {
		return store.Expense{}, err
	}
	if e.CreatedBy != caller.UserID && caller.Role != roleOwner {
		return store.Expense{}, errForbidden
	}
	return e, nil
}

func (s *Server) updateExpense(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "expenseID")
	if err != nil {
		return err
	}
	in, err := s.parseExpense(w, r)
	if err != nil {
		return err
	}
	ctx, h := r.Context(), household(r)
	var out expenseDTO
	err = s.inTx(ctx, func(q *store.Queries) error {
		existing, err := lockOwnExpense(ctx, q, r, id)
		if err != nil {
			return err
		}
		old, err := q.ListSharesForExpenses(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		already := []uuid.UUID{existing.PaidBy}
		for _, sh := range old {
			already = append(already, sh.UserID)
		}
		if err := checkParticipants(ctx, q, h.ID, in, already); err != nil {
			return err
		}
		e, err := q.UpdateExpense(ctx, store.UpdateExpenseParams{
			ID: id, HouseholdID: h.ID, Description: in.description, Note: in.note, Category: in.category,
			AmountCents: in.amount, PaidBy: in.paidBy, SplitType: in.splitType, SpentOn: in.spentOn,
		})
		if err != nil {
			return err
		}
		if err := q.DeleteExpenseShares(ctx, id); err != nil {
			return err
		}
		shares, err := addShares(ctx, q, id, in.shares)
		if err != nil {
			return err
		}
		out = toExpense(e, shares)
		detail := strconv.FormatInt(existing.AmountCents, 10) + " -> " + strconv.FormatInt(e.AmountCents, 10)
		return audit.Write(ctx, q, s.event(r, audit.ExpenseUpdated, h.ID, id, detail))
	})
	if err != nil {
		return err
	}
	return s.respond(w, r, http.StatusOK, out)
}

func (s *Server) deleteExpense(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "expenseID")
	if err != nil {
		return err
	}
	ctx, h := r.Context(), household(r)
	err = s.inTx(ctx, func(q *store.Queries) error {
		e, err := lockOwnExpense(ctx, q, r, id)
		if err != nil {
			return err
		}
		if err := q.DeleteExpense(ctx, store.DeleteExpenseParams{ID: id, HouseholdID: h.ID}); err != nil {
			return err
		}
		return audit.Write(ctx, q, s.event(r, audit.ExpenseDeleted, h.ID, id, strconv.FormatInt(e.AmountCents, 10)))
	})
	if err != nil {
		return err
	}
	return noContent(w)
}

// The cursor marks the last row of a page. It is only a position: the query
// still filters by household, so editing it reveals nothing.
func encodeCursor(e store.Expense) string {
	return base64.RawURLEncoding.EncodeToString([]byte(e.SpentOn.Format(time.DateOnly) + "|" + e.ID.String()))
}

func decodeCursor(s string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	date, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, uuid.Nil, errors.New("bad cursor")
	}
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	u, err := uuid.Parse(id)
	return d, u, err
}

func listParams(r *http.Request, now time.Time) (store.ListExpensesParams, error) {
	query := r.URL.Query()
	p := store.ListExpensesParams{HouseholdID: household(r).ID, PageSize: defaultPageSize}
	var v validator
	for key := range query {
		v.check(slices.Contains([]string{"limit", "cursor", "paidBy", "category", "from", "to", "q"}, key), key, "is not a known parameter")
	}
	if s := query.Get("limit"); s != "" {
		n, err := strconv.ParseInt(s, 10, 32)
		v.check(err == nil && n >= 1 && n <= maxPageSize, "limit", "must be between 1 and 100")
		p.PageSize = int32(n)
	}
	if s := query.Get("cursor"); s != "" {
		d, id, err := decodeCursor(s)
		v.check(err == nil, "cursor", "is not valid")
		p.CursorDate, p.CursorID = &d, &id
	}
	if s := query.Get("paidBy"); s != "" {
		id, err := uuid.Parse(s)
		v.check(err == nil, "paidBy", "must be a user ID")
		p.PaidBy = &id
	}
	if s := query.Get("category"); s != "" {
		v.category("category", s)
		p.Category = &s
	}
	if s := query.Get("from"); s != "" {
		d := v.date("from", s, now)
		p.FromDate = &d
	}
	if s := query.Get("to"); s != "" {
		d := v.date("to", s, now)
		p.ToDate = &d
	}
	if s := query.Get("q"); s != "" {
		s = v.text("q", s, 0, 100, false)
		p.Search = &s
	}
	return p, v.err()
}

func (s *Server) listExpenses(w http.ResponseWriter, r *http.Request) error {
	p, err := listParams(r, s.now())
	if err != nil {
		return err
	}
	size := int(p.PageSize)
	p.PageSize++ // one extra row tells us whether there is a next page
	ctx := r.Context()
	rows, err := s.q.ListExpenses(ctx, p)
	if err != nil {
		return err
	}
	var next *string
	if len(rows) > size {
		rows = rows[:size]
		c := encodeCursor(rows[size-1])
		next = &c
	}
	ids := make([]uuid.UUID, len(rows))
	for i, e := range rows {
		ids[i] = e.ID
	}
	// One query for all shares, not one per expense.
	shares, err := s.q.ListSharesForExpenses(ctx, ids)
	if err != nil {
		return err
	}
	out := make([]expenseDTO, len(rows))
	for i, e := range rows {
		out[i] = toExpense(e, shares)
	}
	return s.respond(w, r, http.StatusOK, map[string]any{"expenses": out, "nextCursor": next})
}
