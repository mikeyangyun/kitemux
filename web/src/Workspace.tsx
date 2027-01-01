import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { change, RequestError, type Host, type ManagedRun } from './workspaceApi'
import type { Run } from './Sessions'
import { SessionFields } from './SessionFields'
import './workspace.css'

type Props = {
  hosts: Host[]
  phoneAccess?: ReactNode
  runs: ManagedRun[]
  reload: () => void
  open: (run: Run) => void
}

type Editor = { kind: 'host'; host?: Host } | { kind: 'remove'; host: Host }
  | { kind: 'session' } | { kind: 'stop'; run: ManagedRun }

const labels = {
  ready: 'Ready', unknown: 'Unknown', stopped: 'Stopped', missing: 'Missing',
  starting: 'Starting…', stopping: 'Stopping…', checking: 'Checking…',
}

function dialogText(editor: Editor) {
  switch (editor.kind) {
    case 'host': return { title: editor.host ? 'Edit host' : 'Add host', submit: 'Save host' }
    case 'remove': return { title: 'Remove host?', submit: 'Remove host' }
    case 'session': return { title: 'New session', submit: 'Create and open' }
    case 'stop': return { title: 'Stop this session?', submit: 'Stop session' }
  }
}

function Dialog({ title, submit, busy, error, danger, onSave, close, children }: {
  title: string
  submit: string
  busy: boolean
  error: string
  danger: boolean
  onSave: (data: FormData) => void
  close: () => void
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])
  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!busy) onSave(new FormData(event.currentTarget))
  }
  return (
    <dialog className="editor" ref={ref} aria-labelledby="editor-title"
      onCancel={event => { event.preventDefault(); if (!busy) close() }}>
      <form onSubmit={handleSubmit}>
        <h2 id="editor-title">{title}</h2>
        <fieldset disabled={busy}>{children}</fieldset>
        {error && <p role="alert">{error}</p>}
        <div className="form-actions">
          <button type="button" disabled={busy} onClick={close}>Cancel</button>
          <button className={danger ? 'destructive' : 'primary'} disabled={busy}>
            {busy ? 'Working…' : submit}
          </button>
        </div>
      </form>
    </dialog>
  )
}

function HostFields({ host }: { host?: Host }) {
  return (
    <>
      <label>SSH alias
        <input name="alias" required readOnly={!!host} defaultValue={host?.alias} placeholder="studio"
          maxLength={253} autoCapitalize="none" spellCheck={false} autoComplete="off" />
      </label>
      <small>Use a trusted OpenSSH alias configured on the controller. Keep keys and passwords there.</small>
      <label>Display name
        <input name="label" defaultValue={host?.label} placeholder="Optional" maxLength={100} />
      </label>
      <label>Default directory
        <input name="directory" defaultValue={host?.directory} placeholder="Remote home"
          autoCapitalize="none" spellCheck={false} autoComplete="off" />
      </label>
      <small>Use an absolute path, such as /srv/project. Leave blank for the remote home.</small>
    </>
  )
}

function Icon({ host = false }: { host?: boolean }) {
  return (
    <svg viewBox="0 0 20 20" aria-hidden="true">
      {host ? <><rect x="2" y="3" width="16" height="11" rx="2" /><path d="M10 14v3M6 17h8" /></>
        : <path d="m3 5 5 5-5 5m7 0h7" />}
    </svg>
  )
}

function RunTarget({ run }: { run: ManagedRun }) {
  return (
    <>
      <span className="run-kind">{run.kind === 'codex' ? 'Codex' : 'Shell'}</span>
      {' · '}{run.host} · {run.directory || 'Remote home'}
    </>
  )
}

export function Workspace({ hosts, runs, reload, open, phoneAccess }: Props) {
  const [tab, setTab] = useState<'Sessions' | 'Hosts'>('Sessions')
  const [editor, setEditor] = useState<Editor>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('')
  const [reachable, setReachable] = useState('')
  const lock = useRef(false)
  const managingHosts = tab === 'Hosts'
  const addHost = managingHosts || hosts.length === 0

  function edit(next?: Editor) {
    setError('')
    setEditor(next)
  }

  async function submit(key: string, operation: () => Promise<void>) {
    if (lock.current) return
    lock.current = true
    setBusy(key)
    setError('')
    try {
      await operation()
      setEditor(undefined)
    } catch (err) {
      const known = err instanceof RequestError
      setError(known ? err.message : 'No reply received. Check the current state before trying again.')
      if (!known || err.reserved || err.locked) setEditor(undefined)
    } finally {
      lock.current = false
      setBusy('')
      reload()
    }
  }

  function save(data: FormData) {
    if (!editor) return
    void submit('save', async () => {
      if (editor.kind === 'session') {
        const run = await change<ManagedRun>('sessions', Object.fromEntries(data))
        open(run)
        return
      }
      if (editor.kind === 'stop') {
        const name = editor.run.name
        await change('sessions/' + encodeURIComponent(name) + '/stop', { confirm: name })
        return
      }
      const current = editor.host
      const path = current ? 'hosts/' + encodeURIComponent(current.alias) : 'hosts'
      if (editor.kind === 'remove') {
        await change(path, {}, 'DELETE')
      } else {
        await change(path, Object.fromEntries(data), current ? 'PUT' : 'POST')
      }
      setReachable('')
      setTab('Hosts')
    })
  }

  return (
    <section className="workspace" aria-label="Workspace">
      <div className="workspace-toolbar">
        <nav aria-label="Workspace views">
          {(['Sessions', 'Hosts'] as const).map(view => (
            <button key={view} aria-pressed={tab === view} disabled={!!busy}
              onClick={() => { setTab(view); setError('') }}>
              <Icon host={view === 'Hosts'} />{view}
              <span aria-hidden="true">{view === 'Hosts' ? hosts.length : runs.length}</span>
            </button>
          ))}
        </nav>
        {phoneAccess}
        <button className="primary" disabled={!!busy} onClick={() => edit(addHost ? { kind: 'host' } : { kind: 'session' })}>
          <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 3v14M3 10h14" /></svg>
          {addHost ? 'Add host' : 'New session'}
        </button>
      </div>
      {!editor && error && <p role="alert">{error}</p>}
      {managingHosts ? (
        <ul className="managed-list">
          {hosts.length === 0 && <li className="empty"><h3>No hosts yet</h3><p>Add an SSH alias to get started.</p></li>}
          {hosts.map(host => (
            <li key={host.alias} className="managed-row">
              <span className="run-icon"><Icon host /></span>
              <div className="item-details">
                <strong>{host.label || host.alias}</strong>
                {reachable === host.alias && <span className="status" data-state="Online" role="status">Reachable</span>}
                <p>{host.label && host.alias + ' · '}{host.directory || 'Remote home'}</p>
              </div>
              <div className="row-actions">
                <button disabled={!!busy} onClick={() => void submit('test-' + host.alias, async () => {
                  setReachable('')
                  await change('hosts/' + encodeURIComponent(host.alias) + '/probe')
                  setReachable(host.alias)
                })}>{busy === 'test-' + host.alias ? 'Testing…' : 'Test connection'}</button>
                <button disabled={!!busy} onClick={() => edit({ kind: 'host', host })}>Edit</button>
                <button disabled={!!busy} className="danger" onClick={() => edit({ kind: 'remove', host })}>Remove</button>
              </div>
            </li>
          ))}
        </ul>
      ) : (
        <ul className="managed-list">
          {!runs.length && <li className="empty">
            <img src="/flight.svg" alt="" width="220" height="118" />
            <h3>No sessions yet</h3>
            <p>{hosts.length ? 'Start a shell or launch Codex on a saved host.' : 'Add a host to start a shell or launch Codex.'}</p>
          </li>}
          {runs.map(run => {
            const canOpen = run.status === 'ready' || run.status === 'unknown'
            const canCheck = canOpen || (run.status === 'missing' && hosts.some(h => h.alias === run.host))
            const key = 'check-' + run.name
            return (
              <li key={run.name} className="managed-row">
                <span className="run-icon"><Icon /></span>
                <div className="item-details">
                  <strong>{run.name}</strong>
                  <span className="status" data-result={run.status}>{labels[run.status]}</span>
                  <p><RunTarget run={run} /></p>
                  <small>Last update <time dateTime={run.updatedAt}>{new Date(run.updatedAt).toLocaleString()}</time></small>
                </div>
                {canCheck && <div className="row-actions">
                  {canOpen && <button className="primary" disabled={!!busy} onClick={() => open(run)}>Open terminal</button>}
                  <button disabled={!!busy} onClick={() => void submit(key, async () => {
                    await change('sessions/' + encodeURIComponent(run.name) + '/inspect')
                  })}>{busy === key ? 'Checking…' : 'Check'}</button>
                  {canOpen && <button className="danger" disabled={!!busy} onClick={() => edit({ kind: 'stop', run })}>Stop</button>}
                </div>}
              </li>
            )
          })}
        </ul>
      )}
      {editor && (
        <Dialog {...dialogText(editor)} busy={!!busy} error={error}
          danger={editor.kind === 'remove' || editor.kind === 'stop'} onSave={save} close={() => edit()}>
          {editor.kind === 'host' && <HostFields host={editor.host} />}
          {editor.kind === 'remove' && <p>Remove <strong>{editor.host.alias}</strong> from this workspace? Its SSH configuration and session history will stay intact.</p>}
          {editor.kind === 'session' && <SessionFields hosts={hosts} />}
          {editor.kind === 'stop' && <>
            <p className="stop-target"><strong>{editor.run.name}</strong><br /><RunTarget run={editor.run} /></p>
            <p>This ends all windows and panes in the tmux session. Unsaved work may be lost. To keep it running, cancel and detach.</p>
          </>}
        </Dialog>
      )}
    </section>
  )
}
