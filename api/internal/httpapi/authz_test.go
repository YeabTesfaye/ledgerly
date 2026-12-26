package httpapi_test

// The authorization suite. Alice's household is A, Bob's household is B.

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"ledgerly/api/internal/httpapi"
)

type world struct {
	a                      *app
	alice, bob, mia        account // mia is a plain member of B
	homeA, homeB           string
	expenseB, inviteB      string
	expenseA, pendingCodeB string
}

func newWorld(t *testing.T) world {
	a := newApp(t, 10000)
	w := world{a: a, alice: a.register("Alice"), bob: a.register("Bob"), mia: a.register("Mia")}
	w.homeA, w.homeB = a.household(w.alice), a.household(w.bob)
	a.join(w.bob, w.homeB, w.mia)
	w.expenseA = a.expect(201, w.alice.access, "POST", w.homeA+"/expenses", expenseBody(w.alice, 500, w.alice)).str("id")
	w.expenseB = a.expect(201, w.bob.access, "POST", w.homeB+"/expenses", expenseBody(w.bob, 1000, w.bob, w.mia)).str("id")
	invite := a.expect(201, w.bob.access, "POST", w.homeB+"/invites", map[string]any{})
	w.inviteB, w.pendingCodeB = invite.str("invite", "id"), invite.str("code")
	return w
}

// validBody is a well-formed request for each route, so that a refusal can only
// come from authorization and not from validation.
func (w world) validBody(rt httpapi.Route) any {
	switch {
	case rt.Method == http.MethodGet || rt.Method == http.MethodDelete || strings.HasSuffix(rt.Path, "/leave"):
		return nil
	case strings.HasSuffix(rt.Path, "{householdID}"):
		return map[string]any{"name": "Taken over"}
	case strings.HasSuffix(rt.Path, "/invites"):
		return map[string]any{}
	case strings.HasSuffix(rt.Path, "/members/{userID}"):
		return map[string]any{"role": "owner"}
	case strings.HasSuffix(rt.Path, "/settlements"):
		return map[string]any{"fromUserId": w.mia.id, "toUserId": w.bob.id, "amountCents": 1}
	default:
		return expenseBody(w.bob, 1, w.bob)
	}
}

func (w world) pathB(rt httpapi.Route, home string) string {
	p := strings.Replace(rt.Path, "/v1/households/{householdID}", home, 1)
	return strings.NewReplacer("{expenseID}", w.expenseB, "{inviteID}", w.inviteB, "{userID}", w.mia.id).Replace(p)
}

// snapshot is everything Bob can see about household B.
func (w world) snapshot() string {
	var sb strings.Builder
	for _, p := range []string{"", "/members", "/expenses", "/balances", "/settlements", "/invites"} {
		sb.Write(w.a.expect(200, w.bob.access, "GET", w.homeB+p, nil).raw)
	}
	return sb.String()
}

// Every route that names a household, taken from the route table, so a new
// endpoint is covered without anyone remembering to add a test.
func TestAuthzOutsiderGets404OnEveryHouseholdRoute(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	unknown := "/v1/households/01900000-0000-7000-8000-000000000000"
	tested := 0
	for _, rt := range httpapi.Routes() {
		if !strings.Contains(rt.Path, "{householdID}") {
			continue
		}
		if rt.Access != httpapi.Member && rt.Access != httpapi.Owner {
			t.Errorf("%s %s has no household authorization", rt.Method, rt.Path)
		}
		tested++
		res := w.a.do(w.alice.access, rt.Method, w.pathB(rt, w.homeB), w.validBody(rt))
		missing := w.a.do(w.alice.access, rt.Method, w.pathB(rt, unknown), w.validBody(rt))
		// Identical answers: a real household cannot be told from a fake one.
		if res.status != 404 || missing.status != 404 || res.code() != missing.code() {
			t.Errorf("%s %s: got %d, unknown household %d: %s", rt.Method, rt.Path, res.status, missing.status, res.raw)
		}
		if anon := w.a.do("", rt.Method, w.pathB(rt, w.homeB), w.validBody(rt)); anon.status != 401 {
			t.Errorf("%s %s without a token: %d", rt.Method, rt.Path, anon.status)
		}
	}
	if tested < 18 {
		t.Fatalf("only %d household routes checked", tested)
	}
	if after := w.snapshot(); after != before {
		t.Fatalf("household B changed:\n%s\n%s", before, after)
	}
}

// Alice uses her own household in the path with IDs that belong to B.
func TestAuthzCannotReachForeignObjectsThroughOwnHousehold(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	cases := []struct {
		method, path string
		body         any
		status       int
	}{
		{"GET", "/expenses/" + w.expenseB, nil, 404},
		{"PUT", "/expenses/" + w.expenseB, expenseBody(w.alice, 1, w.alice), 404},
		{"DELETE", "/expenses/" + w.expenseB, nil, 404},
		{"DELETE", "/invites/" + w.inviteB, nil, 404},
		{"PATCH", "/members/" + w.mia.id, map[string]any{"role": "owner"}, 404},
		{"DELETE", "/members/" + w.bob.id, nil, 404},
		// B's people cannot be given debts in A.
		{"POST", "/expenses", expenseBody(w.bob, 100, w.alice), 422},
		{"POST", "/expenses", expenseBody(w.alice, 100, w.alice, w.mia), 422},
		{"PUT", "/expenses/" + w.expenseA, expenseBody(w.alice, 100, w.mia), 422},
		{"POST", "/settlements", map[string]any{"fromUserId": w.mia.id, "toUserId": w.bob.id, "amountCents": 1}, 409},
		{"POST", "/settlements", map[string]any{"fromUserId": w.alice.id, "toUserId": w.bob.id, "amountCents": 1}, 409},
	}
	for _, c := range cases {
		if res := w.a.do(w.alice.access, c.method, w.homeA+c.path, c.body); res.status != c.status {
			t.Errorf("%s %s: got %d want %d: %s", c.method, c.path, res.status, c.status, res.raw)
		}
	}
	if list := w.a.expect(200, w.alice.access, "GET", w.homeA+"/expenses", nil); strings.Contains(string(list.raw), w.expenseB) {
		t.Error("B's expense listed in A")
	}
	if list := w.a.expect(200, w.alice.access, "GET", "/v1/households", nil); strings.Contains(string(list.raw), strings.TrimPrefix(w.homeB, "/v1/households/")) {
		t.Error("B listed for Alice")
	}
	if after := w.snapshot(); after != before {
		t.Fatal("household B changed")
	}
}

func TestAuthzMemberCannotDoOwnerActions(t *testing.T) {
	w := newWorld(t)
	before := w.snapshot()
	tested := 0
	for _, rt := range httpapi.Routes() {
		if rt.Access != httpapi.Owner {
			continue
		}
		tested++
		if res := w.a.do(w.mia.access, rt.Method, w.pathB(rt, w.homeB), w.validBody(rt)); res.status != 403 {
			t.Errorf("%s %s: got %d", rt.Method, rt.Path, res.status)
		}
	}
	if tested < 7 {
		t.Fatalf("only %d owner routes", tested)
	}
	// Nor touch an expense someone else created.
	w.a.expect(403, w.mia.access, "PUT", w.homeB+"/expenses/"+w.expenseB, expenseBody(w.mia, 1, w.mia))
	w.a.expect(403, w.mia.access, "DELETE", w.homeB+"/expenses/"+w.expenseB, nil)
	if after := w.snapshot(); after != before {
		t.Fatal("household B changed")
	}
	// An owner may change a member's expense.
	mine := w.a.expect(201, w.mia.access, "POST", w.homeB+"/expenses", expenseBody(w.mia, 300, w.mia)).str("id")
	w.a.expect(204, w.bob.access, "DELETE", w.homeB+"/expenses/"+mine, nil)
}

func TestAuthzRemovedMemberLosesAccessImmediately(t *testing.T) {
	w := newWorld(t)
	w.a.expect(200, w.mia.access, "GET", w.homeB, nil)
	w.a.expect(204, w.bob.access, "DELETE", w.homeB+"/members/"+w.mia.id, nil)
	// Same access token, seconds later.
	for _, p := range []string{"", "/expenses", "/expenses/" + w.expenseB, "/balances", "/members", "/settlements"} {
		w.a.expect(404, w.mia.access, "GET", w.homeB+p, nil)
	}
	w.a.expect(404, w.mia.access, "POST", w.homeB+"/expenses", expenseBody(w.mia, 1, w.mia))
	if list := w.a.expect(200, w.mia.access, "GET", "/v1/households", nil).list("households"); len(list) != 0 {
		t.Fatal("still listed")
	}
	// Their history stays, marked as a former member.
	res := w.a.expect(200, w.bob.access, "GET", w.homeB+"/balances", nil)
	if !strings.Contains(string(res.raw), `"isMember":false`) {
		t.Fatalf("former member missing: %s", res.raw)
	}
}

func TestAuthzInviteCodesAreSingleUseAndExpire(t *testing.T) {
	w := newWorld(t)
	carl, dana := w.a.register("Carl"), w.a.register("Dana")
	accept := func(who account, code string) response {
		return w.a.do(who.access, "POST", "/v1/invites/accept", map[string]any{"code": code})
	}
	if res := accept(carl, w.pendingCodeB); res.status != 200 {
		t.Fatalf("first use: %d", res.status)
	}
	if res := accept(dana, w.pendingCodeB); res.status != 404 || res.code() != "invalid_invite" {
		t.Fatalf("second use: %d %s", res.status, res.raw)
	}

	// Expiry is judged by the database clock, so age the row itself.
	invite := w.a.expect(201, w.bob.access, "POST", w.homeB+"/invites", map[string]any{})
	expires, err := time.Parse(time.RFC3339, invite.str("invite", "expiresAt"))
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(expires); left < 47*time.Hour || left > 48*time.Hour+time.Minute {
		t.Fatalf("expires in %v", left)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE invites SET expires_at = now() - interval '1 second' WHERE id = $1", invite.str("invite", "id")); err != nil {
		t.Fatal(err)
	}
	if res := accept(dana, invite.str("code")); res.status != 404 {
		t.Fatalf("expired: %d", res.status)
	}

	revoked := w.a.expect(201, w.bob.access, "POST", w.homeB+"/invites", map[string]any{})
	w.a.expect(204, w.bob.access, "DELETE", w.homeB+"/invites/"+revoked.str("invite", "id"), nil)
	if res := accept(dana, revoked.str("code")); res.status != 404 {
		t.Fatalf("revoked: %d", res.status)
	}
	if res := accept(dana, "nonsense"); res.status != 404 {
		t.Fatalf("garbage: %d", res.status)
	}
}

func TestAuthzInviteRaceHasOneWinner(t *testing.T) {
	w := newWorld(t)
	people := []account{w.a.register("R1"), w.a.register("R2"), w.a.register("R3"), w.a.register("R4")}
	results := make(chan int, len(people))
	for _, p := range people {
		go func() {
			results <- w.a.do(p.access, "POST", "/v1/invites/accept", map[string]any{"code": w.pendingCodeB}).status
		}()
	}
	winners := 0
	for range people {
		if <-results == 200 {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("%d people joined with one code", winners)
	}
}
