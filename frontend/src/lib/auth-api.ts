export async function api<T>(path: string, body?: object): Promise<T> {
  const response = await fetch('/api/auth/' + path, body === undefined ? {} : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-CommonCents-CSRF': '1' },
    body: JSON.stringify(body),
  })
  if (!response.ok) {
    const payload = await response.json().catch(() => ({}))
    throw new Error(payload.error || 'Request failed. Please try again.')
  }
  if (response.status === 204) return undefined as T
  return response.json()
}
