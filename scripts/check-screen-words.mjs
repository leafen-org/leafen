// Screen words keep one word for each meaning (2026-10-28: a chat's "갈라 새
// 채팅", "turns", "places" and "판" beside "버전" were words the code's own
// records had coined). docs/screen-words.md holds the words and those they
// stand for; this check keeps the latter out of the catalogs, what the server
// writes and the apps' screens.
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appEngines, appServers, serviceScreens } from './app-repositories.mjs'
import { relativeSlashPath } from './source-paths.mjs'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const hangul = /[가-힣]/u

function cells(line) {
  return line.trim().replace(/^\||\|$/gu, '').split(/(?<!\\)\|/u).map((cell) => cell.trim().replace(/\\\|/gu, '|'))
}

function patterns(cell) {
  return cell.split(' · ').map((item) => item.trim().replace(/^`|`$/gu, '')).filter(Boolean).map((item) => {
    const regex = /^\/(.+)\/$/u.exec(item)
    return { text: item, pattern: regex ? new RegExp(regex[1], 'u') : null }
  })
}

const avoid = { ko: [], en: [] }
const lines = readFileSync(join(root, 'docs', 'screen-words.md'), 'utf8').split('\n')
for (const line of lines.slice(lines.findIndex((each) => /^\|\s*-/u.test(each)) + 1)) {
  if (!line.startsWith('|')) break
  const [meaning, korean, english, koreanAvoid = '', englishAvoid = ''] = cells(line)
  const product = english === 'Leafen'
  for (const item of patterns(koreanAvoid)) avoid.ko.push({ ...item, use: korean, meaning, product })
  for (const item of patterns(englishAvoid)) avoid.en.push({ ...item, use: english, meaning, product })
}

// Korean words spelled one way with or without a space ("Spelled one way"),
// which every service's catalogs keep too.
const spelled = lines.slice(lines.findIndex((line) => line === '## Spelled one way') + 1)
  .filter((line) => /^\| [^|]+ \| [^|]+ \|$/u.test(line) && !line.startsWith('| 쓰는 꼴')).flatMap((line) => {
    const [korean, koreanAvoid] = cells(line)
    return patterns(koreanAvoid).map((item) => ({ ...item, use: korean, meaning: 'spelled one way', product: false }))
  })
if (!spelled.length) throw new Error('docs/screen-words.md: no table under "## Spelled one way"')
avoid.ko.push(...spelled)
// Words a search takes as they are typed, and lines naming another service's or system's screens, keep other spellings.
const typedOrTheirs = /^ko\/(?:slashMenu\.searchWords|notionTokenGuide|agentConnectorGuide|propertyCell\.placeLocationRefusedWindowsApp$)/u

// A system's settings screens list the app as Leafen in every language, so
// the Korean catalog lines the doc names under "System settings paths" may
// name the product as that screen shows it; no other line may.
const named = (list) => new Set(patterns((lines.find((line) => line.startsWith(list)) ?? '').slice(list.length)).map((item) => item.text))
const settingsPaths = named('System settings paths:')
// The names over the parts of menus and lists the doc names under "Menu part
// names" say what a part is for in everyday words; no other line may.
const partNames = named('Menu part names:')

function found(item, text) {
  return item.pattern ? item.pattern.test(text) : text.includes(item.text)
}

const failures = []
function check(where, text, languages, settingsPath = false) {
  for (const language of languages) {
    for (const item of avoid[language]) {
      if (settingsPath && item.product) continue
      if (found(item, text)) failures.push(`${where}: write “${item.use}” (${item.meaning}), not ${item.text}: ${text.replace(/\s+/gu, ' ').slice(0, 90)}`)
    }
  }
}

// What a plugin of Leafen's own names its data becomes the workspace's own
// databases, as its setup files (content, below) say it.
const dataNames = /^builtinApps\.[\w-]+\.dataNames$/u

// The catalogs: each language against its own words.
for (const language of ['ko', 'en']) {
  const directory = join(root, 'web', 'src', 'locales', language)
  for (const file of readdirSync(directory).filter((name) => name.endsWith('.json') && !name.startsWith('_')).sort()) {
    const visit = (value, path) => {
      if ((language === 'ko' && partNames.has(path)) || dataNames.test(path)) return
      if (typeof value === 'string') {
        if (!typedOrTheirs.test(`${language}/${path}`)) check(`${language}/${path}`, value, [language], language === 'ko' && settingsPaths.has(path))
      }
      else if (value && typeof value === 'object') for (const [key, child] of Object.entries(value)) visit(child, `${path}.${key}`)
    }
    visit(JSON.parse(readFileSync(join(directory, file), 'utf8')), file.replace(/\.json$/u, ''))
  }
}

// The services' catalogs: their Korean words' spelling.
for (const service of [...serviceScreens, 'shared-web']) {
  const directory = join(root, service, 'src', 'locales', 'ko')
  for (const file of readdirSync(directory).filter((name) => name.endsWith('.json') && !name.startsWith('_')).sort()) {
    for (const [key, words] of Object.entries(JSON.parse(readFileSync(join(directory, file), 'utf8')))) {
      for (const item of spelled) if (typeof words === 'string' && found(item, words)) failures.push(`${service} ${key}: write “${item.use}”, not ${item.text}: ${words.slice(0, 90)}`)
    }
  }
}

// What the server writes, the web code holds and the apps show: string
// literals in source and strings in shipped JSON. Korean words are checked where Korean is written,
// English ones in text with a space in it (a sentence or a label, not a key).
const sources = ['internal', 'desktop', 'organization', 'cmd', 'builtin-apps', 'catalog-apps', 'web/src', ...appServers, ...appEngines]
const skippedDirectories = new Set(['node_modules', 'vendor', 'dist', 'testdata', '.git', 'locales'])
const content = /(?:\.generated\.json|(?:^|\/)(?:blueprints\/[^/]+\.json|emojiNames\/[^/]+\.json|recommended_structure[^/]*\.json|database_starter_templates\.json|business_calendars\.json|(?:builtinapps|catalog-apps)\/[^/]+\/data\/[^/]+\.json))$/u

// The string literals of a Go or JavaScript file, past its comments: a Go
// rune and a JavaScript string are quoted alike, and a raw or template string
// keeps its lines.
function* literals(text, javascript) {
  const quotes = javascript ? '"\'`' : '"`'
  for (let at = 0; at < text.length; at += 1) {
    const char = text[at]
    if (char === '/' && text[at + 1] === '/') at = text.indexOf('\n', at) === -1 ? text.length : text.indexOf('\n', at)
    else if (char === '/' && text[at + 1] === '*') at = text.indexOf('*/', at + 2) === -1 ? text.length : text.indexOf('*/', at + 2) + 1
    else if (char === "'" && !javascript) at = text.indexOf("'", at + (text[at + 1] === '\\' ? 3 : 2))
    else if (quotes.includes(char)) {
      let end = at + 1
      while (end < text.length && text[end] !== char && (char === '`' || text[end] !== '\n')) end += text[end] === '\\' && !(char === '`' && !javascript) ? 2 : 1
      yield { index: at, value: text.slice(at + 1, end) }
      at = end
    }
  }
}

// Queries, markup, patterns and the "leafen …" errors the server logs are not
// text a person reads, nor a line marked "screen words: not shown" (a list of
// column names, icon names), nor one marked "screen words: another service's"
// (another service's page drawn as it is, in its own words). Content a structure, blueprint or template lays in a
// workspace becomes the workspace's own pages, which its people edit; it is
// not the product's wording.
const notShown = /\{\{\w+\}\}|\[\[\w+\]\]|^\s*(?:SELECT|INSERT|UPDATE|DELETE|CREATE|ALTER|WITH)\b|<!--|xmlns|^leafen\b|^\^/u

// A stretch read past a script's regular expression is code, not text.
const code = /[;{}]\s*(?:return|const|let|if|var)\b|=>/u

function shown(where, text) {
  if (notShown.test(text) || code.test(text)) return
  // A literal mixing languages (a page in both) is read sentence by sentence.
  for (const sentence of text.split(/\n|<[^>]*>|(?<=[.!?])\s/u)) {
    if (hangul.test(sentence)) check(where, sentence, ['ko'])
  }
  if (/[A-Za-z]+ [A-Za-z]+/u.test(text)) check(where, text, ['en'])
}

function walk(directory) {
  for (const name of readdirSync(directory)) {
    const path = join(directory, name)
    if (statSync(path).isDirectory()) {
      if (!skippedDirectories.has(name) && !name.startsWith('vendor')) walk(path)
      continue
    }
    const where = relativeSlashPath(root, path)
    if (name.endsWith('_test.go') || name.endsWith('.generated.go') || name.endsWith('.min.js') || content.test(where)) continue
    const script = /\.(?:js|ts|tsx)$/u.test(name) && !name.endsWith('.d.ts')
    if (name.endsWith('.go') || script) {
      const text = readFileSync(path, 'utf8')
      const lines = text.split('\n')
      for (const { index, value } of literals(text, script)) {
        const line = text.slice(0, index).split('\n').length
        if (!/screen words: (?:not shown|another service's)/u.test(lines[line - 1])) shown(`${where}:${line}`, value)
      }
    } else if (name.endsWith('.json')) {
      const visit = (value, at) => {
        if (typeof value === 'string') shown(`${where} ${at}`, value)
        // An app's tags are what people look for it by, in their own words, and no screen shows them.
        else if (value && typeof value === 'object') for (const [key, child] of Object.entries(value)) if (`${name}${at}.${key}` !== 'leafen-app.json.tags') visit(child, `${at}.${key}`)
      }
      visit(JSON.parse(readFileSync(path, 'utf8')), '')
    }
  }
}
// A build that copies only part of the tree (the container image) checks
// what it has and says what it did not.
const absent = []
for (const source of sources) {
  const directory = join(root, source)
  if (statSync(directory, { throwIfNoEntry: false })?.isDirectory()) walk(directory)
  else absent.push(source)
}

// The screens' words are in the catalogs, in every language: a table of them in the code, a Korean and an English word
// for each, reads as English in all the others (a colour's name, a time zone's places). So no screen
// holds an object whose `ko` is Korean words, nor, of a service's, three rows or more of an English and a Korean one side
// by side. Not so are words a person types, found by any language's; day names no catalog has, kept for every language
// that has them; and fonts by their own names.
const heldInCode = new Set(['web/src/lib/pageMenuSearchWords.ts', 'leafen-office/office-web/src/menus/searchIndex.ts', 'web/src/lib/dateWords.ts', 'leafen-office/office-web/src/menus/fontLibrary.ts', 'leafen-office/office-web/src/hangulFaces.ts'])
function wordsInCode(directory) {
  for (const name of readdirSync(directory)) {
    const path = join(directory, name)
    if (statSync(path).isDirectory()) {
      if (!skippedDirectories.has(name)) wordsInCode(path)
      continue
    }
    const where = relativeSlashPath(root, path)
    if (!/\.tsx?$/u.test(name) || /\.(?:generated|d)\.ts$/u.test(name) || heldInCode.has(where)) continue
    const text = readFileSync(path, 'utf8')
    if (!hangul.test(text)) continue
    const rows = []
    let before = null
    for (const each of literals(text, true)) {
      const line = text.slice(0, each.index).split('\n').length
      if (hangul.test(each.value)) {
        if (/\bko["']?\s*:[\s[{(]*$/u.test(text.slice(Math.max(0, each.index - 200), each.index))) failures.push(`${where}:${line}: screen words belong in the catalogs (locales/<language>), not in a table by language`)
        else if (before && /^\s*,\s*$/u.test(text.slice(before.end, each.index)) && /[A-Za-z]{2}/u.test(before.value) && !hangul.test(before.value)) rows.push(line)
      }
      before = { value: each.value, end: each.index + each.value.length + 2 }
    }
    if (rows.length > 2 && !where.startsWith('web/')) failures.push(`${where}:${rows[0]}: ${rows.length} rows of an English and a Korean word: screen words belong in the catalogs (locales/<language>)`)
  }
}
for (const screens of ['web', ...serviceScreens, 'shared-web']) wordsInCode(join(root, screens, 'src'))

if (failures.length > 0) {
  console.error(`Screen words (docs/screen-words.md) failed:\n${failures.join('\n')}`)
  process.exit(1)
}
console.log(absent.length ? `Screen words verified, without ${absent.join(', ')} (not in this tree).` : 'Screen words verified.')
