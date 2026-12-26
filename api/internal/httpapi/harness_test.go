package httpapi_test

// Integration tests run the real router against a real PostgreSQL. Every
// response is also checked against docs/openapi.yaml.

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"ledgerly/api/internal/auth"
	"ledgerly/api/internal/httpapi"
	"ledgerly/api/internal/mail"
	"ledgerly/api/internal/testdb"
)

var (
	pool    *pgxpool.Pool
	spec    *openapi3.T
	covered sync.Map // "METHOD /path" -> true once it has answered 2xx
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	flag.Parse()
	var err error
	if spec, err = openapi3.NewLoader().LoadFromFile("../../../docs/openapi.yaml"); err != nil {
		fmt.Println("load openapi:", err)
		return 1
	}
	if testdb.URL() == "" {
		if os.Getenv("CI") != "" {
			fmt.Println("TEST_DATABASE_URL must be set in CI")
			return 1
		}
		fmt.Println("SKIPPING integration tests: set TEST_DATABASE_URL (or run `make test`)")
		return 0
	}
	var cleanup func()
	if pool, cleanup, err = testdb.New(context.Background()); err != nil {
		fmt.Println(err)
		return 1
	}
	defer cleanup()

	code := m.Run()

	// A full run must have exercised every endpoint successfully.
	if code == 0 && flag.Lookup("test.run").Value.String() == "" {
		for _, rt := range httpapi.Routes() {
			if _, ok := covered.Load(rt.Method + " " + rt.Path); !ok {
				fmt.Println("no successful integration test for", rt.Method, rt.Path)
				code = 1
			}
		}
	}
	return code
}

// app is one running API with its own clock and rate limits.
type app struct {
	t      *testing.T
	url    string
	offset atomic.Int64 // added to the real clock
}

func (a *app) now() time.Time          { return time.Now().Add(time.Duration(a.offset.Load())) }
func (a *app) advance(d time.Duration) { a.offset.Add(int64(d)) }

func newApp(t *testing.T, ratePerMinute int) *app {
	t.Helper()
	a := &app{t: t}
	secret := []byte("integration-test-signing-key-0123456789")
	service, err := auth.NewService(t.Context(), auth.NewPostgresRepository(pool), secret, a.now)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.New(httpapi.Options{
		Pool: pool, Auth: service, Mailer: mail.Sender{}, Now: a.now, RatePerMinute: ratePerMinute,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}).Handler())
	t.Cleanup(srv.Close)
	a.url = srv.URL
	return a
}

type response struct {
	status int
	header http.Header
	raw    []byte
	body   map[string]any
}

func (r response) code() string {
	e, _ := r.body["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func (r response) str(path ...string) string {
	var v any = r.body
	for _, p := range path {
		switch node := v.(type) {
		case map[string]any:
			v = node[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i >= len(node) {
				return ""
			}
			v = node[i]
		}
	}
	switch s := v.(type) {
	case string:
		return s
	case float64:
		return strconv.FormatInt(int64(s), 10)
	case bool:
		return strconv.FormatBool(s)
	}
	return ""
}

func (r response) list(key string) []any {
	l, _ := r.body[key].([]any)
	return l
}

// do sends a request. body may be nil, a raw string or any value to encode.
func (a *app) do(token, method, path string, body any) response {
	a.t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			a.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(a.t.Context(), method, a.url+path, reader)
	if err != nil {
		a.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out := response{status: res.StatusCode, header: res.Header}
	if out.raw, err = io.ReadAll(res.Body); err != nil {
		a.t.Fatal(err)
	}
	if len(out.raw) > 0 {
		if err := json.Unmarshal(out.raw, &out.body); err != nil {
			a.t.Fatalf("%s %s: not JSON: %s", method, path, out.raw)
		}
	}
	a.checkContract(method, path, out)
	return out
}

// expect is do plus a status assertion.
func (a *app) expect(status int, token, method, path string, body any) response {
	a.t.Helper()
	res := a.do(token, method, path, body)
	if res.status != status {
		a.t.Fatalf("%s %s: status %d, want %d: %s", method, path, res.status, status, res.raw)
	}
	return res
}

func matchRoute(method, path string) (string, bool) {
	path, _, _ = strings.Cut(path, "?")
	got := strings.Split(path, "/")
	for _, rt := range httpapi.Routes() {
		want := strings.Split(rt.Path, "/")
		if rt.Method != method || len(want) != len(got) {
			continue
		}
		match := true
		for i := range want {
			if !strings.HasPrefix(want[i], "{") && want[i] != got[i] {
				match = false
			}
		}
		if match {
			return rt.Path, true
		}
	}
	return "", false
}

func (a *app) checkContract(method, path string, res response) {
	a.t.Helper()
	route, ok := matchRoute(method, path)
	if !ok {
		return
	}
	if res.status < 300 {
		covered.Store(method+" "+route, true)
	}
	item := spec.Paths.Value(route)
	if item == nil || item.GetOperation(method) == nil {
		a.t.Fatalf("%s %s is not documented", method, route)
	}
	// Errors share one schema; success codes must be listed explicitly.
	schemaRef := spec.Components.Schemas["Error"]
	if res.status < 400 {
		doc := item.GetOperation(method).Responses.Status(res.status)
		if doc == nil {
			a.t.Fatalf("%s %s: status %d is not documented", method, route, res.status)
		}
		if res.status == http.StatusNoContent {
			return
		}
		schemaRef = doc.Value.Content.Get("application/json").Schema
	}
	var decoded any
	if err := json.Unmarshal(res.raw, &decoded); err != nil {
		a.t.Fatal(err)
	}
	if err := schemaRef.Value.VisitJSON(decoded); err != nil {
		a.t.Fatalf("%s %s: response does not match openapi.yaml: %v", method, route, err)
	}
}

type account struct {
	id, email, access, refresh string
}

const testPassword = "integration-password"

func (a *app) register(name string) account {
	a.t.Helper()
	email := strings.ToLower(name) + "-" + uuid.NewString()[:8] + "@example.com"
	res := a.expect(201, "", "POST", "/v1/auth/register", map[string]any{"email": email, "displayName": name, "password": testPassword})
	return account{res.str("user", "id"), email, res.str("tokens", "accessToken"), res.str("tokens", "refreshToken")}
}

func (a *app) household(owner account) string {
	a.t.Helper()
	return "/v1/households/" + a.expect(201, owner.access, "POST", "/v1/households", map[string]any{"name": "Test Home", "currency": "EUR"}).str("id")
}

func (a *app) join(owner account, household string, who account) {
	a.t.Helper()
	code := a.expect(201, owner.access, "POST", household+"/invites", map[string]any{}).str("code")
	a.expect(200, who.access, "POST", "/v1/invites/accept", map[string]any{"code": code})
}

func expenseBody(payer account, cents int64, split ...account) map[string]any {
	ids := []string{}
	for _, s := range split {
		ids = append(ids, s.id)
	}
	return map[string]any{
		"description": "Groceries", "category": "groceries", "amountCents": cents, "currency": "EUR",
		"paidBy": payer.id, "spentOn": "2026-03-01", "split": map[string]any{"type": "equal", "userIds": ids},
	}
}
