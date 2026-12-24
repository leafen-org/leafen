#!/usr/bin/env node
// How the screens' languages some browsers hold nothing of write a date, a
// time, how long ago, a list and a number. Chrome has none of it for five of
// them (Hausa, Khmer, Burmese, Nepali, Sinhala) and only the shell for four
// (Azerbaijani, Kazakh, Punjabi, Uzbek): asked, it answered in the browser's
// own language, or with "M12" for a month. shared-web/src/languageWriting.ts
// answers from these tables in its place, one a language, fetched only by a
// browser that lacks it.
//
// The tables are read from the Unicode CLDR as the ICU of the Node that writes
// them has it, by asking its Intl for every way the screens ask a browser —
// each of the ways a date's or a time's parts go together —, so that a browser
// without a language writes as one with it does. Checking them needs only the
// tables and their manifest.
//
// Usage: node scripts/generate-language-writing.mjs --write|--check
import { createHash } from 'node:crypto'
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const LANGUAGES = ['az', 'ha', 'kk', 'km', 'my', 'ne', 'pa', 'si', 'uz']
const CLDR = '48'
const folder = resolve(dirname(fileURLToPath(import.meta.url)), '../shared-web/src/languageWriting')
const NOTICE = `How a language writes dates, times, lists and numbers comes from the Unicode CLDR ${CLDR}, `
  + 'Copyright © 2004-2026 Unicode, Inc., under the Unicode License v3 (https://www.unicode.org/license.txt).'
const sha256 = (text) => createHash('sha256').update(text).digest('hex')
const json = (value) => `${JSON.stringify(value, null, 1)}\n`

// Western digits and the Gregorian calendar, as the screens write every date.
const plain = { timeZone: 'UTC', calendar: 'gregory', numberingSystem: 'latn' }
const at = (month, day, hour = 15, year = 2026) => new Date(Date.UTC(year, month - 1, day, hour, 4, 5))
// 1 February 2026 is a Sunday; the days and months the names are read on.
const WEEK = [1, 2, 3, 4, 5, 6, 7].map((day) => at(2, day))
const YEAR = Array.from({ length: 12 }, (_, month) => at(month + 1, 3))

const WIDTHS = { l: 'long', s: 'short', a: 'narrow', n: 'numeric', 2: '2-digit' }

function tableOf(language) {
  const names = []
  const listed = (words) => {
    const said = JSON.stringify(words)
    const found = names.findIndex((each) => JSON.stringify(each) === said)
    return found >= 0 ? found : names.push(words) - 1
  }
  const partsOf = (options, when, until) => {
    const format = new Intl.DateTimeFormat(language, { ...plain, ...options })
    return until ? format.formatRangeToParts(when, until) : format.formatToParts(when)
  }
  /** A way of writing a moment as its pattern: what stands for each part in braces, the words of a month or a day by the list they are in. */
  const patternOf = (options, when = at(2, 3), until) => {
    const parts = partsOf(options, when, until)
    return parts.map(({ type, value, source }, index) => {
      const mark = source === 'endRange' ? "'" : ''
      const named = (moments) => `${listed(moments.map((moment) => partsOf(options, moment).filter((part) => part.type === type)[0].value))}`
      if (type === 'literal') {
        if (/[{}]/u.test(value)) throw new Error(`${language}: a literal with a brace`)
        return value
      }
      if (type === 'weekday') return `{E${named(WEEK)}${mark}}`
      if (type === 'month' && !/^\d+$/u.test(value)) return `{L${named(YEAR)}${mark}}`
      if (type === 'dayPeriod') return `{a${listed([4, 15].map((hour) => partsOf(options, at(2, 3, hour)).find((part) => part.type === type).value))}${mark}}`
      const letter = { year: 'y', month: 'M', day: 'd', hour: 'h', minute: 'm', second: 's' }[type]
      if (!letter) throw new Error(`${language}: a part ${type} (${JSON.stringify(parts[index])})`)
      const long = type === 'year' ? value.length === 2 : value.length > 1
      return `{${long ? letter.repeat(2) : letter}${mark}}`
    }).join('')
  }
  const dateOptions = ([weekday, year, month, day]) => ({
    ...(weekday !== '-' ? { weekday: WIDTHS[weekday] } : {}), ...(year !== '-' ? { year: WIDTHS[year] } : {}),
    ...(month !== '-' ? { month: WIDTHS[month] } : {}), ...(day !== '-' ? { day: WIDTHS[day] } : {}),
  })
  const ways = ['a---', '--a-']
  for (const weekday of '-ls') for (const year of '-n2') for (const month of '-lsn2') for (const day of '-n2') {
    if (year === '2' && !'n2'.includes(month)) continue
    if (weekday + year + month + day !== '----') ways.push(weekday + year + month + day)
  }
  const dates = Object.fromEntries(ways.map((way) => [way, patternOf(dateOptions(way))]))
  const styles = Object.fromEntries(['full', 'long', 'medium', 'short'].map((dateStyle) => [dateStyle, patternOf({ dateStyle })]))
  const cycle = new Intl.DateTimeFormat(language, { hour: 'numeric' }).resolvedOptions().hourCycle
  const times = {}
  // At four in the morning: an hour of one digit, padded or not.
  for (const hourCycle of ['h12', 'h23']) for (const way of ['n--', '2--', 'n2-', '22-', 'n22', '222']) {
    const [hour, minute, second] = way
    times[`${hourCycle} ${way}`] = patternOf({ hourCycle, hour: WIDTHS[hour], ...(minute !== '-' ? { minute: '2-digit' } : {}), ...(second !== '-' ? { second: '2-digit' } : {}) }, at(2, 3, 4))
  }
  const timeStyles = Object.fromEntries(['short', 'medium'].map((timeStyle) => [timeStyle, patternOf({ timeStyle }, at(2, 3, 4))]))
  // What stands between a day and its time, by how the day is written.
  const between = (date, time) => {
    const [whole, day, hour] = [{ ...date, ...time }, date, time].map((options) => new Intl.DateTimeFormat(language, { ...plain, ...options }).format(at(2, 3)))
    if (!whole.startsWith(day) || !whole.endsWith(hour)) throw new Error(`${language}: "${whole}" is not "${day}" and then "${hour}"`)
    return whole.slice(day.length, whole.length - hour.length)
  }
  const glue = {
    ...Object.fromEntries(Object.keys(styles).map((dateStyle) => [dateStyle, between({ dateStyle }, { timeStyle: 'short' })])),
    ...Object.fromEntries(['l', 's', 'n'].flatMap((month) => ['-', 'l', 's'].map((weekday) => [weekday + month, between(dateOptions(`${weekday}n${month}n`), { hour: 'numeric', minute: '2-digit' })]))),
  }
  const ranges = {}
  for (const way of ['-nln', '--ln', '-nsn', '--sn']) {
    for (const [apart, until] of [['d', at(2, 9)], ['M', at(4, 9)], ['y', at(4, 9, 15, 2027)]]) ranges[`${way} ${apart}`] = patternOf(dateOptions(way), at(2, 3), until)
  }
  const plural = new Intl.PluralRules(language)
  const counts = Object.fromEntries(plural.resolvedOptions().pluralCategories.map((category) => [category, [2, 3, 5, 1, 0, 11, 100].find((count) => plural.select(count) === category)]))
  const relative = {}
  for (const unit of ['second', 'minute', 'hour', 'day', 'week', 'month', 'quarter', 'year']) {
    const said = (numeric, value) => new Intl.RelativeTimeFormat(`${language}-u-nu-latn`, { numeric }).format(value, unit)
    const counted = (sign) => Object.fromEntries(Object.entries(counts).filter(([, count]) => count !== undefined)
      .map(([category, count]) => [category, said('always', sign * count).replace(String(count), '{n}')]))
    relative[unit] = {
      past: counted(-1), future: counted(1),
      named: Object.fromEntries([-2, -1, 0, 1, 2].filter((value) => said('auto', value) !== said('always', value)).map((value) => [value, said('auto', value)])),
    }
  }
  const lists = {}
  for (const type of ['conjunction', 'disjunction', 'unit']) for (const style of ['long', 'short', 'narrow']) {
    const literals = (count) => {
      const parts = new Intl.ListFormat(language, { type, style }).formatToParts(Array.from({ length: count }, (_, index) => `${index}`))
      if (parts[0].type !== 'element' || parts.at(-1).type !== 'element' || parts.length !== count * 2 - 1) throw new Error(`${language}: a list of ${count} isn't its things and what parts them`)
      return parts.filter((part) => part.type === 'literal').map((part) => part.value)
    }
    lists[`${type} ${style}`] = [...literals(2), ...literals(4)]
  }
  const figures = new Intl.NumberFormat(language, { numberingSystem: 'latn' }).formatToParts(12345678.5)
  const mark = (type) => figures.find((part) => part.type === type).value
  const numbers = { group: mark('group'), decimal: mark('decimal'), lakhs: figures.filter((part) => part.type === 'integer').length === 4 }
  return { notice: NOTICE, names, dates, styles, times, timeStyles, cycle, glue, ranges, relative, lists, numbers }
}

/** How Intl answers from a table (shared-web/src/languageAnswers.js) as an app's page runs it, before its own scripts: its parts unnamed outside it, its comments left out. */
const frameScript = join(folder, '../../../internal/appframe/language.generated.js')
function answersForFrames() {
  const code = readFileSync(join(folder, '../languageAnswers.js'), 'utf8')
    .replace(/^ *\/\*\*[^]*?\*\/\n/gmu, '').replace(/^ *\/\/.*\n/gmu, '').replace(/\n{2,}/gu, '\n').replace(/^export /gmu, '')
  if (/\bimport\b|\bexport\b/u.test(code)) throw new Error('shared-web/src/languageAnswers.js no longer stands alone: an app\'s page can run no module of Leafen\'s')
  return `// Leafen: days, times, lists and numbers in a language this browser holds nothing of. Written by scripts/generate-language-writing.mjs from shared-web/src/languageAnswers.js.
(() => {
${code.trim()}
addEventListener("message", ({ source, data }) => {
  if (source !== window.parent || typeof data !== "object" || typeof data?.writing?.language !== "string") return;
  const { language, table } = data.writing;
  delete data.writing;
  writeLanguage(language, table);
});
})();
`
}

const manifest = () => JSON.parse(readFileSync(join(folder, 'manifest.json'), 'utf8'))
if (process.argv[2] === '--write') {
  writeFileSync(frameScript, answersForFrames())
  if (process.versions.cldr?.split('.')[0] !== CLDR) throw new Error(`This Node has CLDR ${process.versions.cldr}; the tables are of ${CLDR}`)
  mkdirSync(folder, { recursive: true })
  const written = Object.fromEntries(LANGUAGES.map((language) => [language, json(tableOf(language))]))
  for (const [language, text] of Object.entries(written)) writeFileSync(join(folder, `${language}.json`), text)
  writeFileSync(join(folder, 'manifest.json'), json({ source: `CLDR ${CLDR}`, tables: Object.fromEntries(Object.entries(written).map(([language, text]) => [language, sha256(text)])) }))
  console.log(`Wrote how ${LANGUAGES.length} languages write dates, times, lists and numbers, from CLDR ${process.versions.cldr}.`)
} else if (process.argv[2] === '--check') {
  if (readFileSync(frameScript, 'utf8') !== answersForFrames()) throw new Error('internal/appframe/language.generated.js is not what shared-web/src/languageAnswers.js is now; run --write')
  const { source, tables } = manifest()
  const there = readdirSync(folder).filter((name) => name !== 'manifest.json').sort()
  if (source !== `CLDR ${CLDR}` || JSON.stringify(there) !== JSON.stringify(LANGUAGES.map((language) => `${language}.json`))) throw new Error('shared-web/src/languageWriting holds other tables than the script writes; run --write')
  for (const language of LANGUAGES) {
    if (sha256(readFileSync(join(folder, `${language}.json`), 'utf8')) !== tables[language]) throw new Error(`shared-web/src/languageWriting/${language}.json is not the table its manifest pins; run --write`)
  }
  console.log(`Language writing tables verified: ${LANGUAGES.length} languages.`)
} else throw new Error('Usage: node scripts/generate-language-writing.mjs --write|--check')
