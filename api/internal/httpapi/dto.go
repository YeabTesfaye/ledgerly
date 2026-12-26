package httpapi

import (
	"strconv"
	"time"

	"github.com/google/uuid"

	"ledgerly/api/internal/auth"
	"ledgerly/api/internal/store"
)

// The types here are the public shape of the API. Database rows are never
// encoded directly, so adding a column cannot leak it by accident.

func itoa(n int) string { return strconv.Itoa(n) }

type userDTO struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"displayName"`
	CreatedAt   time.Time `json:"createdAt"`
}

func toUser(u auth.User) userDTO {
	return userDTO{u.ID, u.Email, u.DisplayName, u.CreatedAt}
}

type tokensDTO struct {
	AccessToken  string `json:"accessToken"`
	ExpiresIn    int    `json:"expiresIn"`
	RefreshToken string `json:"refreshToken"`
}

func toTokens(t auth.Tokens) tokensDTO {
	return tokensDTO{t.AccessToken, int(t.ExpiresIn.Seconds()), t.RefreshToken}
}

type householdDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

func toHousehold(h store.GetHouseholdForMemberRow) householdDTO {
	return householdDTO{h.ID, h.Name, h.Currency, h.Role, h.CreatedAt}
}

type memberDTO struct {
	UserID      uuid.UUID `json:"userId"`
	DisplayName string    `json:"displayName"`
	Email       string    `json:"email"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joinedAt"`
}

type inviteDTO struct {
	ID        uuid.UUID `json:"id"`
	Email     *string   `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type shareDTO struct {
	UserID      uuid.UUID `json:"userId"`
	AmountCents int64     `json:"amountCents"`
}

type expenseDTO struct {
	ID          uuid.UUID  `json:"id"`
	Description string     `json:"description"`
	Note        string     `json:"note"`
	Category    string     `json:"category"`
	AmountCents int64      `json:"amountCents"`
	Currency    string     `json:"currency"`
	PaidBy      uuid.UUID  `json:"paidBy"`
	SplitType   string     `json:"splitType"`
	SpentOn     string     `json:"spentOn"`
	CreatedBy   uuid.UUID  `json:"createdBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Shares      []shareDTO `json:"shares"`
}

func toExpense(e store.Expense, shares []store.ExpenseShare) expenseDTO {
	d := expenseDTO{
		ID: e.ID, Description: e.Description, Note: e.Note, Category: e.Category,
		AmountCents: e.AmountCents, Currency: e.Currency, PaidBy: e.PaidBy,
		SplitType: e.SplitType, SpentOn: e.SpentOn.Format(time.DateOnly),
		CreatedBy: e.CreatedBy, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
		Shares: []shareDTO{},
	}
	for _, s := range shares {
		if s.ExpenseID == e.ID {
			d.Shares = append(d.Shares, shareDTO{s.UserID, s.ShareCents})
		}
	}
	return d
}

type balanceDTO struct {
	UserID      uuid.UUID `json:"userId"`
	DisplayName string    `json:"displayName"`
	NetCents    int64     `json:"netCents"`
	IsMember    bool      `json:"isMember"`
}

type transferDTO struct {
	FromUserID  uuid.UUID `json:"fromUserId"`
	ToUserID    uuid.UUID `json:"toUserId"`
	AmountCents int64     `json:"amountCents"`
}

type settlementDTO struct {
	ID          uuid.UUID `json:"id"`
	FromUserID  uuid.UUID `json:"fromUserId"`
	ToUserID    uuid.UUID `json:"toUserId"`
	AmountCents int64     `json:"amountCents"`
	Currency    string    `json:"currency"`
	CreatedBy   uuid.UUID `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
}

func toSettlement(s store.Settlement) settlementDTO {
	return settlementDTO{s.ID, s.FromUser, s.ToUser, s.AmountCents, s.Currency, s.CreatedBy, s.CreatedAt}
}
