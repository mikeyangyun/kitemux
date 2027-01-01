import { useEffect, useRef, useState } from 'react'
import type { Run } from './Sessions'
import { connect, type State } from './connection'
import '@xterm/xterm/css/xterm.css'
import './terminal.css'

const keys = [
  ['Esc', '\x1b'], ['Tab', '\t'], ['Ctrl+C', '\x03'],
  ['←', 'arrowD', 'Left'], ['↑', 'arrowA', 'Up'], ['↓', 'arrowB', 'Down'], ['→', 'arrowC', 'Right'],
  ['Enter', '\r'],
] as const

const help: Record<State, string> = {
  Connecting: 'Opening the original tmux session…',
  Connected: 'Detach to leave the session running.',
  Detached: 'Terminal detached. Reconnect to resume an existing session.',
  'In use': 'Another tab has this terminal open. Detach there first.',
  Disconnected: 'Connection lost. Check the original run or return to Sessions to unlock again.',
  Overloaded: 'Terminal buffer full. Check what ran before sending any command again.',
}

export default function Terminal({ run, onBack }: { run: Run; onBack: () => void }) {
  const [status, setStatus] = useState<State>('Connecting')
  const [attempt, setAttempt] = useState(0)
  const panel = useRef<HTMLDivElement>(null)
  const surface = useRef<HTMLDivElement>(null)
  const connection = useRef<ReturnType<typeof connect> | null>(null)
  const online = status === 'Connected'

  useEffect(() => {
    const viewport = window.visualViewport
    const screen = panel.current!
    function fitScreen() {
      if (!viewport || viewport.scale !== 1) return
      screen.style.height = viewport.height + 'px'
      screen.style.top = viewport.offsetTop + 'px'
    }
    fitScreen()
    viewport?.addEventListener('resize', fitScreen)
    viewport?.addEventListener('scroll', fitScreen)
    return () => {
      viewport?.removeEventListener('resize', fitScreen)
      viewport?.removeEventListener('scroll', fitScreen)
    }
  }, [])

  useEffect(() => {
    // Wait for layout and avoid opening an extra socket during StrictMode's trial mount.
    const frame = requestAnimationFrame(() => {
      connection.current = connect(surface.current!, run.name, setStatus)
    })
    return () => {
      cancelAnimationFrame(frame)
      connection.current?.dispose()
      connection.current = null
    }
  }, [run.name, attempt])

  return (
    <div className="terminal-panel" ref={panel}>
      <div className="terminal-bar">
        <img src="/kite.svg" alt="" width="34" height="34" />
        <div className="terminal-title">
          <h1>{run.name}</h1>
          <span>{run.kind === 'codex' && 'Codex · '}{run.host}</span>
        </div>
        <span role="status" className="terminal-state" data-live={online}>{status}</span>
        {online && (
          <button className="keyboard" aria-label="Show keyboard" onClick={() => connection.current?.focus()}>
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <rect x="1" y="5" width="22" height="14" rx="3" />
              <path d="M5 9h1m3 0h1m3 0h1m3 0h1M5 12h1m3 0h1m3 0h1m3 0h1M8 15h8" />
            </svg>
          </button>
        )}
        <button onClick={onBack}>{online || status === 'Connecting' ? 'Detach' : 'Sessions'}</button>
      </div>
      <div className="terminal-body" ref={surface} />
      {online ? (
        <div className="toolbox" role="group" aria-label="Terminal keys">
          <div className="keys">
            {keys.map(([label, value, aria]) => (
              <button key={label} aria-label={aria ?? label} onPointerDown={event => event.preventDefault()}
                onClick={() => connection.current?.key(value)}>{label}</button>
            ))}
          </div>
          <span>{help.Connected}</span>
        </div>
      ) : (
        <div className="terminal-message">
          <p>{help[status]}</p>
          {status !== 'Connecting' && (
            <button onClick={() => { setStatus('Connecting'); setAttempt(n => n + 1) }}>Reconnect</button>
          )}
        </div>
      )}
    </div>
  )
}
