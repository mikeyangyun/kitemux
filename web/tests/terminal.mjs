import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium, webkit } from 'playwright'

const { BROWSER = 'chromium', KITEMUX_TEST_URL: url, KITEMUX_TEST_CODE: code, KITEMUX_TEST_ROOT: root } = process.env
delete process.env.KITEMUX_TEST_CODE
const browser = await ({ chromium, webkit })[BROWSER].launch()

async function marker(name) {
  // Read only synthetic proof from the fixture, never a terminal transcript.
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
  throw new Error(`The fixture did not write ${name}`)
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

async function verifyShared(context) {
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
}

async function verifyManagement(context) {
  const { KITEMUX_TEST_HOST: host, KITEMUX_TEST_DIR: directory } = process.env
  async function mobilePage() {
    const page = await context.newPage()
    await page.setViewportSize({ width: 390, height: 750 })
    await page.goto(url)
    return page
  }
  let page = await mobilePage()
  const button = name => page.getByRole('button', { name, exact: true })
  const field = name => page.getByLabel(name, { exact: true })
  const checkWidth = async () => {
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  }
  await field('Access code').fill(code)
  await button('Unlock').tap()
  await button('Hosts').tap()
  await button('Add host').tap()
  await field('SSH alias').fill(host)
  await field('Default directory').fill(root)
  await checkWidth()
  await button('Save host').tap()
  await button('Test connection').tap()
  await page.getByText('Reachable', { exact: true }).waitFor()
  await button('Edit').tap()
  await field('Display name').fill('Studio Mac')
  await button('Save host').tap()
  await page.getByText('Studio Mac', { exact: true }).waitFor()
  await page.reload()

  await button('Sessions').tap()
  await button('New session').tap()
  assert.ok(await page.getByRole('radio', { name: 'Shell', exact: true }).isChecked())
  await page.getByRole('combobox', { name: 'Host', exact: true }).selectOption(host)
  assert.equal(await field('Working directory').inputValue(), root)
  await field('Session name').fill('managed-1')
  await field('Working directory').fill(root + '/missing')
  await button('Create and open').tap()
  await page.getByRole('alert').waitFor()
  await field('Working directory').fill(directory)
  await checkWidth()
  await button('Create and open').tap()

  async function proof(name, setup = '') {
    await button('Show keyboard').tap()
    await page.locator('.xterm-helper-textarea:focus').waitFor({ state: 'attached' })
    await page.keyboard.type(`${setup}echo "$$ $KM_CHECK $PWD" > "$TMUX_TMPDIR/${name}"`)
    await button('Enter').tap()
    const value = await marker(name)
    await button('Detach').tap()
    return value
  }
  const before = await proof('managed-before', 'unset HISTFILE; KM_CHECK=kept; ')
  const pid = before.split(' ')[0]
  assert.match(pid, /^\d+$/)
  assert.equal(before, `${pid} kept ${directory}\n`)
  await button('Open terminal').tap()
  assert.equal(await proof('managed-after'), before)
  await button('Stop').tap()
  await button('Stop session').waitFor()
  await checkWidth()
  await button('Cancel').tap()
  await button('Check').tap()
  await button('Stop').tap()
  await button('Stop session').tap()
  await page.getByText('Stopped', { exact: true }).waitFor()
  assert.equal(await button('Open terminal').count(), 0)

  await button('New session').tap()
  await page.getByRole('radio', { name: 'Codex', exact: true }).tap()
  await field('Session name').fill('managed-codex')
  await field('Working directory').fill(directory)
  await checkWidth()
  await button('Create and open').tap()
  // Wait for rendered output, including a reply that cannot come from PTY echo.
  const output = text => page.locator('.xterm-rows').filter({ hasText: text }).waitFor()
  await output('KM-CODEX-READY')
  await checkFit(page)
  const codexPid = (await marker('codex-starts')).split(' ')[0]
  assert.match(codexPid, /^\d+$/)
  async function prompt(text, turn) {
    await button('Show keyboard').tap()
    await page.locator('.xterm-helper-textarea:focus').waitFor({ state: 'attached' })
    await page.keyboard.type(text)
    await button('Enter').tap()
    await output(`KM-REPLY-${codexPid}-${turn}-${text}`)
  }
  await prompt('first', 1)
  await page.close()
  page = await mobilePage()
  const codex = page.getByRole('listitem').filter({ hasText: 'managed-codex' })
  await codex.getByText('Codex', { exact: true }).waitFor()
  await button('Open terminal').tap()
  await output(`KM-REPLY-${codexPid}-1-first`)
  await prompt('第二条', 2)
  assert.equal(await marker('codex-starts'), `${codexPid} ${directory}\n`)
  await button('Detach').tap()
  await codex.getByRole('button', { name: 'Stop', exact: true }).tap()
  await button('Stop session').tap()
  await codex.getByText('Stopped', { exact: true }).waitFor()
  assert.equal(await button('Open terminal').count(), 0)

  await button('Hosts').tap()
  await button('Remove').tap()
  await button('Remove host').tap()
  await page.getByText('No hosts yet').waitFor()
  await page.close()
  console.log(`${BROWSER} passed: mobile host setup, directory override, shell and Codex fixture continuity and stop`)
}

try {
  const context = await browser.newContext({ hasTouch: true, isMobile: true })
  context.setDefaultTimeout(12000)
  if (process.argv[2] === 'manage') await verifyManagement(context)
  else await verifyShared(context)
} finally {
  await browser.close()
}
