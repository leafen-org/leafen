// What a person is asked before something is done in their name is one
// catalog, shared-web's asked.json: the screens read it in every language
// (shared-web/src/askedWords.ts), and the server says it in Korean and in
// English, as an agent reads it and as a screen too old to know a line shows
// it. This writes the server's side of it (internal/meant): a function for
// each line, which takes what stands in the line's words. So a question of a
// new meaning doesn't compile before the screens have its words, one whose
// words show another value stops every place that asks it, and the server's
// sentence says what the screen's does. It stops where Korean and English
// don't have the same lines with the same places, where a line is asked
// nowhere, and where an app may ask for what the messenger has no line for.
// The pages the server draws itself where a login at another service comes back
// (signInReturn.json and signInEnded.json, internal/signinreturn) are held to
// the same. --check says whether what it wrote is current.
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appRepositories, appServers } from './app-repositories.mjs'
import { gofmt } from './gofmt.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const locales = join(productRoot, 'shared-web', 'src', 'locales')
const read = (language, bundle) => JSON.parse(readFileSync(join(locales, language, `${bundle}.json`), 'utf8'))
const placesOf = (words) => [...new Set([...words.matchAll(/\{(\w+)\}/gu)].map((match) => match[1]))].sort()
const checks = process.argv.includes('--check')
const problems = []

/** A bundle's lines, each with the words of its forms: one, where it counts, and other. */
function linesOf(bundle, language) {
  const lines = new Map()
  for (const [key, words] of Object.entries(read(language, bundle))) {
    const [, line, form = 'other'] = /^(.+?)(?:_(zero|one|two|few|many|other))?$/u.exec(key)
    lines.set(line, { ...lines.get(line), [form]: words })
  }
  return lines
}

const english = linesOf('asked', 'en')
const korean = linesOf('asked', 'ko')
const nameOf = (line) => line.split('.').map((part) => part[0].toUpperCase() + part.slice(1)).join('')
const lines = [...english].map(([line, { one, other }]) => {
  const ko = korean.get(line)?.other
  const places = placesOf(other ?? '')
  if (!other) problems.push(`en/asked.json: ${line} has no form for other counts`)
  if (!ko) problems.push(`ko/asked.json has no ${line}`)
  else if (placesOf(ko).join() !== places.join()) problems.push(`${line} shows {${places.join('}, {')}} in English and {${placesOf(ko).join('}, {')}} in Korean`)
  if (places.includes('count') !== Boolean(one)) problems.push(`en/asked.json: ${line} counts by {count}, so it has both ${line}_one and ${line}_other, or neither`)
  if (one && placesOf(one).some((place) => !places.includes(place))) problems.push(`en/asked.json: ${line}_one shows what ${line}_other doesn't`)
  return { line, name: nameOf(line), places, en: other ?? '', one: one ?? '', ko: ko ?? '' }
})
for (const line of korean.keys()) if (!english.has(line)) problems.push(`en/asked.json has no ${line}`)
for (const { line, name } of lines) if (lines.some((other) => other.line !== line && other.name === name)) problems.push(`${line} and another line make one Go name, ${name}`)

// Asked of what is written already: a line comes before the question that says it.
// A line no question says is words the translators write for nothing.
const sources = ['internal', ...appServers].flatMap((folder) => readdirSync(join(productRoot, folder), { recursive: true })
  .filter((file) => file.endsWith('.go')).map((file) => readFileSync(join(productRoot, folder, file), 'utf8')))
const said = new Set(sources.flatMap((text) => [...text.matchAll(/\bmeant\.(\w+)/gu)].map((match) => match[1])))
const own = readFileSync(join(productRoot, 'internal', 'meant', 'meant.go'), 'utf8')
if (checks) for (const { line, name } of lines) if (!said.has(name) && !new RegExp(`\\b${name}\\b`, 'u').test(own)) problems.push(`no question says ${line} (meant.${name}): take it out of the catalogs`)

// Every method of the messenger's an app may ask its person for has a line.
const { server: messengerServer } = appRepositories.find(({ folder }) => folder === 'leafen-messenger')
const messenger = (file) => readFileSync(join(productRoot, messengerServer, file), 'utf8')
const asked = /const askedOfApps = `([^`]*)`/u.exec(messenger('installed_apps.go'))?.[1].trim().split(/\s+/u) ?? []
const worded = new Set([...messenger('app_questions.go').matchAll(/^\t"([\w.]+)":\s+\{means: meant\.\w+/gmu)].map((match) => match[1]))
if (asked.length < 20) problems.push(`askedOfApps (${messengerServer}/installed_apps.go) wasn’t read: it is written another way now`)
if (checks) for (const method of asked) if (!worded.has(method)) problems.push(`an app may ask for ${method}, and its question (${messengerServer}/app_questions.go) has no meaning a screen knows`)

const quoted = (text) => JSON.stringify(text)
const source = `// Code generated by scripts/generate-asked-words.mjs. DO NOT EDIT.

package meant

// catalog is the words of each line, as shared-web's asked.json has them.
var catalog = map[string]words{
${lines.map(({ line, ko, en, one }) => `\t${quoted(line)}: {ko: ${quoted(ko)}, en: ${quoted(en)}${one && one !== en ? `, one: ${quoted(one)}` : ''}},`).join('\n')}
}

// The lines with nothing in them to fill.
var (
${lines.filter(({ places }) => !places.length).map(({ line, name }) => `\t${name} = Line{Means: ${quoted(line)}}`).join('\n')}
)
${lines.filter(({ places }) => places.length).map(({ line, name, places, en }) => `
// ${name} says ${quoted(en)}.
func ${name}(${places.map((place) => `${place} ${place === 'count' ? 'int' : 'Value'}`).join(', ')}) Line {
\treturn Line{Means: ${quoted(line)}, Of: map[string]Value{${places.map((place) => `${quoted(place)}: ${place === 'count' ? 'Count(count)' : place}`).join(', ')}}}
}`).join('\n')}
`

// The pages the server draws itself read the catalogs as they are; their Korean has what their English does.
for (const bundle of ['signInReturn', 'signInEnded']) {
  const page = { en: read('en', bundle), ko: read('ko', bundle) }
  for (const line of new Set([...Object.keys(page.en), ...Object.keys(page.ko)])) {
    if (!page.en[line] || !page.ko[line] || placesOf(page.en[line]).join() !== placesOf(page.ko[line]).join()) problems.push(`${bundle}.json: ${line} isn't the same line in Korean and in English`)
  }
}
if (problems.length) {
  process.stderr.write(`${problems.join('\n')}\n`)
  process.exit(1)
}

const formatted = gofmt(source)
if (formatted.status !== 0) throw new Error(formatted.stderr || 'gofmt failed')
const output = join(productRoot, 'internal', 'meant', 'words.generated.go')
if (!checks) writeFileSync(output, formatted.stdout)
else if (!existsSync(output) || readFileSync(output, 'utf8') !== formatted.stdout) {
  process.stderr.write(`stale generated output: ${relative(productRoot, output)} (node scripts/generate-asked-words.mjs writes it)\n`)
  process.exit(1)
}
