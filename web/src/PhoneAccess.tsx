import { useEffect, useRef, useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { change } from './workspaceApi'
import './phone.css'

type Invite = { paired: boolean; url?: string; seconds?: number }

// Run once per navigation, outside React's development remount. Never put
// the invitation in the request URL, persistent storage or the rendered page.
async function redeem() {
  if (!location.hash.startsWith('#pair=')) return
  const code = location.hash.slice(6)
  history.replaceState(history.state, '', location.pathname + location.search)
  try {
    await fetch('/api/pair', {
      method: 'POST', body: code, cache: 'no-store', signal: AbortSignal.timeout(10000),
    })
  } catch {
    // The session check below is authoritative, including after a lost reply.
  }
}

export const pairingReady = redeem()

// Some camera apps reuse an open tab, causing only a fragment navigation.
window.addEventListener('hashchange', () => {
  if (location.hash.startsWith('#pair=')) location.reload()
})

export function ScanAgain() {
  return (
    <section aria-label="Phone access">
      <h2>Scan a new QR code</h2>
      <p>On the controller, unlock KiteMux and select <strong>Pair phone</strong>. If a phone is already paired, open <strong>Phone access</strong> and revoke it first.</p>
      <p>Use the same trusted Wi-Fi network. Each code works once for two minutes.</p>
    </section>
  )
}

function PhoneIcon() {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <rect x="5.5" y="2" width="13" height="20" rx="3" />
      <path d="M10 18.5h4" />
    </svg>
  )
}

export function PhoneAccess() {
  const ref = useRef<HTMLDialogElement>(null)
  const [visible, setVisible] = useState(false)
  const [paired, setPaired] = useState(false)
  const [invite, setInvite] = useState<{ url: string; deadline: number }>()
  const [seconds, setSeconds] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    const controller = new AbortController()
    async function check() {
      try {
        const response = await fetch('/api/pairing', { cache: 'no-store', signal: controller.signal })
        if (!response.ok) return
        const state: Invite = await response.json()
        if (controller.signal.aborted) return
        setPaired(state.paired)
        if (state.paired) setInvite(undefined)
      } catch {
        // A transient network error must not issue another invitation.
      }
    }
    if (!busy) void check()
    const timer = visible && !busy ? window.setInterval(check, 2000) : undefined
    return () => { controller.abort(); clearInterval(timer) }
  }, [visible, busy])

  useEffect(() => {
    if (!invite) return
    const timer = setInterval(() => {
      const left = Math.ceil((invite.deadline - Date.now()) / 1000)
      if (left <= 0) setInvite(undefined)
      setSeconds(left)
    }, 500)
    return () => clearInterval(timer)
  }, [invite])

  async function update(revoke = false) {
    setBusy(true)
    setError('')
    setInvite(undefined)
    try {
      if (revoke) {
        await change('pairing', {}, 'DELETE')
        setPaired(false)
        hide()
      } else {
        const start = Date.now()
        const state = await change<Invite>('pairing')
        setPaired(state.paired)
        if (state.url && state.seconds) {
          setInvite({ url: state.url, deadline: start + state.seconds * 1000 })
          setSeconds(state.seconds)
        }
      }
    } catch {
      setError('Could not confirm phone access. Refresh and try again.')
    } finally {
      setBusy(false)
    }
  }

  function hide() {
    ref.current?.close()
    setVisible(false)
    setInvite(undefined)
  }

  return (
    <div className="phone-access">
      <button data-paired={paired} onClick={() => {
        ref.current?.showModal()
        setVisible(true)
        void update()
      }}>
        <PhoneIcon />{paired ? 'Phone access' : 'Pair phone'}
      </button>
      <dialog className="editor phone-dialog" ref={ref} aria-labelledby="phone-title"
        onCancel={event => { event.preventDefault(); if (!busy) hide() }}>
        <h2 id="phone-title">{paired ? 'Phone paired' : 'Pair your phone'}</h2>
        {error ? <p role="alert">{error}</p> : busy ? <p role="status">Checking access…</p> : paired ? (
          <>
            <p>The paired phone can manage hosts and sessions for up to 12 hours, or until you restart KiteMux.</p>
            <p>Revoking access disconnects the phone. Remote sessions keep running.</p>
          </>
        ) : invite ? (
          <>
            <p>Scan with your phone’s camera on the same Wi-Fi to manage hosts and sessions.</p>
            <QRCodeSVG className="phone-qr" value={invite.url} level="M" marginSize={4}
              size={260} title="Single-use KiteMux pairing code" />
            <strong className="phone-timer">One scan · {Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, '0')} left</strong>
            <p className="phone-address">{new URL(invite.url).origin}</p>
            {invite.url.startsWith('http:') && <p className="phone-warning">Unencrypted HTTP. Only use on trusted private Wi-Fi.</p>}
          </>
        ) : <p>This code has expired. Generate a new code to pair.</p>}
        <div className="form-actions">
          <button disabled={busy} onClick={hide}>{invite ? 'Hide' : 'Close'}</button>
          {!busy && (paired || invite
            ? <button className={paired ? 'destructive' : 'danger'} onClick={() => void update(true)}>
                {paired ? 'Revoke access' : 'Cancel code'}
              </button>
            : <button className="primary" onClick={() => void update()}>New code</button>)}
        </div>
      </dialog>
    </div>
  )
}
