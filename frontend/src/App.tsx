import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { ArrowRight, CheckCircle2, LockKeyhole, Users, Wallet } from 'lucide-react'
import { Button } from './components/ui/button'
import { api } from './lib/auth-api'

type User = { id: number; username: string; email: string; role: 'admin' | 'member'; googleLinked: boolean }
type AuthStatus = { setupRequired: boolean; googleEnabled: boolean }


function Field({ label, name, type = 'text', autoComplete, minLength, maxLength, placeholder }: {
  label: string; name: string; type?: string; autoComplete?: string; minLength?: number; maxLength?: number; placeholder?: string
}) {
  return <label className="block space-y-2 text-sm font-medium">
    <span>{label}</span>
    <input className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5 text-base text-slate-900 outline-none transition focus:border-primary focus:ring-2 focus:ring-emerald-100"
      required name={name} type={type} autoComplete={autoComplete} minLength={minLength} maxLength={maxLength} placeholder={placeholder} />
  </label>
}

function Notice({ children, success = false }: { children: ReactNode; success?: boolean }) {
  return <p role={success ? 'status' : 'alert'} className={'rounded-lg px-4 py-3 text-sm ' + (success ? 'bg-emerald-50 text-emerald-800' : 'bg-red-50 text-red-800')}>{children}</p>
}

function AccountFields() {
  return <>
    <Field label="Username" name="username" autoComplete="username" minLength={3} maxLength={32} />
    <Field label="Email" name="email" type="email" autoComplete="email" maxLength={254} />
    <Field label="Password (at least 12 characters)" name="password" type="password" autoComplete="new-password" minLength={12} maxLength={1024} />
  </>
}

function SignIn({ status, onLogin }: { status: AuthStatus; onLogin: (u: User) => void }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setBusy(true); setError('')
    const data = Object.fromEntries(new FormData(e.currentTarget))
    try { onLogin(await api<User>(status.setupRequired ? 'setup' : 'login', data)) }
    catch (err) { setError((err as Error).message) }
    finally { setBusy(false) }
  }
  async function google() {
    setBusy(true); setError('')
    try { location.assign((await api<{ url: string }>('oidc/start', { link: false })).url) }
    catch (err) { setError((err as Error).message); setBusy(false) }
  }
  return <section className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-7 shadow-sm sm:p-9">
    <div className="mb-7">
      <h2 className="text-2xl font-semibold tracking-tight">{status.setupRequired ? 'Create your admin account' : 'Welcome back'}</h2>
      <p className="mt-2 text-sm leading-relaxed text-slate-600">
        {status.setupRequired ? 'First-time setup. Find the private setup token in the application logs or your configured SETUP_TOKEN.' : 'Sign in to your household workspace.'}
      </p>
    </div>
    <form onSubmit={submit} className="space-y-4">
      {status.setupRequired ? <>
        <Field label="Setup token" name="token" type="password" autoComplete="off" maxLength={1024} />
        <AccountFields />
      </> : <>
        <Field label="Username or email" name="identifier" autoComplete="username" maxLength={254} />
        <Field label="Password" name="password" type="password" autoComplete="current-password" maxLength={1024} />
      </>}
      {error && <Notice>{error}</Notice>}
      <Button type="submit" disabled={busy} className="w-full justify-center gap-2">{busy ? 'Please wait…' : status.setupRequired ? 'Create account' : 'Sign in'} <ArrowRight className="size-4" aria-hidden /></Button>
    </form>
    {!status.setupRequired && status.googleEnabled && <div className="mt-5 border-t border-slate-200 pt-5">
      <Button type="button" variant="outline" disabled={busy} className="w-full" onClick={google}>Sign in with Google</Button>
      <p className="mt-2 text-xs text-slate-500">Link Google from your account settings before signing in with it.</p>
    </div>}
  </section>
}

function UserManagement() {
  const [users, setUsers] = useState<User[]>([])
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => { api<User[]>('users').then(setUsers).catch(err => setError(err.message)) }, [])
  async function create(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    setError(''); setSuccess(''); setBusy(true)
    try {
      const user = await api<User>('users', Object.fromEntries(new FormData(form)))
      setUsers(previous => [...previous, user]); form.reset(); setSuccess('Account created.')
    } catch (err) { setError((err as Error).message) }
    finally { setBusy(false) }
  }
  return <section className="rounded-xl border border-slate-200 bg-white p-6">
    <h2 className="flex items-center gap-2 text-lg font-semibold"><Users className="size-5" aria-hidden /> Users</h2>
    <div className="mt-4 divide-y divide-slate-100">
      {users.map(user => <div key={user.id} className="flex items-center justify-between gap-3 py-3">
        <div className="min-w-0"><p className="font-medium">{user.username}</p><p className="break-all text-sm text-slate-500">{user.email}</p></div>
        <span className="rounded-full bg-slate-100 px-3 py-1 text-xs capitalize">{user.role}</span>
      </div>)}
    </div>
    <form className="mt-5 space-y-4 border-t border-slate-200 pt-5" onSubmit={create}>
      <h3 className="font-semibold">Add a user</h3>
      <AccountFields />
      <label className="block space-y-2 text-sm font-medium"><span>Role</span><select name="role" className="w-full rounded-lg border border-slate-300 bg-white p-2.5"><option value="member">Member</option><option value="admin">Administrator</option></select></label>
      {error && <Notice>{error}</Notice>}
      {success && <Notice success>{success}</Notice>}
      <Button type="submit" disabled={busy}>{busy ? 'Creating…' : 'Create user'}</Button>
    </form>
  </section>
}

function Account({ user, status, onLogout }: { user: User; status: AuthStatus; onLogout: () => void }) {
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')
  const [busy, setBusy] = useState(false)
  async function changePassword(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    setError(''); setSuccess(''); setBusy(true)
    try { await api('password', Object.fromEntries(new FormData(form))); form.reset(); setSuccess('Password changed. Other sessions were revoked.') }
    catch (err) { setError((err as Error).message) }
    finally { setBusy(false) }
  }
  async function link() {
    setError(''); setBusy(true)
    try { location.assign((await api<{ url: string }>('oidc/start', { link: true })).url) }
    catch (err) { setError((err as Error).message); setBusy(false) }
  }
  async function logout() {
    setError(''); setBusy(true)
    try { await api('logout', {}); onLogout() }
    catch (err) { setError((err as Error).message); setBusy(false) }
  }
  return <div className="mx-auto w-full max-w-4xl">
    <div className="mb-7 flex flex-wrap items-center justify-between gap-4">
      <div><h2 className="text-3xl font-semibold tracking-tight">Hello, {user.username}</h2><p className="mt-1 text-slate-600">{user.email}</p></div>
      <Button variant="outline" disabled={busy} onClick={logout}>Sign out</Button>
    </div>
    <div className="grid items-start gap-5 md:grid-cols-2">
      <section className="rounded-xl border border-slate-200 bg-white p-6">
        <h2 className="flex items-center gap-2 text-lg font-semibold"><LockKeyhole className="size-5" aria-hidden /> Account security</h2>
        {status.googleEnabled && <div className="my-5 rounded-lg bg-slate-50 p-4">
          {user.googleLinked ? <p className="flex gap-2 text-sm font-medium text-primary"><CheckCircle2 className="size-4" aria-hidden /> Google account linked</p> :
            <><p className="mb-3 text-sm text-slate-600">Connect the Google account matching {user.email}.</p><Button variant="outline" disabled={busy} onClick={link}>Link Google account</Button></>}
        </div>}
        <form onSubmit={changePassword} className="mt-5 space-y-4">
          <Field label="Current password" name="currentPassword" type="password" autoComplete="current-password" maxLength={1024} />
          <Field label="New password (at least 12 characters)" name="password" type="password" autoComplete="new-password" minLength={12} maxLength={1024} />
          {error && <Notice>{error}</Notice>}
          {success && <Notice success>{success}</Notice>}
          <Button type="submit" disabled={busy}>Change password</Button>
        </form>
      </section>
      {user.role === 'admin' && <UserManagement />}
    </div>
    <p className="mt-6 text-sm text-slate-500">Budgeting and expense splitting are coming next.</p>
  </div>
}

export default function App() {
  const [user, setUser] = useState<User | null>(null)
  const [status, setStatus] = useState<AuthStatus | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  useEffect(() => {
    let active = true
    async function load() {
      try {
        const settings = await api<AuthStatus>('status')
        const response = await fetch('/api/auth/me')
        if (!response.ok && response.status !== 401) throw new Error('Unable to check session.')
        const current = response.ok ? await response.json() : null
        if (!active) return
        setUser(current); setStatus(settings)
        if (new URLSearchParams(location.search).has('authError')) {
          setError('Google sign-in or linking failed. Verify your linked account and allowed email.')
          history.replaceState(null, '', location.pathname)
        }
      } catch (err) { if (active) setError((err as Error).message) }
      finally { if (active) setLoading(false) }
    }
    void load()
    return () => { active = false }
  }, [])
  function loggedIn(u: User) {
    setUser(u); setStatus(previous => previous ? { ...previous, setupRequired: false } : previous); setError('')
  }
  return <main className="mx-auto min-h-screen max-w-6xl px-5 py-8 sm:px-10">
    <header className="mb-10 flex items-center gap-3">
      <div className="rounded-xl bg-primary p-2.5 text-white"><Wallet className="size-6" aria-hidden /></div>
      <h1 className="text-xl font-bold tracking-tight">CommonCents</h1>
    </header>
    {error && <div className="mx-auto mb-5 max-w-xl"><Notice>{error}</Notice></div>}
    {loading ? <p role="status">Checking session…</p> : status ? user ?
      <Account user={user} status={status} onLogout={() => { setUser(null); setError('') }} /> :
      <div className="flex flex-col items-center justify-center gap-8 lg:mt-14 lg:flex-row lg:gap-20">
        <div className="max-w-md"><h2 className="text-4xl font-bold leading-tight tracking-tight sm:text-5xl">A shared budget.<br />A fairer split.</h2><p className="mt-4 max-w-sm text-lg leading-relaxed text-slate-600">Manage household spending and income-based contributions together, wherever you host CommonCents.</p></div>
        <SignIn status={status} onLogin={loggedIn} />
      </div> : <Button onClick={() => location.reload()}>Retry</Button>}
  </main>
}
