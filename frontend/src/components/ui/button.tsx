import type {ComponentProps} from 'react'
import {cn} from '@/lib/utils'
export function Button({className,...props}:ComponentProps<'button'>) {return <button className={cn('rounded-lg bg-primary px-4 py-2 font-medium text-primary-foreground focus-visible:outline-2 focus-visible:outline-offset-2 disabled:opacity-50',className)} {...props}/>}
