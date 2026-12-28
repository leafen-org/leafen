// Gathers the words the desktop app draws itself — its menu bar or app menu,
// the tray's menu, the tab strip, the window's buttons, a page's right-press
// menu, the open panel and its update and start-up messages — from each
// language's catalog (web/src/locales/<language>/desktopShell.json) into the
// one file the app carries (desktop/shell_words.generated.json), with the
// words an agent's request to connect is asked in, which the pages have too
// (authGate.json's localAgent, "agent." here), so the app
// speaks every language the window does. A language without the catalog yet,
// or a word it lacks, is said in English there (desktop/shell_words.go). The
// phone apps' builds read the same file for the words the phone itself shows
// for a push the app couldn't open (phonePush).
//
//   node scripts/generate-desktop-shell-words.mjs          write it
//   node scripts/generate-desktop-shell-words.mjs --check  fail when it is out of date
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const locales = resolve(productRoot, 'web/src/locales')
const output = resolve(productRoot, 'desktop/shell_words.generated.json')
const check = process.argv.includes('--check')

function flatten(node, prefix, out) {
  for (const [key, value] of Object.entries(node)) {
    const id = prefix ? `${prefix}.${key}` : key
    if (value && typeof value === 'object' && !Array.isArray(value)) flatten(value, id, out)
    // An empty line says nothing on a menu: the app says the English there.
    else if (typeof value === 'string' && value !== '') out[id] = value
  }
  return out
}

const catalogs = {}
for (const language of readdirSync(locales, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((entry) => entry.name).sort()) {
  const file = resolve(locales, language, 'desktopShell.json')
  if (!existsSync(file)) continue
  const words = flatten(JSON.parse(readFileSync(file, 'utf8')), '', {})
  const pages = resolve(locales, language, 'authGate.json')
  flatten((existsSync(pages) && JSON.parse(readFileSync(pages, 'utf8')).localAgent) || {}, 'agent', words)
  catalogs[language] = Object.fromEntries(Object.keys(words).sort().map((key) => [key, words[key]]))
}
if (!catalogs.en) {
  console.error('web/src/locales/en/desktopShell.json is missing: the desktop app says its words in English where a language lacks them')
  process.exit(1)
}
const text = `${JSON.stringify(catalogs, null, 1)}\n`

if (check) {
  if (!existsSync(output) || readFileSync(output, 'utf8') !== text) {
    console.error('desktop/shell_words.generated.json is out of date with web/src/locales/*/desktopShell.json: run node scripts/generate-desktop-shell-words.mjs')
    process.exit(1)
  }
} else {
  writeFileSync(output, text)
}
