import {expect,test} from 'vitest'
import {cn} from './utils'
test('merges conflicting utility classes',()=>expect(cn('p-2','p-4')).toBe('p-4'))
