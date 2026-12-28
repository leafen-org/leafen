// The browser walks' harness: the built server program run as its own
// process on an empty folder, and a headless Chromium that reaches it only
// as a person's browser does, at its address. Nothing here reads Leafen's
// insides; a step checks what the screen shows.
//
// LEAFEN_E2E_BINARY names the server program (a path from the repository's
// root, default dist/leafen: npm --prefix web run build, then go build -o
// dist/leafen ./cmd/leafen). LEAFEN_E2E_PORTS ("<http>,<door>") names the two
// loopback ports to serve on instead of free ones. LEAFEN_E2E_BROWSER names a
// Chromium program instead of the one playwright-core installed
// (npx playwright-core install --only-shell chromium).

import { spawn } from 'node:child_process'
import { existsSync, mkdtempSync, openSync, readFileSync, rmSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, isAbsolute, join, resolve } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'

const repositoryRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const serverStart = 90_000

/** The server program the walk runs. */
export function serverProgram() {
  const named = (process.env.LEAFEN_E2E_BINARY ?? '').trim() || 'dist/leafen'
  const path = isAbsolute(named) ? named : join(repositoryRoot, named)
  if (!existsSync(path)) {
    throw new Error(`no server program at ${path}: build it first (npm --prefix web run build, then go build -o dist/leafen ./cmd/leafen), or name one with LEAFEN_E2E_BINARY`)
  }
  return path
}

async function freePort() {
  const listener = createServer()
  await new Promise((done, failed) => listener.once('error', failed).listen(0, '127.0.0.1', done))
  const { port } = listener.address()
  await new Promise((done) => listener.close(done))
  return port
}

/** The server's port and its tunnel door's: LEAFEN_E2E_PORTS, or two free loopback ports. */
export async function serverPorts() {
  const named = (process.env.LEAFEN_E2E_PORTS ?? '').trim()
  if (!named) return [await freePort(), await freePort()]
  const ports = named.split(',').map((each) => Number(each.trim()))
  if (ports.length !== 2 || ports.some((each) => !Number.isInteger(each) || each <= 0)) {
    throw new Error(`LEAFEN_E2E_PORTS is "<http port>,<door port>", not ${JSON.stringify(named)}`)
  }
  return ports
}

/**
 * Starts the server program on a new empty folder and waits until its
 * health answers ok. Outward connections are off and the update check too,
 * so the walk asks nothing of the network. `restart` stops it as Ctrl-C
 * does and starts it again on the same folder and port. `services` names those
 * it runs beside the pages, which a new server begins with alone.
 */
export async function startServer({ services = '' } = {}) {
  const program = serverProgram()
  const [port, door] = await serverPorts()
  const root = mkdtempSync(join(tmpdir(), 'leafen-e2e-'))
  const data = join(root, 'data')
  const log = join(root, 'server.log')
  const origin = `http://127.0.0.1:${port}`
  const environment = {
    ...process.env,
    LEAFEN_SETUP_OPEN_MODE: 'print',
    LEAFEN_UPDATE_CHECK: 'off',
    LEAFEN_OUTWARD_CONNECTIONS: 'off',
    LEAFEN_TUNNEL_DOOR_PORT: String(door),
    LEAFEN_SERVICES: services,
  }
  let child = null
  let exited = null
  let exit = Promise.resolve()
  const logTail = (lines = 60) => {
    try {
      return readFileSync(log, 'utf8').trimEnd().split('\n').slice(-lines).join('\n')
    } catch {
      return ''
    }
  }
  const halt = async () => {
    if (!child || exited) return
    child.kill('SIGINT')
    const stopped = await Promise.race([exit.then(() => true), delay(30_000, false, { ref: false })])
    if (!stopped) {
      child.kill('SIGKILL')
      await exit
    }
  }
  const launch = async () => {
    const output = openSync(log, 'a')
    child = spawn(program, ['--dir', data, 'serve', '--http', `127.0.0.1:${port}`], { env: environment, stdio: ['ignore', output, output] })
    exited = null
    const started = child
    exit = new Promise((done) => started.once('exit', (code, signal) => { exited = { code, signal }; done() }))
    const deadline = Date.now() + serverStart
    for (;;) {
      const healthy = await fetch(`${origin}/api/leafen/v1/health`, { signal: AbortSignal.timeout(5_000) })
        .then(async (response) => response.ok && (await response.json()).status === 'ok', () => false)
      if (healthy) return
      if (exited) throw new Error(`the server stopped before it answered (${JSON.stringify(exited)}):\n${logTail()}`)
      if (Date.now() > deadline) throw new Error(`the server's health didn't answer ok within ${serverStart / 1000} s:\n${logTail()}`)
      await delay(250)
    }
  }
  const server = {
    origin,
    root,
    data,
    program,
    environment,
    logTail,
    async restart() {
      await halt()
      await launch()
    },
    async stop() {
      await halt()
      rmSync(root, { recursive: true, force: true })
    },
  }
  try {
    await launch()
  } catch (error) {
    await server.stop()
    throw error
  }
  return server
}

/** A headless Chromium: LEAFEN_E2E_BROWSER's, or the one playwright-core installed. */
export function launchBrowser() {
  const executablePath = (process.env.LEAFEN_E2E_BROWSER ?? '').trim() || undefined
  return chromium.launch({ executablePath, headless: true })
}

/**
 * A browser of its own for one person: its own storage, so two of them are
 * two people signed in side by side, in English at a desktop's size.
 */
export function personBrowser(browser) {
  return browser.newContext({ locale: 'en-US', viewport: { width: 1280, height: 800 } })
}

/**
 * Sets a new server up from its first screen as its first administrator:
 * the language (English), the name, and the first run's two questions — a
 * public address and connecting an agent — answered "later". The server's
 * service chooser shows then, and its Pages icon opens the workspace: it
 * ends with the workspace open, and answers the tab it is open in, which
 * the walk goes on in.
 */
export async function setUpFromFirstScreen(page, origin, name) {
  await page.goto(origin)
  await page.locator('[data-testid="first-run-language"]').getByRole('button', { name: 'Continue' }).click()
  await page.locator('#setup-display-name').fill(name)
  await page.locator('[data-testid="instance-setup"] button[type="submit"]').click()
  await page.locator('[data-remote-choice="later"]').click()
  await page.locator('[data-first-run-agents-later]').click()
  return openPagesFromChooser(page, name)
}

/**
 * Presses the service chooser's Pages icon, shown at the server's root, which
 * opens the pages in a tab of their own, the chooser staying in its tab, and
 * waits there for the workspace: its switcher holding the name (`name`, the
 * workspace's or a part of it, when given) once the list has come — before
 * that the switcher is there with its mark and name empty. Answers the pages'
 * tab; the chooser's, not walked any further, is closed.
 */
export async function openPagesFromChooser(page, name) {
  const icon = page.locator('[data-service-chooser] [data-desktop-landing-card="pages"]')
  const [pages] = await Promise.all([page.context().waitForEvent('page'), icon.click()])
  await pages.locator('[data-sidebar-workspace-button]').filter({ hasText: name ?? /\S/u }).waitFor()
  await icon.waitFor()
  await page.close()
  return pages
}

/**
 * What the screen shows, in one line, to say where a step stopped: a window
 * open over the page first, then the page.
 */
export async function screenText(page, length = 400) {
  const line = (text) => text.replace(/\s+/gu, ' ').trim()
  const windows = await page.locator('[role="dialog"], [role="alertdialog"]').allInnerTexts().catch(() => [])
  const body = await page.locator('body').innerText({ timeout: 2_000 }).catch(() => '')
  const open = windows.map(line).filter(Boolean).map((text) => `[window: ${text.slice(0, length)}] `).join('')
  return `${open}${line(body).slice(0, length)}`
}
