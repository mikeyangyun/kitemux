import { useEffect, useState, type FormEvent } from 'react'
import { Workspace } from './Workspace'
import { PhoneAccess, ScanAgain, pairingReady } from './PhoneAccess'
import type { Host, ManagedRun } from './workspaceApi'

export type Run = { name: string; host: string; kind?: 'shell' | 'codex' | 'counter' }
type Props = { onOpen: (run: Run) => void; revision: number }

function Unlock({ onSuccess, management }: { onSuccess: () => void; management: boolean }) {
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
      <p>Enter the access code printed by <code>kitemux serve</code> to {management ? 'manage hosts and sessions' : 'open your terminals'}.</p>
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
  const [state, setState] = useState<Run[] | { hosts: Host[]; runs: ManagedRun[]; controller: boolean } | 'loading' | 'locked' | 'admin' | 'scan' | 'failed'>('loading')
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    let active = true
    let timer: number | undefined
    async function load() {
      try {
        await pairingReady
        if (!active) return
        timer = window.setTimeout(() => controller.abort(), 5000)
        const response = await fetch('/api/sessions', { signal: controller.signal, cache: 'no-store' })
        const pairing = response.headers.get('X-KiteMux-Pairing')
        const management = response.headers.get('X-KiteMux-Mode') === 'manage'
        if (response.status === 401) {
          if (active) setState(pairing === 'phone' ? 'scan' : management ? 'admin' : 'locked')
          return
        }
        if (!response.ok) throw new Error()
        const runs = await response.json()
        if (!Array.isArray(runs)) throw new Error()
        if (management) {
          const result = await fetch('/api/hosts', { signal: controller.signal, cache: 'no-store' })
          if (!result.ok) throw new Error()
          const hosts = await result.json()
          if (!Array.isArray(hosts)) throw new Error()
          if (active) setState({ hosts, runs, controller: pairing === 'controller' })
          return
        }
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

  const reload = () => setAttempt(n => n + 1)
  if (state === 'scan') return <ScanAgain />
  if (typeof state === 'object' && !Array.isArray(state)) {
    return <>
      {state.controller && <PhoneAccess />}
      <Workspace hosts={state.hosts} runs={state.runs} reload={reload} open={onOpen} />
    </>
  }

  return (
    <section aria-labelledby="sessions">
      <h2 id="sessions">{state === 'admin' ? 'Manage workspace' : 'Sessions'}</h2>
      {state === 'loading' && <p role="status">Loading sessions…</p>}
      {state === 'failed' && <p role="alert">Could not load sessions. Refresh to try again.</p>}
      {(state === 'locked' || state === 'admin') && <Unlock management={state === 'admin'} onSuccess={reload} />}
      {Array.isArray(state) && (state.length === 0 ? (
        <div className="empty">
          <img src="/flight.svg" alt="" width="220" height="118" />
          <h3>No shared sessions</h3>
          <p>Start the server in management mode to add hosts and create sessions.</p>
          <code>kitemux serve --manage</code>
          <p>To share one existing session, use <code>--session NAME</code> instead.</p>
        </div>
      ) : (
        <ul className="runs">
          {state.map(run => (
            <li key={run.name}>
              <span className="run-icon" aria-hidden="true">
                <svg viewBox="0 0 20 20"><path d="m3 5 5 5-5 5m7 0h7" /></svg>
              </span>
              <div>
                <strong>{run.name}</strong>
                <p>{run.kind === 'codex' && <><span className="run-kind">Codex</span> · </>}{run.host}</p>
              </div>
              <button className="primary" onClick={() => onOpen(run)}>Open terminal</button>
            </li>
          ))}
        </ul>
      ))}
    </section>
  )
}
