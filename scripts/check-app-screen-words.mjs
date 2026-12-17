// Leafen's own apps read their screens' words from the web catalogs
// (appScreens, handed to an app as context.words): each app's
// ui/screen-words.js rebuilds the app's table in the shape its ui/i18n.js
// names, and a screen reads a word by its name there (`w.name`). Where the
// catalog held a table under a name a screen read as a word — the Obsidian
// window's words under the name the Drive screen's Obsidian row read — the
// row said "[object Object]". This check reads every `w.…` an app's screen
// reads and finds it in each catalog: a plain word is a string, a word with
// values is called, a list is read as a list and a table only by its own
// words; none is missing.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { relativeSlashPath } from './source-paths.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const languages = ['en', 'ko']
const catalogs = Object.fromEntries(languages.map((language) => [language,
  JSON.parse(readFileSync(join(root, 'web', 'src', 'locales', language, 'appScreens.json'), 'utf8'))]))

// The office's Hangul engine keeps its package in its source folder (builtin-apps/hwp-viewer).
const appFolders = ['catalog-apps', join('internal', 'app', 'builtinapps'), 'builtin-apps'].flatMap((parent) => {
  const directory = join(root, parent)
  if (!existsSync(directory)) return []
  return readdirSync(directory, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((entry) => join(directory, entry.name))
    .filter((folder) => parent !== 'builtin-apps' || existsSync(join(folder, 'leafen-app.json')))
})

const failures = []
// A word read, by its dotted names, and what follows it: a call, an index, or
// what stands in where a Leafen older than the app lacks the word (`??`).
const reads = /\bw((?:\??\.[A-Za-z_$][\w$]*)+)\s*(\?\?|\?\.\(|\?\.\[|\(|\[)?/gu

/** What reading `names` (own names) in an app's words finds: ok, or why not. */
function find(words, names, call, shape) {
  let node = words
  let path = ''
  for (const [index, own] of names.entries()) {
    const key = shape.keys[path]?.[own] ?? own
    const at = path ? `${path}.${key}` : key
    const last = index === names.length - 1
    if (shape.functions[at]) return last && call === '(' ? null : 'a word with values read without them'
    const value = node?.[key]
    if (value === undefined) return call === '??' ? null : 'missing'
    if (shape.lists.includes(at)) return typeof value === 'object' ? null : 'a list that is a word'
    if (typeof value === 'string') return null
    if (!value || typeof value !== 'object') return 'neither a word nor a table'
    if (last) return call === '[' ? null : 'a table read as a word'
    node = value
    path = at
  }
  return null
}

for (const folder of appFolders) {
  const ui = join(folder, 'ui')
  const i18n = join(ui, 'i18n.js')
  if (!existsSync(i18n)) continue
  const shapeText = /const SHAPE = (\{[\s\S]*?\n\});/u.exec(readFileSync(i18n, 'utf8'))?.[1]
  if (!shapeText) continue
  const shape = JSON.parse(shapeText)
  const slug = JSON.parse(readFileSync(join(folder, 'leafen-app.json'), 'utf8')).slug
  for (const language of languages) {
    if (!catalogs[language][slug]) failures.push(`${relativeSlashPath(root, folder)}: appScreens.${slug} is missing from the ${language} catalog`)
  }
  for (const name of readdirSync(ui).filter((file) => file.endsWith('.js')).sort()) {
    const path = join(ui, name)
    const text = readFileSync(path, 'utf8')
    if (!/\bconst w = wordsFor\(/u.test(text)) continue
    for (const match of text.matchAll(reads)) {
      const names = match[1].replace(/^\??\./u, '').split(/\??\./u)
      const call = (match[2] ?? '').replace('?.', '')
      for (const language of languages) {
        // A language without a word reads English's (leafenAppScreenWords).
        const words = catalogs[language][slug] ?? {}
        const english = catalogs.en[slug] ?? {}
        const why = find(language === 'en' ? english : merged(english, words), names, call, shape)
        if (why) {
          const line = text.slice(0, match.index).split('\n').length
          failures.push(`${relativeSlashPath(root, path)}:${line}: w.${names.join('.')} (${language}): ${why}`)
        }
      }
    }
  }
}

/** A language's words over English's, as an app is handed them. */
function merged(english, own) {
  const made = { ...(english && typeof english === 'object' ? english : {}) }
  for (const [key, value] of Object.entries(own && typeof own === 'object' ? own : {})) {
    made[key] = value && typeof value === 'object' ? merged(made[key], value) : value
  }
  return made
}

if (failures.length > 0) {
  console.error(`App screen words (appScreens) failed:\n${[...new Set(failures)].join('\n')}`)
  process.exit(1)
}
console.log('App screen words verified.')
