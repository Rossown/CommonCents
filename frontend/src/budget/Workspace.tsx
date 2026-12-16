import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { BarChart3, CalendarDays, ChevronDown, CircleDollarSign, CreditCard, House, LayoutDashboard, List, LogOut, Plus, ReceiptText, Settings, Users, Wallet } from 'lucide-react'
import { Button } from '../components/ui/button'
import { APIError, currentMonth, monthLabel, request, type Household, type State } from './model'
import { Accounts, Bills, Budgets, Dashboard, HouseholdSettings, IncomePage, Reports, Splits, Transactions } from './pages'
import { Editor, Input, Notice, str, inputClass } from './ui'

const nav = [
  ['Dashboard', LayoutDashboard], ['Transactions', List], ['Accounts', CreditCard], ['Income', CircleDollarSign],
  ['Budgets', Wallet], ['Bills', ReceiptText], ['Expense splits', Users], ['Reports', BarChart3], ['Settings', Settings],
] as const

export function Workspace({ user, accountSettings, onSignOut, onUnauthorized }: { user: { id: number; username: string }; accountSettings: ReactNode; onSignOut: () => Promise<void>; onUnauthorized: () => void }) {
  const [households, setHouseholds] = useState<Household[]>([])
  const [selected, setSelected] = useState(0), [month, setMonth] = useState(currentMonth), [page, setPage] = useState('Dashboard')
  const [snapshot, setSnapshot] = useState<State | null>(null), [reload, setReload] = useState(0)
  const [loading, setLoading] = useState(true), [error, setError] = useState(''), [creating, setCreating] = useState(false), [deleting, setDeleting] = useState(false)
  const [householdError, setHouseholdError] = useState('')
  const handleError = useCallback((e: unknown) => {
    if (e instanceof APIError && e.status === 401) onUnauthorized()
    else setError((e as Error).message)
  }, [onUnauthorized])
  useEffect(() => {
    let alive = true
    request<Household[]>('').then(h => {
      if (!alive) return
      setHouseholds(h); setSelected(prev => h.some(x => x.id === prev) ? prev : h[0]?.id || 0)
      setHouseholdError('')
    }).catch(e => { if (!alive) return; if (e instanceof APIError && e.status === 401) onUnauthorized(); else setHouseholdError(e.message) })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
  }, [reload, onUnauthorized])
  useEffect(() => {
    let alive = true
    if (selected) request<State>('/' + selected + '/state?month=' + encodeURIComponent(month)).then(s => { if (alive) { setSnapshot(s); setError('') } }).catch(e => { if (alive) { setSnapshot(null); handleError(e) } })
    return () => { alive = false }
  }, [selected, month, reload, handleError])
  // Never render a previous household/month while its replacement is loading.
  const s = snapshot?.household.id === selected && snapshot.month === month ? snapshot : null
  const selectedHousehold = households.find(h => h.id === selected)
  async function save(resource: string, body: object) {
    try { await request('/' + selected + '/' + resource, 'POST', body); setReload(v => v + 1); setError('') }
    catch (e) { if (e instanceof APIError && e.status === 401) onUnauthorized(); throw e }
  }
  async function remove(resource: string, id: number) {
    if (deleting || !confirm('Delete this record? This changes household financial totals and cannot be undone.')) return
    setDeleting(true)
    try { await request('/' + selected + '/' + resource + '/' + id, 'DELETE'); setReload(v => v + 1); setError('') }
    catch (e) { handleError(e) } finally { setDeleting(false) }
  }
  async function createHousehold(name: string) {
    try {
      const h = await request<Household>('', 'POST', { name })
      setHouseholds(previous => [...previous, h]); setSelected(h.id); setPage('Dashboard'); setReload(v => v + 1)
    } catch (e) { if (e instanceof APIError && e.status === 401) onUnauthorized(); throw e }
  }
  function select(id: number) { setSelected(id); setError(''); setPage('Dashboard') }
  const props = s ? { s, save, remove: (resource: string, id: number) => { void remove(resource, id) } } : null
  function renderPage() {
    if (page === 'Settings') return <div className="space-y-5">{props && <HouseholdSettings {...props} />}{accountSettings}</div>
    if (!props) return null
    switch (page) {
      case 'Dashboard': return <Dashboard s={props.s} navigate={setPage} />
      case 'Accounts': return <Accounts {...props} />
      case 'Transactions': return <Transactions {...props} />
      case 'Income': return <IncomePage {...props} />
      case 'Budgets': return <Budgets {...props} />
      case 'Bills': return <Bills {...props} />
      case 'Expense splits': return <Splits {...props} />
      case 'Reports': return <Reports s={props.s} />
      default: return null
    }
  }
  return <div className="min-h-screen bg-[#f7f8f5] text-[#243831]">
    <aside className="fixed inset-y-0 left-0 z-20 hidden w-64 flex-col border-r border-[#d9e2db] bg-[#133c30] px-4 py-6 text-white lg:flex">
      <div className="mb-9 flex items-center gap-3 px-2"><div className="rounded-xl bg-[#367a5f] p-2.5"><Wallet className="size-6" /></div><span className="text-lg font-bold tracking-tight">CommonCents</span></div>
      <nav aria-label="Main navigation" className="space-y-1">{nav.map(([name, Icon]) => <button key={name} onClick={() => setPage(name)} disabled={!selected && name !== 'Settings'} className={'flex w-full items-center gap-3 rounded-lg px-3 py-3 text-left text-sm font-medium transition-colors disabled:opacity-35 ' + (page === name ? 'bg-[#2c624f] text-white' : 'text-[#bcd2c5] hover:bg-[#245242] hover:text-white')} aria-current={page === name ? 'page' : undefined}><Icon className="size-[19px]" />{name}</button>)}</nav>
      <div className="mt-auto border-t border-[#3c6757] pt-4"><div className="mb-3 flex items-center gap-3 px-2"><div className="flex size-9 items-center justify-center rounded-full bg-[#367a5f] text-sm font-semibold uppercase">{user.username.slice(0, 2)}</div><div className="min-w-0"><p className="truncate text-sm font-semibold">{user.username}</p><p className="text-xs text-[#bcd2c5]">{selectedHousehold?.role || 'Account'}</p></div></div><button onClick={() => { void onSignOut().catch(handleError) }} className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-sm text-[#bcd2c5] hover:bg-[#245242]"><LogOut className="size-4" />Sign out</button></div>
    </aside>
    <main className="lg:ml-64">
      <header className="border-b border-stone-200 bg-white px-4 py-4 sm:px-8">
        <div className="mx-auto flex max-w-[1500px] flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2"><span className="rounded-lg bg-emerald-50 p-2 text-primary"><House className="size-5" /></span>
            <div className="relative"><select aria-label="Household" value={selected} onChange={e => select(Number(e.target.value))} className="max-w-[220px] appearance-none rounded-lg border border-stone-200 bg-white py-2 pl-3 pr-8 text-sm font-medium"><option value={0} disabled>Select household</option>{households.map(h => <option key={h.id} value={h.id}>{h.name}</option>)}</select><ChevronDown className="pointer-events-none absolute right-2 top-2.5 size-4 text-slate-500" /></div>
            <button type="button" aria-label="Create household" title="Create household" className="rounded-lg border border-stone-200 p-2 hover:bg-stone-50" onClick={() => setCreating(true)}><Plus className="size-5" /></button>
          </div>
          <div className="flex items-center gap-2"><CalendarDays className="size-5 text-slate-500" /><input aria-label="Reporting month" type="month" min="1900-01" max="2200-12" value={month} onChange={e => { if (e.target.value) { setMonth(e.target.value); setError('') } }} className={inputClass + ' !w-auto !py-2'} /><button aria-label="Sign out" onClick={() => { void onSignOut().catch(handleError) }} className="rounded-lg p-2 lg:hidden"><LogOut className="size-5" /></button></div>
        </div>
        <nav aria-label="Main navigation" className="mt-4 flex gap-1 overflow-x-auto lg:hidden">{nav.map(([name, Icon]) => <button key={name} disabled={!selected && name !== 'Settings'} onClick={() => setPage(name)} className={'flex shrink-0 items-center gap-1 rounded-lg px-3 py-2 text-sm disabled:opacity-35 ' + (page === name ? 'bg-emerald-100 font-semibold text-primary' : 'text-slate-600')}><Icon className="size-4" />{name}</button>)}</nav>
      </header>
      <div className="mx-auto max-w-[1500px] px-4 py-6 sm:px-8 sm:py-8">
        <div className="mb-6"><h1 className="text-3xl font-semibold tracking-tight text-slate-900">{page === 'Dashboard' ? 'Overview' : page}</h1><p className="mt-1 text-sm text-slate-500">{page === 'Settings' ? 'Manage your household and account' : selectedHousehold ? monthLabel(month) : 'Your household workspace'}</p></div>
        {(error || householdError) && <div className="mb-5"><Notice>{error || householdError} <button className="underline" onClick={() => { setReload(v => v + 1); setError(''); setLoading(true) }}>Retry</button></Notice></div>}
        {loading ? <p role="status" className="text-sm text-slate-500">Loading households…</p> : !selected && page !== 'Settings' ? <div className="mx-auto mt-10 max-w-lg rounded-2xl border border-stone-200 bg-white p-8 text-center"><div className="mx-auto mb-5 w-fit rounded-2xl bg-emerald-50 p-4 text-primary"><House className="size-8" /></div><h2 className="text-2xl font-semibold">Create your household</h2><p className="my-4 text-sm leading-relaxed text-slate-600">Start a shared workspace for your accounts, budgets, and expense splitting. If you're joining someone else's household, ask its owner to add your username.</p><Button onClick={() => setCreating(true)}>Create household</Button><button className="mt-4 block w-full text-sm font-medium text-primary" onClick={() => setReload(v => v + 1)}>Refresh memberships</button></div> : !s && page !== 'Settings' ? <p role="status" className="text-sm text-slate-500">Loading financial data…</p> : <div key={selected + ':' + month + ':' + page}>{renderPage()}</div>}
      </div>
    </main>
    {creating && <Editor title="Create household" onClose={() => setCreating(false)} submitText="Create household" onSave={d => createHousehold(str(d, 'name'))}><Input label="Household name" name="name" placeholder="Our household" maxLength={100} /><p className="text-sm text-slate-500">US dollars (USD). You will be the household owner.</p></Editor>}
  </div>
}
