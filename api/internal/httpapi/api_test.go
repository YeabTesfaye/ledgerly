package httpapi_test

import (
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ledgerly/api/internal/httpapi"
	"ledgerly/api/internal/store"
)

func TestHealthHeadersAndUnknownRoutes(t *testing.T) {
	a := newApp(t, 1000)
	res := a.expect(200, "", "GET", "/v1/health", nil)
	want := map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Cache-Control": "no-store",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
	}
	for k, v := range want {
		if got := res.header.Get(k); got != v {
			t.Errorf("%s = %q", k, got)
		}
	}
	if res.header.Get("Access-Control-Allow-Origin") != "" || res.header.Get("X-Request-ID") == "" {
		t.Error("unexpected CORS header or missing request ID")
	}
	if res := a.expect(404, "", "GET", "/v1/nope", nil); res.code() != "not_found" {
		t.Errorf("got %s", res.raw)
	}
}

func TestOpenAPIMatchesRoutes(t *testing.T) {
	if err := spec.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	documented := map[string]bool{}
	for path, item := range spec.Paths.Map() {
		for method := range item.Operations() {
			documented[method+" "+path] = true
		}
	}
	for _, rt := range httpapi.Routes() {
		key := rt.Method + " " + rt.Path
		if !documented[key] {
			t.Errorf("route not in openapi.yaml: %s", key)
		}
		delete(documented, key)
	}
	for key := range documented {
		t.Errorf("documented but not served: %s", key)
	}
}

func TestAuthFlow(t *testing.T) {
	a := newApp(t, 1000)
	user := a.register("Ana")

	res := a.expect(409, "", "POST", "/v1/auth/register", map[string]any{"email": strings.ToUpper(user.email), "displayName": "Ana", "password": testPassword})
	if res.code() != "email_taken" {
		t.Fatal(res.code())
	}
	res = a.expect(422, "", "POST", "/v1/auth/register", map[string]any{"email": "nope", "displayName": "", "password": "short"})
	for _, f := range []string{"email", "displayName", "password"} {
		if res.str("error", "fields", f) == "" {
			t.Errorf("no message for %s", f)
		}
	}
	a.expect(400, "", "POST", "/v1/auth/login", `{"email":"a@example.com","password":"x","isAdmin":true}`)

	login := a.expect(200, "", "POST", "/v1/auth/login", map[string]any{"email": user.email, "password": testPassword})
	a.expect(401, "", "POST", "/v1/auth/login", map[string]any{"email": user.email, "password": "not-the-password"})

	me := a.expect(200, user.access, "GET", "/v1/auth/me", nil)
	if me.str("email") != user.email || strings.Contains(string(me.raw), "argon2") {
		t.Fatalf("me: %s", me.raw)
	}
	a.expect(401, "", "GET", "/v1/auth/me", nil)
	a.expect(401, "garbage", "GET", "/v1/auth/me", nil)

	// Rotation, then reuse of the old token revokes the family.
	second := a.expect(200, "", "POST", "/v1/auth/refresh", map[string]any{"refreshToken": user.refresh})
	reuse := a.expect(401, "", "POST", "/v1/auth/refresh", map[string]any{"refreshToken": user.refresh})
	if reuse.code() != "refresh_token_reused" {
		t.Fatal(reuse.code())
	}
	a.expect(401, "", "POST", "/v1/auth/refresh", map[string]any{"refreshToken": second.str("refreshToken")})
	a.expect(401, second.str("accessToken"), "GET", "/v1/auth/me", nil)

	// Logout ends one session.
	other := login.str("tokens", "accessToken")
	a.expect(204, "", "POST", "/v1/auth/logout", map[string]any{"refreshToken": login.str("tokens", "refreshToken")})
	a.expect(401, other, "GET", "/v1/auth/me", nil)

	// Logout-all ends every session.
	one := a.expect(200, "", "POST", "/v1/auth/login", map[string]any{"email": user.email, "password": testPassword})
	two := a.expect(200, "", "POST", "/v1/auth/login", map[string]any{"email": user.email, "password": testPassword})
	a.expect(204, one.str("tokens", "accessToken"), "POST", "/v1/auth/logout-all", nil)
	a.expect(401, two.str("tokens", "accessToken"), "GET", "/v1/auth/me", nil)
	a.expect(401, "", "POST", "/v1/auth/refresh", map[string]any{"refreshToken": two.str("tokens", "refreshToken")})
}

func TestConcurrentRefreshAllowsOneWinner(t *testing.T) {
	a := newApp(t, 1000)
	user := a.register("Race")
	var wg sync.WaitGroup
	results := make(chan int, 8)
	for range 8 {
		wg.Go(func() {
			results <- a.do("", "POST", "/v1/auth/refresh", map[string]any{"refreshToken": user.refresh}).status
		})
	}
	wg.Wait()
	close(results)
	ok := 0
	for status := range results {
		if status == 200 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("%d requests succeeded with the same refresh token", ok)
	}
}

func TestAccessTokenExpires(t *testing.T) {
	a := newApp(t, 1000)
	user := a.register("Eve")
	a.advance(16 * time.Minute)
	a.expect(401, user.access, "GET", "/v1/auth/me", nil)
}

func TestLoginLockout(t *testing.T) {
	a := newApp(t, 1000)
	user := a.register("Lou")
	bad := map[string]any{"email": user.email, "password": "not-the-password"}
	for range 5 {
		a.expect(401, "", "POST", "/v1/auth/login", bad)
	}
	res := a.expect(429, "", "POST", "/v1/auth/login", map[string]any{"email": user.email, "password": testPassword})
	if res.code() != "account_locked" || res.header.Get("Retry-After") == "" {
		t.Fatal(res.code())
	}
	// Unknown emails lock the same way, so lockout does not reveal accounts.
	ghost := map[string]any{"email": "ghost-lockout@example.com", "password": "not-the-password"}
	for range 5 {
		a.expect(401, "", "POST", "/v1/auth/login", ghost)
	}
	a.expect(429, "", "POST", "/v1/auth/login", ghost)

	a.advance(2 * time.Minute)
	a.expect(200, "", "POST", "/v1/auth/login", map[string]any{"email": user.email, "password": testPassword})
}

func TestRateLimits(t *testing.T) {
	a := newApp(t, 3)
	var last response
	for range 4 {
		last = a.do("", "POST", "/v1/auth/login", map[string]any{"email": "rl@example.com", "password": "whatever-password"})
	}
	if last.status != 429 || last.code() != "rate_limited" || last.header.Get("Retry-After") == "" {
		t.Fatalf("login: %d %s", last.status, last.raw)
	}
}

func TestInviteAcceptIsRateLimited(t *testing.T) {
	setup := newApp(t, 1000)
	user := setup.register("Guess")
	a := newApp(t, 3)
	var last response
	for range 4 {
		last = a.do(user.access, "POST", "/v1/invites/accept", map[string]any{"code": "AAAA-AAAA-AAAA-AAAA"})
	}
	if last.status != 429 {
		t.Fatalf("got %d", last.status)
	}
}

func TestHouseholdsInvitesAndMembers(t *testing.T) {
	a := newApp(t, 1000)
	owner, friend := a.register("Olive"), a.register("Finn")
	home := a.household(owner)

	a.expect(422, owner.access, "POST", "/v1/households", map[string]any{"name": " ", "currency": "BTC"})
	a.expect(200, owner.access, "GET", home, nil)
	if res := a.expect(200, owner.access, "PATCH", home, map[string]any{"name": "Renamed"}); res.str("name") != "Renamed" {
		t.Fatal("not renamed")
	}

	invite := a.expect(201, owner.access, "POST", home+"/invites", map[string]any{"email": "friend@example.com"})
	code := invite.str("code")
	if n := len(a.expect(200, owner.access, "GET", home+"/invites", nil).list("invites")); n != 1 {
		t.Fatalf("%d invites", n)
	}
	// Owners cannot consume their own code by accident.
	a.expect(409, owner.access, "POST", "/v1/invites/accept", map[string]any{"code": code})
	joined := a.expect(200, friend.access, "POST", "/v1/invites/accept", map[string]any{"code": strings.ToLower(code)})
	if joined.str("role") != "member" || joined.str("name") != "Renamed" {
		t.Fatalf("%s", joined.raw)
	}
	if n := len(a.expect(200, friend.access, "GET", "/v1/households", nil).list("households")); n != 1 {
		t.Fatalf("%d households", n)
	}
	if n := len(a.expect(200, friend.access, "GET", home+"/members", nil).list("members")); n != 2 {
		t.Fatalf("%d members", n)
	}

	// The only owner cannot leave, be demoted or be removed.
	for _, res := range []response{
		a.do(owner.access, "POST", home+"/leave", nil),
		a.do(owner.access, "PATCH", home+"/members/"+owner.id, map[string]any{"role": "member"}),
		a.do(owner.access, "DELETE", home+"/members/"+owner.id, nil),
	} {
		if res.status != 409 || res.code() != "last_owner" {
			t.Fatalf("got %d %s", res.status, res.raw)
		}
	}

	a.expect(204, owner.access, "PATCH", home+"/members/"+friend.id, map[string]any{"role": "owner"})
	orphan := a.expect(201, owner.access, "POST", home+"/invites", map[string]any{}).str("code")
	a.expect(204, friend.access, "PATCH", home+"/members/"+owner.id, map[string]any{"role": "member"})
	// The demoted owner's unused invite died with their role.
	third := a.register("Theo")
	a.expect(404, third.access, "POST", "/v1/invites/accept", map[string]any{"code": orphan})

	a.expect(204, owner.access, "POST", home+"/leave", nil)
	a.join(friend, home, third)
	a.expect(204, friend.access, "DELETE", home+"/members/"+third.id, nil)

	revoked := a.expect(201, friend.access, "POST", home+"/invites", map[string]any{})
	a.expect(204, friend.access, "DELETE", home+"/invites/"+revoked.str("invite", "id"), nil)
	a.expect(404, friend.access, "DELETE", home+"/invites/"+revoked.str("invite", "id"), nil)

	a.expect(204, friend.access, "DELETE", home, nil)
	a.expect(404, friend.access, "GET", home, nil)
}

func TestExpensesBalancesAndSettlements(t *testing.T) {
	a := newApp(t, 1000)
	ana, ben, cat := a.register("Ana"), a.register("Ben"), a.register("Cat")
	home := a.household(ana)
	a.join(ana, home, ben)
	a.join(ana, home, cat)

	// 10.00 split three ways: 3.34 + 3.33 + 3.33.
	created := a.expect(201, ana.access, "POST", home+"/expenses", expenseBody(ana, 1000, ana, ben, cat))
	total := 0
	for i := range 3 {
		n, _ := strconv.Atoi(created.str("shares", strconv.Itoa(i), "amountCents"))
		total += n
	}
	if total != 1000 {
		t.Fatalf("shares add up to %d", total)
	}
	expense := home + "/expenses/" + created.str("id")
	a.expect(200, ben.access, "GET", expense, nil)

	update := expenseBody(ana, 900, ana, ben, cat)
	update["note"] = "Receipt in the drawer"
	if res := a.expect(200, ana.access, "PUT", expense, update); res.str("amountCents") != "900" || res.str("note") == "" {
		t.Fatalf("%s", res.raw)
	}

	exact := expenseBody(ben, 500)
	exact["split"] = map[string]any{"type": "exact", "shares": []map[string]any{{"userId": ana.id, "amountCents": 500}}}
	a.expect(201, ben.access, "POST", home+"/expenses", exact)

	invalid := []func(m map[string]any){
		func(m map[string]any) { m["amountCents"] = 0 },
		func(m map[string]any) { m["amountCents"] = -5 },
		func(m map[string]any) { m["amountCents"] = 1_000_000_001 },
		func(m map[string]any) { m["currency"] = "USD" },
		func(m map[string]any) { m["category"] = "bribes" },
		func(m map[string]any) { m["description"] = "" },
		func(m map[string]any) { m["spentOn"] = "yesterday" },
		func(m map[string]any) { m["paidBy"] = "00000000-0000-0000-0000-000000000000" },
		func(m map[string]any) { m["split"] = map[string]any{"type": "equal", "userIds": []string{}} },
		func(m map[string]any) { m["split"] = map[string]any{"type": "half"} },
	}
	for i, mutate := range invalid {
		body := expenseBody(ana, 100, ana)
		mutate(body)
		if res := a.do(ana.access, "POST", home+"/expenses", body); res.status != 422 {
			t.Errorf("case %d: %d %s", i, res.status, res.raw)
		}
	}
	a.expect(400, ana.access, "POST", home+"/expenses", `{"amountCents":1.5}`)

	// Balances: ana paid 900, owes 300 + 500; ben paid 500, owes 300; cat owes 300.
	balances := a.expect(200, cat.access, "GET", home+"/balances", nil)
	net := map[string]string{}
	for i := range balances.list("balances") {
		p := strconv.Itoa(i)
		net[balances.str("balances", p, "userId")] = balances.str("balances", p, "netCents")
	}
	if net[ana.id] != "100" || net[ben.id] != "200" || net[cat.id] != "-300" {
		t.Fatalf("balances: %s", balances.raw)
	}

	settle := func(from, to account, cents int) map[string]any {
		return map[string]any{"fromUserId": from.id, "toUserId": to.id, "amountCents": cents}
	}
	if res := a.expect(409, cat.access, "POST", home+"/settlements", settle(cat, ben, 201)); res.code() != "exceeds_balance" {
		t.Fatal(res.code())
	}
	a.expect(409, ben.access, "POST", home+"/settlements", settle(ben, ana, 10))
	a.expect(422, cat.access, "POST", home+"/settlements", settle(cat, cat, 1))
	a.expect(201, cat.access, "POST", home+"/settlements", settle(cat, ben, 200))
	a.expect(201, ana.access, "POST", home+"/settlements", settle(cat, ana, 100))
	if res := a.expect(200, ana.access, "GET", home+"/balances", nil); len(res.list("transfers")) != 0 {
		t.Fatalf("not settled: %s", res.raw)
	}
	if n := len(a.expect(200, ana.access, "GET", home+"/settlements", nil).list("settlements")); n != 2 {
		t.Fatalf("%d settlements", n)
	}

	a.expect(204, ana.access, "DELETE", expense, nil)
	a.expect(404, ana.access, "GET", expense, nil)

	actions, err := store.New(pool).ListAuditActions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	seen := strings.Join(actions, " ")
	for _, want := range []string{"auth.register", "household.created", "invite.accepted", "expense.deleted", "settlement.created"} {
		if !strings.Contains(seen, want) {
			t.Errorf("no audit event %s", want)
		}
	}
}

func TestExpensePaginationAndFilters(t *testing.T) {
	a := newApp(t, 1000)
	ana, ben := a.register("Pia"), a.register("Quin")
	home := a.household(ana)
	a.join(ana, home, ben)
	for i := range 7 {
		body := expenseBody(ana, int64(100+i), ana, ben)
		body["spentOn"] = "2026-03-0" + strconv.Itoa(1+i/2) // several share a date
		if i == 6 {
			body["paidBy"], body["description"], body["category"] = ben.id, "100% juice", "dining"
		}
		a.expect(201, ana.access, "POST", home+"/expenses", body)
	}

	seen := map[string]bool{}
	cursor, pages := "", 0
	for {
		res := a.expect(200, ana.access, "GET", home+"/expenses?limit=3&cursor="+cursor, nil)
		for _, item := range res.list("expenses") {
			id := item.(map[string]any)["id"].(string)
			if seen[id] {
				t.Fatal("same expense on two pages")
			}
			seen[id] = true
		}
		pages++
		if cursor = res.str("nextCursor"); cursor == "" {
			break
		}
	}
	if len(seen) != 7 || pages != 3 {
		t.Fatalf("%d expenses over %d pages", len(seen), pages)
	}

	count := func(query string) int {
		return len(a.expect(200, ana.access, "GET", home+"/expenses?"+query, nil).list("expenses"))
	}
	for query, want := range map[string]int{
		"paidBy=" + ben.id: 1, "category=dining": 1, "q=JUICE": 1, "q=100%25": 1, "q=%25_": 0,
		"q=%27%20OR%201%3D1--": 0, "from=2026-03-02&to=2026-03-03": 4, "": 7,
	} {
		if got := count(query); got != want {
			t.Errorf("?%s: %d, want %d", query, got, want)
		}
	}
	for _, bad := range []string{"limit=0", "limit=101", "cursor=!!!", "paidBy=x", "from=x", "sort=amount"} {
		a.expect(422, ana.access, "GET", home+"/expenses?"+bad, nil)
	}
}
