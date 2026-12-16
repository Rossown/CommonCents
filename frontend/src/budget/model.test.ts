import { describe, expect, it } from 'vitest'
import { cents, settlementsFor, type Member } from './model'
describe('financial helpers', () => {
  it('parses integer cents without floating-point rounding', () => {
    expect(cents('10.01')).toBe(1001)
    expect(cents('-12.34', true)).toBe(-1234)
    expect(cents('0.00', true)).toBe(0)
    expect(() => cents('1.001')).toThrow()
    expect(() => cents('1e3')).toThrow()
    expect(() => cents('-1')).toThrow()
  })
  it('nets multiple household debtors and creditors exactly', () => {
    const members: Member[] = [
      { user_id: 1, username: 'a', role: 'owner', active: true, income_cents: 0, net_cents: 2000 },
      { user_id: 2, username: 'b', role: 'member', active: true, income_cents: 0, net_cents: -1001 },
      { user_id: 3, username: 'c', role: 'member', active: true, income_cents: 0, net_cents: -999 },
    ]
    expect(settlementsFor(members)).toEqual([
      { from_user_id: 2, to_user_id: 1, amount_cents: 1001 },
      { from_user_id: 3, to_user_id: 1, amount_cents: 999 },
    ])
  })
})
