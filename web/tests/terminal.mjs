import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium, webkit } from 'playwright'

const { BROWSER = 'chromium', KITEMUX_TEST_URL: url, KITEMUX_TEST_CODE: code, KITEMUX_TEST_ROOT: root } = process.env
delete process.env.KITEMUX_TEST_CODE
const browser = await ({ chromium, webkit })[BROWSER].launch()

async function marker(name) {
  // Read only the synthetic proof written by the shell, never its terminal transcript.
  const deadline = Date.now() + 10000
  while (Date.now() < deadline) {
    try {
      const value = await readFile(join(root, name), 'utf8')
      if (value.endsWith('\n')) return value
    } catch (error) {
      if (error.code !== 'ENOENT') throw error
    }
    await delay(50)
  }
  throw new Error(`The shell did not write ${name}`)
}

async function open(context, mobile) {
  const page = await context.newPage()
  if (mobile) await page.setViewportSize({ width: 390, height: 750 })
  await page.goto(url)
  if (!mobile) {
    await page.getByLabel('Access code').fill(code)
    await page.getByRole('button', { name: 'Unlock' }).click()
  }

  // Wait for the first remote redraw so keystrokes cannot race the SSH handshake.
  const output = page.waitForEvent('websocket').then(socket =>
    socket.waitForEvent('framereceived', frame => Buffer.isBuffer(frame.payload)))
  await Promise.all([output, page.getByRole('button', { name: 'Open terminal' }).click()])
  if (mobile) {
    await page.getByRole('button', { name: 'Show keyboard' }).tap()
    await page.locator('.xterm-helper-textarea:focus').waitFor({ state: 'attached' })
  } else {
    await page.locator('.xterm-helper-textarea').focus()
  }
  return page
}

async function checkFit(page) {
  await page.waitForFunction(() => {
    const bounds = document.querySelector('.terminal-body').getBoundingClientRect()
    const grid = document.querySelector('.xterm-screen').getBoundingClientRect()
    return grid.width > 0 && grid.height > 0 && grid.bottom <= bounds.bottom + 1 &&
      grid.right <= bounds.right + 1
  })
}

try {
  const context = await browser.newContext({ hasTouch: true, isMobile: true })
  context.setDefaultTimeout(12000)
  const desktop = await open(context, false)
  await desktop.keyboard.type('unset HISTFILE; KM_PROBE=retained; echo $$ $KM_PROBE >> "$TMUX_TMPDIR/before"')
  await desktop.keyboard.press('Enter')
  const before = await marker('before')
  await checkFit(desktop)
  assert.match(before, /^\d+ retained\n$/)
  const other = await context.newPage()
  await other.goto(url)
  await other.getByRole('button', { name: 'Open terminal' }).click()
  await other.getByText('In use', { exact: true }).waitFor()
  await desktop.close()
  await other.getByRole('button', { name: 'Reconnect' }).click()
  await other.getByText('Connected', { exact: true }).waitFor()
  await other.getByRole('button', { name: 'Detach' }).click()
  await other.getByRole('button', { name: 'Open terminal' }).waitFor()
  await other.close()

  const mobile = await open(context, true)
  assert.ok(await mobile.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  await mobile.keyboard.type('echo $$ $KM_PROBE >> "$TMUX_TMPDIR/after"; stty size > "$TMUX_TMPDIR/tall"')
  await mobile.getByRole('button', { name: 'Enter', exact: true }).tap()
  assert.equal(await marker('after'), before)
  await checkFit(mobile)
  const tall = parseInt(await marker('tall'), 10)
  // A smaller visual area approximates the space left above a software keyboard.
  await mobile.setViewportSize({ width: 390, height: 380 })
  await mobile.waitForFunction(() => {
    const panel = document.querySelector('.terminal-panel')
    const screen = document.querySelector('.xterm-screen')
    return panel.clientHeight <= 380 && screen.clientHeight < 300
  })
  await checkFit(mobile)
  // A completed browser layout precedes SIGWINCH propagation through SSH
  // and the tmux client. Read a fresh remote measurement on every attempt.
  let short = tall
  for (let attempt = 0; attempt < 10 && short >= tall - 5; attempt++) {
    if (attempt) await delay(150)
    const name = 'short-' + attempt
    await mobile.getByRole('button', { name: 'Show keyboard' }).tap()
    await mobile.keyboard.type(`stty size > "$TMUX_TMPDIR/${name}"`)
    await mobile.getByRole('button', { name: 'Enter', exact: true }).tap()
    short = parseInt(await marker(name), 10)
  }
  assert.ok(short > 1 && short < tall - 5, `remote rows did not shrink: ${tall} -> ${short}`)
  await mobile.close()
  console.log(`${BROWSER} passed: exclusive writer, same PID and state, touch input, ${tall} -> ${short} rows`)
} finally {
  await browser.close()
}
