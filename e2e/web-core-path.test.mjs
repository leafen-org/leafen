// Leafen's web core path, walked in a headless browser as a person walks it:
// a server started on an empty folder is set up from its first screen; a
// few pages are made and typed in, one after another, and what each shows is
// still there after a reload made at once; a person the first is shared with
// joins by its invite link, in a browser of their own, finds it there and
// sees a line the owner adds, though the owner reloaded the moment it
// showed; and a database table shared with them shows a row as the owner
// adds it, a row the owner's reload made at once keeps, and which, opened in
// a side peek, shows its text as sharp as the page's.
// Each step goes on from what the one before it made; a step that fails
// skips the rest.
//
//   npm --prefix e2e test
//
// runs it against dist/leafen (harness.mjs says how to name another
// program, other ports or another Chromium).

import assert from 'node:assert/strict'
import { after, before, describe, test } from 'node:test'

import { launchBrowser, personBrowser, screenText, setUpFromFirstScreen, startServer } from './harness.mjs'

const ownerName = 'Owner Person'
const secondName = 'Second Person'
const secondEmail = 'second@example.test'
const pageTitle = 'Trip plan'
const pageText = 'Pack the tent and the lantern.'
// Pages typed and reloaded one after another, each in the page the reload before it opened. Eight in all: a line lost
// as a browser now and then drops what a page began to write as it went showed in one walk of three pages in ten, and
// in eight walks of eight in ten.
const morePages = [
  ['Packing list', 'Tent, lantern and a map.'], ['Lake walk', 'Three hours around the lake.'], ['Camp food', 'Rice, beans and coffee.'],
  ['Route notes', 'Left at the old bridge.'], ['Weather', 'Rain on the second day.'], ['Gear check', 'Stove, fuel and matches.'],
  ['Day two', 'Up the hill before noon.'],
]
const liveText = 'A line typed while the other person watches.'
const databaseTitle = 'Reading list'
const firstRow = 'First book'
const stepTimeout = 120_000
const seen = 20_000

describe('the web core path', () => {
  let server, browser, owner, second, pageAddress
  let stoppedAt = ''

  before(async () => {
    server = await startServer()
    browser = await launchBrowser()
  })

  after(async () => {
    await browser?.close()
    await server?.stop()
  })

  // step runs one test of the walk: skipped once an earlier one failed, and
  // a failure says what each person's screen showed and how the server's
  // log ended.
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
          if (page && !page.isClosed()) screens.push(`${who}'s screen at ${page.url()}: ${await screenText(page)}`)
        }
        const seenThen = `${screens.join('\n')}\nthe end of the server's log:\n${server.logTail(30)}`
        if (error instanceof Error) error.stack = `${error.stack}\n${seenThen}`
        throw error
      }
    })
  }

  step('the first screen sets the server up, once, with its first administrator', async () => {
    const context = await personBrowser(browser)
    context.setDefaultTimeout(seen)
    // The invite link is passed on by copying it, as a person does.
    await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: server.origin })
    // Named before the setup too, so a step that stops in it says what its screen shows.
    owner = await context.newPage()
    owner = await setUpFromFirstScreen(owner, server.origin, ownerName)
    const workspace = owner.locator('[data-sidebar-workspace-button]')
    assert.match(await workspace.innerText(), new RegExp(ownerName, 'u'), 'the workspace is the first administrator\'s')
    // Set up, the server doesn't ask again: a reload opens the workspace.
    await owner.reload()
    await workspace.waitFor()
    assert.equal(await owner.locator('#setup-display-name').count(), 0, 'the setup is not asked again after a reload')
  })

  step('pages made and typed in the browser keep their titles and text through a reload made at once', async () => {
    pageAddress = await typePageAndReload(pageTitle, pageText)
    for (const [title, text] of morePages) await typePageAndReload(title, text)
  })

  // Makes a page from the sidebar, types its title and, after Enter, its text, and reloads the page the moment it shows
  // the last letter: the reloaded page shows them as typed. Answers the page's address.
  async function typePageAndReload(titleWords, textWords) {
    await owner.locator('[data-sidebar-new-page="true"]').click()
    await owner.locator('[data-sidebar-new-choice="page"]').click()
    const title = owner.locator('[data-page-title-editor]')
    const body = owner.locator('[data-native-editor-content]')
    await title.waitFor()
    // A new page opens with its title ready to type; Enter goes on to its text.
    await owner.keyboard.type(titleWords)
    await owner.keyboard.press('Enter')
    await owner.keyboard.type(textWords)
    await owner.locator('[data-page-title-editor]', { hasText: exactly(titleWords) }).waitFor()
    await body.filter({ hasText: textWords }).waitFor()
    const address = owner.url()
    await owner.reload()
    await assert.doesNotReject(body.filter({ hasText: textWords }).waitFor(), `the text of "${titleWords}" is there after the reload`)
    assert.equal(owner.url(), address)
    assert.equal(await title.innerText(), titleWords)
    assert.equal((await body.innerText()).trim(), textWords)
    await assert.doesNotReject(owner.getByRole('treeitem', { name: titleWords }).waitFor(), 'the sidebar lists the page by its title')
    return address
  }

  step('a person the page is shared with by an invite link joins and opens it with its title and text', async () => {
    await owner.goto(pageAddress)
    await owner.locator('[data-native-editor-content]', { hasText: pageText }).waitFor()
    await owner.locator('[data-topbar-share-action]').click()
    await owner.getByRole('combobox', { name: 'Invite people' }).fill(secondEmail)
    await owner.keyboard.press('Enter')
    await shareButton(owner).click()
    // This server sends no mail: the owner copies the invite link from the
    // person's row and passes it on.
    await owner.locator('[data-share-invite-copy]').click()
    const invite = await owner.evaluate(() => navigator.clipboard.readText())
    assert.match(invite, /#invitation=/u, 'the copied link carries the invitation')
    await owner.keyboard.press('Escape')

    const context = await personBrowser(browser)
    context.setDefaultTimeout(seen)
    second = await context.newPage()
    await second.goto(invite)
    // An invitation asks its language first, then goes straight in with the name.
    await second.getByRole('button', { name: 'Continue', exact: true }).click()
    await second.locator('#invitation-display-name').fill(secondName)
    await second.getByRole('button', { name: 'Join', exact: true }).click()
    await second.locator('[data-native-editor-content]', { hasText: pageText }).waitFor()
    assert.equal(second.url().split('#')[0], pageAddress, 'the invite link opens the page shared')
    assert.equal(await second.locator('[data-page-title-editor]').innerText(), pageTitle)
  })

  step('a line the owner adds shows for the person without a reload, though the owner reloaded the moment it showed', async () => {
    const shown = second.locator('[data-native-editor-content]')
    const body = owner.locator('[data-native-editor-content]')
    await body.click()
    await owner.keyboard.press('ControlOrMeta+End')
    await owner.keyboard.press('Enter')
    await owner.keyboard.type(liveText)
    await body.filter({ hasText: liveText }).waitFor()
    await owner.reload()
    await body.filter({ hasText: liveText }).waitFor()
    assert.equal(await owner.locator('[data-page-title-editor]').innerText(), pageTitle)
    assert.deepEqual((await body.innerText()).split('\n').filter(Boolean), [pageText, liveText])
    await assert.doesNotReject(shown.filter({ hasText: liveText }).waitFor(), 'the owner\'s new line shows without a reload')
  })

  step('a person a table is shared with sees a row the owner adds, which the owner\'s reload made at once keeps', async () => {
    await owner.locator('[data-sidebar-new-page="true"]').click()
    await owner.locator('[data-sidebar-new-choice="database"]').click()
    await owner.locator('[data-add-page-blank="database"]').click()
    const title = owner.locator('[data-page-title-editor]')
    await title.click()
    await owner.keyboard.type(databaseTitle)
    await owner.locator('[data-page-title-editor]', { hasText: exactly(databaseTitle) }).waitFor()
    await owner.locator('[data-topbar-share-action]').click()
    await owner.getByRole('combobox', { name: 'Invite people' }).fill(secondName)
    await owner.locator('[role="option"][data-share-principal-option="user"]', { hasText: secondName }).click()
    await shareButton(owner).click()
    // Shared, the window goes back to its people and links.
    await owner.locator('[data-share-copy-link]').waitFor()
    await owner.keyboard.press('Escape')

    const listed = second.getByRole('treeitem', { name: databaseTitle })
    await assert.doesNotReject(listed.waitFor(), 'the shared table shows in the person\'s sidebar without a reload')
    await listed.click()
    await second.locator('main [data-table-new-row], main [role="grid"]').first().waitFor()

    await owner.locator('[data-table-new-row]').click()
    await owner.keyboard.type(firstRow)
    await owner.keyboard.press('Enter')
    // The row as the screen shows it is kept: the owner's page reloaded the moment it shows.
    await rowTitled(owner, firstRow).waitFor()
    await owner.reload()
    await rowTitled(owner, firstRow).waitFor()
    assert.equal(await title.innerText(), databaseTitle)
    assert.deepEqual(await rowTitles(owner), [firstRow])
    await assert.doesNotReject(rowTitled(second, firstRow).waitFor(), 'the owner\'s new row shows without a reload')
    assert.deepEqual(await rowTitles(second), [firstRow])
  })

  step('a row opened in a side peek is not left on a layer of its own, which blurs its text on a half pixel', async () => {
    // An odd window: the peek, half of it, starts on a half pixel (sidePeekWidth.ts).
    await owner.setViewportSize({ width: 1281, height: 800 })
    const row = rowTitled(owner, firstRow)
    await row.hover()
    await row.locator('[data-table-row-open="side"]').click()
    const panel = owner.locator('aside[data-row-peek-panel][data-mode="side"][data-motion-state="open"]')
    await panel.waitFor()
    await panel.evaluate((element) => Promise.all(element.getAnimations().map((animation) => animation.finished)))
    assert.equal(await panel.evaluate((element) => getComputedStyle(element).willChange), 'auto',
      'the open peek asks for no layer of its own')
  })
})

/** The share window's Share button, which shares with the people chosen. */
function shareButton(page) {
  return page.locator('[data-overlay-root] button[data-menu-item]', { hasText: /^Share$/u })
}

/** A table row whose title is the words given. */
function rowTitled(page, words) {
  return page.locator('main [role="row"][data-table-row-id]')
    .filter({ has: page.locator('[data-table-title-input]', { hasText: exactly(words) }) })
}

/** Matches text that is the words given and nothing more. */
function exactly(words) {
  return new RegExp(`^${words.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&')}$`, 'u')
}

/** The titles of a table's rows, top to bottom. */
function rowTitles(page) {
  return page.locator('main [role="row"][data-table-row-id] [data-table-title-input]').allInnerTexts()
}
