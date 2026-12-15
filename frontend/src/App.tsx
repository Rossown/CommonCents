import {useEffect,useState} from 'react'
import {Wallet} from 'lucide-react'
import {Button} from './components/ui/button'
export default function App(){
 const [email,setEmail]=useState<string|null>(null)
 const [loading,setLoading]=useState(true)
 const [error,setError]=useState('')
 useEffect(()=>{fetch('/api/auth/me').then(async r=>{if(r.ok)setEmail((await r.json()).email);else if(r.status!==401)throw Error()}).catch(()=>setError('Unable to check session')).finally(()=>setLoading(false))},[])
 async function logout(){try{const r=await fetch('/api/auth/logout',{method:'POST',headers:{'X-CommonCents-CSRF':'1'}});if(!r.ok)throw Error();setEmail(null)}catch{setError('Unable to sign out')}}
 return <main className="mx-auto max-w-3xl p-6 sm:p-12"><header className="flex items-center gap-3"><Wallet aria-hidden/><h1 className="text-3xl font-bold">CommonCents</h1></header><section className="mt-8 rounded-2xl border border-emerald-100 bg-white p-6 shadow-sm"><h2 className="text-xl font-semibold">Household budgeting, together.</h2><p className="my-4 text-slate-600">A private space for shared budgets and fair contributions.</p>{error&&<p role="alert">{error}</p>}{loading?<p>Checking session…</p>:email?<><p className="mb-4">Signed in as {email}. Financial features are coming next.</p><Button onClick={logout}>Sign out</Button></>:<Button onClick={()=>{location.href='/api/auth/login'}}>Sign in with Google</Button>}</section></main>
}
