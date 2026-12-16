package budget

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/Rossown/CommonCents/backend/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type API struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *API { return &API{db: db} }

type apiError struct {
	status  int
	message string
}

func (e apiError) Error() string { return e.message }
func invalid(s string) error     { return apiError{400, s} }
func notFound() error            { return apiError{404, "Not found"} }
func forbidden() error           { return apiError{403, "Household owner access required"} }
func conflict(s string) error    { return apiError{409, s} }
func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func fail(w http.ResponseWriter, err error) {
	var e apiError
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &e):
		respond(w, e.status, map[string]string{"error": e.message})
	case errors.Is(err, pgx.ErrNoRows):
		respond(w, 404, map[string]string{"error": "Not found"})
	case errors.As(err, &pg):
		switch pg.Code {
		case "23505":
			respond(w, 409, map[string]string{"error": "A record with these details already exists"})
		case "23503":
			respond(w, 409, map[string]string{"error": "Referenced record is unavailable or still in use"})
		case "23514", "22003", "22007", "22008":
			respond(w, 400, map[string]string{"error": "Invalid record"})
		default:
			respond(w, 500, map[string]string{"error": "Database request failed"})
		}
	default:
		respond(w, 500, map[string]string{"error": "Request failed"})
	}
}
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return apiError{415, "Expected application/json"}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		return invalid("Invalid request body")
	}
	return nil
}
func positiveID(s string) (int64, error) {
	id, e := strconv.ParseInt(s, 10, 64)
	if e != nil || id <= 0 {
		return 0, notFound()
	}
	return id, nil
}
func label(s string, n int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > n {
		return "", invalid(fmt.Sprintf("Enter a name or description (1–%d characters)", n))
	}
	return s, nil
}
func (a *API) Register(r chi.Router, authn *auth.Auth) {
	r.Group(func(r chi.Router) {
		r.Use(authn.RequireSession)
		r.Get("/api/households", a.list)
		r.Get("/api/households/{householdID}/state", a.state)
		r.Group(func(r chi.Router) {
			r.Use(auth.ProtectMutation)
			r.Post("/api/households", a.create)
			r.Post("/api/households/{householdID}/{resource}", a.mutate)
			r.Delete("/api/households/{householdID}/{resource}/{id}", a.remove)
		})
	})
}
func (a *API) list(w http.ResponseWriter, r *http.Request) {
	var raw []byte
	err := a.db.QueryRow(r.Context(), `SELECT COALESCE(jsonb_agg(jsonb_build_object('id',h.id,'name',h.name,'currency',h.currency,'role',m.role) ORDER BY h.id),'[]') FROM households h JOIN household_members m ON m.household_id=h.id WHERE m.user_id=$1 AND m.active`, auth.SessionUser(r.Context()).ID).Scan(&raw)
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 200, json.RawMessage(raw))
}
func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &input); err != nil {
		fail(w, err)
		return
	}
	name, err := label(input.Name, 100)
	if err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var id int64
	err = tx.QueryRow(ctx, "INSERT INTO households(name) VALUES($1) RETURNING id", name).Scan(&id)
	if err == nil {
		_, err = tx.Exec(ctx, "INSERT INTO household_members(household_id,user_id,role) VALUES($1,$2,'owner')", id, auth.SessionUser(ctx).ID)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO categories(household_id,name) SELECT $1,unnest(ARRAY['Housing','Groceries','Dining','Transportation','Utilities','Insurance','Health','Entertainment','Shopping','Other'])`, id)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id, "name": name, "currency": "USD", "role": "owner"})
}

// Every write serializes on the household row. Membership is checked before
// touching data and all subsequent statements are scoped by household_id.
func (a *API) write(w http.ResponseWriter, r *http.Request, fn func(context.Context, pgx.Tx, int64, string) error) {
	h, err := positiveID(chi.URLParam(r, "householdID"))
	if err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var role string
	// Acquire the serialize lock first; read authorization in a separate
	// READ COMMITTED statement so a concurrent revocation cannot be stale.
	var locked int64
	err = tx.QueryRow(ctx, "SELECT id FROM households WHERE id=$1 FOR UPDATE", h).Scan(&locked)
	if err == nil {
		err = tx.QueryRow(ctx, "SELECT role FROM household_members WHERE household_id=$1 AND user_id=$2 AND active", h, auth.SessionUser(ctx).ID).Scan(&role)
	}
	if err == nil {
		err = fn(ctx, tx, h, role)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}
func changed(tag pgconn.CommandTag, err error) error {
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return notFound()
	}
	return nil
}
func (a *API) mutate(w http.ResponseWriter, r *http.Request) {
	a.write(w, r, func(ctx context.Context, tx pgx.Tx, h int64, role string) error {
		switch chi.URLParam(r, "resource") {
		case "settings":
			if role != "owner" {
				return forbidden()
			}
			var v struct {
				Name string `json:"name"`
			}
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			name, e := label(v.Name, 100)
			if e != nil {
				return e
			}
			return changed(tx.Exec(ctx, "UPDATE households SET name=$2 WHERE id=$1", h, name))
		case "members":
			if role != "owner" {
				return forbidden()
			}
			var v struct {
				Username string `json:"username"`
			}
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			var user int64
			if e := tx.QueryRow(ctx, "SELECT id FROM users WHERE username=$1", strings.ToLower(strings.TrimSpace(v.Username))).Scan(&user); e != nil {
				return e
			}
			return changed(tx.Exec(ctx, "INSERT INTO household_members(household_id,user_id,role) VALUES($1,$2,'member')", h, user))
		case "member-access":
			if role != "owner" {
				return forbidden()
			}
			var v struct {
				UserID int64 `json:"user_id"`
				Active *bool `json:"active"`
			}
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			if v.Active == nil {
				return invalid("Specify whether member access is active")
			}
			return changed(tx.Exec(ctx, "UPDATE household_members SET active=$3 WHERE household_id=$1 AND user_id=$2 AND role='member'", h, v.UserID, *v.Active))
		case "categories":
			var v struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			}
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			name, e := label(v.Name, 80)
			if e != nil {
				return e
			}
			if v.ID == 0 {
				return changed(tx.Exec(ctx, "INSERT INTO categories(household_id,name) VALUES($1,$2)", h, name))
			}
			return changed(tx.Exec(ctx, "UPDATE categories SET name=$3 WHERE household_id=$1 AND id=$2", h, v.ID, name))
		case "accounts":
			var v accountInput
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			return saveAccount(ctx, tx, h, v)
		case "incomes":
			var v incomeInput
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			return saveIncome(ctx, tx, h, v)
		case "budgets":
			var v budgetInput
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			return saveBudget(ctx, tx, h, v)
		case "transactions":
			var v transactionInput
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			return saveTransaction(ctx, tx, h, v, nil)
		case "bills":
			var v billInput
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			return saveBill(ctx, tx, h, v)
		case "bill-payment":
			var v billPaymentInput
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			return payBill(ctx, tx, h, v)
		case "settlements":
			var v settlementInput
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			return recordSettlement(ctx, tx, h, v)
		case "import":
			var v importInput
			if e := readJSON(w, r, &v); e != nil {
				return e
			}
			return importCSV(ctx, tx, h, v)
		default:
			return notFound()
		}
	})
}
func (a *API) remove(w http.ResponseWriter, r *http.Request) {
	a.write(w, r, func(ctx context.Context, tx pgx.Tx, h int64, role string) error {
		// These are constant, server-owned identifiers, never SQL from the request.
		tables := map[string]string{"accounts": "accounts", "categories": "categories", "incomes": "income_sources", "budgets": "monthly_budgets", "transactions": "transactions", "bills": "bills", "settlements": "settlements"}
		table, ok := tables[chi.URLParam(r, "resource")]
		if !ok {
			return notFound()
		}
		id, e := positiveID(chi.URLParam(r, "id"))
		if e != nil {
			return e
		}
		return changed(tx.Exec(ctx, "DELETE FROM "+table+" WHERE household_id=$1 AND id=$2", h, id))
	})
}
