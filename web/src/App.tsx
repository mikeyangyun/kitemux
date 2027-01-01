import { lazy, Suspense, useState } from 'react'
import { Sessions, type Run } from './Sessions'
import { useHealth } from './useHealth'

const Terminal = lazy(() => import('./Terminal'))

export function App() {
  const { health, refresh, revision } = useHealth()
  const [selected, select] = useState<Run>()
  const checking = health.status === 'Checking'

  if (selected) {
    return (
      <Suspense fallback={<main className="container" role="status">Loading terminal…</main>}>
        <Terminal run={selected} onBack={() => { select(undefined); refresh() }} />
      </Suspense>
    )
  }

  return (
    <>
      <header>
        <div className="container bar">
          <div className="brand"><img src="/kite.svg" width="36" height="36" alt="" />KiteMux</div>
          <a href="https://github.com/mikeyangyun/kitemux" target="_blank" rel="noreferrer">
            GitHub
            <svg viewBox="0 0 16 16" aria-hidden="true">
              <path d="M4 12 12 4M5 4h7v7" />
            </svg>
          </a>
        </div>
      </header>
      <main className="container">
        <div className="bar">
          <h1>Overview</h1>
          <button onClick={refresh} disabled={checking}>
            <svg viewBox="0 0 20 20" aria-hidden="true">
              <path d="M17 3v5h-5M3 17v-5h5M3.3 8A7 7 0 0 1 17 8M3 12a7 7 0 0 0 13.7 0" />
            </svg>
            {checking ? 'Checking…' : 'Refresh'}
          </button>
        </div>
        <Sessions onOpen={select} revision={revision} />
        <section aria-labelledby="server">
          <div className="bar">
            <h2 id="server">Local server</h2>
            <span role="status" className="status" data-state={health.status}>{health.status}</span>
          </div>
          {health.status === 'Unreachable' && (
            <p>Could not reach the KiteMux API. Check that the server is running and refresh.</p>
          )}
          <dl>
            <div><dt>Endpoint</dt><dd><code>/api/health</code></dd></div>
            <div><dt>Response time</dt><dd>{health.status === 'Online' ? health.elapsed + ' ms' : '—'}</dd></div>
            <div><dt>Last checked</dt><dd>{checking ? '—' : health.checkedAt.toLocaleTimeString()}</dd></div>
          </dl>
        </section>
      </main>
    </>
  )
}
