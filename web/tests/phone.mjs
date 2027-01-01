import assert from 'node:assert/strict'
import jsQR from 'jsqr'
import { PNG } from 'pngjs'
import { chromium, webkit } from 'playwright'

const { BROWSER = 'chromium', KITEMUX_TEST_URL: url, KITEMUX_TEST_CODE: code,
  KITEMUX_TEST_HOST: host, KITEMUX_TEST_ROOT: root, KITEMUX_TEST_TLS: tls } = process.env
delete process.env.KITEMUX_TEST_CODE

// Decode pixels independently of the app and never log or save an invitation.
async function scan(mac) {
  const image = PNG.sync.read(await mac.locator('.phone-qr').screenshot())
  const decoded = jsQR(new Uint8ClampedArray(image.data), image.width, image.height)
  assert.ok(decoded, 'unreadable QR code')
  const link = new URL(decoded.data)
  assert.ok(link.hash.startsWith('#pair=') && !link.search && !link.href.includes(code))
  assert.equal(link.protocol, tls ? 'https:' : 'http:')
  return link
}

const browser = await ({ chromium, webkit })[BROWSER].launch()
const button = (page, name) => page.getByRole('button', { name, exact: true })
try {
  const mac = await browser.newPage()
  mac.setDefaultTimeout(15000)
  await mac.goto(url)
  await mac.getByLabel('Access code').fill(code)
  await button(mac, 'Unlock').click()
  await button(mac, 'Pair phone').click()
  const link = await scan(mac)
  const mobile = await browser.newContext({
    viewport: { width: 390, height: 750 }, hasTouch: true, isMobile: true,
    ignoreHTTPSErrors: !!tls, // Only the loopback test uses an ephemeral certificate.
  })
  mobile.setDefaultTimeout(15000)
  const phone = await mobile.newPage()
  let exchanges = 0
  phone.on('request', request => {
    assert.ok(!request.url().includes(link.hash.slice(6)))
    if (request.url().endsWith('/api/pair')) exchanges++
  })
  await phone.goto(link.href)
  await button(phone, 'Hosts').waitFor()
  assert.ok(!new URL(phone.url()).hash)
  assert.equal(exchanges, 1)
  assert.equal(await button(phone, 'Pair phone').count(), 0)
  await mac.getByText('Phone paired', { exact: true }).waitFor()

  const other = await browser.newPage({ ignoreHTTPSErrors: !!tls })
  await other.goto(link.href)
  await other.getByText('Scan a new QR code', { exact: true }).waitFor()
  await other.close()

  await button(phone, 'Hosts').tap()
  await button(phone, 'Add host').tap()
  await phone.getByLabel('SSH alias').fill(host)
  await button(phone, 'Save host').tap()
  await button(phone, 'Sessions').tap()
  await button(phone, 'New session').tap()
  await phone.getByRole('radio', { name: 'Codex', exact: true }).tap()
  await phone.getByLabel('Session name').fill('phone-codex')
  await phone.getByLabel('Working directory').fill(root)
  await button(phone, 'Create and open').tap()
  const output = text => phone.locator('.xterm-rows').filter({ hasText: text }).waitFor()
  await output('KM-CODEX-READY')
  await button(phone, 'Show keyboard').tap()
  await phone.keyboard.type('wifi-test')
  await button(phone, 'Enter').tap()
  await output(/KM-REPLY-\d+-1-wifi-test/)
  await phone.reload()
  await button(phone, 'Open terminal').tap()
  await output(/KM-REPLY-\d+-1-wifi-test/)
  assert.equal(exchanges, 1)

  await button(mac, 'Revoke access').click()
  await button(phone, 'Reconnect').waitFor()
  await phone.reload()
  await phone.getByText('Scan a new QR code', { exact: true }).waitFor()
  await mac.reload()
  await button(mac, 'Open terminal').click()
  await mac.locator('.xterm-rows').filter({ hasText: /KM-REPLY-\d+-1-wifi-test/ }).waitFor()
  await button(mac, 'Detach').click()
  const row = mac.getByRole('listitem').filter({ hasText: 'phone-codex' })
  await button(row, 'Stop').click()
  await button(mac, 'Stop session').click()
  await row.getByText('Stopped', { exact: true }).waitFor()
  console.log(BROWSER, 'passed QR decoding, pairing, replay rejection, Codex fixture, reload and live revocation')
} catch (error) {
  // Playwright errors can include the navigated URL and its fragment.
  console.error(error.message.replace(/#pair=[^\s"']+/g, '#pair=REDACTED'))
  process.exitCode = 1
} finally {
  await browser.close()
}
