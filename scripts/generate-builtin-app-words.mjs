// Writes the screen words of Leafen's own apps — the built-in ones
// (internal/app/builtinapps), those of Leafen's catalog (catalog-apps) and the
// office's engines — into the web app's catalogs as the namespace builtinApps, English and
// Korean from each app's leafen-app.json, its one source. An app's manifest
// names things in English and Korean; a screen in any other language read
// them in English (2026-11-29: every description on a German Apps screen),
// though Leafen's own words are for its translations to carry. The other
// languages translate this namespace as they do any other, and a screen
// reads an app's words in its language by their English
// (web/src/lib/leafenAppWords.ts). The names an app's data takes come with
// them, for the server to make that data in each language
// (generate-mcp-screen-names.mjs, internal/app/app_platform_data_names.go). What only agents read (an app's "agent"
// part) stays in English and Korean.
//
// Usage: node scripts/generate-builtin-app-words.mjs --write
//        node scripts/generate-builtin-app-words.mjs --check
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { basename, dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appEngines } from './app-repositories.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const localesRoot = resolve(productRoot, 'web/src/locales')
const builtinRoot = resolve(productRoot, 'internal/app/builtinapps')
const catalogRoot = resolve(productRoot, 'catalog-apps')
const NAMESPACE = 'builtinApps'
const write = process.argv.includes('--write')
if (!write && !process.argv.includes('--check')) {
  console.error('usage: node scripts/generate-builtin-app-words.mjs --write | --check')
  process.exit(2)
}

const hangulEngine = appEngines.filter((folder) => folder.endsWith('/hwp-viewer'))
const packageFolders = (folders) => folders.map((folder) => resolve(productRoot, folder))
  .sort((a, b) => (basename(a) < basename(b) ? -1 : 1)).map((folder) => resolve(folder, 'leafen-app.json')).filter((file) => existsSync(file))
const manifests = [
  ...JSON.parse(readFileSync(resolve(builtinRoot, 'builtin.json'), 'utf8')).apps.map((app) => app.folder)
    .filter((folder) => existsSync(resolve(builtinRoot, folder, 'leafen-app.json')))
    .map((folder) => resolve(builtinRoot, folder, 'leafen-app.json')),
  // The office's engines, whose packages are in their source folders: the
  // Hangul one, and the Word, Excel and PowerPoint one among the catalog's by
  // its name, the order every language's catalog has them in.
  ...packageFolders(hangulEngine),
  ...packageFolders([...appEngines.filter((folder) => !hangulEngine.includes(folder)),
    ...readdirSync(catalogRoot, { withFileTypes: true }).filter((item) => item.isDirectory()).map((item) => `catalog-apps/${item.name}`)]),
]

const LANGUAGE_TAG = /^[a-z]{2,3}(?:-[A-Za-z0-9]+)*$/u
// A manifest's words in several languages: an object of language tags to strings, English among them.
const isWords = (value) => value && typeof value === 'object' && !Array.isArray(value) && typeof value.en === 'string'
  && Object.entries(value).every(([tag, words]) => LANGUAGE_TAG.test(tag) && typeof words === 'string')
// A list's item is named by its key, else its name, else its place, so a key
// stays the same while items are added after it.
const itemName = (item, index) => {
  const named = item && typeof item === 'object' ? (typeof item.key === 'string' ? item.key : typeof item.name === 'string' ? item.name : '') : ''
  return (named || String(index)).replace(/[.:]/gu, '-')
}

function collect(node, path, en, ko) {
  if (isWords(node)) {
    setAt(en, path, node.en)
    setAt(ko, path, node.ko || node.en)
    return
  }
  if (Array.isArray(node)) {
    node.forEach((item, index) => collect(item, [...path, itemName(item, index)], en, ko))
    return
  }
  if (node && typeof node === 'object') {
    for (const [key, value] of Object.entries(node)) {
      // Words only agents read.
      if (path.length === 1 && key === 'agent') continue
      collect(value, [...path, key.replace(/[.:]/gu, '-')], en, ko)
    }
  }
}

function setAt(root, path, value) {
  let at = root
  for (const part of path.slice(0, -1)) at = at[part] ??= {}
  at[path.at(-1)] = value
}

// What an app's data is named (its setup files' "names"): a title, a column, an option, by its English.
function collectData(folder, manifest, en, ko) {
  const files = [...new Set((manifest.data ?? []).map((data) => data.file))].sort()
  const held = new Map()
  for (const file of files) {
    const { language = 'en', names = {} } = JSON.parse(readFileSync(resolve(folder, file), 'utf8'))
    for (const written of Object.keys(names[language === 'en' ? 'ko' : 'en'] ?? {})) {
      const said = (tag) => (language === tag ? written : names[tag]?.[written])
      const [english, korean] = [said('en'), said('ko')]
      if (!english || held.has(english)) continue
      const words = english.replace(/[^A-Za-z0-9 ]/gu, ' ').trim().split(/\s+/u).slice(0, 6)
      const base = words.map((word, index) => (index ? word[0].toUpperCase() + word.slice(1) : word[0].toLowerCase() + word.slice(1))).join('')
      let key = base
      for (let number = 2; [...held.values()].includes(key); number += 1) key = `${base}${number}`
      held.set(english, key)
      const path = [manifest.slug.replace(/[.:]/gu, '-'), 'dataNames', key]
      setAt(en, path, english)
      setAt(ko, path, korean || english)
    }
  }
}

const en = {}
const ko = {}
for (const file of manifests) {
  const manifest = JSON.parse(readFileSync(file, 'utf8'))
  if (typeof manifest.slug !== 'string' || !manifest.slug) {
    console.error(`${file}: an app's manifest names its slug`)
    process.exit(1)
  }
  collect(manifest, [manifest.slug.replace(/[.:]/gu, '-')], en, ko)
  collectData(dirname(file), manifest, en, ko)
}

const text = (catalog) => `${JSON.stringify(catalog, null, 2)}\n`
const outputs = [[resolve(localesRoot, 'en', `${NAMESPACE}.json`), text(en)], [resolve(localesRoot, 'ko', `${NAMESPACE}.json`), text(ko)]]
const stale = outputs.filter(([file, wanted]) => !existsSync(file) || readFileSync(file, 'utf8') !== wanted)
if (!write) {
  if (stale.length) {
    console.error(`Leafen's app words are stale: ${stale.map(([file]) => file.slice(productRoot.length + 1)).join(', ')}. `
      + 'Run node scripts/generate-builtin-app-words.mjs --write.')
    process.exit(1)
  }
  process.exit(0)
}
for (const [file, wanted] of stale) writeFileSync(file, wanted)
// Korean says what English says: both come from the same manifest.
const keys = []
const flatten = (node, prefix) => {
  for (const [key, value] of Object.entries(node)) {
    const id = prefix ? `${prefix}.${key}` : key
    if (value && typeof value === 'object') flatten(value, id)
    else keys.push(`${NAMESPACE}:${id}`)
  }
}
flatten(ko, '')
if (stale.length && keys.length) {
  execFileSync(process.execPath, [resolve(productRoot, 'web/scripts/check-korean-catalog.mjs'), '--stamp', ...keys], { stdio: 'inherit' })
}
console.log(stale.length ? `Wrote ${stale.length} file(s), ${keys.length} words.` : "Leafen's app words are current.")
