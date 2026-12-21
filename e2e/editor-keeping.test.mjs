// What a page and a table keep through the editor, in a headless browser: a
// long text typed is all there after a reload; undo takes typing back and
// redo brings it back as it was; blocks copied and pasted within a page keep
// their kinds and their words; and a page of 2,000 blocks and a table of
// 20,000 rows, made through the API, open, take a change, and come back
// whole after a reload. Time limits are generous: this checks what is kept,
// not how fast.
//
//   npm --prefix e2e test
//
// runs it against dist/leafen (harness.mjs says how to name another
// program, other ports or another Chromium).

import assert from 'node:assert/strict'
import { after, before, describe, test } from 'node:test'

import { addBlocks, addDatabase, connectAgent, countRows, makePage, readPageByMCP, readRows } from './agent.mjs'
import { launchBrowser, personBrowser, screenText, setUpFromFirstScreen, startServer } from './harness.mjs'

const stepTimeout = 600_000
const seen = 120_000
const bigPageBlocks = 2000
const bigTableRows = 20_000

describe('what the editor keeps', () => {
  let server, browser, agent, page

  before(async () => {
    server = await startServer()
    browser = await launchBrowser()
    const context = await personBrowser(browser)
    context.setDefaultTimeout(seen)
    await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: server.origin })
    page = await context.newPage()
    page = await setUpFromFirstScreen(page, server.origin, 'Owner Person')
    agent = await connectAgent(server)
  })

  after(async () => {
    await browser?.close()
    await server?.stop()
  })

  function step(name, run) {
    test(name, { timeout: stepTimeout }, async () => {
      try {
        await run()
      } catch (error) {
        if (error instanceof Error && page && !page.isClosed()) {
          error.stack = `${error.stack}\nthe screen at ${page.url()}: ${await screenText(page, 800)}\nthe end of the server's log:\n${server.logTail(30)}`
        }
        throw error
      }
    })
  }

  step('a long text typed into a page is all there after a reload', async () => {
    const pageId = await makePage(agent, 'Long note')
    await addBlocks(agent, pageId, [{ type: 'paragraph', text: '' }])
    const written = [1, 2, 3].map((part) => Array.from({ length: 12 }, (_, word) => `Part ${part} sentence ${word + 1} goes on a little longer.`).join(' '))
    await open(pageId)
    await body(page).locator(':scope > *').first().click()
    for (const [index, text] of written.entries()) {
      if (index > 0) await page.keyboard.press('Enter')
      await page.keyboard.type(text)
    }
    await body(page).filter({ hasText: written.at(-1) }).waitFor()
    await page.reload()
    await body(page).filter({ hasText: written.at(-1) }).waitFor()
    assert.deepEqual(lines(await body(page).innerText()), written)
    await serverHolds(pageId, (content) => written.every((text) => content.includes(text)), 'each paragraph as typed')
  })

  step('undo takes typing back to where it began, and redo brings it back as it was', async () => {
    const start = 'Start of the note.'
    const pageId = await makePage(agent, 'Undo note')
    await addBlocks(agent, pageId, [{ type: 'paragraph', text: start }])
    await open(pageId)
    await body(page).getByText(start).click()
    await page.keyboard.press('End')
    await page.keyboard.type(' Added words.')
    await page.keyboard.press('Enter')
    await page.keyboard.type('A second line.')
    const full = [`${start} Added words.`, 'A second line.']
    await body(page).filter({ hasText: full[1] }).waitFor()
    await pressUntil('ControlOrMeta+Z', [start])
    await pressUntil('ControlOrMeta+Shift+Z', full)
    await page.reload()
    await body(page).filter({ hasText: full[1] }).waitFor()
    assert.deepEqual(lines(await body(page).innerText()), full)
    await serverHolds(pageId, (content) => JSON.stringify(lines(content)) === JSON.stringify(full), full.join('\n'))
  })

  step('blocks copied and pasted within a page keep their kinds and words', async () => {
    const blocks = [
      { type: 'heading_1', text: 'Packing' },
      { type: 'paragraph', text: 'Bring these:' },
      { type: 'bulleted_list_item', text: 'Tent' },
      { type: 'bulleted_list_item', text: 'Lantern' },
      { type: 'to_do', text: 'Check the weather' },
      { type: 'quote', text: 'Leave no trace.' },
    ]
    const pageId = await makePage(agent, 'Copied list')
    await addBlocks(agent, pageId, [...blocks, { type: 'paragraph', text: '' }])
    await open(pageId)
    // The page's six blocks as the server holds them (the empty paragraph at the end, pasted into, left out).
    const before = lines((await readPageByMCP(agent, pageId)).content).filter((line) => line !== '<p />')
    // The six blocks chosen as a person drags over them, from the heading's first word to the quote's last.
    await body(page).getByText(blocks[0].text).click()
    await page.evaluate(([first, last]) => {
      const find = (words) => {
        const walker = document.createTreeWalker(document.querySelector('[data-native-editor-content]'), NodeFilter.SHOW_TEXT)
        for (let node = walker.nextNode(); node; node = walker.nextNode()) if (node.textContent.includes(words)) return node
        return null
      }
      const range = document.createRange()
      range.setStart(find(first), 0)
      const end = find(last)
      range.setEnd(end, end.textContent.length)
      const selection = window.getSelection()
      selection.removeAllRanges()
      selection.addRange(range)
    }, [blocks[0].text, blocks.at(-1).text])
    await page.keyboard.press('ControlOrMeta+C')
    await body(page).locator(':scope > *').last().click()
    await page.keyboard.press('ControlOrMeta+V')
    await body(page).getByText('Leave no trace.').nth(1).waitFor()
    // The server holds the six again after the page's own, the heading first, each of its kind, with its words.
    const wanted = [...before, ...before]
    await serverHolds(pageId, (content) => JSON.stringify(lines(content)) === JSON.stringify(wanted), `the blocks pasted after the page's own:\n${wanted.join('\n')}`)
  })

  step(`a page of ${bigPageBlocks} blocks opens, takes a change and comes back whole after a reload`, async () => {
    const pageId = await makePage(agent, 'Long page')
    await addBlocks(agent, pageId, Array.from({ length: bigPageBlocks }, (_, index) => ({ type: 'paragraph', text: `Line ${index + 1} of the long page` })))
    await open(pageId)
    await body(page).getByText('Line 1 of the long page', { exact: true }).click()
    await page.keyboard.press('End')
    await page.keyboard.type(' changed')
    await body(page).getByText('Line 1 of the long page changed').waitFor()
    await page.reload()
    await body(page).getByText('Line 1 of the long page changed').waitFor()
    const kept = (content) => lines(content).filter((line) => /^Line \d+ of the long page/u.test(line))
    await serverHolds(pageId, (content) => kept(content).length === bigPageBlocks && kept(content).includes('Line 1 of the long page changed')
      && kept(content).includes(`Line ${bigPageBlocks} of the long page`), `${bigPageBlocks} blocks, the first changed`)
  })

  step(`a table of ${bigTableRows} rows opens, takes a change and comes back whole after a reload`, async () => {
    const pageId = await makePage(agent, 'Big table')
    const table = await addDatabase(agent, pageId, { title: 'Many rows', columns: [{ name: 'Points', type: 'number' }, { name: 'Notes', type: 'rich_text' }],
      rows: Array.from({ length: bigTableRows }, (_, index) => ({ Name: `Row ${index + 1}`, Points: index + 1 })) })
    await open(pageId)
    const firstRow = page.locator('main [role="row"][data-table-row-id]').first()
    await firstRow.waitFor()
    const name = (await firstRow.locator('[data-table-title-input]').innerText()).trim()
    const note = 'Checked by hand'
    const columns = (await page.locator('main [role="columnheader"][data-property-id]').allInnerTexts()).map((column) => column.trim())
    await firstRow.locator(`[data-col-index="${columns.indexOf('Notes')}"]`).click()
    await page.keyboard.type(note)
    await page.keyboard.press('Enter')
    const changed = page.locator('main [role="row"][data-table-row-id]', { hasText: name }).filter({ hasText: note })
    await changed.waitFor()
    await page.reload()
    await changed.waitFor()
    assert.equal(await countRows(agent, pageId, table.sourceId), bigTableRows, 'every row is there')
    const rows = await readRows(agent, pageId, table.sourceId, 100)
    const row = rows.find((each) => each.values[table.columnIds.Name] === name)
    assert.ok(row, `the query answers the row "${name}"`)
    assert.equal(row.values[table.columnIds.Notes], note)
    assert.equal(row.values[table.columnIds.Points], Number(name.replace('Row ', '')), 'its other values as they were')
  })

  // Waits until the page as the server holds it, read through MCP, is as `wanted` says.
  async function serverHolds(pageId, wanted, what) {
    const deadline = Date.now() + seen
    for (;;) {
      const { content } = await readPageByMCP(agent, pageId)
      if (wanted(content)) return
      if (Date.now() > deadline) assert.fail(`the server's page doesn't hold ${what}:\n${content.slice(0, 2000)}`)
      await new Promise((done) => setTimeout(done, 500))
    }
  }

  async function open(pageId) {
    await page.goto(`${server.origin}/p/${pageId}`)
    await page.locator('[data-page-title-editor]').waitFor()
  }

  // Presses a key until the page shows `wanted`, at most 60 times.
  async function pressUntil(key, wanted) {
    for (let press = 0; press < 60; press += 1) {
      if (JSON.stringify(lines(await body(page).innerText())) === JSON.stringify(wanted)) return
      await page.keyboard.press(key)
      await new Promise((done) => setTimeout(done, 100))
    }
    assert.deepEqual(lines(await body(page).innerText()), wanted, `${key} brings the page to what it was`)
  }
})

function body(page) {
  return page.locator('[data-native-editor-content]')
}

// The page's paragraphs as the screen shows them, empty lines left out.
function lines(text) {
  return text.split('\n').map((line) => line.trim()).filter(Boolean)
}
