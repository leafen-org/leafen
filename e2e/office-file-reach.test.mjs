// A page's Word file opened in the office's editor reaches the file it
// opened and nothing else of the person's, in a headless browser: the
// office's screen for it runs in the file's window with no session or token
// of its own, and the window answers its calls as the person for that one
// file alone. The walk puts a probe in the screen's place — the same
// address, the same app SDK — and has it ask for the file it opened, another
// file of the same person's, the person's start, a new page, a store, an
// action, a page to open, a room and an outside address: the file it opened
// comes, everything else is refused.
//
//   npm --prefix e2e test
//
// runs it against dist/leafen (harness.mjs says how to name another
// program, other ports or another Chromium).

import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { after, before, describe, test } from 'node:test'

import { api, connectAgent } from './agent.mjs'
import { launchBrowser, personBrowser, screenText, setUpFromFirstScreen, startServer } from './harness.mjs'

const stepTimeout = 300_000
const seen = 90_000

// The probe the screen's address answers with in the walk: it connects with
// the app SDK, as the office's screen does — its module written into the
// page, which then loads nothing of its own — and tries each call, saying
// what came of each.
const sdk = readFileSync(fileURLToPath(new URL('../sdk/app/dist/index.js', import.meta.url)), 'utf8')
const probe = (otherFile, pageId) => `<!doctype html><html><head><meta charset="utf-8"><script type="module">
${sdk}
const leafen = await connect();
const own = encodeURIComponent(leafen.context.file.fileId);
const tried = async (name, run) => {
  try {
    const answer = await run();
    return [name, answer && typeof answer === "object" && "status" in answer ? "answered " + answer.status : "answered"];
  } catch (error) {
    return [name, "refused"];
  }
};
const results = Object.fromEntries(await Promise.all([
  tried("own", () => leafen.api("GET", "/files/" + own)),
  tried("ownAgainWithMore", () => leafen.api("GET", "/files/" + own + "?download=1")),
  tried("ownChanged", () => leafen.api("PATCH", "/files/" + own, { name: "x" })),
  tried("other", () => leafen.api("GET", "/files/${encodeURIComponent(otherFile)}")),
  tried("start", () => leafen.api("GET", "/bootstrap")),
  tried("newPage", () => leafen.api("POST", "/pages", { title: "made by the screen" })),
  tried("store", () => leafen.kv({ command: "get", key: "a" })),
  tried("ownStore", () => leafen.storage.get("a")),
  tried("action", () => leafen.action("anything", {})),
  tried("openPage", () => leafen.openPage("${pageId}")),
  tried("navigate", () => leafen.navigate("elsewhere")),
  tried("room", () => leafen.room("a")),
  tried("relay", () => leafen.relay({ method: "GET", url: "https://example.com/" })),
]));
console.log("reach:" + JSON.stringify(results));
</script></head><body></body></html>`

describe("what the office's screen on a page's file reaches", () => {
  let server, browser, agent, page

  before(async () => {
    server = await startServer({ services: 'pages,drive,office' })
    browser = await launchBrowser()
    const context = await personBrowser(browser)
    context.setDefaultTimeout(seen)
    page = await context.newPage()
    page = await setUpFromFirstScreen(page, server.origin, 'Owner Person')
    agent = await connectAgent(server)
  })

  after(async () => {
    await browser?.close()
    await server?.stop()
  })

  test('the file it opened, and nothing else', { timeout: stepTimeout }, async () => {
    try {
      const make = (name, pageId) => api(agent, 'POST', `/workspaces/${agent.workspaceId}/documents`, {
        requestId: randomUUID(), service: 'office', opener: 'docx', type: '.docx', name, ...(pageId ? { pageId } : { homeTitle: 'Documents' }),
      })
      const { document: plan } = await make('Plan')
      const { document: other } = await make('Other', plan.pageId)
      await page.context().route(/\/office\/engine\/[^/]+\/[^/]+\/index\.html(?:[?#].*)?$/u,
        (route) => route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body: probe(other.fileId, plan.pageId) }))
      const said = []
      const heard = new Promise((done) => page.on('console', (message) => {
        said.push(message.text().slice(0, 200))
        if (message.text().startsWith('reach:')) done(JSON.parse(message.text().slice('reach:'.length)))
      }))
      await page.goto(`${server.origin}/p/${plan.pageId}`)
      await page.getByRole('button', { name: /^Open Plan\.docx/u }).click()
      const reach = await Promise.race([heard, new Promise((_, failed) => setTimeout(() =>
        failed(new Error(`the probe said nothing: ${said.slice(-8).join(' | ')}`)), seen))])
      assert.deepEqual(reach, {
        own: 'answered 200', ownAgainWithMore: 'refused', ownChanged: 'refused', other: 'refused', start: 'refused', newPage: 'refused',
        store: 'refused', ownStore: 'refused', action: 'refused', openPage: 'refused', navigate: 'refused', room: 'refused', relay: 'refused',
      })
    } catch (error) {
      if (error instanceof Error && page && !page.isClosed()) {
        error.stack = `${error.stack}\nthe screen at ${page.url()}: ${await screenText(page, 800)}\nthe end of the server's log:\n${server.logTail(30)}`
      }
      throw error
    }
  })
})
