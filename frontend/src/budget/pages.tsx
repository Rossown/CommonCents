import { useState } from 'react'
import { CreditCard, Download, Landmark, PiggyBank, ReceiptText, TrendingUp, Upload, Wallet } from 'lucide-react'
import { Button } from '../components/ui/button'
import { type State, type Account, type Income, type Budget, type Category, type Transaction, type Bill, type Settlement, cents, dollars, money, today, currentMonth, settlementsFor, monthLabel } from './model'
import { Actions, Add, Amount, Cashflow, DataTable, Editor, Empty, Input, Metric, Panel, Progress, Select, TD, id, nullableID, str, inputClass } from './ui'

export type PageProps = { s: State; save: (resource: string, body: object) => Promise<void>; remove: (resource: string, id: number) => void }
const memberName = (s: State, value: number | null) => s.members.find(m => m.user_id === value)?.username || 'Shared'
const accountName = (s: State, value: number | null) => s.accounts.find(a => a.id === value)?.name || '—'
const dateFor = (s: State) => s.month === currentMonth() ? today() : s.month + '-01'
function MemberOptions({ s }: { s: State }) { return <>{s.members.map(m => <option key={m.user_id} value={m.user_id}>{m.username}{!m.active ? " (inactive)" : ""}</option>)}</> }
function AccountOptions({ s }: { s: State }) { return <>{s.accounts.map(a => <option key={a.id} value={a.id}>{a.name} ({memberName(s, a.owner_id)})</option>)}</> }
function CategoryOptions({ s }: { s: State }) { return <>{s.categories.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}</> }
const titleCase = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

function TrendChart({ s }: { s: State }) {
  const max = Math.max(1, ...s.trends.flatMap(x => [x.income_cents, x.expense_cents]))
  return <div>
    <div className="mb-4 flex gap-5 text-xs text-slate-600"><span className="flex items-center gap-2"><span className="size-2.5 rounded-sm bg-primary" />Income</span><span className="flex items-center gap-2"><span className="size-2.5 rounded-sm bg-[#b0cbbd]" />Expenses</span></div>
    <div className="grid h-44 grid-cols-6 items-end gap-2 border-b border-stone-200 px-1 sm:gap-4" aria-label="Six-month income and expense chart">
      {s.trends.map(t => <div key={t.month} className="flex h-full items-end justify-center gap-1" title={monthLabel(t.month) + ': income ' + money(t.income_cents) + ', expenses ' + money(t.expense_cents)}>
        <div className="w-1/3 rounded-t-md bg-primary" style={{ height: (t.income_cents / max * 100) + '%' }} />
        <div className="w-1/3 rounded-t-md bg-[#b0cbbd]" style={{ height: (t.expense_cents / max * 100) + '%' }} />
      </div>)}
    </div>
    <div className="mt-2 grid grid-cols-6 text-center text-xs text-slate-500">{s.trends.map(t => <span key={t.month}>{monthLabel(t.month).split(' ')[0].slice(0, 3)}</span>)}</div>
  </div>
}
function Spending({ s }: { s: State }) {
  if (!s.spending.length) return <Empty>No expenses in this month yet.</Empty>
  return <div className="space-y-4">{s.spending.map(t => <div key={t.name}><div className="mb-1.5 flex justify-between gap-3 text-sm"><span>{t.name}</span><span className="font-semibold tabular-nums">{money(t.amount_cents)}</span></div><Progress value={t.amount_cents} maximum={s.summary.expense_cents} /></div>)}</div>
}
export function Dashboard({ s, navigate }: { s: State; navigate: (page: string) => void }) {
  const net = s.summary.income_cents - s.summary.expense_cents
  const remaining = s.summary.budget_cents - s.summary.budget_spent_cents
  const due = s.bills.filter(b => b.due && !b.paid)
  return <div className="space-y-5">
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <Metric label="Account balances" value={s.summary.balance_cents} icon={<Wallet className="size-5" />} detail="All recorded account activity" />
      <Metric label="Income" value={s.summary.income_cents} icon={<TrendingUp className="size-5" />} detail={'Planned: ' + money(s.summary.planned_income_cents)} />
      <Metric label="Spending" value={s.summary.expense_cents} icon={<ReceiptText className="size-5" />} detail={'Net cash flow: ' + money(net)} />
      <Metric label="Remaining budgets" value={remaining} icon={<PiggyBank className="size-5" />} detail={money(s.summary.budget_cents) + ' allocated'} />
    </div>
    {!s.accounts.length && <Panel className="!bg-[#eaf3ed]"><div className="flex flex-wrap items-center justify-between gap-4"><div><h2 className="text-lg font-semibold">Start with an account</h2><p className="mt-1 text-sm text-slate-600">Add your joint or personal accounts and begin recording income and expenses.</p></div><Button onClick={() => navigate('Accounts')}>Add an account</Button></div></Panel>}
    <div className="grid gap-5 lg:grid-cols-[1.2fr_1fr]"><Panel title="Income & spending"><TrendChart s={s} /></Panel><Panel title="Spending by category"><Spending s={s} /></Panel></div>
    <div className="grid items-start gap-5 lg:grid-cols-2">
      <Panel title="Monthly budgets" action={<button className="text-sm font-medium text-primary" onClick={() => navigate('Budgets')}>View budgets</button>}>
        {!s.budgets.length ? <Empty>Set category limits to track your budget.</Empty> : <div className="space-y-5">{s.budgets.slice(0, 5).map(b => <div key={b.id}><div className="mb-2 flex justify-between gap-2 text-sm"><span className="font-medium">{b.name}</span><span className="text-slate-500">{money(b.spent_cents)} / {money(b.amount_cents)}</span></div><Progress value={b.spent_cents} maximum={b.amount_cents} /></div>)}</div>}
      </Panel>
      <Panel title="Household contributions" action={<button className="text-sm font-medium text-primary" onClick={() => navigate('Income')}>Manage income</button>}>
        {!s.summary.planned_income_cents ? <Empty>Add planned net income for each member to calculate the proportional split.</Empty> : <div className="space-y-4">{s.members.map(m => <div key={m.user_id}><div className="mb-2 flex justify-between text-sm"><span>{m.username}</span><span className="font-semibold">{(m.income_cents / s.summary.planned_income_cents * 100).toFixed(1)}%</span></div><Progress value={m.income_cents} maximum={s.summary.planned_income_cents} /></div>)}</div>}
      </Panel>
      <Panel title="Recent transactions" action={<button className="text-sm font-medium text-primary" onClick={() => navigate('Transactions')}>View all</button>}>
        {!s.transactions.length ? <Empty>No transactions this month.</Empty> : <div className="divide-y divide-stone-100">{s.transactions.slice(0, 5).map(t => <div className="flex justify-between gap-3 py-3 text-sm" key={t.id}><div><p className="font-medium">{t.description}</p><p className="text-xs text-slate-500">{t.occurred_on} · {accountName(s, t.account_id)}</p></div><Cashflow kind={t.kind} amount={t.amount_cents} /></div>)}</div>}
      </Panel>
      <Panel title="Unpaid bills" action={<button className="text-sm font-medium text-primary" onClick={() => navigate('Bills')}>View bills</button>}>
        {!due.length ? <Empty>No unpaid bills for this month.</Empty> : due.slice(0, 5).map(b => <div key={b.id} className="flex justify-between gap-2 border-b border-stone-100 py-3 text-sm"><div><p className="font-medium">{b.name}</p><p className="text-xs text-slate-500">Due {b.due_date}</p></div><span className="font-semibold">{money(b.amount_cents)}</span></div>)}
      </Panel>
    </div>
  </div>
}

export function Accounts({ s, save, remove }: PageProps) {
  const [editor, setEditor] = useState<{ value?: Account } | null>(null)
  const a = editor?.value
  return <><Panel title="Accounts" action={<Add onClick={() => setEditor({})}>Add account</Add>}>
    <p className="mb-5 text-sm text-slate-600">Balances use opening balances plus recorded activity. Personal ownership identifies who pays split expenses; all household members can see these accounts.</p>
    {!s.accounts.length ? <Empty>No accounts yet.</Empty> : <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">{s.accounts.map(a => <div key={a.id} className="rounded-xl border border-stone-200 p-4">
      <div className="flex items-center gap-3"><span className="rounded-lg bg-emerald-50 p-2 text-primary">{a.kind === 'credit' ? <CreditCard className="size-5" /> : <Landmark className="size-5" />}</span><div className="min-w-0 flex-1"><p className="truncate font-semibold">{a.name}</p><p className="text-xs text-slate-500">{titleCase(a.kind)} · {memberName(s, a.owner_id)}</p></div><Actions edit={() => setEditor({ value: a })} remove={() => remove('accounts', a.id)} /></div>
      <p className="mt-5 text-2xl font-semibold tabular-nums">{money(a.balance_cents)}</p><p className="mt-1 text-xs text-slate-500">Opening: {money(a.opening_cents)}</p>
    </div>)}</div>}
  </Panel>{editor && <Editor title={a ? 'Edit account' : 'Add account'} onClose={() => setEditor(null)} onSave={d => save('accounts', { id: a?.id || 0, name: str(d, 'name'), kind: str(d, 'kind'), owner_id: nullableID(d, 'owner'), opening_cents: cents(str(d, 'amount'), true) })}>
    <Input label="Account name" name="name" maxLength={100} defaultValue={a?.name} />
    <Select label="Type" name="kind" defaultValue={a?.kind || 'checking'}>{['checking', 'savings', 'credit', 'cash', 'other'].map(k => <option key={k} value={k}>{titleCase(k)}</option>)}</Select>
    <Select label="Ownership" name="owner" defaultValue={a?.owner_id || 0}><option value={0}>Shared / joint</option><MemberOptions s={s} /></Select>
    <Amount label="Opening balance ($)" value={dollars(a?.opening_cents || 0)} negative />
    <p className="text-xs text-slate-500">Enter outstanding credit card debt as a negative balance. Don't import transactions already included in the opening balance.</p>
  </Editor>}</>
}
export function IncomePage({ s, save, remove }: PageProps) {
  const [editor, setEditor] = useState<{ value?: Income } | null>(null)
  const a = editor?.value
  return <div className="space-y-5"><Panel title="Planned income" action={<Add onClick={() => setEditor({})}>Add income source</Add>}>
    <p className="mb-5 text-sm text-slate-600">Enter after-tax monthly income for each member. These amounts determine income-based expense splits. Record actual deposits separately under Transactions.</p>
    <div className="mb-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">{s.members.map(m => <div key={m.user_id} className="rounded-xl border border-stone-200 p-4"><p className="font-semibold">{m.username}</p><p className="mt-2 text-2xl font-semibold">{money(m.income_cents)}</p><p className="text-sm text-slate-500">{s.summary.planned_income_cents ? (100 * m.income_cents / s.summary.planned_income_cents).toFixed(1) : '0'}% of planned household income</p></div>)}</div>
    {s.incomes.length ? <DataTable headings={['Source', 'Member', 'Amount', '']} >{s.incomes.map(i => <tr key={i.id}><TD>{i.name}</TD><TD>{memberName(s, i.user_id)}</TD><TD>{money(i.amount_cents)}</TD><TD><Actions edit={() => setEditor({ value: i })} remove={() => remove('incomes', i.id)} /></TD></tr>)}</DataTable> : <Empty>No planned income for {monthLabel(s.month)}.</Empty>}
  </Panel>{editor && <Editor title={a ? 'Edit income source' : 'Add income source'} onClose={() => setEditor(null)} onSave={d => save('incomes', { id: a?.id || 0, name: str(d, 'name'), user_id: id(d, 'user'), month: s.month, amount_cents: cents(str(d, 'amount')) })}>
    <Input label="Income source" name="name" defaultValue={a?.name} maxLength={100} /><Select label="Member" name="user" defaultValue={a?.user_id || s.members[0]?.user_id}><MemberOptions s={s} /></Select><Amount value={a ? dollars(a.amount_cents) : undefined} />
  </Editor>}</div>
}
export function Budgets({ s, save, remove }: PageProps) {
  const [budget, setBudget] = useState<{ value?: Budget } | null>(null)
  const [category, setCategory] = useState<{ value?: Category } | null>(null)
  const b = budget?.value, c = category?.value
  return <div className="space-y-5"><Panel title={'Monthly limits'} action={<Add onClick={() => setBudget({})} disabled={!s.categories.length}>Add budget</Add>}>
    <div className="mb-5 grid gap-4 sm:grid-cols-3"><div className="rounded-xl bg-stone-50 p-4"><p className="text-sm text-slate-500">Allocated</p><p className="mt-1 text-xl font-semibold">{money(s.summary.budget_cents)}</p></div><div className="rounded-xl bg-stone-50 p-4"><p className="text-sm text-slate-500">Budgeted spending</p><p className="mt-1 text-xl font-semibold">{money(s.summary.budget_spent_cents)}</p></div><div className="rounded-xl bg-stone-50 p-4"><p className="text-sm text-slate-500">Remaining</p><p className="mt-1 text-xl font-semibold">{money(s.summary.budget_cents - s.summary.budget_spent_cents)}</p></div></div>
    {s.budgets.length ? <div className="divide-y divide-stone-100">{s.budgets.map(b => <div key={b.id} className="flex items-center gap-4 py-4"><div className="min-w-0 flex-1"><div className="mb-2 flex flex-wrap items-center justify-between gap-2"><p className="font-medium">{b.name}</p><p className="text-sm text-slate-500">{money(b.spent_cents)} of {money(b.amount_cents)}</p></div><Progress value={b.spent_cents} maximum={b.amount_cents} /></div><span className={'min-w-24 text-right text-sm font-semibold ' + (b.spent_cents > b.amount_cents ? 'text-red-700' : 'text-primary')}>{money(b.amount_cents - b.spent_cents)}</span><Actions edit={() => setBudget({ value: b })} remove={() => remove('budgets', b.id)} /></div>)}</div> : <Empty>Set your first spending limit for this month.</Empty>}
    <p className="mt-4 text-sm text-slate-500">Spending outside budgeted categories: {money(s.summary.expense_cents - s.summary.budget_spent_cents)}</p>
  </Panel><Panel title="Categories" action={<Add onClick={() => setCategory({})}>Add category</Add>}><div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">{s.categories.map(c => <div key={c.id} className="flex items-center justify-between rounded-lg border border-stone-200 px-3 py-2 text-sm">{c.name}<Actions edit={() => setCategory({ value: c })} remove={() => remove('categories', c.id)} /></div>)}</div></Panel>
  {budget && <Editor title={b ? 'Edit budget' : 'Add budget'} onClose={() => setBudget(null)} onSave={d => save('budgets', { id: b?.id || 0, category_id: id(d, 'category'), month: s.month, amount_cents: cents(str(d, 'amount')) })}><Select label="Category" name="category" defaultValue={b?.category_id}><CategoryOptions s={s} /></Select><Amount label="Monthly limit ($)" value={b ? dollars(b.amount_cents) : undefined} /></Editor>}
  {category && <Editor title={c ? 'Edit category' : 'Add category'} onClose={() => setCategory(null)} onSave={d => save('categories', { id: c?.id || 0, name: str(d, 'name') })}><Input label="Category name" name="name" defaultValue={c?.name} maxLength={80}/></Editor>}</div>
}

function TransactionEditor({ s, t, close, save }: { s: State; t?: Transaction; close: () => void; save: PageProps['save'] }) {
  const [kind, setKind] = useState<Transaction['kind']>(t?.kind || 'expense')
  const [account, setAccount] = useState(t?.account_id || s.accounts[0]?.id || 0)
  const [split, setSplit] = useState<Transaction['split_method']>(t?.split_method || 'none')
  const owner = s.accounts.find(a => a.id === account)?.owner_id ?? null
  const splitAllowed = kind === 'expense' && owner !== null && s.members.filter(m => m.active).length > 1 && s.members.some(m => m.user_id === owner && m.active)
  async function submit(d: FormData) {
    const method = splitAllowed ? split : 'none'
    const weights: Record<string, number> = {}
    if (method === 'custom') {
      for (const m of s.members.filter(m => m.active)) weights[m.user_id] = cents(str(d, 'weight_' + m.user_id), true)
      if (Object.values(weights).some(v => v < 0 || v > 10000) || Object.values(weights).reduce((a, b) => a + b, 0) !== 10000) throw new Error('Custom percentages must add up to 100%.')
    }
    await save('transactions', {
      id: t?.id || 0, kind, account_id: account, to_account_id: kind === 'transfer' ? nullableID(d, 'destination') : null,
      category_id: kind === 'expense' ? nullableID(d, 'category') : null, occurred_on: str(d, 'date'), description: str(d, 'description'),
      amount_cents: cents(str(d, 'amount')), split_method: method, paid_by: method !== 'none' ? owner : null, weights,
    })
  }
  return <Editor title={t ? 'Edit transaction' : 'Add transaction'} onClose={close} onSave={submit}>
    <Select label="Type" value={kind} onChange={e => { setKind(e.target.value as Transaction['kind']); setSplit('none') }}><option value="expense">Expense</option><option value="income">Income</option><option value="transfer">Transfer</option></Select>
    <Input label="Description" name="description" defaultValue={t?.description} maxLength={200} />
    <Input label="Date" name="date" type="date" defaultValue={t?.occurred_on || dateFor(s)} />
    <Amount value={t ? dollars(t.amount_cents) : undefined} />
    <Select label={kind === 'transfer' ? 'From account' : 'Account'} value={account} onChange={e => { setAccount(Number(e.target.value)); setSplit('none') }}><AccountOptions s={s} /></Select>
    {kind === 'transfer' && <Select label="To account" name="destination" defaultValue={t?.to_account_id || ''}><option value="" disabled>Choose destination</option>{s.accounts.filter(a => a.id !== account).map(a => <option key={a.id} value={a.id}>{a.name}</option>)}</Select>}
    {kind === 'expense' && <Select label="Category" name="category" defaultValue={t?.category_id || 0}><option value={0}>Uncategorized</option><CategoryOptions s={s} /></Select>}
    {splitAllowed && <><Select label="Expense splitting" value={split} onChange={e => setSplit(e.target.value as Transaction['split_method'])}><option value="none">No reimbursement</option><option value="equal">Equal split</option><option value="income">By monthly income</option><option value="custom">Custom percentages</option></Select>
    {split !== 'none' && <p className="text-sm text-slate-500">Paid by {memberName(s, owner)}. {t ? 'Saving recalculates allocations using current split weights.' : 'The calculated amount per member is saved with this expense.'}</p>}
    {split === 'custom' && s.members.filter(m => m.active).map(m => <Input key={m.user_id} label={m.username + ' (%)'} name={'weight_' + m.user_id} inputMode="decimal" defaultValue={t?.weights?.[m.user_id] !== undefined ? dollars(t.weights[m.user_id]) : '0.00'} />)}</>}
    {kind === 'expense' && !splitAllowed && <p className="text-sm text-slate-500">A split needs at least two members and a personal account. Joint-account spending does not create reimbursement debt.</p>}
  </Editor>
}
function CSVEditor({ s, close, save }: { s: State; close: () => void; save: PageProps['save'] }) {
  const [csv, setCSV] = useState('')
  const [fileError, setFileError] = useState('')
  async function loadFile(file?: File) {
    if (!file) return
    if (file.size > 256 * 1024) { setFileError('CSV must be under 256 KiB.'); return }
    try { setCSV(await file.text()); setFileError('') } catch { setFileError('Unable to read CSV file.') }
  }
  function template() {
    const url = URL.createObjectURL(new Blob(['date,description,amount,category\n' + dateFor(s) + ',Example grocery purchase,-45.67,Groceries\n'], { type: 'text/csv' }))
    const a = document.createElement('a'); a.href = url; a.download = 'commoncents-import-template.csv'; a.click(); URL.revokeObjectURL(url)
  }
  return <Editor title="Import CSV transactions" onClose={close} submitText="Import transactions" onSave={async d => { if (!csv.trim()) throw new Error('Select or paste a CSV file.'); await save('import', { account_id: id(d, 'account'), csv }) }}>
    <Select label="Destination account" name="account"><AccountOptions s={s} /></Select><p className="text-sm text-slate-600">Format: date,description,amount,category. Positive amounts are income, negative amounts are expenses. Use YYYY-MM-DD dates and existing category names (blank for income). Imports are unsplit.</p>
    <button type="button" onClick={template} className="inline-flex items-center gap-2 text-sm font-medium text-primary"><Download className="size-4" /> Download template</button>
    <Input label="CSV file" type="file" accept=".csv,text/csv" required={false} onChange={e => { void loadFile(e.target.files?.[0]) }} />
    {fileError && <p role="alert" className="text-sm text-red-700">{fileError}</p>}
    <label className="block space-y-1.5 text-sm font-medium"><span>Review or paste CSV</span><textarea className={inputClass + ' h-36 font-mono text-xs'} value={csv} onChange={e => setCSV(e.target.value)} placeholder="date,description,amount,category" required /></label>
    <p className="text-xs text-slate-500">Maximum 1,000 transactions. Review dates and overlaps before importing; identical files are rejected, but overlapping exports may contain duplicates.</p>
  </Editor>
}
export function Transactions({ s, save, remove }: PageProps) {
  const [editor, setEditor] = useState<{ value?: Transaction } | null>(null)
  const [importing, setImporting] = useState(false), [search, setSearch] = useState(''), [kind, setKind] = useState('all')
  const visible = s.transactions.filter(t => (kind === 'all' || t.kind === kind) && t.description.toLowerCase().includes(search.toLowerCase()))
  return <><Panel title="Transactions" action={<div className="flex flex-wrap gap-2"><Button variant="outline" disabled={!s.accounts.length} onClick={() => setImporting(true)} className="gap-2"><Upload className="size-4" />Import CSV</Button><Add disabled={!s.accounts.length} onClick={() => setEditor({})}>Add transaction</Add></div>}>
    {!s.accounts.length && <p className="mb-4 text-sm text-slate-600">Create an account before entering transactions.</p>}
    <div className="mb-4 grid gap-2 sm:grid-cols-[1fr_180px]"><input aria-label="Search transactions" className={inputClass} value={search} onChange={e => setSearch(e.target.value)} placeholder="Search descriptions" /><select aria-label="Transaction type" className={inputClass} value={kind} onChange={e => setKind(e.target.value)}><option value="all">All types</option><option value="expense">Expenses</option><option value="income">Income</option><option value="transfer">Transfers</option></select></div>
    {!visible.length ? <Empty>No matching transactions.</Empty> : <DataTable headings={['Date', 'Description', 'Account', 'Category', 'Amount', '']} >{visible.map(t => <tr key={t.id}><TD className="whitespace-nowrap text-slate-500">{t.occurred_on}</TD><TD><p className="font-medium">{t.description}</p>{t.split_method !== 'none' && <p className="text-xs text-primary">{titleCase(t.split_method)} split</p>}{t.bill_id && <p className="text-xs text-slate-500">Bill payment</p>}</TD><TD>{accountName(s, t.account_id)}{t.to_account_id && <p className="text-xs text-slate-500">→ {accountName(s, t.to_account_id)}</p>}</TD><TD>{s.categories.find(c => c.id === t.category_id)?.name || '—'}</TD><TD><Cashflow kind={t.kind} amount={t.amount_cents} /></TD><TD><Actions edit={t.bill_id ? undefined : () => setEditor({ value: t })} remove={() => remove('transactions', t.id)} /></TD></tr>)}</DataTable>}
  </Panel>{editor && <TransactionEditor s={s} t={editor.value} close={() => setEditor(null)} save={save} />}{importing && <CSVEditor s={s} close={() => setImporting(false)} save={save} />}</>
}

function BillPaymentEditor({ s, payment, close, save }: { s: State; payment: Bill; close: () => void; save: PageProps['save'] }) {
  const [method, setMethod] = useState<Transaction['split_method']>('none')
  const owner = s.accounts.find(a => a.id === payment.account_id)?.owner_id
  const active = s.members.filter(m => m.active)
  const canSplit = active.length > 1 && active.some(m => m.user_id === owner)
  return <Editor title={'Record payment: ' + payment.name} onClose={close} onSave={async d => {
    const weights: Record<string, number> = {}
    if (method === 'custom') {
      for (const m of active) weights[m.user_id] = cents(str(d, 'weight_' + m.user_id), true)
      if (Object.values(weights).some(v => v < 0 || v > 10000) || Object.values(weights).reduce((a,b) => a+b,0) !== 10000) throw new Error('Custom percentages must add up to 100%.')
    }
    await save('bill-payment', { id: payment.id, month: s.month, occurred_on: str(d, 'date'), amount_cents: cents(str(d, 'amount')), split_method: method, weights })
  }} submitText="Record expense">
    <Input label="Paid on" name="date" type="date" defaultValue={dateFor(s)} /><Amount value={dollars(payment.amount_cents)} />
    {canSplit && <><Select label="Expense splitting" value={method} onChange={e => setMethod(e.target.value as Transaction['split_method'])}><option value="none">No reimbursement</option><option value="equal">Equal split</option><option value="income">By monthly income</option><option value="custom">Custom percentages</option></Select>
    {method === 'custom' && active.map(m => <Input key={m.user_id} label={m.username + ' (%)'} name={'weight_' + m.user_id} inputMode="decimal" defaultValue="0.00" />)}</>}
    <p className="text-sm text-slate-600">This creates an expense from {accountName(s, payment.account_id)}. Delete the expense to undo the recorded payment.</p>
  </Editor>
}
export function Bills({ s, save, remove }: PageProps) {
  const [editor, setEditor] = useState<{ value?: Bill } | null>(null)
  const [payment, setPayment] = useState<Bill | null>(null)
  const b = editor?.value
  return <><Panel title="Recurring bills" action={<Add disabled={!s.accounts.length} onClick={() => setEditor({})}>Add recurring bill</Add>}>
    <p className="mb-5 text-sm text-slate-600">Track monthly obligations and record a payment once per bill each month. Payments create expense transactions; nothing is automatically debited.</p>
    {s.bills.length ? <DataTable headings={['Bill', 'Due date', 'Amount', 'Status', '']} >{s.bills.map(b => <tr key={b.id}><TD><p className="font-medium">{b.name}</p><p className="text-xs text-slate-500">{accountName(s, b.account_id)}</p></TD><TD className="whitespace-nowrap">{b.due ? b.due_date : '—'}</TD><TD>{money(b.amount_cents)}</TD><TD><span className={'rounded-full px-2 py-1 text-xs font-medium ' + (b.paid ? 'bg-emerald-50 text-primary' : b.due ? 'bg-amber-50 text-amber-800' : 'bg-stone-100 text-slate-500')}>{b.paid ? 'Paid' : b.due ? 'Unpaid' : b.active ? 'Not started' : 'Inactive'}</span></TD><TD><div className="flex items-center justify-end gap-2">{b.due && !b.paid && <Button variant="outline" onClick={() => setPayment(b)} className="whitespace-nowrap text-xs">Record payment</Button>}<Actions edit={() => setEditor({ value: b })} remove={() => remove('bills', b.id)} /></div></TD></tr>)}</DataTable> : <Empty>{s.accounts.length ? 'No recurring bills yet.' : 'Add an account first.'}</Empty>}
  </Panel>{editor && <Editor title={b ? 'Edit recurring bill' : 'Add recurring bill'} onClose={() => setEditor(null)} onSave={d => save('bills', { id: b?.id || 0, name: str(d, 'name'), account_id: id(d, 'account'), category_id: nullableID(d, 'category'), amount_cents: cents(str(d, 'amount')), due_day: id(d, 'day'), start_month: str(d, 'start'), active: str(d, 'active') === 'true' })}>
    <Input label="Bill name" name="name" maxLength={100} defaultValue={b?.name} /><Amount value={b ? dollars(b.amount_cents) : undefined} />
    <Select label="Account" name="account" defaultValue={b?.account_id}><AccountOptions s={s} /></Select><Select label="Category" name="category" defaultValue={b?.category_id || 0}><option value={0}>Uncategorized</option><CategoryOptions s={s} /></Select>
    <Input label="Due day of month" name="day" type="number" min={1} max={31} defaultValue={b?.due_day || 1} /><Input label="Starts in" name="start" type="month" defaultValue={b?.start_month || s.month} /><Select label="Status" name="active" defaultValue={String(b?.active ?? true)}><option value="true">Active</option><option value="false">Inactive</option></Select>
    <p className="text-xs text-slate-500">A due day beyond the end of a month becomes its last day. Bills with recorded payments can be deactivated rather than deleted.</p>
  </Editor>}{payment && <BillPaymentEditor s={s} payment={payment} close={() => setPayment(null)} save={save} />}</>
}
export function Splits({ s, save, remove }: PageProps) {
  const [payment, setPayment] = useState<ReturnType<typeof settlementsFor>[number] | null>(null)
  const suggestions = settlementsFor(s.members)
  return <div className="space-y-5"><Panel title="Outstanding balances"><p className="mb-5 text-sm text-slate-600">Balances include all recorded split expenses and settlements, regardless of the selected month.</p>
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">{s.members.map(m => <div key={m.user_id} className="rounded-xl border border-stone-200 p-4"><p className="font-medium">{m.username}</p><p className={'mt-2 text-2xl font-semibold ' + (m.net_cents < 0 ? 'text-amber-700' : 'text-primary')}>{money(Math.abs(m.net_cents))}</p><p className="text-sm text-slate-500">{m.net_cents < 0 ? 'Owes' : m.net_cents > 0 ? 'Should receive' : 'Settled up'}</p></div>)}</div>
    <h3 className="mb-3 mt-6 font-semibold">Suggested settlements</h3>
    {!suggestions.length ? <Empty>All balances are settled. Split a personal-account expense to get started.</Empty> : <div className="divide-y divide-stone-100">{suggestions.map(p => <div key={p.from_user_id + '-' + p.to_user_id} className="flex flex-wrap items-center justify-between gap-3 py-3"><p className="text-sm"><strong>{memberName(s, p.from_user_id)}</strong> pays <strong>{memberName(s, p.to_user_id)}</strong> <strong className="text-primary">{money(p.amount_cents)}</strong></p><Button variant="outline" onClick={() => setPayment(p)}>Record settlement</Button></div>)}</div>}
  </Panel><Panel title="Split expenses this month">{s.transactions.some(t => t.split_method !== 'none') ? <DataTable headings={['Expense', 'Paid by', 'Total', 'Allocations']}>{s.transactions.filter(t => t.split_method !== 'none').map(t => <tr key={t.id}><TD><p className="font-medium">{t.description}</p><p className="text-xs text-slate-500">{t.occurred_on} · {titleCase(t.split_method)}</p></TD><TD>{memberName(s, t.paid_by)}</TD><TD>{money(t.amount_cents)}</TD><TD>{t.allocations.map(a => <p key={a.user_id} className="whitespace-nowrap text-sm">{memberName(s, a.user_id)}: {money(a.amount_cents)}</p>)}</TD></tr>)}</DataTable> : <Empty>No split expenses this month.</Empty>}</Panel>
  <Panel title="Settlement history">{s.settlements.length ? <DataTable headings={['Date', 'From', 'To', 'Amount', 'Note', '']}>{s.settlements.map((p: Settlement) => <tr key={p.id}><TD>{p.occurred_on}</TD><TD>{memberName(s, p.from_user_id)}</TD><TD>{memberName(s, p.to_user_id)}</TD><TD>{money(p.amount_cents)}</TD><TD>{p.note}</TD><TD><Actions remove={() => remove('settlements', p.id)} /></TD></tr>)}</DataTable> : <Empty>No settlements recorded in this month.</Empty>}</Panel>
  {payment && <Editor title="Record settlement" onClose={() => setPayment(null)} onSave={d => save('settlements', { ...payment, occurred_on: str(d, 'date'), amount_cents: cents(str(d, 'amount')), note: str(d, 'note') })}>
    <p className="text-sm"><strong>{memberName(s, payment.from_user_id)}</strong> pays <strong>{memberName(s, payment.to_user_id)}</strong>. Record only once money has actually changed hands.</p><Input label="Date" name="date" type="date" defaultValue={dateFor(s)} /><Amount value={dollars(payment.amount_cents)} /><Input label="Note (optional)" name="note" required={false} maxLength={200} />
    <p className="text-xs text-slate-500">Settlements clear interpersonal debt, not account balances. Record the corresponding account transfer separately if both accounts are tracked.</p>
  </Editor>}</div>
}
export function Reports({ s }: { s: State }) {
  return <div className="space-y-5"><div className="grid gap-5 lg:grid-cols-2"><Panel title="Cash flow · last six months"><TrendChart s={s} /></Panel><Panel title="Spending breakdown"><Spending s={s} /></Panel></div>
    <Panel title="Income and expenses by month"><DataTable headings={['Month', 'Income', 'Expenses', 'Net cash flow']}>{s.trends.map(t => <tr key={t.month}><TD>{monthLabel(t.month)}</TD><TD>{money(t.income_cents)}</TD><TD>{money(t.expense_cents)}</TD><TD className={t.income_cents < t.expense_cents ? 'text-red-700' : 'text-primary'}>{money(t.income_cents - t.expense_cents)}</TD></tr>)}</DataTable></Panel>
    <Panel title="Budget vs actual">{s.budgets.length ? <DataTable headings={['Category', 'Budget', 'Actual', 'Remaining']}>{s.budgets.map(b => <tr key={b.id}><TD>{b.name}</TD><TD>{money(b.amount_cents)}</TD><TD>{money(b.spent_cents)}</TD><TD className={b.spent_cents > b.amount_cents ? 'text-red-700' : 'text-primary'}>{money(b.amount_cents - b.spent_cents)}</TD></tr>)}</DataTable> : <Empty>No category budgets for this month.</Empty>}</Panel>
  </div>
}
export function HouseholdSettings({ s, save }: PageProps) {
  const [edit, setEdit] = useState<'name' | 'member' | null>(null)
  const [accessError, setAccessError] = useState('')
  const [accessBusy, setAccessBusy] = useState(false)
  async function changeAccess(member: State['members'][number]) {
    if (!confirm(member.active ? 'Revoke this member’s access? Historical financial records will be retained.' : 'Restore this member’s access to all household records?')) return
    setAccessBusy(true); setAccessError('')
    try { await save('member-access', { user_id: member.user_id, active: !member.active }) } catch(e) { setAccessError((e as Error).message) } finally { setAccessBusy(false) }
  }
  const owner = s.household.role === 'owner'
  return <><Panel title="Household settings" action={owner && <Button variant="outline" onClick={() => setEdit('name')}>Rename</Button>}>
    <div className="mb-6 flex flex-wrap justify-between rounded-xl bg-stone-50 p-4"><div><p className="font-semibold">{s.household.name}</p><p className="text-sm text-slate-500">USD · US Dollar</p></div><span className="text-sm text-slate-600">Your role: {s.household.role}</span></div>
    <div className="mb-3 flex items-center justify-between gap-3"><h3 className="font-semibold">Members</h3>{owner && <Add onClick={() => setEdit('member')}>Add member</Add>}</div><div className="divide-y divide-stone-100">{s.members.map(m => <div className="flex items-center justify-between gap-3 py-3 text-sm" key={m.user_id}><span className="font-medium">{m.username}</span><div className="flex items-center gap-2"><span className="rounded-full bg-stone-100 px-3 py-1 capitalize">{m.active ? m.role : "Access revoked"}</span>{owner && m.role === "member" && <Button variant="outline" disabled={accessBusy} onClick={() => void changeAccess(m)} className="text-xs">{m.active ? "Revoke" : "Restore"}</Button>}</div></div>)}</div>{accessError && <p role="alert" className="mt-3 text-sm text-red-700">{accessError}</p>}
    <p className="mt-4 text-sm text-slate-500">Household members share visibility and editing access to household financial records. Only the owner can add or revoke members or rename the household. Invite only people you trust.</p>
  </Panel>{edit && <Editor title={edit === 'name' ? 'Rename household' : 'Add existing user'} onClose={() => setEdit(null)} onSave={d => save(edit === 'name' ? 'settings' : 'members', edit === 'name' ? { name: str(d, 'name') } : { username: str(d, 'username') })}>
    {edit === 'name' ? <Input label="Household name" name="name" defaultValue={s.household.name} maxLength={100} /> : <><Input label="Exact username" name="username" maxLength={32} /><p className="text-sm text-slate-600">An app administrator must first create the user's account in Settings. Adding them grants access to this household.</p></>}
  </Editor>}</>
}
