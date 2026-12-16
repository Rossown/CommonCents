export type Household = { id: number; name: string; currency: 'USD'; role: 'owner' | 'member' }
export type Member = { user_id: number; username: string; role: 'owner' | 'member'; active: boolean; income_cents: number; net_cents: number }
export type Account = { id: number; name: string; kind: string; owner_id: number | null; opening_cents: number; balance_cents: number }
export type Category = { id: number; name: string }
export type Income = { id: number; user_id: number; name: string; amount_cents: number }
export type Budget = { id: number; category_id: number; name: string; amount_cents: number; spent_cents: number }
export type Transaction = {
  id: number; account_id: number; to_account_id: number | null; category_id: number | null;
  occurred_on: string; description: string; kind: 'income' | 'expense' | 'transfer'; amount_cents: number;
  paid_by: number | null; split_method: 'none' | 'equal' | 'income' | 'custom'; weights: Record<string, number>;
  bill_id: number | null; allocations: { user_id: number; amount_cents: number }[];
}
export type Bill = { id: number; name: string; account_id: number; category_id: number | null; amount_cents: number; due_day: number; start_month: string; active: boolean; due: boolean; due_date: string; paid: boolean }
export type Settlement = { id: number; from_user_id: number; to_user_id: number; occurred_on: string; amount_cents: number; note: string }
export type State = {
  household: Household; month: string; members: Member[]; accounts: Account[]; categories: Category[];
  incomes: Income[]; budgets: Budget[]; transactions: Transaction[]; bills: Bill[]; settlements: Settlement[];
  spending: { name: string; amount_cents: number }[];
  trends: { month: string; income_cents: number; expense_cents: number }[];
  summary: { income_cents: number; expense_cents: number; planned_income_cents: number; budget_cents: number; budget_spent_cents: number; balance_cents: number };
}

export class APIError extends Error {
  constructor(message: string, readonly status: number) { super(message) }
}
export async function request<T>(path: string, method = 'GET', body?: object): Promise<T> {
  const response = await fetch('/api/households' + path, {
    method, credentials: 'same-origin',
    headers: method === 'GET' ? {} : { 'Content-Type': 'application/json', 'X-CommonCents-CSRF': '1' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const data = await response.json().catch(() => ({}))
  if (!response.ok) throw new APIError(data.error || 'Unable to complete request', response.status)
  return data as T
}
const currency = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' })
export const money = (value: number) => currency.format(value / 100)
export function cents(input: string, allowNegative = false): number {
  const value = input.trim()
  if (!/^-?\d{1,10}(\.\d{1,2})?$/.test(value)) throw new Error('Enter an amount with up to two decimal places.')
  const [whole, fraction = ''] = value.replace(/^-/, '').split('.')
  const result = (Number(whole) * 100 + Number(fraction.padEnd(2, '0'))) * (value.startsWith('-') ? -1 : 1)
  if (Math.abs(result) > 100000000000 || (!allowNegative && result <= 0)) throw new Error('Enter a valid positive amount within the supported range.')
  return result
}
export const dollars = (value: number) => (value / 100).toFixed(2)
export const currentMonth = () => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}` }
export const today = () => { const d = new Date(); return `${currentMonth()}-${String(d.getDate()).padStart(2, '0')}` }
export const monthLabel = (month: string) => new Intl.DateTimeFormat('en-US', { month: 'long', year: 'numeric', timeZone: 'UTC' }).format(new Date(month + '-01T00:00:00Z'))

// Deterministic suggestions net all historical obligations. The server checks
// the live outstanding amount again before recording a settlement.
export function settlementsFor(members: Member[]) {
  const debtors = members.filter(m => m.net_cents < 0).map(m => ({ id: m.user_id, amount: -m.net_cents })).sort((a, b) => a.id - b.id)
  const creditors = members.filter(m => m.net_cents > 0).map(m => ({ id: m.user_id, amount: m.net_cents })).sort((a, b) => a.id - b.id)
  const result: { from_user_id: number; to_user_id: number; amount_cents: number }[] = []
  let i = 0, j = 0
  while (i < debtors.length && j < creditors.length) {
    const amount = Math.min(debtors[i].amount, creditors[j].amount)
    result.push({ from_user_id: debtors[i].id, to_user_id: creditors[j].id, amount_cents: amount })
    debtors[i].amount -= amount; creditors[j].amount -= amount
    if (!debtors[i].amount) i++
    if (!creditors[j].amount) j++
  }
  return result
}
