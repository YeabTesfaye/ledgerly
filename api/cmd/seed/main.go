// Command seed loads fake demo data for local development.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"ledgerly/api/internal/auth"
	"ledgerly/api/internal/config"
	"ledgerly/api/internal/database"
	"ledgerly/api/internal/ledger"
	"ledgerly/api/internal/store"
)

// Public on purpose: it only unlocks fake accounts on a development database.
const demoPassword = "ledgerly-demo-only"

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

type expense struct {
	description, category, note string
	cents                       int64
	paidBy                      uuid.UUID
	daysAgo                     int
	split                       []uuid.UUID
}

type payment struct {
	from, to uuid.UUID
	cents    int64
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.Env != "development" {
		return errors.New("refusing to load demo data outside development")
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool); err != nil {
		return err
	}

	q := store.New(pool)
	if _, err := q.GetUserByEmail(ctx, "alex@example.com"); err == nil {
		fmt.Println("Demo data is already there.")
		return nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	hash, err := auth.NewHasher().Hash(ctx, demoPassword)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return load(ctx, q.WithTx(tx), hash)
	})
	if err != nil {
		return err
	}
	fmt.Printf("Seeded. Sign in as alex@example.com, bea@example.com or cam@example.com\nPassword: %s\n", demoPassword)
	return nil
}

func load(ctx context.Context, q *store.Queries, hash string) error {
	user := func(email, name string) (uuid.UUID, error) {
		id := uuid.Must(uuid.NewV7())
		_, err := q.CreateUser(ctx, store.CreateUserParams{ID: id, Email: email, DisplayName: name, PasswordHash: hash})
		return id, err
	}
	alex, err := user("alex@example.com", "Alex Rivers")
	if err != nil {
		return err
	}
	bea, err := user("bea@example.com", "Bea Marlow")
	if err != nil {
		return err
	}
	cam, err := user("cam@example.com", "Cam Ellery")
	if err != nil {
		return err
	}

	flat := []uuid.UUID{alex, bea, cam}
	err = household(ctx, q, "Maple Street Flat", "EUR", flat, []expense{
		{"Monthly rent", "rent", "Paid by bank transfer on the first", 186000, alex, 25, flat},
		{"Electricity bill", "utilities", "", 7430, bea, 18, flat},
		{"Weekly groceries", "groceries", "", 6215, cam, 12, flat},
		{"Internet", "utilities", "", 3999, alex, 10, flat},
		{"Cleaning supplies", "household", "", 1785, bea, 8, flat},
		{"Pizza night", "dining", "", 4250, cam, 5, []uuid.UUID{alex, cam}},
		{"Train tickets", "transport", "Return tickets to the coast", 2680, alex, 3, []uuid.UUID{alex, bea}},
		{"Weekly groceries", "groceries", "Includes coffee for the month", 5832, bea, 1, flat},
	}, []payment{{from: cam, to: alex, cents: 40000}})
	if err != nil {
		return err
	}
	trip := []uuid.UUID{alex, cam}
	err = household(ctx, q, "Coast Road Trip", "EUR", trip, []expense{
		{"Fuel", "transport", "", 9120, alex, 16, trip},
		{"Guest house", "rent", "Two nights", 16400, cam, 15, trip},
		{"Seafood dinner", "dining", "", 5860, alex, 15, trip},
	}, nil)
	if err != nil {
		return err
	}
	garden := []uuid.UUID{bea, alex}
	err = household(ctx, q, "Garden Plot", "GBP", garden, []expense{
		{"Seeds and soil", "household", "", 3450, bea, 30, garden},
		{"Watering hose", "household", "", 2199, alex, 11, garden},
	}, nil)
	if err != nil {
		return err
	}
	// Alex is not in this one, which makes household isolation easy to try.
	cabin := []uuid.UUID{bea, cam}
	return household(ctx, q, "Lakeside Cabin", "USD", cabin, []expense{
		{"Firewood", "household", "", 4500, bea, 20, cabin},
		{"Boat fuel", "transport", "", 6380, cam, 9, cabin},
		{"Board games", "entertainment", "", 3299, bea, 2, cabin},
	}, nil)
}

// household creates a household whose first member is the owner.
func household(ctx context.Context, q *store.Queries, name, currency string, members []uuid.UUID, expenses []expense, payments []payment) error {
	id := uuid.Must(uuid.NewV7())
	if _, err := q.CreateHousehold(ctx, store.CreateHouseholdParams{ID: id, Name: name, Currency: currency}); err != nil {
		return err
	}
	for i, m := range members {
		role := "member"
		if i == 0 {
			role = "owner"
		}
		if err := q.AddMembership(ctx, store.AddMembershipParams{HouseholdID: id, UserID: m, Role: role}); err != nil {
			return err
		}
	}
	for _, e := range expenses {
		expenseID := uuid.Must(uuid.NewV7())
		_, err := q.CreateExpense(ctx, store.CreateExpenseParams{
			ID: expenseID, HouseholdID: id, Description: e.description, Category: e.category, Note: e.note,
			AmountCents: e.cents, Currency: currency, PaidBy: e.paidBy, SplitType: "equal",
			SpentOn: time.Now().AddDate(0, 0, -e.daysAgo), CreatedBy: e.paidBy,
		})
		if err != nil {
			return err
		}
		shares, err := ledger.SplitEqual(e.cents, e.split)
		if err != nil {
			return err
		}
		for _, s := range shares {
			if err := q.AddExpenseShare(ctx, store.AddExpenseShareParams{ExpenseID: expenseID, UserID: s.UserID, ShareCents: s.Cents}); err != nil {
				return err
			}
		}
	}
	for _, p := range payments {
		_, err := q.CreateSettlement(ctx, store.CreateSettlementParams{
			ID: uuid.Must(uuid.NewV7()), HouseholdID: id, FromUser: p.from, ToUser: p.to,
			AmountCents: p.cents, Currency: currency, CreatedBy: p.from,
		})
		if err != nil {
			return err
		}
	}
	return nil
}
