import { useEffect, useId, useRef, useState, type FormEvent, type InputHTMLAttributes, type ReactNode, type SelectHTMLAttributes } from 'react'
import { ArrowDownRight, ArrowUpRight, Pencil, Trash2, X, Plus } from 'lucide-react'
import { Button } from '../components/ui/button'
import { money } from './model'

export const inputClass = 'w-full rounded-lg border border-stone-300 bg-white px-3 py-2.5 text-sm text-slate-900 outline-none focus:border-primary focus:ring-2 focus:ring-emerald-100 disabled:opacity-60'
export function Input({ label, ...props }: InputHTMLAttributes<HTMLInputElement> & { label: string }) {
  const fieldID = useId()
  return <div className="block space-y-1.5 text-sm font-medium"><label htmlFor={fieldID} className="block">{label}</label><input id={fieldID} className={inputClass} required {...props} /></div>
}
export function Select({ label, children, ...props }: SelectHTMLAttributes<HTMLSelectElement> & { label: string; children: ReactNode }) {
  const fieldID = useId()
  return <div className="block space-y-1.5 text-sm font-medium"><label htmlFor={fieldID} className="block">{label}</label><select id={fieldID} className={inputClass} required {...props}>{children}</select></div>
}
export function Amount({ label = 'Amount ($)', value, negative = false, name = 'amount' }: { label?: string; value?: string; negative?: boolean; name?: string }) {
  return <Input label={label} name={name} type="text" inputMode="decimal" placeholder="0.00" defaultValue={value} pattern={negative ? '-?[0-9]+([.][0-9]{1,2})?' : '[0-9]+([.][0-9]{1,2})?'} />
}
export function Panel({ title, children, action, className = '' }: { title?: string; children: ReactNode; action?: ReactNode; className?: string }) {
  return <section className={'rounded-2xl border border-stone-200 bg-white p-5 shadow-[0_2px_8px_rgba(23,43,34,0.035)] sm:p-6 ' + className}>
    {(title || action) && <header className="mb-5 flex flex-wrap items-center justify-between gap-3">{title && <h2 className="text-lg font-semibold text-slate-900">{title}</h2>}{action}</header>}
    {children}
  </section>
}
export function Empty({ children }: { children: ReactNode }) { return <div className="rounded-xl border border-dashed border-stone-300 bg-stone-50 px-5 py-10 text-center text-sm text-slate-600">{children}</div> }
export function Notice({ children }: { children: ReactNode }) { return <div role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-800">{children}</div> }
export function Add({ children, onClick, disabled }: { children: ReactNode; onClick: () => void; disabled?: boolean }) {
  return <Button type="button" disabled={disabled} onClick={onClick} className="gap-2"><Plus className="size-4" aria-hidden />{children}</Button>
}
export function Actions({ edit, remove }: { edit?: () => void; remove?: () => void }) {
  return <div className="flex justify-end gap-1">
    {edit && <button type="button" className="rounded-md p-2 text-slate-500 hover:bg-stone-100 hover:text-primary" onClick={edit} title="Edit" aria-label="Edit"><Pencil className="size-4" /></button>}
    {remove && <button type="button" className="rounded-md p-2 text-slate-500 hover:bg-red-50 hover:text-red-700" onClick={remove} title="Delete" aria-label="Delete"><Trash2 className="size-4" /></button>}
  </div>
}
export function Editor({ title, children, onClose, onSave, submitText = 'Save' }: { title: string; children: ReactNode; onClose: () => void; onSave: (d: FormData) => Promise<void>; submitText?: string }) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleID = useId()
  const [error, setError] = useState(''), [busy, setBusy] = useState(false)
  useEffect(() => { const dialog = ref.current; dialog?.showModal(); return () => { dialog?.close() } }, [])
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault(); if (busy) return
    const data = new FormData(e.currentTarget)
    setBusy(true); setError('')
    try { await onSave(data); onClose() } catch (e) { setError((e as Error).message); setBusy(false) }
  }
  return <dialog ref={ref} aria-labelledby={titleID} onCancel={e => { e.preventDefault(); if (!busy) onClose() }} className="m-auto max-h-[90dvh] w-[calc(100%-2rem)] max-w-lg overflow-y-auto rounded-2xl border border-stone-200 bg-white p-0 text-slate-900 shadow-2xl backdrop:bg-slate-900/45">
    <form onSubmit={submit} className="space-y-4 p-6">
      <div className="flex items-center justify-between gap-3"><h2 id={titleID} className="text-xl font-semibold">{title}</h2><button type="button" aria-label="Close" disabled={busy} onClick={onClose} className="rounded-lg p-2 hover:bg-stone-100"><X className="size-5" /></button></div>
      {children}
      {error && <Notice>{error}</Notice>}
      <footer className="flex justify-end gap-2 border-t border-stone-200 pt-4"><Button type="button" variant="outline" disabled={busy} onClick={onClose}>Cancel</Button><Button type="submit" disabled={busy}>{busy ? 'Saving…' : submitText}</Button></footer>
    </form>
  </dialog>
}
export function DataTable({ headings, children }: { headings: string[]; children: ReactNode }) {
  return <div className="overflow-x-auto"><table className="w-full min-w-[430px] text-left text-sm"><thead className="border-b border-stone-200 text-xs font-medium uppercase tracking-wide text-slate-500"><tr>{headings.map((h, i) => <th scope="col" className="px-2 py-3 font-medium" key={i}>{h}</th>)}</tr></thead><tbody className="divide-y divide-stone-100">{children}</tbody></table></div>
}
export function TD({ children, className = '' }: { children?: ReactNode; className?: string }) { return <td className={'px-2 py-3 align-middle ' + className}>{children}</td> }
export function Metric({ label, value, icon, detail }: { label: string; value: number; icon: ReactNode; detail?: string }) {
  return <div className="rounded-2xl border border-stone-200 bg-white p-5 shadow-[0_2px_8px_rgba(23,43,34,0.035)]">
    <div className="flex items-center justify-between gap-3"><span className="text-sm font-medium text-slate-600">{label}</span><span className="rounded-xl bg-emerald-50 p-2.5 text-primary">{icon}</span></div>
    <p className={'mt-4 text-2xl font-semibold tracking-tight tabular-nums xl:text-3xl ' + (value < 0 ? 'text-red-700' : 'text-slate-900')}>{money(value)}</p>
    {detail && <p className="mt-2 text-xs text-slate-500">{detail}</p>}
  </div>
}
export function Progress({ value, maximum }: { value: number; maximum: number }) {
  const percent = maximum > 0 ? value / maximum * 100 : 0
  return <div className="h-2 w-full overflow-hidden rounded-full bg-stone-100" role="progressbar" aria-valuenow={Math.min(percent, 100)} aria-valuemin={0} aria-valuemax={100} aria-label="Budget used"><div className={'h-full rounded-full ' + (percent > 100 ? 'bg-red-500' : percent > 85 ? 'bg-amber-500' : 'bg-primary')} style={{ width: Math.max(0, Math.min(percent, 100)) + '%' }} /></div>
}
export function Cashflow({ kind, amount }: { kind: string; amount: number }) {
  return <span className={'inline-flex items-center gap-1 whitespace-nowrap font-semibold tabular-nums ' + (kind === 'income' ? 'text-emerald-700' : kind === 'expense' ? 'text-slate-800' : 'text-slate-500')}>
    {kind === 'income' ? <ArrowDownRight className="size-4" /> : kind === 'expense' ? <ArrowUpRight className="size-4" /> : null}{kind === 'expense' ? '-' : kind === 'income' ? '+' : ''}{money(amount)}
  </span>
}
export const str = (d: FormData, key: string) => String(d.get(key) ?? '')
export const id = (d: FormData, key: string) => Number(str(d, key))
export const nullableID = (d: FormData, key: string) => id(d, key) || null
