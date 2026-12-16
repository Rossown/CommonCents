package budget

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Rossown/CommonCents/backend/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type testState struct {
	Members []struct {
		UserID int64 `json:"user_id"`
		Net    int64 `json:"net_cents"`
		Income int64 `json:"income_cents"`
	} `json:"members"`
	Accounts []struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Balance int64  `json:"balance_cents"`
	} `json:"accounts"`
	Categories []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"categories"`
	Incomes []struct {
		ID int64 `json:"id"`
	} `json:"incomes"`
	Transactions []struct {
		ID          int64           `json:"id"`
		Description string          `json:"description"`
		Allocations []allocation    `json:"allocations"`
		Weights     map[int64]int64 `json:"weights"`
	} `json:"transactions"`
	Bills []struct {
		ID      int64  `json:"id"`
		DueDate string `json:"due_date"`
		Paid    bool   `json:"paid"`
	} `json:"bills"`
	Summary struct {
		Income  int64 `json:"income_cents"`
		Expense int64 `json:"expense_cents"`
		Budget  int64 `json:"budget_cents"`
		Spent   int64 `json:"budget_spent_cents"`
		Balance int64 `json:"balance_cents"`
	} `json:"summary"`
	Trends []struct {
		Month   string `json:"month"`
		Income  int64  `json:"income_cents"`
		Expense int64  `json:"expense_cents"`
	} `json:"trends"`
}

func TestBudgetingHTTP(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	base, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer base.Close()
	b := make([]byte, 8)
	if _, e = rand.Read(b); e != nil {
		t.Fatal(e)
	}
	schema := "budget_test_" + hex.EncodeToString(b)
	if _, e = base.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	defer base.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for _, name := range []string{"00001_sessions.sql", "00002_local_auth.sql", "00003_budgeting.sql"} {
		raw, e := os.ReadFile("../../migrations/" + name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(ctx, strings.Split(string(raw), "-- +goose Down")[0]); e != nil {
			t.Fatal(name, e)
		}
	}
	t.Setenv("COOKIE_SECURE", "false")
	for _, k := range []string{"OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_REDIRECT_URL", "OIDC_ALLOWED_EMAILS"} {
		t.Setenv(k, "")
	}
	seed := func(name, role string) (int64, *http.Cookie) {
		t.Helper()
		var id int64
		if e := db.QueryRow(ctx, "INSERT INTO users(username,email,password_hash,role) VALUES($1,$2,'test-fixture',$3) RETURNING id", name, name+"@example.com", role).Scan(&id); e != nil {
			t.Fatal(e)
		}
		raw := make([]byte, 32)
		_, _ = rand.Read(raw)
		token := base64.RawURLEncoding.EncodeToString(raw)
		hash := sha256.Sum256([]byte(token))
		if _, e := db.Exec(ctx, "INSERT INTO sessions(token_hash,subject,email,expires_at,user_id) VALUES($1,$2,$3,now()+interval '1 day',$4)", hash[:], name, name+"@example.com", id); e != nil {
			t.Fatal(e)
		}
		return id, &http.Cookie{Name: "cc_session", Value: token}
	}
	nate, nc := seed("nate", "admin")
	kayla, kc := seed("kayla", "member")
	outsider, oc := seed("outsider", "admin")
	authentication, e := auth.New(ctx, db)
	if e != nil {
		t.Fatal(e)
	}
	r := chi.NewRouter()
	New(db).Register(r, authentication)
	call := func(method, path string, cookie *http.Cookie, body any, status int, csrf bool) []byte {
		t.Helper()
		var payload []byte
		if body != nil {
			payload, e = json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
		}
		req := httptest.NewRequest(method, "/api/households"+path, bytes.NewReader(payload))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		req.Header.Set("Content-Type", "application/json")
		if csrf {
			req.Header.Set("X-CommonCents-CSRF", "1")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("financial response can be cached")
		}
		return w.Body.Bytes()
	}
	create := func(cookie *http.Cookie, name string) int64 {
		t.Helper()
		var val struct {
			ID int64 `json:"id"`
		}
		if e := json.Unmarshal(call("POST", "", cookie, map[string]string{"name": name}, 201, true), &val); e != nil {
			t.Fatal(e)
		}
		return val.ID
	}
	h := create(nc, "Test household")
	other := create(oc, "Other")
	path := func(h int64, resource string) string { return fmt.Sprintf("/%d/%s", h, resource) }
	getState := func(h int64, c *http.Cookie, month string) testState {
		t.Helper()
		var s testState
		if e := json.Unmarshal(call("GET", path(h, "state?month="+month), c, nil, 200, true), &s); e != nil {
			t.Fatal(e)
		}
		return s
	}
	post := func(h int64, res string, c *http.Cookie, body any, status int) {
		t.Helper()
		call("POST", path(h, res), c, body, status, true)
	}
	call("GET", "", nil, nil, 401, true)
	call("POST", path(h, "members"), nc, map[string]string{"username": "kayla"}, 403, false)
	call("GET", path(h, "state?month=2026-02"), oc, nil, 404, true)
	call("GET", path(h, "state?month=2026-02"), kc, nil, 404, true)
	post(h, "members", nc, map[string]string{"username": "kayla"}, 200)
	post(h, "members", kc, map[string]string{"username": "outsider"}, 403)
	post(h, "settings", kc, map[string]string{"name": "not permitted"}, 403)
	s := getState(h, kc, "2026-02")
	if len(s.Members) != 2 || len(s.Categories) != 10 {
		t.Fatal("initial household missing data")
	}
	var grocery int64
	for _, c := range s.Categories {
		if c.Name == "Groceries" {
			grocery = c.ID
		}
	}
	post(other, "accounts", oc, accountInput{Name: "Foreign", Kind: "checking", OwnerID: &outsider}, 200)
	otherState := getState(other, oc, "2026-02")
	foreignAccount := otherState.Accounts[0].ID
	foreignCategory := otherState.Categories[0].ID
	post(h, "accounts", nc, accountInput{Name: "Not a member", Kind: "checking", OwnerID: &outsider}, 409)
	post(h, "accounts", nc, accountInput{Name: "Personal", Kind: "checking", OwnerID: &nate, Opening: 100000}, 200)
	post(h, "accounts", kc, accountInput{Name: "Joint", Kind: "checking"}, 200)
	s = getState(h, kc, "2026-02")
	if len(s.Accounts) != 2 {
		t.Fatal("missing accounts")
	}
	personal, joint := s.Accounts[0].ID, s.Accounts[1].ID
	post(h, "accounts", nc, accountInput{ID: foreignAccount, Name: "Stolen", Kind: "checking"}, 404)
	call("DELETE", path(h, fmt.Sprintf("accounts/%d", foreignAccount)), nc, nil, 404, true)
	post(h, "budgets", nc, budgetInput{CategoryID: foreignCategory, Month: "2026-02", Amount: 15000}, 409)
	post(h, "budgets", nc, budgetInput{CategoryID: grocery, Month: "2026-02", Amount: 15000}, 200)
	post(h, "incomes", nc, incomeInput{UserID: nate, Month: "2026-02", Name: "Salary", Amount: 600000}, 200)
	post(h, "incomes", kc, incomeInput{UserID: kayla, Month: "2026-02", Name: "Salary", Amount: 400000}, 200)
	post(h, "transactions", nc, transactionInput{AccountID: foreignAccount, Date: "2026-02-02", Description: "Cross-tenant", Kind: "expense", Amount: 100}, 404)
	post(h, "transactions", nc, transactionInput{AccountID: joint, ToAccountID: &foreignAccount, Date: "2026-02-02", Description: "Cross-tenant transfer", Kind: "transfer", Amount: 100}, 409)
	post(h, "transactions", nc, transactionInput{AccountID: joint, Date: "2026-02-02", Description: "Invalid joint split", Kind: "expense", Amount: 100, Split: "equal", PaidBy: &nate}, 400)
	post(h, "transactions", nc, transactionInput{AccountID: joint, Date: "2026-02-01", Description: "Actual income", Kind: "income", Amount: 200000}, 200)
	post(h, "transactions", nc, transactionInput{AccountID: personal, Date: "2026-02-02", Description: "Split groceries", Kind: "expense", CategoryID: &grocery, Amount: 10001, Split: "income", PaidBy: &nate}, 200)
	post(h, "transactions", nc, transactionInput{AccountID: joint, ToAccountID: &personal, Date: "2026-02-03", Description: "Transfer", Kind: "transfer", Amount: 50000}, 200)
	s = getState(h, kc, "2026-02")
	if s.Summary.Income != 200000 || s.Summary.Expense != 10001 || s.Summary.Budget != 15000 || s.Summary.Spent != 10001 || s.Summary.Balance != 289999 || s.Accounts[0].Balance != 139999 || s.Accounts[1].Balance != 150000 {
		t.Fatalf("incorrect totals %+v %+v", s.Summary, s.Accounts)
	}
	if len(s.Trends) != 6 || s.Trends[5].Expense != 10001 || s.Trends[5].Income != 200000 {
		t.Fatal("incorrect trend")
	}
	if s.Members[0].Net != 4000 || s.Members[1].Net != -4000 {
		t.Fatalf("incorrect net %+v", s.Members)
	}
	// Alter planned income; existing allocation must remain unchanged.
	post(h, "incomes", nc, incomeInput{ID: s.Incomes[0].ID, UserID: nate, Name: "Salary", Month: "2026-02", Amount: 400000}, 200)
	s = getState(h, kc, "2026-02")
	if s.Members[0].Net != 4000 {
		t.Fatal("historical split changed")
	}
	post(h, "settlements", kc, settlementInput{From: kayla, To: nate, Date: "2026-02-04", Amount: 4001}, 409)
	post(h, "settlements", kc, settlementInput{From: kayla, To: nate, Date: "2026-02-04", Amount: 4000}, 200)
	s = getState(h, kc, "2026-02")
	if s.Members[0].Net != 0 || s.Members[1].Net != 0 || s.Summary.Expense != 10001 {
		t.Fatal("incorrect settlement")
	}
	// Unlinked custom split weights are rejected; valid percentages persist.
	custom := transactionInput{AccountID: personal, Date: "2026-02-05", Description: "Custom", Kind: "expense", Amount: 100, Split: "custom", PaidBy: &nate, Weights: map[int64]int64{nate: 3000, outsider: 7000}}
	post(h, "transactions", nc, custom, 400)
	custom.Weights = map[int64]int64{nate: 3000, kayla: 7000}
	post(h, "transactions", nc, custom, 200)
	s = getState(h, kc, "2026-02")
	customID := s.Transactions[0].ID
	if s.Transactions[0].Weights[kayla] != 7000 || s.Members[1].Net != -70 {
		t.Fatal("custom split incorrect")
	}
	call("DELETE", path(h, fmt.Sprintf("transactions/%d", customID)), nc, nil, 200, true)
	post(h, "bills", nc, billInput{Name: "Internet", AccountID: joint, CategoryID: &grocery, Amount: 7000, DueDay: 31, StartMonth: "2026-02", Active: true}, 200)
	s = getState(h, kc, "2026-02")
	if s.Bills[0].DueDate != "2026-02-28" {
		t.Fatalf("bad due date %+v", s.Bills)
	}
	payment := billPaymentInput{ID: s.Bills[0].ID, Month: "2026-02", Date: "2026-02-28", Amount: 7000}
	post(h, "bill-payment", nc, payment, 200)
	post(h, "bill-payment", kc, payment, 409)
	s = getState(h, kc, "2026-02")
	if !s.Bills[0].Paid || s.Summary.Expense != 17001 {
		t.Fatal("bill payment not reflected")
	}
	validCSV := "date,description,amount,category\n2026-02-10,Deposit,50.00,\n2026-02-11,Food,-12.34,Groceries\n"
	invalidCSV := validCSV + "2026-02-12,Bad,-1.00,Not a category\n"
	before := len(s.Transactions)
	post(h, "import", nc, importInput{AccountID: joint, CSV: invalidCSV}, 400)
	if len(getState(h, kc, "2026-02").Transactions) != before {
		t.Fatal("partial CSV committed")
	}
	post(h, "import", nc, importInput{AccountID: joint, CSV: validCSV}, 200)
	post(h, "import", nc, importInput{AccountID: joint, CSV: validCSV}, 409)
	s = getState(h, kc, "2026-02")
	if s.Summary.Income != 205000 || s.Summary.Expense != 18235 {
		t.Fatalf("CSV totals incorrect %+v", s.Summary)
	}
	march := getState(h, kc, "2026-03")
	if march.Summary.Income != 0 || march.Summary.Expense != 0 || march.Bills[0].Paid {
		t.Fatal("month isolation incorrect")
	}
	post(h, "bills", nc, billInput{Name: "Personal bill", AccountID: personal, Amount: 1000, DueDay: 1, StartMonth: "2026-02", Active: true}, 200)
	bs := getState(h, nc, "2026-02")
	post(h, "bill-payment", nc, billPaymentInput{ID: bs.Bills[0].ID, Month: "2026-02", Date: "2026-02-01", Amount: 1000, Split: "equal"}, 200)
	if getState(h, nc, "2026-02").Members[1].Net != -500 {
		t.Fatal("split bill allocation incorrect")
	}
	post(h, "member-access", kc, map[string]any{"user_id": nate, "active": false}, 403)
	post(h, "member-access", nc, map[string]any{"user_id": nate, "active": false}, 404)
	post(h, "member-access", nc, map[string]any{"user_id": kayla, "active": false}, 200)
	call("GET", path(h, "state?month=2026-02"), kc, nil, 404, true)
	post(h, "transactions", kc, transactionInput{AccountID: joint, Date: "2026-02-01", Description: "Revoked", Kind: "income", Amount: 100}, 404)
	if len(getState(h, nc, "2026-02").Members) != 2 {
		t.Fatal("history lost on revocation")
	}
	post(h, "member-access", nc, map[string]any{"user_id": kayla, "active": true}, 200)
	getState(h, kc, "2026-02")
	if len(getState(other, oc, "2026-02").Transactions) != 0 {
		t.Fatal("cross-household data leak")
	}
}
