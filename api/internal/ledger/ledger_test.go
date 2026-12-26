package ledger

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func ids(n int) []uuid.UUID {
	out := make([]uuid.UUID, n)
	for i := range out {
		out[i] = uuid.UUID{15: byte(i + 1)}
	}
	return out
}

func cents(shares []Share) []int64 {
	out := make([]int64, len(shares))
	for i, s := range shares {
		out[i] = s.Cents
	}
	return out
}

func TestSplitEqualRounding(t *testing.T) {
	cases := []struct {
		amount int64
		people int
		want   []int64
	}{
		{900, 3, []int64{300, 300, 300}},
		{1000, 3, []int64{334, 333, 333}},
		{1001, 3, []int64{334, 334, 333}},
		{1, 3, []int64{1, 0, 0}},
		{100, 7, []int64{15, 15, 14, 14, 14, 14, 14}},
	}
	for _, c := range cases {
		got, err := SplitEqual(c.amount, ids(c.people))
		if err != nil || !slices.Equal(cents(got), c.want) {
			t.Errorf("%d/%d: got %v %v", c.amount, c.people, cents(got), err)
		}
	}
}

func TestSplitEqualIgnoresRequestOrder(t *testing.T) {
	users := ids(3)
	a, _ := SplitEqual(1000, users)
	slices.Reverse(users)
	b, _ := SplitEqual(1000, users)
	if !slices.Equal(a, b) {
		t.Fatalf("%v != %v", a, b)
	}
}

func TestSplitAlwaysSumsToAmount(t *testing.T) {
	for range 2000 {
		amount := rand.Int64N(MaxAmountCents) + 1
		shares, err := SplitEqual(amount, ids(rand.IntN(MaxParticipants)+1))
		if err != nil {
			t.Fatal(err)
		}
		var sum, lo, hi int64 = 0, math.MaxInt64, 0
		for _, s := range shares {
			sum += s.Cents
			lo, hi = min(lo, s.Cents), max(hi, s.Cents)
		}
		if sum != amount || hi-lo > 1 {
			t.Fatalf("amount %d: sum %d spread %d", amount, sum, hi-lo)
		}
	}
}

func TestSplitErrors(t *testing.T) {
	u := ids(2)
	check := func(name string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s: got %v want %v", name, err, want)
		}
	}
	_, err := SplitEqual(0, u)
	check("zero", err, ErrAmount)
	_, err = SplitEqual(-5, u)
	check("negative", err, ErrAmount)
	_, err = SplitEqual(MaxAmountCents+1, u)
	check("too big", err, ErrAmount)
	_, err = SplitEqual(10, nil)
	check("nobody", err, ErrParticipants)
	_, err = SplitEqual(10, []uuid.UUID{u[0], u[0]})
	check("duplicate", err, ErrDuplicateUser)
	_, err = SplitExact(10, []Share{{u[0], 5}, {u[1], 4}})
	check("short", err, ErrShareSumsWrong)
	_, err = SplitExact(10, []Share{{u[0], 15}, {u[1], -5}})
	check("negative share", err, ErrShareAmount)
	_, err = SplitExact(10, []Share{{u[0], math.MaxInt64}, {u[1], math.MaxInt64}})
	check("overflow", err, ErrShareAmount)
	_, err = SplitExact(10, []Share{{u[0], 5}, {u[0], 5}})
	check("duplicate exact", err, ErrDuplicateUser)
	if _, err := SplitExact(10, []Share{{u[0], 10}, {u[1], 0}}); err != nil {
		t.Errorf("valid exact split: %v", err)
	}
}

func TestSimplify(t *testing.T) {
	u := ids(4)
	got := Simplify([]Balance{{u[0], 500}, {u[1], -300}, {u[2], -200}, {u[3], 0}})
	want := []Transfer{{u[1], u[0], 300}, {u[2], u[0], 200}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	if len(Simplify(nil)) != 0 {
		t.Fatal("nothing owed, nothing to pay")
	}
}

func TestSimplifyClearsEveryBalance(t *testing.T) {
	for range 500 {
		users := ids(rand.IntN(10) + 2)
		balances := make([]Balance, len(users))
		var sum int64
		for i := range users[1:] {
			c := rand.Int64N(2001) - 1000
			balances[i+1] = Balance{users[i+1], c}
			sum += c
		}
		balances[0] = Balance{users[0], -sum}
		transfers := Simplify(balances)
		if len(transfers) > len(users)-1 {
			t.Fatalf("too many transfers: %d", len(transfers))
		}
		net := map[uuid.UUID]int64{}
		for _, b := range balances {
			net[b.UserID] = b.Cents
		}
		for _, tr := range transfers {
			net[tr.From] += tr.Cents
			net[tr.To] -= tr.Cents
		}
		for id, c := range net {
			if c != 0 {
				t.Fatalf("%v left with %d", id, c)
			}
		}
	}
}
