// Package ledger does the money maths. All amounts are integer cents: floating
// point cannot represent 0.10 exactly and would slowly lose money.
package ledger

import (
	"bytes"
	"errors"
	"slices"

	"github.com/google/uuid"
)

// MaxAmountCents is the largest single amount accepted (10 million units).
const MaxAmountCents = 1_000_000_000

// MaxParticipants limits how many people one expense can be split between.
const MaxParticipants = 50

// Errors returned by the split functions.
var (
	ErrAmount         = errors.New("amount must be between 1 and 1000000000 cents")
	ErrParticipants   = errors.New("an expense needs between 1 and 50 participants")
	ErrDuplicateUser  = errors.New("a participant appears more than once")
	ErrShareAmount    = errors.New("each share must be between 0 and the total")
	ErrShareSumsWrong = errors.New("shares must add up to the total amount")
)

// Share is one person's part of an expense.
type Share struct {
	UserID uuid.UUID
	Cents  int64
}

// Balance is a user's position: positive is owed money, negative owes money.
type Balance struct {
	UserID uuid.UUID
	Cents  int64
}

// Transfer is a suggested payment.
type Transfer struct {
	From  uuid.UUID
	To    uuid.UUID
	Cents int64
}

func compareIDs(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }

// SplitEqual divides amount between users. When it does not divide exactly, the
// leftover cents go one each to the first users in ID order, so the shares
// always add up to the amount and the result does not depend on request order.
func SplitEqual(amount int64, users []uuid.UUID) ([]Share, error) {
	if err := checkAmount(amount); err != nil {
		return nil, err
	}
	if len(users) == 0 || len(users) > MaxParticipants {
		return nil, ErrParticipants
	}
	sorted := slices.Clone(users)
	slices.SortFunc(sorted, compareIDs)
	if len(slices.Compact(slices.Clone(sorted))) != len(sorted) {
		return nil, ErrDuplicateUser
	}

	n := int64(len(sorted))
	base, remainder := amount/n, amount%n
	shares := make([]Share, len(sorted))
	for i, u := range sorted {
		shares[i] = Share{UserID: u, Cents: base}
		if int64(i) < remainder {
			shares[i].Cents++
		}
	}
	return shares, nil
}

// SplitExact checks caller-provided shares against the total.
func SplitExact(amount int64, shares []Share) ([]Share, error) {
	if err := checkAmount(amount); err != nil {
		return nil, err
	}
	if len(shares) == 0 || len(shares) > MaxParticipants {
		return nil, ErrParticipants
	}
	sorted := slices.Clone(shares)
	slices.SortFunc(sorted, func(a, b Share) int { return compareIDs(a.UserID, b.UserID) })
	var sum int64
	for i, s := range sorted {
		if i > 0 && sorted[i-1].UserID == s.UserID {
			return nil, ErrDuplicateUser
		}
		// Bounding each share also means the sum cannot overflow int64.
		if s.Cents < 0 || s.Cents > amount {
			return nil, ErrShareAmount
		}
		sum += s.Cents
	}
	if sum != amount {
		return nil, ErrShareSumsWrong
	}
	return sorted, nil
}

func checkAmount(amount int64) error {
	if amount < 1 || amount > MaxAmountCents {
		return ErrAmount
	}
	return nil
}

// Simplify turns net balances into a short list of payments by repeatedly
// matching the largest debtor with the largest creditor. It produces at most
// n-1 transfers. The balances must sum to zero.
func Simplify(balances []Balance) []Transfer {
	var debtors, creditors []Balance
	for _, b := range balances {
		switch {
		case b.Cents < 0:
			debtors = append(debtors, Balance{b.UserID, -b.Cents})
		case b.Cents > 0:
			creditors = append(creditors, b)
		}
	}
	largestFirst := func(a, b Balance) int {
		if a.Cents != b.Cents {
			if a.Cents > b.Cents {
				return -1
			}
			return 1
		}
		return compareIDs(a.UserID, b.UserID)
	}

	transfers := []Transfer{}
	for len(debtors) > 0 && len(creditors) > 0 {
		slices.SortFunc(debtors, largestFirst)
		slices.SortFunc(creditors, largestFirst)
		pay := min(debtors[0].Cents, creditors[0].Cents)
		transfers = append(transfers, Transfer{From: debtors[0].UserID, To: creditors[0].UserID, Cents: pay})
		debtors[0].Cents -= pay
		creditors[0].Cents -= pay
		if debtors[0].Cents == 0 {
			debtors = debtors[1:]
		}
		if creditors[0].Cents == 0 {
			creditors = creditors[1:]
		}
	}
	return transfers
}
