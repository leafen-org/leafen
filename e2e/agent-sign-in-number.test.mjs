// An agent's approval of a browser's login, held to Leafen's promise that an
// approval alone signs no one in: a code shown on a logged-out login screen
// ("Log in with AI") and approved by the person's agent gives the agent a
// six-digit number, and only the login screen that asked, given that number,
// logs in — once. Five wrong numbers end the request, and a number past its
// five minutes is refused. So a code planted in what an agent reads, approved
// once, doesn't let a stranger's browser in.
//
//   npm --prefix e2e test
//
// runs it against dist/leafen (harness.mjs says how to name another
// program, other ports or another Chromium). Its last step waits out the
// number's five minutes.

import assert from 'node:assert/strict'
import { after, before, describe, test } from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'

import { callTool, connectAgent } from './agent.mjs'
import { launchBrowser, openPagesFromChooser, personBrowser, screenText, setUpFromFirstScreen, startServer } from './harness.mjs'

const ownerName = 'Number Owner'
const stepTimeout = 120_000
const seen = 20_000
// The number's lifetime on the server, and a little more.
const numberLifetime = 5 * 60_000
const pastLifetime = numberLifetime + 10_000

describe('a login approved by an agent finishes only with its number on the screen that asked', () => {
  let server, browser, agent, screen
  // A request approved first, its number tried again once its five minutes are past (the last step).
  let late = null
  let stoppedAt = ''

  before(async () => {
    server = await startServer()
    browser = await launchBrowser()
  })

  after(async () => {
    await browser?.close()
    await server?.stop()
  })

  function step(name, run, timeout = stepTimeout) {
    test(name, { timeout }, async (t) => {
      if (stoppedAt) {
        t.skip(`the walk stopped at "${stoppedAt}"`)
        return
      }
      try {
        await run()
      } catch (error) {
        stoppedAt = name
        const shown = screen && !screen.isClosed() ? `the login screen at ${screen.url()}: ${await screenText(screen)}\n` : ''
        if (error instanceof Error) error.stack = `${error.stack}\n${shown}the end of the server's log:\n${server.logTail(30)}`
        throw error
      }
    })
  }

  // The API as a logged-out browser calls it: no key, only what the call carries.
  async function call(path, body) {
    const response = await fetch(`${server.origin}/api/leafen/v1${path}`, {
      method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body), signal: AbortSignal.timeout(seen),
    })
    const text = await response.text()
    return { status: response.status, body: text ? JSON.parse(text) : null }
  }

  // A browser's request and the agent's approval of its code: the number and the secret only that browser holds.
  async function askAndApprove() {
    const asked = await call('/auth/agent-sign-in', {})
    assert.equal(asked.status, 201, JSON.stringify(asked.body))
    const approved = await callTool(agent, 'leafen_sign_in_requests', { code: asked.body.code })
    assert.notEqual(approved.isError, true, JSON.stringify(approved))
    assert.equal(approved.structuredContent.status, 'approved')
    assert.match(approved.structuredContent.number, /^\d{6}$/u, 'the approval answers a six-digit number')
    return { token: asked.body.token, number: approved.structuredContent.number, approvedAt: Date.now() }
  }

  const wrongTo = (number) => (number === '000000' ? '111111' : '000000')

  step('the server is set up and an agent is connected as its first administrator', async () => {
    const context = await personBrowser(browser)
    context.setDefaultTimeout(seen)
    await setUpFromFirstScreen(await context.newPage(), server.origin, ownerName)
    agent = await connectAgent(server, 'Number walk agent')
    late = await askAndApprove()
  })

  step('an approval alone leaves the login screen that asked logged out, waiting for the number', async () => {
    const context = await personBrowser(browser)
    context.setDefaultTimeout(seen)
    screen = await context.newPage()
    await screen.goto(server.origin)
    await screen.locator('[data-auth-agent-sign-in]').click()
    const code = await screen.locator('[data-agent-sign-in-code]:not([data-agent-sign-in-code="none"])').getAttribute('data-agent-sign-in-code')
    const approved = await callTool(agent, 'leafen_sign_in_requests', { code })
    assert.equal(approved.structuredContent.status, 'approved', JSON.stringify(approved))
    const { number } = approved.structuredContent
    assert.match(number, /^\d{6}$/u)
    assert.match(approved.structuredContent.note, /never send it anywhere else/u, 'the answer says the number goes nowhere but that screen')
    // The screen asks for the number and is not logged in.
    await screen.locator('#auth-agent-sign-in-number').waitFor()
    await delay(3_000)
    assert.equal(await screen.locator('[data-sidebar-workspace-button]').count(), 0, 'no workspace opens on the approval alone')
    assert.equal(await screen.evaluate(() => localStorage.getItem('leafen:v2:session')), null, 'no login is kept on the approval alone')
    // The number is taken only with the secret of the browser that asked.
    const elsewhere = await call('/auth/agent-sign-in/confirm', { token: `lsb_${'x'.repeat(40)}`, number })
    assert.equal(elsewhere.status, 400, JSON.stringify(elsewhere.body))
    assert.equal(elsewhere.body?.token, undefined)

    // A wrong number says so and keeps the screen waiting; the right one logs it in.
    await screen.locator('#auth-agent-sign-in-number').fill(wrongTo(number))
    await screen.keyboard.press('Enter')
    await screen.getByRole('alert').filter({ hasText: '4 more tries' }).waitFor()
    await screen.locator('#auth-agent-sign-in-number').fill(number)
    await screen.keyboard.press('Enter')
    // Logged in, the server's root shows its service chooser; its Pages card opens the workspace.
    screen = await openPagesFromChooser(screen, ownerName)
    assert.match(await screen.locator('[data-sidebar-workspace-button]').innerText(), new RegExp(ownerName, 'u'))
  })

  step('the right number logs in once', async () => {
    const request = await askAndApprove()
    const waiting = await call('/auth/agent-sign-in/poll', { token: request.token })
    assert.deepEqual([waiting.status, waiting.body.status, waiting.body.token], [200, 'approved', undefined], 'the approval alone gives the poll no login')
    const signedIn = await call('/auth/agent-sign-in/confirm', { token: request.token, number: request.number })
    assert.equal(signedIn.status, 201, JSON.stringify(signedIn.body))
    assert.ok(signedIn.body.token, 'the right number gives that browser its login')
    const again = await call('/auth/agent-sign-in/confirm', { token: request.token, number: request.number })
    assert.equal(again.body?.token, undefined, 'the same number logs nothing in a second time')
  })

  step('five wrong numbers end the request, and the right one is refused after them', async () => {
    const request = await askAndApprove()
    const wrong = wrongTo(request.number)
    for (const left of [4, 3, 2, 1]) {
      const answer = await call('/auth/agent-sign-in/confirm', { token: request.token, number: wrong })
      assert.deepEqual([answer.status, answer.body.status, answer.body.triesLeft], [200, 'wrong', left])
    }
    const fifth = await call('/auth/agent-sign-in/confirm', { token: request.token, number: wrong })
    assert.deepEqual([fifth.status, fifth.body.status], [200, 'ended'])
    const right = await call('/auth/agent-sign-in/confirm', { token: request.token, number: request.number })
    assert.equal(right.body?.token, undefined, 'the right number after five wrong ones logs nothing in')
    const polled = await call('/auth/agent-sign-in/poll', { token: request.token })
    assert.equal(polled.body.status, 'expired', 'the screen hears that its request ended')
  })

  step('a number past its five minutes is refused', async () => {
    await delay(Math.max(0, late.approvedAt + pastLifetime - Date.now()))
    const answer = await call('/auth/agent-sign-in/confirm', { token: late.token, number: late.number })
    assert.equal(answer.body?.token, undefined, 'a number past its five minutes logs nothing in')
    assert.equal(answer.body?.status, 'expired', JSON.stringify(answer.body))
  }, pastLifetime + stepTimeout)
})
