import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'

export type State = 'Connecting' | 'Connected' | 'Detached' | 'In use' | 'Disconnected' | 'Overloaded'

const encoder = new TextEncoder()
const MAX_PENDING = 2 * 1024 * 1024

export function connect(element: HTMLElement, name: string, update: (status: State) => void) {
  const term = new Terminal({
    cursorBlink: true,
    fontFamily: 'Menlo, Consolas, "Liberation Mono", monospace',
    fontSize: element.clientWidth < 600 ? 13 : 15,
    lineHeight: 1.18,
    scrollback: 2000,
    disableStdin: true,
    theme: {
      background: '#0e192c', foreground: '#e1ebff', cursor: '#83b7ff',
      selectionBackground: '#365584', blue: '#72a7ff', green: '#69dcb0',
      brightBlack: '#889cba', cyan: '#69d5fa', red: '#ff918f',
    },
  })
  const fit = new FitAddon()
  term.loadAddon(fit)
  term.open(element)
  term.textarea?.setAttribute('autocapitalize', 'none')
  term.textarea?.setAttribute('autocorrect', 'off')

  function resize() {
    const fontSize = element.clientWidth < 600 ? 13 : 15
    if (term.options.fontSize !== fontSize) term.options.fontSize = fontSize
    const size = fit.proposeDimensions()
    if (size) term.resize(Math.min(500, Math.max(2, size.cols)), Math.min(250, Math.max(2, size.rows)))
  }
  resize()
  const url = new URL('/api/sessions/' + encodeURIComponent(name) + '/terminal', location.href)
  url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
  url.searchParams.set('cols', String(term.cols))
  url.searchParams.set('rows', String(term.rows))
  const ws = new WebSocket(url)
  ws.binaryType = 'arraybuffer'
  let ready = false
  let pending = 0
  let disposed = false
  let overloaded = false

  function overload() {
    overloaded = true
    ws.close(4010, 'Terminal buffer full')
  }

  // Never replay input into a new attachment, including partial pasted commands.
  function send(bytes: Uint8Array<ArrayBuffer>) {
    if (!ready || ws.readyState !== WebSocket.OPEN) return
    if (ws.bufferedAmount + bytes.length > MAX_PENDING) return overload()
    for (let start = 0; start < bytes.length; start += 32768) {
      ws.send(bytes.subarray(start, start + 32768))
    }
  }

  function sendSize() {
    if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ cols: term.cols, rows: term.rows }))
  }
  term.onResize(sendSize)
  term.onData(data => send(encoder.encode(data)))
  term.onBinary(data => send(Uint8Array.from(data, char => char.charCodeAt(0))))
  const observer = new ResizeObserver(resize)
  observer.observe(element)
  ws.onopen = sendSize
  ws.onmessage = event => {
    if (disposed || overloaded || !(event.data instanceof ArrayBuffer)) return
    if (!ready) {
      ready = true
      term.options.disableStdin = false
      update('Connected')
      if (!matchMedia('(pointer: coarse)').matches) term.focus()
    }
    const bytes = new Uint8Array(event.data)
    pending += bytes.length
    if (pending > MAX_PENDING) return overload()
    term.write(bytes, () => { pending -= bytes.length })
  }
  ws.onclose = event => {
    if (disposed) return
    ready = false
    term.options.disableStdin = true
    update(overloaded ? 'Overloaded' : event.code === 4009 ? 'In use' :
      event.code === 1000 ? 'Detached' : 'Disconnected')
  }
  function detach() { ws.close(1000) }
  window.addEventListener('pagehide', detach)

  return {
    focus: () => term.focus(),
    key: (key: string) => {
      const arrow = key.startsWith('arrow')
      const prefix = term.modes.applicationCursorKeysMode ? '\x1bO' : '\x1b['
      send(encoder.encode(arrow ? prefix + key.slice(-1) : key))
    },
    dispose() {
      disposed = true
      window.removeEventListener('pagehide', detach)
      observer.disconnect()
      detach()
      term.dispose()
    },
  }
}
