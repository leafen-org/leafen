// A yes for an hour goes by what the question calls the action (meant.Hour): the
// name a person read is what goes ahead without asking, on whatever else, until
// the hour is over. So one name covers one thing. A yes to "Remove a member from
// the organization" once handed the organization to another owner, both being
// changes one route makes. This refuses, in the pages, the messenger and the
// drive, where an action that may be allowed for an hour could be called by
// another's name:
//
//   - a route of the pages' whose body picks what it does with an action that
//     has no name of its own, or with the one switch it holds, which its name
//     doesn't tell (mcp_action_named.go);
//   - a name that says two things: "Make or remove admin";
//   - a route of the drive's organization with no name of its own, or a kind of
//     change of the drive's asked about with no words.
//
// What is one thing whichever way its switch goes, and a name whose "or" is
// between what it is done to, are listed here with why.
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appRepositories } from './app-repositories.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const read = (...path) => readFileSync(join(root, ...path), 'utf8')
const sourceOf = (...folder) => readdirSync(join(root, ...folder)).filter((file) => file.endsWith('.go') && !file.endsWith('_test.go')).map((file) => read(...folder, file)).join('\n')
const problems = []

/** Routes whose one switch is one thing either way, with why. */
const oneThing = {
  'PUT /workspaces/{workspaceId}/members/{userId}/restriction': 'a member’s role, one step up or down: how much someone may do is the question’s to say',
  'POST /pages/{pageId}/agent-grant-scope': 'which people may give agents access: how many is the question’s to say',
  'POST /mcp/connections/{id}/token': 'a new token either way, the earlier one ended now or a little later',
  'POST /workspaces/{workspaceId}/internal-connections/{connectionId}/token': 'a new token either way, the earlier one ended now or a little later',
  'POST /workspaces/{workspaceId}/move-out/where': 'a moving workspace’s place told, which the name says: "which server a moving workspace is on"',
}
/** Names whose "or" is between what it is done to, not between two things done. */
const oneAct = {
  'Let more people or channels use an app': 'whom an app is opened to',
  'Let fewer people or channels use an app': 'whom an app is closed to',
  'Change who can share a canvas or a list': 'what may be shared',
  'Create or replace an app webhook’s secret': 'the first one asks no one (askingNoOne): an hour is to replacing them alone',
  'Turn the trust rules on or off': 'turned off, every rule is deleted, which is asked each time (trustTurnedOff): an hour is to turning them on alone',
}

// A string made of parts, by the constants of the source it stands in.
function constantsOf(source) {
  const held = new Map()
  const evaluate = (expression) => {
    const parts = [...expression.matchAll(/"((?:[^"\\]|\\.)*)"|`([^`]*)`|([A-Za-z_]\w*)/gu)]
    return parts.map(([, quoted, raw, name]) => quoted ?? raw ?? held.get(name) ?? '').join('')
  }
  for (let turn = 0; turn < 3; turn += 1) {
    for (const [, names, values] of source.matchAll(/^\s*(?:const )?([A-Za-z_]\w*(?:, *[A-Za-z_]\w*)*)\s*=\s*((?:"[^"\n]*"|`[^`\n]*`|[A-Za-z_]\w*)(?:\s*[+,]\s*(?:"[^"\n]*"|`[^`\n]*`|[A-Za-z_]\w*))*)\s*$/gmu)) {
      const each = names.split(/, */u), given = values.split(/\s*,\s*/u)
      if (each.length === given.length) for (const [index, name] of each.entries()) held.set(name, evaluate(given[index]))
    }
  }
  return { held, evaluate }
}

/** The text of a Go literal that begins at an opening brace. */
function braced(source, from) {
  let depth = 0
  for (let index = from; index < source.length; index += 1) {
    if (source[index] === '"') { index += 1; while (source[index] !== '"') index += source[index] === '\\' ? 2 : 1 } else if (source[index] === '`') index = source.indexOf('`', index + 1)
    else if (source[index] === '{') depth += 1
    else if (source[index] === '}' && (depth -= 1) === 0) return source.slice(from, index + 1)
  }
  throw new Error('a literal without its end')
}
function tableOf(source, name) {
  const found = new RegExp(`\\bvar ${name} = `, 'u').exec(source)
  if (!found) { problems.push(`${name} wasn’t found: it is written another way now (scripts/check-asked-names.mjs)`); return '{}' }
  return braced(source, source.indexOf('{\n', found.index))
}

const english = JSON.parse(read('shared-web', 'src', 'locales', 'en', 'asked.json'))
const meantWords = new Map(Object.entries(english).map(([key, words]) => [key.replace(/_(?:one|other)$/u, '').split('.').map((part) => part[0].toUpperCase() + part.slice(1)).join(''), words]))
const saysTwo = (words) => / or (?!less\b)/u.test(words) && !(words in oneAct)
const twice = (where, words) => { if (words && saysTwo(words)) problems.push(`${where}: “${words}” says two things, and a yes for an hour to one would do the other: name each by itself`) }

// The pages: the routes that ask, but those asked every time.
const pages = sourceOf('internal', 'app')
const { held } = constantsOf(pages)
const inputs = JSON.parse(read('internal', 'app', 'native_operation_inputs.generated.json'))
const operations = new Set([...pages.matchAll(/"((?:GET|POST|PUT|PATCH|DELETE)(?: (?:GET|POST|PUT|PATCH|DELETE))*) (\/[^" ]*)"/gu)].flatMap(([, methods, path]) => methods.split(' ').map((method) => `${method} ${path}`)))
const inputOf = (operation) => {
  const [method, path] = operation.split(' ')
  return inputs[method.toLowerCase() + path.split('/').filter((part) => part && !part.startsWith('{')).flatMap((part) => part.split('-')).map((part) => part[0].toUpperCase() + part.slice(1)).join('')]
}
const asked = new Map()
// Routes one rule is given to, a group at a time: userKeyEach(func(…) { return userKeyRoute(methods, path, …) }, "METHOD /path", …).
for (const each of pages.matchAll(/\buserKeyEach\(func\(methods, path string\) userKeyRule \{\s*return ([^{}]*)\},((?:\s|\/\/[^\n]*|"[^"]*",)*)\)/gu)) {
  const [, chain, list] = each
  if (!/\.\s*askedWhereItActs\(/u.test(chain) || /\.\s*asked(?:EveryTime|When)\(/u.test(chain)) continue
  for (const [, methods, path] of list.replaceAll(/\/\/[^\n]*/gu, '').matchAll(/"([A-Z ]+) (\/[^"]*)"/gu)) for (const method of methods.split(' ')) asked.set(`${method} ${path}`)
}
for (const [, methods, path, chain] of pages.matchAll(/\buserKeyRoute\(\s*(\w+|"[A-Z ]+"),\s*("[^"]+"|\w+),[^)]*\)((?:\s*\.\s*\w+\((?:[^()]|\([^()]*\))*\))*)/gu)) {
  if (!/\.\s*(?:askedWhereItActs|confirmedFor)\(/u.test(chain) || /\.\s*asked(?:EveryTime|When)\(/u.test(chain)) continue
  const at = path.startsWith('"') ? path.slice(1, -1) : held.get(path)
  for (const operation of operations) {
    const [method, route] = operation.split(' ')
    if (route !== at || method === 'GET' || methods.startsWith('"') && !methods.slice(1, -1).split(' ').includes(method)) continue
    asked.set(operation, /\.\s*confirmedFor\(([^)]*)\)/u.exec(chain)?.[1].match(/"([^"]*)"/gu)?.map((each) => each.slice(1, -1)))
  }
}
if (asked.size < 70) problems.push('the routes a key asks its person about weren’t read: they are written another way now (scripts/check-asked-names.mjs)')
const [lines, names, bodyLines, bodyNames, picks] = ['mcpActionLines', 'mcpActionNames', 'mcpActionBodyLines', 'mcpActionBodyNames', 'mcpActionBodyPicks'].map((name) => tableOf(pages, name))
/** A route's part of a table of tables, or of functions. */
const partOf = (table, operation) => { const key = `"${operation}": `, at = table.indexOf(key); return at < 0 ? '' : braced(table, table.indexOf('{', at + key.length)) }
const quiet = new Set(['requestId', 'mutationId', 'expectedRevision', 'baseCursor'])
for (const [operation, confirmed] of asked) {
  const record = inputOf(operation), fields = record?.records?.[record.record] ?? []
  const pick = partOf(picks, operation), lined = partOf(bodyLines, operation), named = partOf(bodyNames, operation)
  const action = fields.find((field) => field.name === 'action')
  for (const value of confirmed ?? action?.values ?? []) {
    const byPick = [...pick.matchAll(/(?:\bcase |== |, )(\w+)/gu)].some(([, name]) => held.get(name) === value)
    if (!byPick && !lined.includes(`"${value}": `) && !named.includes(`"${value}": `)) problems.push(`${operation} asks before its action “${value}” by the route’s name alone: give it one of its own (mcp_action_named.go says how)`)
  }
  const rest = fields.filter((field) => !quiet.has(field.name))
  const switched = !action && rest.length === 1 && (rest[0].type === 'bool' || rest[0].closed && rest[0].values?.length > 1) ? rest[0].name : ''
  if (switched && !pick && !oneThing[operation]) problems.push(`${operation} does another thing by its ${switched}, and is called the same either way: name both in mcpActionBodyPicks, or say in scripts/check-asked-names.mjs why it is one`)
  // The words it is asked in, where one name is all of it.
  if (!action && !pick) {
    const line = new RegExp(`"${operation.replaceAll(/[{}/]/gu, '\\$&')}":\\s+(?:meant\\.(\\w+)|\\{"[^"]*",\\s*"([^"]*)"\\})`, 'u').exec(lines + names)
    if (!line) problems.push(`${operation} asks by no name of its own, so its person can’t say yes for an hour: name it in mcpActionNames, or in mcpActionLines where an app may ask for it`)
    twice(operation, line?.[2] ?? meantWords.get(line?.[1]))
  }
  for (const [, words] of (pick + named).matchAll(/\{"[^"]*",\s*"([^"]*)"\}/gu)) twice(operation, words)
  for (const [, name] of (pick.replaceAll(/return [^\n]*, false/gu, '') + lined).matchAll(/meant\.(\w+)/gu)) twice(operation, meantWords.get(name))
}
for (const operation of Object.keys(oneThing)) if (!asked.has(operation)) problems.push(`${operation} asks for no hour any more: take it out of scripts/check-asked-names.mjs`)

// The messenger: its methods' questions, but those asked each time.
const serverOf = (folder) => appRepositories.find((each) => each.folder === folder).server.split('/')
const messenger = sourceOf(...serverOf('leafen-messenger'))
let methods = 0
for (const [, method, body] of messenger.matchAll(/^\s*("[\w.]+"|\w+):\s+(\{(?:means|ko): [^\n]*\}),$/gmu)) {
  if (/\bonce: true/u.test(body)) continue
  methods += 1
  twice(method, /\ben: "([^"]*)"/u.exec(body)?.[1] ?? meantWords.get(/means: meant\.(\w+)/u.exec(body)?.[1]))
}
for (const [, words] of messenger.matchAll(/\basked\.does\("[^"]*", "([^"]*)"\)/gu)) twice('a messenger’s question', words)
if (methods < 50) problems.push('the messenger’s questions weren’t read: they are written another way now (scripts/check-asked-names.mjs)')

// The drive: every change of the organization's is asked about by a name.
const drive = sourceOf(...serverOf('leafen-drive'), 'v3'), whole = `${sourceOf(...serverOf('leafen-drive'))}\n${drive}`
const { held: driveHeld, evaluate } = constantsOf(whole)
const pattern = (text) => { const [method, path] = /^[A-Z]+ /u.test(text) ? text.split(' ') : ['', text]; return { method, path, parts: path.split('/') } }
const matches = (one, method, path) => {
  if (one.method && one.method !== method) return false
  if (one.path.endsWith('/')) return path.startsWith(one.path)
  const parts = path.split('/')
  for (const [index, part] of one.parts.entries()) {
    if (part.endsWith('...}')) return parts.length > index
    if (parts[index] === undefined || !part.startsWith('{') && part !== parts[index]) return false
  }
  return parts.length === one.parts.length
}
const rules = braced(drive, drive.indexOf('{\n', drive.indexOf('range map[agentRule][]string{')))
const ruled = [...rules.matchAll(/\{(true|false), "([\w.]*)"\}:\s+\{/gu)].flatMap((found) => braced(rules, found.index + found[0].length - 1).slice(1, -1).replaceAll(/\/\/[^\n]*/gu, '').split(',').map((each) => each.trim()).filter(Boolean)
  .map((each) => ({ asks: found[1] === 'true', kind: found[2], ...pattern(evaluate(each)) })))
const askedOf = [...braced(drive, drive.indexOf('{\n', drive.indexOf('return map[string]organizationAsk{'))).matchAll(/([^\n{,:]+(?:\{\w+(?:\.\.\.)?\}[^\n{,:]*)*):\s+\{word: "([\w.]+)"/gu)].map(([, of, word]) => ({ word, ...pattern(evaluate(of)) }))
const catchAll = 'org.changes'
if (askedOf.length < 30 || ruled.length < 40) problems.push('the drive’s questions weren’t read: they are written another way now (scripts/check-asked-names.mjs)')
for (const [name, path] of driveHeld) {
  if (!name.endsWith('Path') || !/^\/drive\/(?:admin\/|v1\/)/u.test(path)) continue
  const method = driveHeld.get(`${name.slice(0, -4)}HTTPMethod`)
  if (!['POST', 'PUT', 'PATCH', 'DELETE'].includes(method)) continue
  const narrowest = (list) => list.filter((one) => matches(one, method, path)).sort((one, other) => other.path.length - one.path.length)[0]
  if (!narrowest(ruled)?.asks) continue
  if ((narrowest(askedOf)?.word ?? catchAll) === catchAll) problems.push(`${method} ${path} is asked about as “Change the organization’s settings”, whatever it does: name it in organizationAsks and organizationWords (${serverOf('leafen-drive').join('/')}/v3)`)
}
const worded = [...braced(drive, drive.indexOf('{\n', drive.indexOf('asks := map[string]func(*asking, *http.Request) error{'))).matchAll(/^\s*((?:"[^"]*"|\w+)(?: \+ (?:"[^"]*"|\w+))*):\s/gmu)].map(([, of]) => pattern(evaluate(of)))
for (const one of ruled) {
  const path = one.path.replaceAll(/\{\w+\}/gu, 'x')
  if (one.asks && one.kind && !one.path.endsWith('/') && ![...worded, ...askedOf].some((each) => !each.path.endsWith('/') && matches(each, one.method, path))) problems.push(`${one.method} ${one.path} is asked about in no words, so its person can’t say yes for an hour: give it some in askRoutes or organizationAsks`)
}
const words = braced(drive, drive.indexOf('{\n', drive.indexOf('delivery.English: {')))
for (const [, word, said] of words.matchAll(/"([\w.]+)": "([^"]*)"/gu)) if (word !== catchAll) twice(word, said)
for (const [, name] of drive.matchAll(/\b(?:title|onFile|plainly)\(meant\.(\w+)/gu)) twice('the drive', meantWords.get(name))

// A question a service words itself names what it does itself: without, a yes is to that once alone.
for (const source of [sourceOf('internal', 'platform'), pages, messenger, whole]) {
  for (const found of source.matchAll(/\baccount\.AppQuestion\{/gu)) {
    const from = found.index + found[0].length - 1, literal = braced(source, from)
    if (/\bKind: /u.test(literal) && !/\bAct: /u.test(literal) && !/^\s*\w+\.Say\(/u.test(source.slice(from + literal.length))) problems.push(`a question with a Kind has no Act, and isn’t said by Say, so its person can’t say yes for an hour: ${literal.replaceAll(/\s+/gu, ' ').slice(0, 120)}`)
  }
}

if (problems.length) {
  process.stderr.write(`${[...new Set(problems)].join('\n')}\n`)
  process.exit(1)
}
if (process.argv.includes('--list')) process.stdout.write(`${JSON.stringify({ pages: [...asked].map(([operation, confirmed]) => [operation, ...confirmed ?? []].join(' ')), messenger: methods, drive: ruled.filter((one) => one.asks && one.kind).map((one) => `${one.method} ${one.path} (${one.kind})`) }, null, 1)}\n`)
