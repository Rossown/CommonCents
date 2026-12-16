import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from './auth-api'

afterEach(() => vi.unstubAllGlobals())

describe('auth API', () => {
  it('sends JSON and the CSRF header for local sign-in', async () => {
    const user = { id: 1, username: 'local-user', role: 'member' }
    const fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify(user), { status: 200 }))
    vi.stubGlobal('fetch', fetch)
    const credentials = { identifier: 'local-user', password: 'test-only-password' }
    expect(await api('login', credentials)).toEqual(user)
    expect(fetch).toHaveBeenCalledWith('/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CommonCents-CSRF': '1' },
      body: JSON.stringify(credentials),
    })
  })

  it('returns the backend error for rejected credentials', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: 'Invalid credentials' }), { status: 401 })))
    await expect(api('login', {})).rejects.toThrow('Invalid credentials')
  })

  it('handles successful logout without trying to parse JSON', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 204 })))
    await expect(api('logout', {})).resolves.toBeUndefined()
  })
})
