// Makes src/menus/hangul-command-coverage.json: each command of rhwp-studio's
// own menus (its `data-cmd`s), with its names as the studio gives them in
// Korean and English and its shortcut, and where the office reaches it — the
// Hangul editor draws Google Docs' menu bar and toolbar (src/menus/hangul.ts)
// in place of the studio's, so no command of the studio's menus may be left
// out unsaid: a line or a tool of the office's (src/menus/reach.ts), the
// studio's own shortcut, or the menus' search, which finds it by the studio's
// own names ("search"); one left out says why (`omitted`). The commands the
// office's lines run beyond those (the studio lists them, its menus don't
// show them) are in the table too, with their places. A check that every
// command of the studio's menus is in the table and every place it names is
// still in the menus keeps it so.
//
// The names are the studio's own catalog's (rhwp-studio's src/i18n/locales,
// MIT), by the label its menu line shows, else by its command's: read from the
// studio's source at the version the app carries (build-rhwp.mjs's work folder).
//
//   node scripts/hangul-command-coverage.mjs <rhwp work folder>/rhwp/rhwp-studio
import { readFileSync, readdirSync, writeFileSync, existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

const root = fileURLToPath(new URL('..', import.meta.url))
const out = `${root}/src/menus/hangul-command-coverage.json`
const studio = process.argv[2]
if (!studio || !existsSync(`${studio}/index.html`)) {
  console.error('usage: node scripts/hangul-command-coverage.mjs <rhwp-studio folder>')
  process.exit(2)
}
const kept = existsSync(out) ? JSON.parse(readFileSync(out, 'utf8')) : {}
const catalog = (language) => {
  const words = {}
  for (const [, key, value] of readFileSync(`${studio}/src/i18n/locales/${language}.ts`, 'utf8').matchAll(/^\s*"([^"]+)":\s*"((?:[^"\\]|\\.)*)",?$/gmu)) words[key] = JSON.parse(`"${value}"`)
  return words
}
const ko = catalog('ko')
const en = catalog('en')
const html = readFileSync(`${studio}/index.html`, 'utf8')
const menu = html.slice(html.indexOf('<nav id="menu-bar"'), html.indexOf('</nav>', html.indexOf('<nav id="menu-bar"')))
// Each line of the studio's menus: its command, its words' key and its shortcut; each command once, by its first line.
const lines = new Map()
for (const [, command, body] of menu.matchAll(/<(?:div|button)(?=[^>]*class="md-item[^"]*")[^>]*data-cmd="([^"]+)"[^>]*>(.*?)<\/(?:div|button)>/gsu)) {
  if (lines.has(command)) continue
  lines.set(command, { key: /data-i18n="([^"]+)"/u.exec(body)?.[1], text: />([^<>]+)<\/(?:span|b)>/u.exec(body)?.[1], keys: /class="md-shortcut">([^<]*)</u.exec(body)?.[1] })
}
// The commands' own labels, for those the menus don't show (registryLabel, else label).
const registered = new Map()
for (const file of readdirSync(`${studio}/src/command/commands`)) {
  const source = readFileSync(`${studio}/src/command/commands/${file}`, 'utf8')
  for (const [, command, body] of source.matchAll(/id: '([a-z-]+:[a-z0-9-]+)',([\s\S]*?)(?=\n\s*\{\s*\n\s*(?:\/\/[^\n]*\n\s*)*id: |\n\];)/gu)) {
    registered.set(command, { key: /label: t\('([^']+)'\)/u.exec(body)?.[1], keys: /shortcutLabel: '([^']*)'/u.exec(body)?.[1] })
  }
}
const named = (key, text) => ({ label: (key && en[key]) || text || '', ko: (key && ko[key]) || text || '' })
// The header and footer templates the studio's Page menu lists, by the side they are for (data-apply-to) and their number.
const templates = {}
for (const part of ['isHeader', 'isFooter']) {
  templates[part] = Array.from({ length: 11 }, (_, at) => named(`command.page.applyHfTemplate.applyTo0.${part}.templateId${at}.label`))
}
const sides = [['0', 'menu.page.label.xac51a1'], ['2', 'menu.page.label.xf8c0bd'], ['1', 'menu.page.label.xcf8117']].map(([to, key]) => ({ to, ...named(key) }))
// The studio's own menus, by the name its commands start with (file:, edit:, …): where the search says a command is.
const menus = {}
for (const [, id, key, text] of menu.matchAll(/data-menu="([a-z]+)">\s*<span class="menu-title" data-i18n="([^"]+)">([^<]*)</gu)) menus[id] = named(key, text)

/** Commands the studio's menus have that the office leaves out, and why. */
const left = [
  [/^view:(theme|skin)-/, 'The studio\'s look: the page around it is the office\'s, in the office\'s light or dark.'],
  [/^view:toolbox-/, 'The studio\'s own toolboxes, which the office\'s toolbar stands in for.'],
  [/^file:(new-doc|open|clear-recent)$/, 'The studio opens no other document where the office holds the one file (its embed profile).'],
  [/^edit:compare-documents$/, 'It loads another document into the editor, which the office\'s one file can\'t be swapped for (the studio\'s embed profile).'],
  [/^format:bullet-shape$/, 'It opens the list of marks under the studio\'s own toolbox button, hidden under the office\'s toolbar, whose bulleted list offers the same marks.'],
]
/** Commands the office's own pages do instead: its saving and its copies. */
const instead = {
  'file:save': ['keys:Mod+S'],
  'file:save-as': ['menu:menu.file › menu.makeCopy'],
  // The clipboard's lines copy, cut and paste as the studio does for its keys (studio-menus.js).
  'edit:cut': ['menu:menu.edit › menu.cut'],
  'edit:copy': ['menu:menu.edit › menu.copy'],
  'edit:paste': ['menu:menu.edit › menu.paste', 'menu:menu.edit › menu.pastePlain'],
  // Find and replace's line opens the studio's window; its Find, its own key.
  'edit:find': ['keys:Mod+F'],
  // Print and a PDF to keep are the studio's (the menus' asPdf, useHangulMenus.tsx).
  'file:print': ['menu:menu.file › menu.print', 'tool:menu.print', 'keys:Mod+P'],
  'file:print-to-pdf': ['menu:menu.file › menu.download › format.pdf'],
}
const server = await createServer({ configFile: false, root, server: { middlewareMode: true, hmr: false }, appType: 'custom', logLevel: 'error', optimizeDeps: { noDiscovery: true, include: [] } })
try {
  const { reachOf } = await server.ssrLoadModule('/src/menus/reach.ts')
  const hangul = await server.ssrLoadModule('/src/menus/hangul.ts')
  const tools = await server.ssrLoadModule('/src/menus/hangulTools.ts')
  // An HWP file's menus and an HWPX file's differ in which format is the drive's own file.
  const reach = await reachOf(hangul.hangulMenus({ korean: true, hwpx: true }), tools.hangulTools(true))
  for (const [command, places] of await reachOf(hangul.hangulMenus({ korean: true, hwpx: false }), [])) {
    for (const place of places) (reach.get(command) ?? reach.set(command, new Set()).get(command)).add(place)
  }
  const commands = new Set([...lines.keys(), ...[...reach.keys()].filter((command) => /^[a-z]+:/u.test(command) && !command.startsWith('ext:'))])
  const entries = {}
  for (const command of [...commands].sort()) {
    const line = lines.get(command)
    const own = registered.get(command)
    const names = named(line?.key ?? own?.key, line?.text)
    const keys = line?.keys || own?.keys
    const places = [...(reach.get(command) ?? []), ...(instead[command] ?? [])].sort()
    const rule = left.find(([test]) => test.test(command))
    const omitted = places.length ? undefined : rule?.[1] ?? kept.hwp?.[command]?.omitted
    if (!omitted && !places.length) places.push('search')
    entries[command] = { ...names, ...(keys ? { keys } : {}), ...(line ? {} : { menuless: true }), ...(omitted ? { omitted } : { reach: places }) }
  }
  const table = {
    about: 'Each command of rhwp-studio\'s own menus (its data-cmd), and those the office\'s lines run beyond them (`menuless`): `label` its English name and `ko` its Korean one, as the studio\'s catalog gives them (rhwp-studio src/i18n/locales, MIT), `keys` its shortcut as the studio writes it, and `reach` where the office reaches it — "menu:" a line of the Hangul editor\'s menu bar and "tool:" its toolbar, by their label keys; "keys:" a shortcut; "search" the menus\' search, by those names (src/menus/searchIndex.ts) —, or `omitted` with why. `templates` are the header and footer templates of the studio\'s Page menu, `sides` the pages they are for, and `menus` the studio\'s own menus by the name its commands start with. Made by scripts/hangul-command-coverage.mjs; `omitted` written by hand is kept.',
    templates,
    sides,
    menus,
    hwp: entries,
  }
  writeFileSync(out, `${JSON.stringify(table, null, 1)}\n`)
  const tally = (test) => Object.values(entries).filter(test).length
  console.log(`hwp: ${commands.size} commands (${lines.size} on the studio's menus) — menu or tool ${tally((e) => e.reach?.some((p) => /^(menu|tool):/.test(p)))}, search ${tally((e) => e.reach?.includes('search'))}, left out ${tally((e) => e.omitted)}`)
} finally {
  await server.close()
}
