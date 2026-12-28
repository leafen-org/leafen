#!/usr/bin/env node

// A line that sends a person to a button, a menu or a place of the settings
// calls it by the name it has on the screen: "Use Export workspace archive"
// stood after that button had gone. So a name a Korean or English line quotes
// (“Add plugin”), and each step of a path (Settings → People → Groups), is a
// line of the screens now, and what follows "Settings →" or "Server admin →"
// is one of their sections — in the server's mails, notices and answers too
// (internal/app). A name of another company's screens, a file's or
// a word to say is listed below; a path on them, by its line.

import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appEngines, appServers, serviceScreens } from '../../scripts/app-repositories.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..')
const APPS = ['web', ...serviceScreens]

// Bundles whose quotes are values to write or an agent's own text.
const VALUES = new Set(['formulaEditor', 'agentPrompt'])
// Lines about another program's, company's or release's screens.
const ELSEWHERE = [
  /^authGate:(?:administratorCode|setupLink|setupCode|setupRestoreAgentPrompt)/, /^workspaceSettingsDialog:ssoDirectory\./, /^appScreens:(?:webdav|import-toolbox|vault|mail)\./,
  /^propertyCell:placeLocationRefused/, /^desktopBackground:openAtLogin/, /^importDialog:(?:handoff\.firstWords|notionSteps\.)/, /^builtinApps:/, /^serverConsole:remoteChoice\.live\./,
  /^agentPasteGuide:/, /^agentConnectorGuide:/, /^app:openInApp\./, /^workspaceSettingsDialog:(?:notificationsPushHomeScreen|agents\.connectorHint)/, /^office:voice\./,
  /^drive:import\.how/, /^messenger:importStep/, /[eE]arlierLeafen$/, /^pageExport:pdfNote$/, /^productErrors:meanings\.growRailwayVolume$/,
]
// Quoted words that are no name on a screen: what to say or type, a value, a file, a name the server gives in English.
const NO_NAMES = new Set([
  'It’s done,', '끝났어', 'Quiz questions', '퀴즈 문제', '#invitation=', 'leafen mcp', 'duplicate_page', 'Blocking', 'Leafen backups', 'Leafen backups/replica/kept', 'Restored', 'restored', 'restoreCode',
  'Get me a Leafen administrator login code.', '리펜 관리자 로그인 코드 알려줘', 'Get me my Leafen setup link.', '리펜 설정 링크 알려줘', '문구', '내 이름',
])
const NOT_CALLED = /^(?:\/remind |Allow the Leafen connection |리펜 연결 |Authorization: |\/)/

function* lines(words, key = '') {
  if (typeof words === 'string') yield [key, words]
  else if (words && typeof words === 'object') for (const [name, inner] of Object.entries(words)) yield* lines(inner, key ? `${key}.${name}` : name)
}

// What an English line may go on with after a button's name.
const GOES_ON = new Set(`a above after again an and any as at before below beside but by first for from here if in instead into is it its next now of on once only or out so than that the
  their then there these this to too under until when where which while with your`.split(/\s+/u))
// Capitals after "use" or "choose" that are no button's.
const CAPITALS = /^(?:Leafen|Tailscale|PKCE|CIDR|RE2|WebDAV|Claude|Notion|Slack|Google|OpenID|HTTPS|ZIP|I)\b/u

const plain = (text) => text.replace(/<[^>]+>|\*\*/g, '')
const named = (text) => plain(text).replace(/[….:]+$/u, '').trim().toLowerCase()
const JOSA = /(?:에서는|에서도|에서만|에서|에게|으로|이나|까지|부터|로|을|를|이|가|은|는|의|에|과|와|도|만|나)$/u

// A line no code names is on no screen: its key's last part is nowhere in the
// sources, nor does a template there make its beginning (`status.${state}`).
const SOURCES = [...APPS, 'shared-web'].map((app) => join(app, 'src')).concat('internal', 'desktop', 'organization', 'builtin-apps', 'catalog-apps', 'scripts', appServers, appEngines)
const written = new Set(), beginnings = new Set()
function read(folder) {
  for (const entry of readdirSync(join(root, folder), { withFileTypes: true })) {
    const path = join(folder, entry.name)
    if (entry.isDirectory()) { if (!/^(?:locales|vendor|node_modules|dist|\.git)$/u.test(entry.name)) read(path) }
    else if (/\.(?:tsx?|m?js|go|json)$/u.test(entry.name) && !entry.name.includes('.generated.')) {
      const text = readFileSync(join(root, path), 'utf8')
      for (const [word] of text.matchAll(/[\w-]+/gu)) written.add(word)
      for (const [, begins] of text.matchAll(/[`"']([\w:.-]+)(?:\$\{|["'] ?\+)/gu)) beginnings.add(begins.split(':').at(-1))
    }
  }
}
// A build with only part of the tree (the container image) reads what it has.
for (const folder of SOURCES) if (existsSync(join(root, folder))) read(folder)

function shown(key) {
  const name = key.split(':').at(-1).replace(/_(?:one|other|self|onDay|otherPage|unnamed)$/u, '')
  if (written.has(name.split('.').at(-1)) || written.has(name)) return true
  for (let end = 2; end < name.length; end += 1) if (beginnings.has(name.slice(0, end))) return true
  return false
}

function catalog(language) {
  const all = []
  for (const app of APPS) {
    const folder = join(root, app, 'src', 'locales', language)
    for (const file of readdirSync(folder)) {
      if (!file.endsWith('.json') || file === '_meta.json') continue
      const bundle = file.slice(0, -'.json'.length)
      for (const [key, words] of lines(JSON.parse(readFileSync(join(folder, file), 'utf8')))) all.push([app, `${bundle}:${key}`, words])
    }
  }
  return all
}

// The settings window's sections, from where it names them.
const labels = readFileSync(join(root, 'web/src/components/settings/settingsWindowLabels.tsx'), 'utf8')
const sectionKeys = [...labels.slice(labels.indexOf('section(section: SettingsSection)')).matchAll(/case "([\w-]+)": return (t|tc)\((?:touchList \? "\w+" : )?"([\w.:]+)"\)/gu)]
  .map(([, section, from, key]) => ({ server: section.startsWith('server-') && section !== 'server-admin', key: key.includes(':') ? key : `${from === 'tc' ? 'serverConsole' : 'workspaceSettingsDialog'}:${key}` }))
if (sectionKeys.length < 30) throw new Error('settingsWindowLabels.tsx no longer names its sections as this check reads them')

// What the server's own code says, its comments left out.
const serverFolder = join(root, 'internal', 'app')
const serverLines = readdirSync(serverFolder).filter((file) => file.endsWith('.go') && !file.endsWith('_test.go') && !file.includes('.generated.'))
  .flatMap((file) => readFileSync(join(serverFolder, file), 'utf8').split('\n').filter((line) => /[→›]/u.test(line) && !/^\s*\/\//u.test(line)).map((line) => [file, line]))

const found = []
for (const language of ['en', 'ko']) {
  const all = catalog(language)
  const have = new Set(all.filter(([, key]) => shown(key)).map(([, , words]) => named(words)))
  const of = new Map(all.map(([, key, words]) => [key, named(words)]))
  const sections = { [of.get('workspaceSettingsDialog:settingsWindowTitle')]: new Set(sectionKeys.filter(({ server }) => !server).map(({ key }) => of.get(key))),
    [of.get('workspaceSettingsDialog:navServerAdmin')]: new Set(sectionKeys.filter(({ server }) => server).map(({ key }) => of.get(key))) }
  // What another service calls the same thing, in brackets: all of it to the bracket's end, as a row's old name may begin
  // with the one it has now ("모바일에서 로그인하기").
  const theirs = new Set(all.filter(([app, key]) => app === 'leafen-messenger/messenger-web' && shown(key)).map(([, , words]) => named(words)))
  for (const [app, key, words] of all) {
    for (const [, inside] of words.matchAll(language === 'ko' ? /\(메신저는 ([^()]+)\)/gu : /\(in the messenger, ([^()]+)\)/gu)) {
      const row = inside.split(' → ').at(-1)
      if (!theirs.has(named(row))) found.push(`${language} ${app} ${key}: ${row}, in the messenger`)
    }
  }
  // A step at a path's start or end stands among other words, and a Korean one before its particle.
  const forms = (step, end) => {
    const words = step.trim().split(' ')
    const cut = end === 'first' ? words.map((_, at) => words.slice(at).join(' ')) : end === 'last' ? words.map((_, at) => words.slice(0, at + 1).join(' ')) : [step.trim()]
    return (language === 'ko' ? [...cut, ...cut.map((form) => form.replace(JOSA, ''))] : cut).map(named)
  }
  for (const [file, line] of serverLines) {
    for (const [, title, step] of line.matchAll(/(Settings|Server admin|설정|서버 관리) [→›] ([^→›.,;:"”’\\\]()]+)/gu)) {
      const names = sections[title.toLowerCase()]
      if (names && !forms(step, 'last').some((form) => names.has(form))) found.push(`${language} ${file}: no section of ${title} in "${title} → ${step.trim()}"`)
    }
  }
  for (const [app, key, words] of all) {
    if (VALUES.has(key.split(':')[0]) || ELSEWHERE.some((line) => line.test(key))) continue
    const text = plain(words)
    for (const [, quoted] of text.matchAll(language === 'ko' ? /[“"]([^”"]{2,60})[”"]/gu : /“([^”]{2,60})”/gu)) {
      // A long line's first words name it too; a straight quote's end and the next one's start hold words between two names.
      const name = named(quoted)
      if (quoted !== quoted.trim() || quoted.includes('{') || NO_NAMES.has(quoted) || NOT_CALLED.test(quoted)) continue
      if (!have.has(name) && !(name.length >= 12 && all.some(([, , line]) => line !== words && named(line).startsWith(name)))) found.push(`${language} ${app} ${key}: “${quoted}”`)
    }
    // "Use Export workspace archive": an unquoted name in capitals after a verb, as far as a known one reaches.
    if (language === 'en') for (const [, called] of text.matchAll(/\b(?:[Uu]se|[Pp]ress|[Cc]hoose|[Ss]elect|[Cc]lick|[Tt]ap) ((?:[A-Z][\w’&-]*)(?: [\w’&-]+)*)/gu)) {
      const parts = called.split(' ')
      let known = parts.length
      while (known && !have.has(named(parts.slice(0, known).join(' ')))) known -= 1
      if (!CAPITALS.test(called) && (known === 0 || known < parts.length && !GOES_ON.has(parts[known].toLowerCase()))) found.push(`${language} ${app} ${key}: ${called}`)
    }
    const PATH = language === 'ko' ? /[^.;,()“”"‘’'\n→›]+(?: [→›] [^.;,()“”"‘’'\n→›]+)+/gu : /[^.;,()“”"‘’\n→›]+(?: [→›] [^.;,()“”"‘’\n→›]+)+/gu
    for (const [path] of text.matchAll(PATH)) {
      const steps = path.split(/ [→›] /u)
      if (steps.some((step) => step.includes('{') || /^(?:a|z|old|new|high|low|checked|unchecked)\b/iu.test(step.trim()) || /(?:^| )(?:a|z|old|new|high|low|checked|unchecked)$/iu.test(step.trim()))) continue
      steps.forEach((step, at) => {
        const tried = forms(step, at === 0 ? 'first' : at === steps.length - 1 ? 'last' : 'middle')
        if (!/[⋯+]$/u.test(step.trim()) && !tried.some((form) => have.has(form))) found.push(`${language} ${app} ${key}: ${step.trim()} in "${path.trim()}"`)
        // The longest name its words end with: "Data source settings" is no "Settings".
        const place = at === 0 && [tried.find((form) => have.has(form))].find((title) => title && sections[title])
        if (place && !forms(steps[1], steps.length === 2 ? 'last' : 'middle').some((form) => sections[place].has(form))) found.push(`${language} ${app} ${key}: no section of ${place} in "${path.trim()}"`)
      })
    }
  }
}

if (found.length) {
  console.error(`Names no screen has now (${found.length}); call each as its button, menu or section is called, or list it in web/scripts/check-named-places.mjs with why:\n${found.join('\n')}`)
  process.exit(1)
}
