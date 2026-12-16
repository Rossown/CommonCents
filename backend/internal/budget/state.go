package budget

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/Rossown/CommonCents/backend/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// Positive net means the member should receive money, negative means they owe.
// Settlements affect the interpersonal ledger only, never spending or income.
const netBalancesSQL = `WITH changes AS (
    SELECT paid_by AS user_id,amount_cents AS cents FROM transactions WHERE household_id=$1 AND split_method<>'none'
    UNION ALL SELECT user_id,-amount_cents FROM expense_allocations WHERE household_id=$1
    UNION ALL SELECT from_user_id,amount_cents FROM settlements WHERE household_id=$1
    UNION ALL SELECT to_user_id,-amount_cents FROM settlements WHERE household_id=$1
), net AS (
    SELECT m.user_id,COALESCE(sum(c.cents),0)::bigint AS net_cents FROM household_members m LEFT JOIN changes c ON c.user_id=m.user_id WHERE m.household_id=$1 GROUP BY m.user_id
)`

const stateSQL = netBalancesSQL + `,
bounds AS (SELECT $2::date AS first_day,($2::date+interval '1 month')::date AS next_month),
monthly AS (SELECT t.* FROM transactions t,bounds b WHERE t.household_id=$1 AND t.occurred_on>=b.first_day AND t.occurred_on<b.next_month),
monthly_income AS (SELECT * FROM income_sources WHERE household_id=$1 AND month=$2::date),
spending AS (
    SELECT category_id,sum(amount_cents)::bigint AS spent_cents FROM monthly WHERE kind='expense' GROUP BY category_id
),
movement AS (
    SELECT account_id,CASE WHEN kind='income' THEN amount_cents ELSE -amount_cents END AS cents FROM transactions WHERE household_id=$1
    UNION ALL SELECT to_account_id,amount_cents FROM transactions WHERE household_id=$1 AND kind='transfer'
),
account_balances AS (
    SELECT a.id,a.name,a.kind,a.owner_id,a.opening_cents,(a.opening_cents+COALESCE(sum(m.cents),0))::bigint AS balance_cents
    FROM accounts a LEFT JOIN movement m ON m.account_id=a.id WHERE a.household_id=$1 GROUP BY a.id
),
member_details AS (
    SELECT m.user_id,u.username,m.role,m.active,n.net_cents,CASE WHEN m.active THEN COALESCE((SELECT sum(i.amount_cents) FROM monthly_income i WHERE i.user_id=m.user_id),0)::bigint ELSE 0 END AS income_cents
    FROM household_members m JOIN users u ON u.id=m.user_id JOIN net n ON n.user_id=m.user_id WHERE m.household_id=$1
),
budget_details AS (
    SELECT b.id,b.category_id,c.name,b.amount_cents,COALESCE(s.spent_cents,0) AS spent_cents FROM monthly_budgets b JOIN categories c ON c.household_id=b.household_id AND c.id=b.category_id LEFT JOIN spending s ON s.category_id=b.category_id
    WHERE b.household_id=$1 AND b.month=$2::date
),
bill_details AS (
    SELECT b.id,b.name,b.account_id,b.category_id,b.amount_cents,b.due_day,to_char(b.start_month,'YYYY-MM') AS start_month,b.active,
    (b.active AND b.start_month<=$2::date) AS due,
    EXISTS(SELECT 1 FROM transactions t WHERE t.household_id=b.household_id AND t.bill_id=b.id AND t.bill_month=$2::date) AS paid,
    ($2::date + (LEAST(b.due_day,extract(day FROM ($2::date+interval '1 month - 1 day'))::int)-1))::date AS due_date
    FROM bills b WHERE b.household_id=$1
),
months AS (SELECT generate_series($2::date-interval '5 months',$2::date,interval '1 month')::date AS month),
trends AS (
    SELECT to_char(m.month,'YYYY-MM') AS month,
    COALESCE(sum(t.amount_cents) FILTER (WHERE t.kind='income'),0)::bigint AS income_cents,
    COALESCE(sum(t.amount_cents) FILTER (WHERE t.kind='expense'),0)::bigint AS expense_cents
    FROM months m LEFT JOIN transactions t ON t.household_id=$1 AND t.occurred_on>=m.month AND t.occurred_on<m.month+interval '1 month' GROUP BY m.month
)
SELECT jsonb_build_object(
    'household',(SELECT jsonb_build_object('id',id,'name',name,'currency',currency,'role',$3::text) FROM households WHERE id=$1),
    'month',to_char($2::date,'YYYY-MM'),
    'members',COALESCE((SELECT jsonb_agg(to_jsonb(m) ORDER BY user_id) FROM member_details m),'[]'),
    'accounts',COALESCE((SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM account_balances a),'[]'),
    'categories',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'name',name) ORDER BY name) FROM categories WHERE household_id=$1),'[]'),
    'incomes',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'user_id',user_id,'name',name,'amount_cents',amount_cents) ORDER BY id) FROM monthly_income),'[]'),
    'budgets',COALESCE((SELECT jsonb_agg(to_jsonb(b) ORDER BY name) FROM budget_details b),'[]'),
    'transactions',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',t.id,'account_id',t.account_id,'to_account_id',t.to_account_id,'category_id',t.category_id,'occurred_on',t.occurred_on,'description',t.description,'kind',t.kind,'amount_cents',t.amount_cents,'paid_by',t.paid_by,'split_method',t.split_method,'weights',t.split_weights,'bill_id',t.bill_id,'allocations',COALESCE((SELECT jsonb_agg(jsonb_build_object('user_id',user_id,'amount_cents',amount_cents) ORDER BY user_id) FROM expense_allocations WHERE household_id=$1 AND transaction_id=t.id),'[]')) ORDER BY t.occurred_on DESC,t.id DESC) FROM monthly t),'[]'),
    'bills',COALESCE((SELECT jsonb_agg(to_jsonb(b) ORDER BY due_day,id) FROM bill_details b),'[]'),
    'settlements',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',s.id,'from_user_id',s.from_user_id,'to_user_id',s.to_user_id,'occurred_on',s.occurred_on,'amount_cents',s.amount_cents,'note',s.note) ORDER BY occurred_on DESC,id DESC) FROM settlements s,bounds b WHERE s.household_id=$1 AND s.occurred_on>=b.first_day AND s.occurred_on<b.next_month),'[]'),
    'spending',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',COALESCE(c.name,'Uncategorized'),'amount_cents',s.spent_cents) ORDER BY s.spent_cents DESC) FROM spending s LEFT JOIN categories c ON c.household_id=$1 AND c.id=s.category_id),'[]'),
    'trends',COALESCE((SELECT jsonb_agg(to_jsonb(t) ORDER BY month) FROM trends t),'[]'),
    'summary',jsonb_build_object(
        'income_cents',COALESCE((SELECT sum(amount_cents) FROM monthly WHERE kind='income'),0),
        'expense_cents',COALESCE((SELECT sum(amount_cents) FROM monthly WHERE kind='expense'),0),
        'planned_income_cents',COALESCE((SELECT sum(income_cents) FROM member_details),0),
        'budget_cents',COALESCE((SELECT sum(amount_cents) FROM budget_details),0),
        'budget_spent_cents',COALESCE((SELECT sum(spent_cents) FROM budget_details),0),
        'balance_cents',COALESCE((SELECT sum(balance_cents) FROM account_balances),0)
    )
)`

func (a *API) state(w http.ResponseWriter, r *http.Request) {
	h, e := positiveID(chi.URLParam(r, "householdID"))
	if e != nil {
		fail(w, e)
		return
	}
	month := r.URL.Query().Get("month")
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	m, e := monthDate(month)
	if e != nil {
		fail(w, e)
		return
	}
	ctx := r.Context()
	tx, e := a.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		fail(w, e)
		return
	}
	defer tx.Rollback(ctx)
	var role string
	if e = tx.QueryRow(ctx, "SELECT role FROM household_members WHERE household_id=$1 AND user_id=$2 AND active", h, auth.SessionUser(ctx).ID).Scan(&role); e != nil {
		fail(w, e)
		return
	}
	var raw []byte
	if e = tx.QueryRow(ctx, stateSQL, h, m, role).Scan(&raw); e != nil {
		fail(w, e)
		return
	}
	if e = tx.Commit(ctx); e != nil {
		fail(w, e)
		return
	}
	respond(w, 200, json.RawMessage(raw))
}
