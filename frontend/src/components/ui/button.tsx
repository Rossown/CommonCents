import type { ComponentProps } from 'react'
import { cn } from '@/lib/utils'

export function Button({ className, variant = 'default', ...props }: ComponentProps<'button'> & { variant?: 'default' | 'outline' }) {
  return <button className={cn(
    'inline-flex items-center justify-center rounded-lg px-4 py-2.5 font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 disabled:opacity-50',
    variant === 'outline' ? 'border border-slate-300 bg-white text-slate-800 hover:bg-slate-50' : 'bg-primary text-primary-foreground hover:bg-emerald-800',
    className,
  )} {...props} />
}
