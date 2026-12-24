import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync, readdirSync, statSync, unlinkSync, writeFileSync } from 'node:fs'
import { dirname, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { CLDR_VERSION, cldrNotice, eachOnce, emoticonsOf, searchText, tagsOf, rootOrder } from './emoji-search-words.mjs'

// The emoji picker names each emoji in the screen's language and finds it by
// that language's words beside the English ones
// (a Chinese screen's "赞" finds 👍👏🤨👎🇿🇲 and
// no Korean word, a Hebrew one's "אגודל" 👍👎, both still "thumbs up").
// Korean and English are the catalog's own (generate-emoji-catalog.mjs); this
// writes one table for every other language Leafen's screens speak, loaded
// only on that language's screen: each emoji's name, then its words after the
// name in the order the picker ranks them by (the words in the root
// collation's order, the emoticons) — the name is the first word, and the
// picker reads it from the name, but for Turkish and Azerbaijani, whose
// casing it can't read. The names and words are the Unicode CLDR
// annotations: emojibase-data's compiled copy for the languages it carries,
// else CLDR's own files. An emoji CLDR doesn't annotate keeps its English
// name and words.
//
// The CLDR files aren't a dependency: npm would fetch every language. Writing
// takes a folder holding the pinned ones, fetched from
//   https://raw.githubusercontent.com/unicode-org/cldr-json/<version>/cldr-json/
//     cldr-annotations-full/annotations/<locale>/annotations.json
//     cldr-annotations-derived-full/annotationsDerived/<locale>/annotations.json
// as <folder>/annotations/<locale>.json and <folder>/derived/<locale>.json;
// their digests are pinned in the tables' manifest (the npm packages
// cldr-annotations-full and cldr-annotations-derived-full of the version hold
// the same files, and their license; CLDR_VERSION is in emoji-search-words.mjs).
// Checking needs nothing but the tables, the manifest and emojibase-data.
//
// Usage: node scripts/generate-emoji-names.mjs --write --cldr <folder>
//        node scripts/generate-emoji-names.mjs --check [--cldr <folder>]

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const localesRoot = resolve(productRoot, 'web/src/locales')
const emojibaseRoot = resolve(productRoot, 'web/node_modules/emojibase-data')
const catalogPath = resolve(productRoot, 'shared-web/src/emojiCatalog.generated.json')
const outputRoot = resolve(productRoot, 'shared-web/src/emojiNames')
const manifestPath = resolve(outputRoot, 'manifest.json')

// Korean and English are the catalog's own lists.
const CATALOG_LANGUAGES = ['en', 'ko']
// Swahili's table isn't carried yet: its screens name emoji in English.
const NOT_CARRIED = ['sw']
// Leafen's languages emojibase-data carries, by its folder.
const EMOJIBASE = {
  bn: 'bn', da: 'da', de: 'de', es: 'es', fi: 'fi', fr: 'fr', hi: 'hi', hu: 'hu', it: 'it', ja: 'ja', ms: 'ms', nb: 'nb',
  nl: 'nl', pl: 'pl', 'pt-BR': 'pt', ru: 'ru', sv: 'sv', th: 'th', uk: 'uk', vi: 'vi', 'zh-Hans': 'zh', 'zh-Hant': 'zh-hant',
}
// The others, by CLDR's locale. European Portuguese is CLDR's "pt-PT", which
// holds only what it says otherwise than Brazilian Portuguese ("pt").
const CLDR = Object.fromEntries([
  'af', 'am', 'ar', 'az', 'bg', 'cs', 'el', 'fa', 'fil', 'gu', 'ha', 'he', 'hr', 'id', 'kk', 'km', 'kn', 'ml', 'mr', 'my',
  'ne', 'pa', 'ro', 'si', 'sk', 'sl', 'sr', 'sw', 'ta', 'te', 'tr', 'ur', 'uz',
].map((language) => [language, language]))
CLDR['pt-PT'] = 'pt-PT'
const OVER_EMOJIBASE = { 'pt-PT': 'pt' }
// Turkish and Azerbaijani lowercase "I" to "ı" and "İ" to "i".
const CASING = { tr: 'tr', az: 'az' }

const CLDR_NOTICE = `Emoji names and search words come from ${cldrNotice(` (cldr-json ${CLDR_VERSION})`)}`
const emojibaseNotice = (version) => `Emoji names and search words come from emojibase-data ${version}, `
  + `Copyright (c) 2017-2019 Miles Johnson, under the MIT License, compiled from ${cldrNotice()}`

const sha256 = (text) => createHash('sha256').update(text).digest('hex')
const plain = (emoji) => emoji.replaceAll('️', '')
const emojibaseVersion = () => JSON.parse(readFileSync(resolve(emojibaseRoot, 'package.json'), 'utf8')).version

function leafenLanguages() {
  return readdirSync(localesRoot)
    .filter((name) => name.endsWith('.ts') && statSync(resolve(localesRoot, name)).isFile())
    .map((name) => name.slice(0, -3))
    .filter((language) => !CATALOG_LANGUAGES.includes(language) && !NOT_CARRIED.includes(language))
    .sort()
}

// The catalog's emoji, in its order: what the tables name.
function catalogEmoji() {
  return JSON.parse(readFileSync(catalogPath, 'utf8')).emoji.map((row) => row[0])
}

// emojibase-data's entries of one folder, by the emoji without U+FE0F.
function emojibaseEntries(folder) {
  const data = JSON.parse(readFileSync(resolve(emojibaseRoot, folder, 'data.json'), 'utf8'))
  return new Map(data.map((entry) => [plain(entry.emoji), entry]))
}

// One CLDR file of the folder given, checked against the digest pinned for it.
function cldrFile(cldr, kind, locale, pinned, read) {
  const name = `${kind}/${locale}.json`
  const text = readFileSync(resolve(cldr, name), 'utf8')
  if (pinned?.[name] && sha256(text) !== pinned[name]) throw new Error(`${resolve(cldr, name)} is not the pinned file`)
  read[name] = sha256(text)
  return JSON.parse(text)
}

// CLDR's name and words of every emoji of a locale, by the emoji without
// U+FE0F: its own annotations and the derived ones (skin tones, flags,
// keycaps and the other sequences). An entry may hold only one of the two, as
// European Portuguese's do where Brazilian's other one stands.
function cldrAnnotations(cldr, locale, pinned, read) {
  const own = cldrFile(cldr, 'annotations', locale, pinned, read).annotations
  const derived = cldrFile(cldr, 'derived', locale, pinned, read).annotationsDerived
  if (own.identity.language !== locale.split('-')[0]) throw new Error(`annotations/${locale}.json is another language's`)
  const found = new Map()
  for (const [emoji, entry] of [...Object.entries(derived.annotations), ...Object.entries(own.annotations)]) {
    const before = found.get(plain(emoji))
    found.set(plain(emoji), { name: entry.tts?.[0] ?? before?.name, words: entry.default ?? before?.words })
  }
  return found
}

// A table's names and words for the catalog's emoji.
function tableOf(language, emoji, english, cldr, pinned, read) {
  const folder = EMOJIBASE[language] ?? OVER_EMOJIBASE[language]
  const compiled = folder ? emojibaseEntries(folder) : null
  const own = CLDR[language] ? cldrAnnotations(cldr, CLDR[language], pinned, read) : null
  const locale = CASING[language]
  const entries = []
  for (const each of emoji) {
    const key = plain(each)
    const emoticons = english.has(key) ? emoticonsOf(english.get(key)) : []
    const base = compiled?.get(key)
    const annotated = own?.get(key)
    const named = annotated?.name ?? base?.label
    if (!named) continue
    const name = named.normalize('NFC')
    const words = annotated?.words
      ? annotated.words.filter((word) => word !== named).sort(rootOrder.compare)
      : base ? tagsOf(base) : []
    // The name is the first word; it is left for the picker to read.
    const searched = eachOnce([name, ...words, ...emoticons], locale)
    entries.push([each, [name, !locale && searched[0] === searchText(name) ? searched.slice(1) : searched]])
  }
  const notice = !own ? emojibaseNotice(emojibaseVersion())
    : compiled ? `${CLDR_NOTICE} ${emojibaseNotice(emojibaseVersion())}` : CLDR_NOTICE
  const lines = entries.map(([each, value]) => `${JSON.stringify(each)}:${JSON.stringify(value)}`)
  return `{"notice":${JSON.stringify(notice)},${locale ? '"nameInWords":true,' : ''}"emoji":{\n${lines.join(',\n')}\n}}\n`
}

function tables(languages, cldr, pinned) {
  const emoji = catalogEmoji()
  const english = emojibaseEntries('en')
  const read = {}
  const written = Object.fromEntries(languages.map((language) => {
    if (!EMOJIBASE[language] && !CLDR[language]) throw new Error(`no source for ${language}'s emoji names`)
    return [language, tableOf(language, emoji, english, cldr, pinned, read)]
  }))
  return { written, read }
}

const emojiDigest = () => sha256(catalogEmoji().join(' '))
const readManifest = () => (existsSync(manifestPath) ? JSON.parse(readFileSync(manifestPath, 'utf8')) : null)

function manifestOf(written, sources) {
  return `${JSON.stringify({
    cldr: `unicode-org/cldr-json ${CLDR_VERSION}`,
    emojibase: `emojibase-data@${emojibaseVersion()}`,
    emoji: emojiDigest(),
    sources: Object.fromEntries(Object.entries(sources).sort(([left], [right]) => left.localeCompare(right))),
    tables: Object.fromEntries(Object.entries(written).map(([language, text]) => [language, sha256(text)])),
  }, null, 2)}\n`
}

function pinnedSources() {
  const manifest = readManifest()
  return manifest?.cldr === `unicode-org/cldr-json ${CLDR_VERSION}` ? manifest.sources : undefined
}

function write(cldr) {
  if (!cldr) throw new Error('--write needs --cldr <folder> (see the head of this script)')
  const { written, read } = tables(leafenLanguages(), resolve(cldr), pinnedSources())
  mkdirSync(outputRoot, { recursive: true })
  for (const name of readdirSync(outputRoot)) {
    if (name.endsWith('.json') && name !== 'manifest.json' && !(name.slice(0, -5) in written)) unlinkSync(resolve(outputRoot, name))
  }
  for (const [language, text] of Object.entries(written)) writeFileSync(resolve(outputRoot, `${language}.json`), text)
  writeFileSync(manifestPath, manifestOf(written, read))
  console.log(`Wrote ${Object.keys(written).length} emoji name tables.`)
}

// Every language has its table, as the manifest pins it; the tables drawn from
// emojibase-data are what it gives now, and with the CLDR files at hand so are
// the others.
function check(cldr) {
  const manifest = readManifest()
  if (!manifest) throw new Error(`${relative(productRoot, manifestPath)} is missing; run --write`)
  const languages = leafenLanguages()
  const found = readdirSync(outputRoot).filter((name) => name.endsWith('.json') && name !== 'manifest.json').map((name) => name.slice(0, -5)).sort()
  if (manifest.cldr !== `unicode-org/cldr-json ${CLDR_VERSION}` || manifest.emojibase !== `emojibase-data@${emojibaseVersion()}`
    || manifest.emoji !== emojiDigest() || JSON.stringify(Object.keys(manifest.tables).sort()) !== JSON.stringify(languages)
    || JSON.stringify(found) !== JSON.stringify(languages)) {
    throw new Error('the emoji name tables are not the catalog\'s and languages\' of now; run --write')
  }
  const read = (language) => readFileSync(resolve(outputRoot, `${language}.json`), 'utf8')
  for (const language of languages) {
    if (sha256(read(language)) !== manifest.tables[language]) throw new Error(`emojiNames/${language}.json is not the table the manifest pins; run --write`)
  }
  const again = cldr ? languages : languages.filter((language) => !CLDR[language])
  const { written } = tables(again, cldr && resolve(cldr), cldr ? manifest.sources : undefined)
  for (const [language, text] of Object.entries(written)) {
    if (read(language) !== text) throw new Error(`emojiNames/${language}.json is stale; run --write`)
  }
  console.log(`Emoji name tables verified: ${languages.length} languages.`)
}

const at = process.argv.indexOf('--cldr')
const cldr = at < 0 ? undefined : process.argv[at + 1]
if (process.argv.includes('--write')) write(cldr)
else if (process.argv.includes('--check')) check(cldr)
else throw new Error('Usage: node scripts/generate-emoji-names.mjs --write --cldr <folder> | --check [--cldr <folder>]')
