// What an app on the app platform asks before it is installed is one list,
// the server's (internal/platform/asked.go): the review's window draws its
// lines and the question an administrator's agent puts to them says them. This
// writes the kinds of lines there are for the window, whose lines are typed by
// them (PlatformAppAsks.tsx), so a kind it has no line for stops the type
// check; and it stops where a part of the manifest is told by no line of the
// list and isn't among those a new version changes as it likes (freeParts,
// internal/platform/update_asks.go). A page plugin's permissions are one list
// too (internal/app/app_platform_permissions.go), and it stops where a kind
// of them has no words in Korean and English, which the window would show by
// its name in the code. And it writes the kinds of lines the server's audit log
// keeps about the apps (internal/account/administered.go) and the names of the
// parts they open (internal/platform/doors.go), by which the log's window is
// typed (administratorAuditApps.ts): one without its words stops the type
// check. --check says whether what it wrote is current.
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const platform = join(productRoot, 'internal', 'platform')
const output = join(productRoot, 'web', 'src', 'components', 'admin', 'platformAsks.generated.ts')
const source = (name) => readFileSync(join(platform, name), 'utf8')

/** The body of what a Go declaration opens, up to the brace that closes it at the line's start. */
function body(text, opening, where) {
  const from = text.indexOf(opening)
  const to = text.indexOf('\n}\n', from)
  if (from < 0 || to < 0) throw new Error(`${where} no longer has "${opening.trim()}": tell this script where it went`)
  return text.slice(from + opening.length, to)
}

/** A struct's fields as JSON names them, with their Go types. */
function fieldsOf(text, name, where) {
  return [...body(text, `type ${name} struct {\n`, where).matchAll(/^\t\w+\s+(.+?)\s+`json:"([A-Za-z]+)[^`]*`/gmu)].map(([, type, json]) => ({ type, json }))
}

const asked = source('asked.go')
const rows = body(source('asked_rows.go'), 'var askedRows = []askedRow{\n', 'asked_rows.go')
const kinds = [...asked.matchAll(/^\tasked[A-Z]\w*\s+= "([A-Za-z]+)"$/gmu)].map(([line, kind]) => ({ name: line.trim().split(/\s/u)[0], kind }))
  .filter(({ name }) => !['askedAnew', 'askedMore', 'askedShut', 'askedBoxed', 'askedHidden', 'askedLocked', 'askedPerPerson'].includes(name))
const ordered = [...rows.matchAll(/^\t\{(asked\w+), (nil|\[\]string\{[^}]*\}), (head\w+|inDetail)/gmu)].map(([, name, parts, head]) => ({ name, head, parts: [...parts.matchAll(/"([^"]+)"/gu)].map((match) => match[1]) }))
const problems = []
for (const { name } of kinds) if (!ordered.some((row) => row.name === name)) problems.push(`${name} is a kind of line askedRows (internal/platform/asked_rows.go) has no row for`)
for (const { name } of ordered) if (!kinds.some((kind) => kind.name === name)) problems.push(`askedRows has a row for ${name}, which asked.go doesn't name`)

const said = new Set(ordered.flatMap((row) => row.parts))
const names = (text) => new Set([...text.matchAll(/"([A-Za-z.]+)":\s+true/gu)].map((match) => match[1]))
const free = names(body(source('update_asks.go'), 'var freeParts = map[string]bool{\n', 'update_asks.go'))
const words = names(body(source('update_asks.go'), 'var wordParts = map[string]bool{\n', 'update_asks.go'))
const things = names(body(source('asked_parts.go'), 'var thingParts = map[string]bool{\n', 'asked_parts.go'))
const go = (folder) => readdirSync(folder).filter((name) => name.endsWith('.go')).map((name) => readFileSync(join(folder, name), 'utf8'))
const everything = [...go(platform), ...['outbound', 'appkv'].flatMap((name) => go(join(productRoot, 'internal', name)))].join('\n')
const missing = (part) => problems.push(`the manifest's ${part} is told by no line of what an app asks: give it a row in askedRows (internal/platform/asked_rows.go), `
  + 'name it in thingParts (asked_parts.go) if the line of the thing it is of stands for it, or in freeParts (update_asks.go) if a new version may change it as it likes')
const known = new Set()
const manifest = fieldsOf(source('manifest.go'), 'Manifest', 'manifest.go')
if (manifest.length < 30) problems.push('the manifest’s fields weren’t read: its struct is written another way now')
for (const { type, json } of [...manifest, { type: 'struct', json: 'storage' }]) {
  known.add(json)
  if (free.has(json)) continue
  // A part told piece by piece: each of its own fields has its line, or its thing's.
  const fields = within(type)
  const whole = said.has(json)
  if (!whole && !(fields.length && [...said].some((each) => each.startsWith(`${json}.`)))) {
    missing(json)
    continue
  }
  told(fields, json, whole)
}
/** The fields of what a Go type is or lists, of the manifest's or of the packages it is made of; none for one that has none. */
function within(type) {
  const name = /^(?:\*|\[\])*(?:\w+\.)?(\w+)$/u.exec(type)?.[1]
  if (!name || !everything.includes(`type ${name} struct {\n`)) return []
  if (/^\t\w+\s+.*\bstruct \{$/mu.test(body(everything, `type ${name} struct {\n`, name))) problems.push(`${name} has a field whose type has no name of its own, so what it asks isn't read here: name it`)
  return fieldsOf(everything, name, 'internal/platform')
}
/** Every field of a part, down to those of the things it lists. */
function told(fields, at, whole) {
  for (const { type, json } of fields) {
    const path = `${at}.${json}`
    known.add(path)
    if (free.has(path) || words.has(json)) continue
    const inner = within(type), own = said.has(path)
    if (!own && !things.has(path) && !(inner.length && [...said, ...things].some((each) => each.startsWith(`${path}.`)))) missing(path)
    told(inner, path, whole || own)
  }
}
for (const path of things) {
  if (!known.has(path)) problems.push(`thingParts (internal/platform/asked_parts.go) has ${path}, which the manifest doesn't`)
  if (said.has(path)) problems.push(`${path} has a line of its own in askedRows: take it out of thingParts (internal/platform/asked_parts.go)`)
}
for (const part of said) if (!known.has(part)) problems.push(`askedRows tells of ${part}, which the manifest doesn't have`)

// A window made before the list hears of each kind too, or goes without it on purpose.
const before = source('asked_before.go')
const lists = ['untoldBefore', 'fieldBefore', 'leftBefore'].map((name) => new RegExp(`^\\t${name} = \\[\\]string\\{([^}]*)\\}`, 'mu').exec(before)?.[1].split(/,\s*/u) ?? [])
for (const { name } of kinds) {
  if (lists.filter((list) => list.includes(name)).length !== 1) problems.push(`${name} is to be in one of untoldBefore, fieldBefore and leftBefore (internal/platform/asked_before.go): what a window of 0.10.2 is told of it`)
}

// The page plugins' kinds, each by its words (appPermissionWords.ts): by what it names where each has a line of its own.
const plugins = readFileSync(join(productRoot, 'internal', 'app', 'app_platform_permissions.go'), 'utf8')
const checked = readFileSync(join(productRoot, 'internal', 'app', 'app_platform_manifest_check.go'), 'utf8')
const added = [...plugins.matchAll(/\badd\(([^,]+),/gu)].map((match) => match[1])
const pluginKinds = new Set(added.filter((kind) => kind.startsWith('"')).map((kind) => kind.slice(1, -1)))
for (const [, kind] of plugins.matchAll(/\bkind(?:, \w+)? :?= "(\w+)"/gu)) pluginKinds.add(kind)
const strings = (text = '') => [...text.matchAll(/"([\w-]+)"/gu)].map((match) => match[1])
const byDetail = {
  device: strings(/appDeviceKinds\s*=\s*\[\]string\{([^}]*)\}/u.exec(checked)?.[1]),
  personAccess: [...strings([...body(plugins, '\tswitch manifest.PersonAccess {\n', 'app_platform_permissions.go').matchAll(/^\tcase (.+):$/gmu)].map((match) => match[1]).join()), 'openedFile'],
}
if (pluginKinds.size < 30 || Object.values(byDetail).some((details) => details.length < 4) || added.some((kind) => !kind.startsWith('"') && kind !== 'kind')) {
  problems.push('the page plugins’ permissions weren’t read: app_platform_permissions.go is written another way now')
}
for (const language of ['en', 'ko']) {
  const words = JSON.parse(readFileSync(join(productRoot, 'web', 'src', 'locales', language, 'serverConsole.json'), 'utf8')).apps.permission
  for (const kind of pluginKinds) {
    for (const line of byDetail[kind]?.map((detail) => `${kind}_${detail}`) ?? [kind]) {
      if (!words[line] && !words[`${line}_other`]) problems.push(`a page plugin's permission ${line} has no words: give apps.permission.${line} in web/src/locales/${language}/serverConsole.json its line`)
    }
  }
}

// What the server's audit log says of the apps, and of which of their parts.
const administered = readFileSync(join(productRoot, 'internal', 'account', 'administered.go'), 'utf8')
const changes = [...administered.matchAll(/^\tApps?[A-Z]\w*\s+AppChange\s+= "([a-z_]+)"$/gmu)].map((match) => match[1])
const parts = [...body(source('doors.go'), 'var doors = []door{\n', 'doors.go').matchAll(/^\t\{name: ([^,]+),/gmu)].map(([, name]) => name.split(' + ').map((piece) =>
  piece.startsWith('"') ? piece.slice(1, -1) : new RegExp(`\\b${piece}\\s*= "([^"]+)"`, 'u').exec(everything)?.[1]).join(''))
if (changes.length < 30 || parts.length < 35 || parts.some((part) => part.includes('undefined') || !part)) {
  problems.push('the lines of the audit log about apps, or the parts of a manifest, weren’t read: administered.go or doors.go is written another way now')
}
if (problems.length) {
  process.stderr.write(`${problems.join('\n')}\n`)
  process.exit(1)
}

const heads = Object.fromEntries([...asked.matchAll(/^\t(head\w+|inDetail)\s+= "([a-z]*)"$/gmu)].map(([, name, head]) => [name, head]))
const written = `// Code generated by scripts/generate-app-asks.mjs. DO NOT EDIT.

/** The kinds of lines the server says what an app asks in, in the order they are read (internal/platform/asked.go). */
export type PlatformAskedKind =
${ordered.map(({ name }) => `  | "${kinds.find((kind) => kind.name === name).kind}"`).join('\n')};

/** The heads of the review a line is told under, "" for one of the details alone. */
export type PlatformAskedHead = ${[...new Set(ordered.map(({ head }) => JSON.stringify(heads[head])))].join(' | ')};

/** The head of each kind. */
export const askedHeads: Record<PlatformAskedKind, PlatformAskedHead> = {
${ordered.map(({ name, head }) => `  ${kinds.find((kind) => kind.name === name).kind}: ${JSON.stringify(heads[head])},`).join('\n')}
};

/** The kinds of lines the server's audit log keeps about the apps (internal/account/administered.go). */
export type AppChange =
${changes.map((change) => `  | "${change}"`).join('\n')};

/** The parts of an app an administrator opens or leaves shut, by their names in its manifest (internal/platform/doors.go). */
export type AppPart =
${parts.map((part) => `  | "${part}"`).join('\n')};
`
if (!process.argv.includes('--check')) writeFileSync(output, written)
else if ((() => { try { return readFileSync(output, 'utf8') } catch { return '' } })() !== written) {
  process.stderr.write(`stale generated output: ${relative(productRoot, output)} (node scripts/generate-app-asks.mjs writes it)\n`)
  process.exit(1)
}
