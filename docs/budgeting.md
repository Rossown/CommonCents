# Budgeting MVP

CommonCents is a shared household ledger, not a bank integration or a payment service. All values are USD (two decimal places); the database and API use integer cents.

## First-time workflow

1. Sign in to the local administrator account you created in the previous release.
2. Create a household. The home page becomes the dashboard and the household selector supports multiple independent workspaces.
3. In **Settings → Users**, create a separate local Member account for your partner. Then use **Settings → Household settings → Add member** with their exact username. They can sign in from their own browser. App administrators do not automatically have access to households they have not joined. Household owners can revoke or restore a member's access without deleting historical transactions.
4. Add checking, savings, credit, cash or other accounts in **Accounts**. Set an opening balance and ownership. Use negative opening balances for credit card debt. Record only transactions occurring after the balance you entered (there is no enforced opening date).
5. In **Income**, set each active person's planned monthly take-home income for the selected month. This supplies the income-based split weights. Actual deposits are separate transaction records. Planned incomes and budgets are month-specific; create them for each month.
6. Set limits in **Budgets**, then add or import transactions and assign expense categories.
7. Add recurring monthly bills with a due day and start month. Record payments manually. A bill payment becomes an ordinary expense (optionally split when paid from a personal account) exactly once per month. A due day beyond that month's length is clamped to its last day.
8. Use **Expense splits** to see outstanding obligations and record settlements. **Reports** shows six months of income/expenses and compares category budgets against actual spending.

### Shared, personal, credit and transfer semantics

A household is the isolation boundary: all its active members can read and edit its financial records, including accounts designated personal. Ownership identifies the person responsible for a split expense; it does **not** make the account private. Do not add accounts you want to keep confidential from other household members. Only the household owner can change membership and household name. Revoked members cannot read or write household records but remain in history; inactive members are excluded from new split weights. The owner cannot be revoked in this version.

Account balance = opening cents + deposits + inbound transfers − expenses − outbound transfers. Credit card charges decrease the balance (negative debt); paying the card is a transfer, not a second expense. Transfers require two different tracked accounts and don't affect income, expenses or budgets. Income/refunds may be recorded as income; a dedicated expense-refund/reversal type is not implemented. If one side of a transfer is outside the tracked accounts, this version does not have a special external transfer type.

A budget compares the selected month's category expenses to that month's limit. Unbudgeted spending is shown separately. Account balances and settlement balances include all recorded activity, not just the selected month. The six-month reports end in the selected month. Bill definitions are current settings, not a history of changes to the recurring schedule.

### Expense splitting

Only an expense paid from a personal account can create reimbursement debt. Shared/joint account spending is unsplit, to avoid charging each person twice. The payer is the personal account's owner.

- Equal: all active household members have the same weight.
- Income: each active member's planned net income in the expense's calendar month is their weight. The total must be positive. A member with no planned income has a zero share, so enter and review everyone's income first.
- Custom: percent per active member; the total must be exactly 100.00%. Zero shares are allowed.

Example: planned net incomes $6,000 and $4,000 yield a 60/40 split. If the first member pays $100.01, their share is $60.01 and the other member owes $40.00. Largest-remainder rounding distributes any residual cents deterministically so allocations always total the original expense. Allocations are stored when a split is saved, so changing planned income later does not retroactively change it. Editing a split transaction intentionally recalculates its allocation using the current month weights/active members; review the result. Deleting a transaction removes its allocations; deleting or editing a historical expense can change already-settled net balances.

Net debt = the sum of paid split expenses minus allocated shares plus settlements sent minus settlements received. Positive balances should receive money, negative balances owe. Suggestions net across members; they are not bank instructions or payment processing. Record settlements after money changes hands. The server checks against current debts and rejects overpayment; settlements do not affect bank balances, income, or category budgets. Separately record an account transfer if both accounts are tracked. Historical settlements remain even if an expense is corrected, and may be deleted explicitly to undo a mistaken record.

### Manual CSV import

Select the destination account in Transactions → Import CSV, download the template or paste data. Required exact column order:

```csv
date,description,amount,category
2026-12-01,Paycheck,2500.00,
2026-12-02,Grocery store,-82.37,Groceries
```

Dates are YYYY-MM-DD. Positive amounts are income; negative amounts are expenses. Income has a blank category; expense category is an existing household category name (case-insensitive) or blank. Quoted CSV fields are supported. Imports are unsplit; edit individual expenses to split them. Transfers and card payments must be recorded manually as transfers, not imported as expenses/income. Maximum 1,000 rows and 256 KiB per import. The server validates and commits the entire file atomically; malformed rows roll back the import. Re-importing the identical normalized file into the same account is rejected; overlapping or modified bank exports may still contain duplicate transactions. Review before import. A duplicate-file receipt remains even if transactions are deleted; re-enter corrected transactions manually or use a corrected export.

## API

Financial APIs use the same authenticated session cookie as /api/auth/me. Mutating requests require Content-Type: application/json and X-CommonCents-CSRF: 1. Every resource ID is scoped by household. An unknown or inaccessible household returns 404; an active member without owner permission receives 403. Amounts are positive integer cents unless opening_cents, which may be signed. IDs are server-issued positive integers. Months use YYYY-MM and dates YYYY-MM-DD.

| Method | Path | Request / response |
|---|---|---|
| GET | /api/households | Member's active households |
| POST | /api/households | name → new household (USD) |
| GET | /api/households/{id}/state?month=YYYY-MM | Month snapshot: accounts, members, income, transactions, bills, budgets, allocations, settlements, summary, reports |
| POST | /api/households/{id}/settings | name (owner) |
| POST | /api/households/{id}/members | username (owner; existing local user) |
| POST | /api/households/{id}/member-access | user_id, active (owner; cannot revoke owner) |
| POST | /api/households/{id}/categories | id (0 or omitted creates), name |
| POST | /api/households/{id}/accounts | id, name, kind, owner_id (null for shared), opening_cents |
| POST | /api/households/{id}/incomes | id, user_id, month, name, amount_cents |
| POST | /api/households/{id}/budgets | id, category_id, month, amount_cents |
| POST | /api/households/{id}/transactions | id, account_id, to_account_id (transfer only), category_id (expense only), occurred_on, description, kind, amount_cents, split_method, paid_by (split only), weights (custom only: user IDs to basis points) |
| POST | /api/households/{id}/bills | id, name, account_id, category_id (nullable), amount_cents, due_day, start_month, active |
| POST | /api/households/{id}/bill-payment | id (bill), month, occurred_on, amount_cents, split_method, weights (custom only) |
| POST | /api/households/{id}/settlements | from_user_id, to_user_id, occurred_on, amount_cents, note |
| POST | /api/households/{id}/import | account_id, csv |
| DELETE | /api/households/{id}/{resource}/{recordId} | accounts, categories, incomes, budgets, transactions, bills, settlements |

A save or delete returns {"ok":true}. Record IDs from other households are rejected; foreign key references cannot cross households. Accounts/categories with dependent records cannot be deleted; recurring bills with recorded payments can be deactivated. Bill payment transactions cannot be edited directly; delete and record again. Share expenses and settlement corrections are intentionally manual.

## MVP boundaries

USD only, no exchange rates, bank synchronization, automated payments, monthly rollover, private account visibility, ownership transfer, household deletion, audit trail, categories for income, external transfers, dedicated refunds, automatically executed split bill payments, or advanced statement reconciliation. Reports show recorded data; they are not investment, tax, or accounting advice. All household members are trusted editors. Back up PostgreSQL before upgrading and periodically thereafter. Do not publicly expose the app without reviewing HTTPS, proxy access controls, backups, and operational security.
