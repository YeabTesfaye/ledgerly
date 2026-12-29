package main

import (
	"context"
	"testing"

	"ledgerly/api/internal/store"
	"ledgerly/api/internal/testdb"
)

// The demo data is what people see first, so no account may land on an empty screen.
func TestDemoDataFillsEveryScreen(t *testing.T) {
	if testdb.URL() == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, drop, err := testdb.New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer drop()

	q := store.New(pool)
	if err := load(ctx, q, "not-a-real-hash"); err != nil {
		t.Fatal(err)
	}

	for _, email := range []string{"alex@example.com", "bea@example.com", "cam@example.com"} {
		user, err := q.GetUserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		households, err := q.ListHouseholdsForUser(ctx, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(households) < 2 {
			t.Errorf("%s is in %d households, want at least 2", email, len(households))
		}
		for _, h := range households {
			balances, err := q.HouseholdNetBalances(ctx, h.ID)
			if err != nil {
				t.Fatal(err)
			}
			var sum int64
			for _, b := range balances {
				sum += b.NetCents
			}
			if len(balances) == 0 || sum != 0 {
				t.Errorf("%s: %d balances adding up to %d, want some adding up to 0", h.Name, len(balances), sum)
			}
		}
	}
}
