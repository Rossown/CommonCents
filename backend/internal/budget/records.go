package budget

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
)

type accountInput struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	OwnerID *int64 `json:"owner_id"`
	Opening int64  `json:"opening_cents"`
}

func saveAccount(ctx context.Context, tx pgx.Tx, h int64, v accountInput) error {
	name, e := label(v.Name, 100)
	if e != nil {
		return e
	}
	switch v.Kind {
	case "checking", "savings", "credit", "cash", "other":
	default:
		return invalid("Invalid account type")
	}
	if v.Opening < -maxCents || v.Opening > maxCents {
		return invalid("Opening balance exceeds limit")
	}
	if v.ID == 0 {
		return changed(tx.Exec(ctx, "INSERT INTO accounts(household_id,name,kind,owner_id,opening_cents) VALUES($1,$2,$3,$4,$5)", h, name, v.Kind, v.OwnerID, v.Opening))
	}
	// Historical split attribution must not be reinterpreted by changing ownership.
	var owner *int64
	var used bool
	e = tx.QueryRow(ctx, `SELECT a.owner_id,EXISTS(SELECT 1 FROM transactions t WHERE t.household_id=$1 AND t.account_id=a.id AND t.split_method<>'none') FROM accounts a WHERE a.household_id=$1 AND a.id=$2`, h, v.ID).Scan(&owner, &used)
	if e != nil {
		return e
	}
	if used && !sameID(owner, v.OwnerID) {
		return conflict("Account ownership cannot change after recording split expenses")
	}
	return changed(tx.Exec(ctx, "UPDATE accounts SET name=$3,kind=$4,owner_id=$5,opening_cents=$6 WHERE household_id=$1 AND id=$2", h, v.ID, name, v.Kind, v.OwnerID, v.Opening))
}
func sameID(a, b *int64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

type incomeInput struct {
	ID     int64  `json:"id"`
	UserID int64  `json:"user_id"`
	Month  string `json:"month"`
	Name   string `json:"name"`
	Amount int64  `json:"amount_cents"`
}

func saveIncome(ctx context.Context, tx pgx.Tx, h int64, v incomeInput) error {
	m, e := monthDate(v.Month)
	if e != nil {
		return e
	}
	name, e := label(v.Name, 100)
	if e != nil {
		return e
	}
	if !validAmount(v.Amount) {
		return invalid("Enter a positive income amount")
	}
	if v.ID == 0 {
		return changed(tx.Exec(ctx, "INSERT INTO income_sources(household_id,user_id,month,name,amount_cents) VALUES($1,$2,$3::date,$4,$5)", h, v.UserID, m, name, v.Amount))
	}
	return changed(tx.Exec(ctx, "UPDATE income_sources SET user_id=$3,month=$4::date,name=$5,amount_cents=$6 WHERE household_id=$1 AND id=$2", h, v.ID, v.UserID, m, name, v.Amount))
}

type budgetInput struct {
	ID         int64  `json:"id"`
	CategoryID int64  `json:"category_id"`
	Month      string `json:"month"`
	Amount     int64  `json:"amount_cents"`
}

func saveBudget(ctx context.Context, tx pgx.Tx, h int64, v budgetInput) error {
	m, e := monthDate(v.Month)
	if e != nil {
		return e
	}
	if !validAmount(v.Amount) {
		return invalid("Enter a positive budget amount")
	}
	if v.ID == 0 {
		return changed(tx.Exec(ctx, "INSERT INTO monthly_budgets(household_id,category_id,month,amount_cents) VALUES($1,$2,$3::date,$4)", h, v.CategoryID, m, v.Amount))
	}
	return changed(tx.Exec(ctx, "UPDATE monthly_budgets SET category_id=$3,month=$4::date,amount_cents=$5 WHERE household_id=$1 AND id=$2", h, v.ID, v.CategoryID, m, v.Amount))
}

type transactionInput struct {
	ID          int64           `json:"id"`
	AccountID   int64           `json:"account_id"`
	ToAccountID *int64          `json:"to_account_id"`
	CategoryID  *int64          `json:"category_id"`
	Date        string          `json:"occurred_on"`
	Description string          `json:"description"`
	Kind        string          `json:"kind"`
	Amount      int64           `json:"amount_cents"`
	Split       string          `json:"split_method"`
	PaidBy      *int64          `json:"paid_by"`
	Weights     map[int64]int64 `json:"weights"`
}
type billLink struct {
	ID    int64
	Month string
}

func saveTransaction(ctx context.Context, tx pgx.Tx, h int64, v transactionInput, bill *billLink) error {
	description, e := label(v.Description, 200)
	if e != nil {
		return e
	}
	if !validDate(v.Date) || !validAmount(v.Amount) {
		return invalid("Enter a valid date and positive amount")
	}
	switch v.Kind {
	case "income", "expense":
		if v.ToAccountID != nil {
			return invalid("Destination account is only for transfers")
		}
		if v.Kind == "income" && v.CategoryID != nil {
			return invalid("Income cannot have an expense category")
		}
	case "transfer":
		if v.ToAccountID == nil || *v.ToAccountID == v.AccountID || v.CategoryID != nil {
			return invalid("Transfers require two different accounts and no category")
		}
	default:
		return invalid("Invalid transaction type")
	}
	if v.Split == "" {
		v.Split = "none"
	}
	var owner *int64
	if e = tx.QueryRow(ctx, "SELECT owner_id FROM accounts WHERE household_id=$1 AND id=$2", h, v.AccountID).Scan(&owner); e != nil {
		return e
	}
	var allocations []allocation
	if v.Split != "none" {
		if v.Kind != "expense" || owner == nil || v.PaidBy == nil || *owner != *v.PaidBy {
			return invalid("Split expenses require a personal account and its owner as payer")
		}
		weights, e := allocationWeights(ctx, tx, h, v)
		if e != nil {
			return e
		}
		allocations, e = allocate(v.Amount, weights)
		if e != nil {
			return invalid(e.Error())
		}
	} else if v.PaidBy != nil || len(v.Weights) > 0 {
		return invalid("Unsplit transactions cannot include allocation details")
	}
	weightsJSON, e := json.Marshal(v.Weights)
	if e != nil {
		return e
	}
	if v.Weights == nil {
		weightsJSON = []byte("{}")
	}
	var id int64
	if v.ID == 0 {
		var billID *int64
		var billMonth *string
		if bill != nil {
			billID = &bill.ID
			billMonth = &bill.Month
		}
		e = tx.QueryRow(ctx, `INSERT INTO transactions(household_id,account_id,to_account_id,category_id,occurred_on,description,kind,amount_cents,paid_by,split_method,bill_id,bill_month,split_weights) VALUES($1,$2,$3,$4,$5::date,$6,$7,$8,$9,$10,$11,$12::date,$13::jsonb) RETURNING id`, h, v.AccountID, v.ToAccountID, v.CategoryID, v.Date, description, v.Kind, v.Amount, v.PaidBy, v.Split, billID, billMonth, weightsJSON).Scan(&id)
	} else {
		if bill != nil {
			return invalid("Cannot change linked payment")
		}
		// Editing a historical split re-snapshots the current weights for that month.
		// A bill payment is corrected by deleting it and paying again.
		id = v.ID
		e = changed(tx.Exec(ctx, `UPDATE transactions SET account_id=$3,to_account_id=$4,category_id=$5,occurred_on=$6::date,description=$7,kind=$8,amount_cents=$9,paid_by=$10,split_method=$11,split_weights=$12::jsonb WHERE household_id=$1 AND id=$2 AND bill_id IS NULL`, h, id, v.AccountID, v.ToAccountID, v.CategoryID, v.Date, description, v.Kind, v.Amount, v.PaidBy, v.Split, weightsJSON))
		if e == nil {
			_, e = tx.Exec(ctx, "DELETE FROM expense_allocations WHERE household_id=$1 AND transaction_id=$2", h, id)
		}
	}
	if e != nil {
		return e
	}
	for _, a := range allocations {
		if _, e = tx.Exec(ctx, "INSERT INTO expense_allocations VALUES($1,$2,$3,$4)", h, id, a.UserID, a.Amount); e != nil {
			return e
		}
	}
	return nil
}
func allocationWeights(ctx context.Context, tx pgx.Tx, h int64, v transactionInput) ([]weight, error) {
	if v.Split != "equal" && v.Split != "income" && v.Split != "custom" {
		return nil, invalid("Invalid split method")
	}
	month := v.Date[:7] + "-01"
	rows, e := tx.Query(ctx, `SELECT m.user_id,COALESCE((SELECT sum(i.amount_cents)::bigint FROM income_sources i WHERE i.household_id=m.household_id AND i.user_id=m.user_id AND i.month=$2::date),0) FROM household_members m WHERE m.household_id=$1 AND m.active ORDER BY m.user_id`, h, month)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	weights := []weight{}
	total := int64(0)
	known := 0
	payerActive := false
	for rows.Next() {
		var w weight
		var income int64
		if e = rows.Scan(&w.UserID, &income); e != nil {
			return nil, e
		}
		if v.PaidBy != nil && w.UserID == *v.PaidBy {
			payerActive = true
		}
		switch v.Split {
		case "equal":
			w.Value = 1
		case "income":
			w.Value = income
		case "custom":
			w.Value = v.Weights[w.UserID]
			if w.Value < 0 || w.Value > 10000 {
				return nil, invalid("Custom split percentages must be between 0 and 100")
			}
			if _, ok := v.Weights[w.UserID]; ok {
				known++
			}
			total += w.Value
		}
		weights = append(weights, w)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if !payerActive {
		return nil, invalid("The paying member is not active in this household")
	}
	if len(weights) < 2 {
		return nil, invalid("Add at least two household members before splitting expenses")
	}
	if v.Split == "custom" && (total != 10000 || len(v.Weights) != known) {
		return nil, invalid("Custom percentages must total 100% and reference household members")
	}
	if v.Split != "custom" && len(v.Weights) != 0 {
		return nil, invalid("Custom weights are only accepted for custom splits")
	}
	return weights, nil
}

type billInput struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	AccountID  int64  `json:"account_id"`
	CategoryID *int64 `json:"category_id"`
	Amount     int64  `json:"amount_cents"`
	DueDay     int    `json:"due_day"`
	StartMonth string `json:"start_month"`
	Active     bool   `json:"active"`
}

func saveBill(ctx context.Context, tx pgx.Tx, h int64, v billInput) error {
	name, e := label(v.Name, 100)
	if e != nil {
		return e
	}
	m, e := monthDate(v.StartMonth)
	if e != nil {
		return e
	}
	if !validAmount(v.Amount) || v.DueDay < 1 || v.DueDay > 31 {
		return invalid("Enter a positive amount and due day between 1 and 31")
	}
	if v.ID == 0 {
		return changed(tx.Exec(ctx, "INSERT INTO bills(household_id,name,account_id,category_id,amount_cents,due_day,start_month,active) VALUES($1,$2,$3,$4,$5,$6,$7::date,$8)", h, name, v.AccountID, v.CategoryID, v.Amount, v.DueDay, m, v.Active))
	}
	return changed(tx.Exec(ctx, "UPDATE bills SET name=$3,account_id=$4,category_id=$5,amount_cents=$6,due_day=$7,start_month=$8::date,active=$9 WHERE household_id=$1 AND id=$2", h, v.ID, name, v.AccountID, v.CategoryID, v.Amount, v.DueDay, m, v.Active))
}

type billPaymentInput struct {
	ID      int64           `json:"id"`
	Month   string          `json:"month"`
	Date    string          `json:"occurred_on"`
	Amount  int64           `json:"amount_cents"`
	Split   string          `json:"split_method"`
	Weights map[int64]int64 `json:"weights"`
}

func payBill(ctx context.Context, tx pgx.Tx, h int64, v billPaymentInput) error {
	m, e := monthDate(v.Month)
	if e != nil {
		return e
	}
	if !validDate(v.Date) || v.Date[:7] != v.Month || !validAmount(v.Amount) {
		return invalid("Payment date must be in the selected month and amount positive")
	}
	var t transactionInput
	e = tx.QueryRow(ctx, "SELECT account_id,category_id,name FROM bills WHERE household_id=$1 AND id=$2 AND active AND start_month<=$3::date", h, v.ID, m).Scan(&t.AccountID, &t.CategoryID, &t.Description)
	if e != nil {
		return e
	}
	t.Date = v.Date
	t.Kind = "expense"
	t.Amount = v.Amount
	t.Split = v.Split
	t.Weights = v.Weights
	if t.Split == "" {
		t.Split = "none"
	}
	if t.Split != "none" {
		if e = tx.QueryRow(ctx, "SELECT owner_id FROM accounts WHERE household_id=$1 AND id=$2", h, t.AccountID).Scan(&t.PaidBy); e != nil {
			return e
		}
	}
	return saveTransaction(ctx, tx, h, t, &billLink{ID: v.ID, Month: m})
}

type settlementInput struct {
	From   int64  `json:"from_user_id"`
	To     int64  `json:"to_user_id"`
	Date   string `json:"occurred_on"`
	Amount int64  `json:"amount_cents"`
	Note   string `json:"note"`
}

func recordSettlement(ctx context.Context, tx pgx.Tx, h int64, v settlementInput) error {
	if v.From == v.To || !validDate(v.Date) || !validAmount(v.Amount) || len([]rune(v.Note)) > 200 {
		return invalid("Enter two different members, positive amount, and valid date")
	}
	// Only settle an existing net debt. Serialize with expense mutations so
	// concurrent requests cannot settle more than the current debt.
	var from, to int64
	e := tx.QueryRow(ctx, netBalancesSQL+` SELECT net_cents FROM net WHERE user_id=$2`, h, v.From).Scan(&from)
	if e != nil {
		return e
	}
	e = tx.QueryRow(ctx, netBalancesSQL+` SELECT net_cents FROM net WHERE user_id=$2`, h, v.To).Scan(&to)
	if e != nil {
		return e
	}
	if from >= 0 || to <= 0 || v.Amount > -from || v.Amount > to {
		return conflict("Payment exceeds the outstanding net debt")
	}
	return changed(tx.Exec(ctx, "INSERT INTO settlements(household_id,from_user_id,to_user_id,occurred_on,amount_cents,note) VALUES($1,$2,$3,$4::date,$5,$6)", h, v.From, v.To, v.Date, v.Amount, strings.TrimSpace(v.Note)))
}
