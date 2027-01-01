import type { Run } from './Sessions'

export type Host = { alias: string; label: string; directory: string }
export type ManagedRun = Run & {
  directory: string
  status: 'ready' | 'unknown' | 'stopped' | 'missing' | 'starting' | 'checking' | 'stopping'
  updatedAt: string
}

export class RequestError extends Error {
  constructor(message: string, readonly reserved = false, readonly locked = false) {
    super(message)
  }
}

// Only send a management write once. After a lost response, reload the list.
export async function change<T = void>(path: string, body: object = {}, method = 'POST'): Promise<T> {
  const response = await fetch('/api/' + path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal: AbortSignal.timeout(48000),
  })
  if (response.status === 401) throw new RequestError('Unlock the console again.', false, true)
  if (response.status === 204) return undefined as T
  const data = await response.json()
  if (!response.ok) throw new RequestError(data.error, data.reserved)
  return data
}
