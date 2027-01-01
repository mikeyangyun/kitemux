import { useEffect, useState, type FormEvent } from 'react'

export type Run = { name: string; host: string }
type Props = { onOpen: (run: Run) => void; revision: number }

function Unlock({ onSuccess }: { onSuccess: () => void }) {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const code = String(new FormData(form).get('code')).trim()
    if (pending || !code) return
    setError('')
    setPending(true)
    try {
      const response = await fetch('/api/login', { method: 'POST', body: code })
      if (response.ok) {
        form.reset()
        onSuccess()
      } else {
        setError('Check the access code from the running KiteMux server.')
      }
    } catch {
      setError('Could not reach KiteMux. Check the server and try again.')
    } finally {
      setPending(false)
    }
  }

  return (
    <form className="unlock" onSubmit={submit}>
      <p>Enter the access code printed by <code>kitemux serve</code> to open your terminals.</p>
      <div>
        <input type="password" name="code" aria-label="Access code" placeholder="Access code"
          required maxLength={128} autoComplete="off" autoCapitalize="none" spellCheck={false} />
        <button className="primary" disabled={pending}>{pending ? 'Unlocking…' : 'Unlock'}</button>
      </div>
      {error && <p role="alert">{error}</p>}
    </form>
  )
}

export function Sessions({ onOpen, revision }: Props) {
  const [state, setState] = useState<Run[] | 'loading' | 'locked' | 'failed'>('loading')
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    const timer = window.setTimeout(() => controller.abort(), 5000)
    let active = true
    async function load() {
      try {
        const response = await fetch('/api/sessions', { signal: controller.signal, cache: 'no-store' })
        if (response.status === 401) {
          if (active) setState('locked')
          return
        }
        if (!response.ok) throw new Error()
        const runs: Run[] = await response.json()
        if (!Array.isArray(runs)) throw new Error()
        if (active) setState(runs)
      } catch {
        if (active) setState('failed')
      } finally {
        window.clearTimeout(timer)
      }
    }
    void load()
    return () => { active = false; controller.abort(); window.clearTimeout(timer) }
  }, [revision, attempt])

  return (
    <section aria-labelledby="sessions">
      <h2 id="sessions">Sessions</h2>
      {state === 'loading' && <p role="status">Loading sessions…</p>}
      {state === 'failed' && <p role="alert">Could not load sessions. Refresh to try again.</p>}
      {state === 'locked' && <Unlock onSuccess={() => setAttempt(n => n + 1)} />}
      {Array.isArray(state) && (state.length === 0 ? (
        <div className="empty">
          <img src="/flight.svg" alt="" width="220" height="118" />
          <h3>No shared sessions</h3>
          <p>To share an existing run, start the server with its name.</p>
          <code>kitemux serve --session NAME</code>
        </div>
      ) : (
        <ul className="runs">
          {state.map(run => (
            <li key={run.name}>
              <span className="run-icon" aria-hidden="true">
                <svg viewBox="0 0 20 20"><path d="m3 5 5 5-5 5m7 0h7" /></svg>
              </span>
              <div><strong>{run.name}</strong><p>{run.host}</p></div>
              <button className="primary" onClick={() => onOpen(run)}>Open terminal</button>
            </li>
          ))}
        </ul>
      ))}
    </section>
  )
}
