// A Notion export brought into Leafen on its web import screen: a ZIP the
// test writes itself, shaped as Notion's "Markdown & CSV" export is — a page
// in Markdown with a child page and an image file of its own, a page in
// HTML, and a database as a CSV (with its "_all" copy) whose columns hold
// numbers and yes/no, with a row's own page — chosen as a person chooses it.
// The browser opens the ZIP and converts its files; the import's page then
// holds the page tree, the table has its columns as numbers and checkboxes
// and its rows, the row's page its text, and the image shows.
//
//   npm --prefix e2e test
//
// runs it against dist/leafen (harness.mjs says how to name another
// program, other ports or another Chromium).

import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { launchBrowser, personBrowser, screenText, setUpFromFirstScreen, startServer } from './harness.mjs'
import { zipFiles } from './zip.mjs'

// An export names each page and database with its 32-digit id.
const id = (n) => `0f1e2d3c4b5a69788796a5b4c3d2e1f${n}`
const tripNotes = `Trip notes ${id(1)}`
const packingList = `Packing list ${id(2)}`
// A 1×1 PNG.
const lakeMap = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64')
const books = 'Name,Pages,Read\nDune,412,Yes\nEmma,320,No\n'
const exported = zipFiles([
  {
    name: `${tripNotes}.md`,
    data: `# Trip notes\n\nA weekend by the lake.\n\n[Packing list](${encodeURIComponent(tripNotes)}/${encodeURIComponent(packingList)}.md)\n\n![Lake map](${encodeURIComponent(tripNotes)}/lake-map.png)\n`,
  },
  { name: `${tripNotes}/${packingList}.md`, data: '# Packing list\n\nTent and lantern.\n' },
  { name: `${tripNotes}/lake-map.png`, data: lakeMap },
  {
    name: `Recipes ${id(3)}.html`,
    data: '<html><head><meta charset="utf-8"><title>Recipes</title></head><body><article class="page"><header><h1 class="page-title">Recipes</h1></header><div class="page-body"><p>Soup with bread.</p></div></article></body></html>',
  },
  { name: `Books ${id(4)}.csv`, data: books },
  { name: `Books ${id(4)}_all.csv`, data: books },
  // A row's page: its properties at its head, then its own text.
  { name: `Books ${id(4)}/Dune ${id(5)}.md`, data: '# Dune\n\nPages: 412\nRead: Yes\n\nA desert planet and its spice.\n' },
])

let server, browser, page

before(async () => {
  server = await startServer()
  browser = await launchBrowser()
})

after(async () => {
  await browser?.close()
  await server?.stop()
})

test('a Notion export ZIP chosen on the import screen becomes its pages, its table and its file', { timeout: 120_000 }, async () => {
  try {
    const context = await personBrowser(browser)
    context.setDefaultTimeout(30_000)
    page = await context.newPage()
    page = await setUpFromFirstScreen(page, server.origin, 'Owner Person')

    await page.locator('[data-sidebar-workspace-button]').click()
    await page.locator('[data-workspace-menu-settings]').click()
    await page.locator('[data-settings-section="import"]').click()
    const chooser = page.waitForEvent('filechooser')
    await page.locator('[data-import-choose]').click()
    await (await chooser).setFiles({ name: 'Export-synthetic.zip', mimeType: 'application/zip', buffer: exported })
    await page.locator('[data-import-kind-continue]').click()
    await page.locator('[data-import-finished-open]').click()

    // The import's own page holds the export's top pages and its database
    // (the folder of the database's row pages makes no page of its own).
    const holder = new URL(page.url()).pathname.split('/').at(-1)
    const linked = page.locator('[data-native-editor-content] a[data-page-id]')
    await linked.first().waitFor()
    assert.deepEqual((await linked.allInnerTexts()).map((title) => title.trim()).sort(), ['Books', 'Recipes', 'Trip notes'])

    // The Markdown page: its text, its child page linked and under it, and its image file.
    await linked.filter({ hasText: 'Trip notes' }).click()
    const body = page.locator('[data-native-editor-content]')
    await body.filter({ hasText: 'A weekend by the lake.' }).waitFor()
    const image = page.locator('main img[alt="Lake map"]')
    await image.waitFor()
    await assert.doesNotReject(image.evaluate((img) => img.complete && img.naturalWidth > 0 ? true : new Promise((done, failed) => {
      img.addEventListener('load', () => done(true))
      img.addEventListener('error', () => failed(new Error('the image did not load')))
    })), 'the image the export held shows')
    await page.locator('[data-native-editor-content] a[data-page-id]', { hasText: 'Packing list' }).click()
    await page.locator('[data-native-editor-content]', { hasText: 'Tent and lantern.' }).waitFor()
    assert.equal(await page.locator('[data-page-title-editor]').innerText(), 'Packing list')
    // The path above it in the top bar: the import's page, then its page.
    const path = await page.locator('[data-topbar-crumb-label]').allInnerTexts()
    assert.deepEqual(path.slice(-2).map((title) => title.trim()), ['Trip notes', 'Packing list'], 'the child page sits under its page')

    // The HTML page.
    await page.goto(`${server.origin}/p/${holder}`)
    await linked.filter({ hasText: 'Recipes' }).click()
    await page.locator('[data-native-editor-content]', { hasText: 'Soup with bread.' }).waitFor()
    assert.equal(await page.locator('[data-page-title-editor]').innerText(), 'Recipes')

    // The database: one table (its "_all" copy makes no second), its
    // columns typed from their values, its rows in order.
    await page.goto(`${server.origin}/p/${holder}`)
    await linked.filter({ hasText: 'Books' }).click()
    const rows = page.locator('main [role="row"][data-table-row-id]')
    await rows.first().waitFor()
    const columns = await page.locator('main [role="columnheader"][data-property-id]').allInnerTexts()
    assert.deepEqual(columns.map((name) => name.trim()), ['Name', 'Pages', 'Read'])
    const table = await rows.evaluateAll((each) => each.map((row) => {
      const cell = (index) => row.querySelector(`[data-col-index="${index}"]`)
      return {
        name: cell(0)?.querySelector('[data-table-title-input]')?.textContent ?? '',
        pages: cell(1)?.querySelector('[data-number]')?.textContent ?? 'not a number',
        read: cell(2)?.querySelector('input[type="checkbox"]')?.checked ?? 'not a checkbox',
      }
    }))
    assert.deepEqual(table, [{ name: 'Dune', pages: '412', read: true }, { name: 'Emma', pages: '320', read: false }])
    // The row's page holds the text of the export's page for it.
    const dune = rows.first()
    await dune.hover()
    await dune.locator('[data-table-row-open]').click()
    const peek = page.locator('[data-row-peek-panel]')
    await peek.locator('[data-native-editor-content]', { hasText: 'A desert planet and its spice.' }).waitFor()
    assert.equal(await peek.locator('[data-row-page-title]').innerText(), 'Dune')
  } catch (error) {
    if (error instanceof Error && page && !page.isClosed()) {
      error.stack = `${error.stack}\nthe screen at ${page.url()}: ${await screenText(page)}\nthe end of the server's log:\n${server.logTail(30)}`
    }
    throw error
  }
})
