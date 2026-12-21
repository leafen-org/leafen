// Two people editing one page at once, each in a browser of their own: what
// both type at the same moment — in the same paragraph and in others — ends
// the same on both screens and on the server, with every letter kept; what
// one types offline joins the page when they are back, beside what the other
// typed meanwhile; two columns of the same table row changed at once both
// stay; and after the server program restarts, all of it is still there.
// The page and its table are made through the API by an agent the owner
// connected; what the server holds is read back through MCP and the API.
//
//   npm --prefix e2e test
//
// runs it against dist/leafen (harness.mjs says how to name another
// program, other ports or another Chromium).

import assert from 'node:assert/strict'
import { after, before, describe, test } from 'node:test'

import { addBlocks, addDatabase, connectAgent, makePage, readPageByMCP, readRows } from './agent.mjs'
import { launchBrowser, personBrowser, screenText, setUpFromFirstScreen, startServer } from './harness.mjs'
import { joinByInvite, shareByInvite } from './people.mjs'

const paragraphs = ['The first paragraph.', 'The second paragraph.', 'The third paragraph.']
const stepTimeout = 180_000
const seen = 30_000

describe('two people editing one page', () => {
  let server, browser, agent, owner, second, pageId, table
  const typed = []
  let stoppedAt = ''

  before(async () => {
    server = await startServer()
    browser = await launchBrowser()
    const ownerContext = await personBrowser(browser)
    ownerContext.setDefaultTimeout(seen)
    await ownerContext.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: server.origin })
    owner = await ownerContext.newPage()
    owner = await setUpFromFirstScreen(owner, server.origin, 'Owner Person')
    agent = await connectAgent(server)
    pageId = await makePage(agent, 'Shared draft')
    await addBlocks(agent, pageId, paragraphs.map((text) => ({ type: 'paragraph', text })))
    table = await addDatabase(agent, pageId, { title: 'Trip tasks', columns: [{ name: 'Notes', type: 'rich_text' }, { name: 'Points', type: 'number' }],
      rows: [{ Name: 'Pack the tent' }] })
    await owner.goto(`${server.origin}/p/${pageId}`)
    await body(owner).filter({ hasText: paragraphs[2] }).waitFor()
    const invite = await shareByInvite(owner, 'second@example.test', 'edit')
    const secondContext = await personBrowser(browser)
    secondContext.setDefaultTimeout(seen)
    second = await joinByInvite(secondContext, invite, 'Second Person')
    await body(second).filter({ hasText: paragraphs[2] }).waitFor()
  })

  after(async () => {
    await browser?.close()
    await server?.stop()
  })

  function step(name, run) {
    test(name, { timeout: stepTimeout }, async (t) => {
      if (stoppedAt) {
        t.skip(`the walk stopped at "${stoppedAt}"`)
        return
      }
      try {
        await run()
      } catch (error) {
        stoppedAt = name
        const screens = []
        for (const [who, page] of [['the owner', owner], ['the second person', second]]) {
          if (page && !page.isClosed()) screens.push(`${who}'s screen at ${page.url()}: ${await screenText(page, 800)}`)
        }
        if (error instanceof Error) error.stack = `${error.stack}\n${screens.join('\n')}\nthe end of the server's log:\n${server.logTail(30)}`
        throw error
      }
    })
  }

  step('what two people type at the same moment, in one paragraph and in others, ends the same for both, every letter kept', async () => {
    const atOnce = [
      { page: owner, paragraph: paragraphs[0], at: 'End', words: ' Owner adds this.' },
      { page: owner, paragraph: paragraphs[1], at: 'End', words: ' Owner in the second.' },
      { page: second, paragraph: paragraphs[0], at: 'Home', words: 'Second starts here. ' },
      { page: second, paragraph: paragraphs[2], at: 'End', words: ' Second in the third.' },
    ]
    // Each person types their two in turn, both people at once.
    await Promise.all([owner, second].map(async (page) => {
      for (const edit of atOnce.filter((each) => each.page === page)) await typeIn(page, edit.paragraph, edit.at, edit.words)
    }))
    typed.push(...atOnce.map(({ words }) => words.trim()))
    await sameOnBoth()
    const first = lines(await body(owner).innerText())[0]
    assert.equal(first, `Second starts here. ${paragraphs[0]} Owner adds this.`, 'the shared paragraph holds both people\'s words around its own')
  })

  step('what one person types offline joins the page when they are back, beside what the other typed meanwhile', async () => {
    await second.context().setOffline(true)
    await typeIn(second, 'Second in the third.', 'End', ' Typed while away.')
    await typeIn(owner, 'Owner in the second.', 'End', ' Typed meanwhile.')
    await body(second).filter({ hasText: 'Typed while away.' }).waitFor()
    await body(owner).filter({ hasText: 'Typed meanwhile.' }).waitFor()
    // Apart, neither sees the other's words.
    await new Promise((done) => setTimeout(done, 1500))
    assert.equal((await body(owner).innerText()).includes('Typed while away.'), false, 'the owner doesn\'t see what was typed offline yet')
    assert.equal((await body(second).innerText()).includes('Typed meanwhile.'), false, 'offline, the second person doesn\'t see the owner\'s words yet')
    await second.context().setOffline(false)
    typed.push('Typed while away.', 'Typed meanwhile.')
    await sameOnBoth()
  })

  step('two columns of the same table row changed at once both stay', async () => {
    await Promise.all([
      setCell(owner, 'Notes', 'Owner note'),
      setCell(second, 'Points', '7'),
    ])
    for (const page of [owner, second]) {
      await page.locator('main [role="row"][data-table-row-id]', { hasText: 'Owner note' }).filter({ hasText: '7' }).waitFor()
    }
    const [row] = await readRows(agent, pageId, table.sourceId)
    assert.equal(row.values[table.columnIds.Notes], 'Owner note')
    assert.equal(row.values[table.columnIds.Points], 7)
  })

  step('after the server program restarts, both people find all of it still there', async () => {
    await server.restart()
    for (const page of [owner, second]) await page.reload()
    await sameOnBoth()
    for (const page of [owner, second]) {
      await page.locator('main [role="row"][data-table-row-id]', { hasText: 'Owner note' }).filter({ hasText: '7' }).waitFor()
    }
    const [row] = await readRows(agent, pageId, table.sourceId)
    assert.equal(row.values[table.columnIds.Notes], 'Owner note')
    assert.equal(row.values[table.columnIds.Points], 7)
  })

  // Waits until both screens show the same text with every word typed in it,
  // and the server holds it too.
  async function sameOnBoth() {
    const deadline = Date.now() + seen
    let shown = []
    for (;;) {
      shown = await Promise.all([owner, second].map(async (page) => lines(await body(page).innerText())))
      const all = typed.every((words) => shown.every((each) => each.join('\n').includes(words)))
      if (all && shown[0].join('\n') === shown[1].join('\n')) break
      if (Date.now() > deadline) assert.fail(`the two screens didn't come to the same text with every word typed:\n${JSON.stringify(shown, null, 1)}`)
      await new Promise((done) => setTimeout(done, 250))
    }
    for (const original of ['The first paragraph.', 'The second paragraph.', 'The third paragraph.']) {
      assert.ok(shown[0].join('\n').includes(original), `the page's own words "${original}" are kept`)
    }
    const deadlineServer = Date.now() + seen
    for (;;) {
      const { content } = await readPageByMCP(agent, pageId)
      if (typed.every((words) => content.includes(words))) break
      if (Date.now() > deadlineServer) assert.fail(`the server's page lacks some of what was typed:\n${content}`)
      await new Promise((done) => setTimeout(done, 500))
    }
  }
})

function body(page) {
  return page.locator('[data-native-editor-content]')
}

// The page's paragraphs as the screen shows them, empty lines left out.
function lines(text) {
  return text.split('\n').map((line) => line.trim()).filter(Boolean)
}

// Clicks into the paragraph holding `words`, goes to its start or end, and types.
// As a person looks for the caret before typing, it types only once the caret
// stands in that paragraph: the other person's words landing at the moment of
// the click can leave the caret where it was, and the click is made again.
async function typeIn(page, words, at, typing) {
  const target = body(page).getByText(words).first()
  for (let tries = 1; ; tries++) {
    await target.click()
    await page.keyboard.press(at)
    const inside = await target.evaluate((element) => {
      const node = document.getSelection()?.anchorNode
      return !!node && element.contains(node)
    }).catch(() => false)
    if (inside) break
    if (tries >= 5) assert.fail(`the caret didn't go into the paragraph holding "${words}"`)
    await new Promise((done) => setTimeout(done, 250))
  }
  await page.keyboard.type(typing)
}

// Types a value into the table's only row's cell of `column`, and ends it with Enter.
async function setCell(page, column, value) {
  const headers = await page.locator('main [role="columnheader"][data-property-id]').allInnerTexts()
  const index = headers.map((name) => name.trim()).indexOf(column)
  const cell = page.locator(`main [role="row"][data-table-row-id] [data-col-index="${index}"]`)
  await cell.click()
  await page.keyboard.type(value)
  await page.keyboard.press('Enter')
}
