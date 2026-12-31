#!/usr/bin/env node
// How the server writes a date in each of Leafen's languages, for whom it
// writes to (internal/datewords): a notice or a mail of an app's that says when,
// a line of a page that has a date in it. It is written as the screens write
// it, which ask the browser's Intl, so it is taken from the Intl of the Node
// that runs this: for each language and each length of a date, how a day, a
// moment and what lies between two of them go together, with the names of the
// months, the days and the halves of a day in them.
//
// Digits are Western and the months Gregorian in every language, Thai's year
// the Buddhist era's, as on the screens (web/src/lib/i18n.ts activeDateLocale).
//
// Beside it goes what the screens take from their own words: today and the days
// around it, and where a chosen 12-hour clock has its half of the day.
//
// A third table is of the names time zones have in each language ("Korean
// Standard Time"), for a date that says which clock it is on.
//
// Usage: node scripts/generate-date-words.mjs --write|--check
// Checking takes no Intl: the tables are held to their digest, the words to the
// catalogs'. Writing the tables takes a Node with the CLDR below; one with
// another leaves them as they are, and writes the words.
import { createHash } from 'node:crypto'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { zoneNames } from './zoneNames.mjs'

const CLDR = '48'
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const folder = join(root, 'internal/datewords')
const tablesFile = join(folder, 'tables.generated.json'), wordsFile = join(folder, 'words.generated.json'), zonesFile = join(folder, 'zones.generated.json')
const NOTICE = `How each language writes a date comes from the Unicode CLDR ${CLDR}, `
  + 'Copyright © 2004-2026 Unicode, Inc., under the Unicode License v3 (https://www.unicode.org/license.txt).'
const read = (path) => readFileSync(path, 'utf8')
const digestOf = (text) => createHash('sha256').update(text).digest('hex')
// As the packages under the documents' have them (generate-auth-wire.mjs).
const LANGUAGES = JSON.parse(`[${/Languages = \[\]string\{([^}]*)\}/u.exec(read(join(root, 'internal/appwords/languages.generated.go')))[1]}]`)
const STYLES = ['full', 'long', 'medium', 'short']
/** A table a line for each language, so a change shows which it is of. */
const lined = (head, languages) => `{\n${Object.entries(head).map(([name, value]) => `${JSON.stringify(name)}: ${JSON.stringify(value)},\n`).join('')}"languages": {\n${
  Object.entries(languages).map(([language, table]) => `${JSON.stringify(language)}: ${JSON.stringify(table)}`).join(',\n')}\n}\n}\n`

// ---- the tables ----

const utc = (year, month, day, hour = 0, minute = 0) => new Date(Date.UTC(year, month - 1, day, hour, minute))
const PARTS = { year: 'y', month: 'M', day: 'd', hour: 'h', minute: 'm' }

/** One language's table, and what it says by it, to hold against Intl. */
function writtenIn(language) {
  const standing = new Intl.DateTimeFormat(language).resolvedOptions().calendar
  const calendar = ['gregory', 'iso8601', 'buddhist'].includes(standing) ? standing : 'gregory'
  const locale = new Intl.Locale(language, { numberingSystem: 'latn', calendar }).toString()
  const era = calendar === 'buddhist' ? 543 : 0
  const formats = new Map()
  const format = (options) => {
    const key = JSON.stringify(options)
    if (!formats.has(key)) formats.set(key, new Intl.DateTimeFormat(locale, { ...options, timeZone: 'UTC' }))
    return formats.get(key)
  }
  const names = []
  /** The list these words are in, one kept for each: a word nothing was seen to say is let be any. */
  const listed = (words) => {
    const at = names.findIndex((list) => list.length === words.length && list.every((word, index) => word === words[index] || word === '' || words[index] === ''))
    if (at < 0) return names.push([...words]) - 1
    names[at] = names[at].map((word, index) => word || words[index])
    return at
  }
  const value = (part) => part?.value ?? ''
  /**
   * The pattern of some moments, all written one way: what each part is of in braces, the words of a day of the week, a
   * month or a half of the day by the list they are in; "'" after a part of the later of two.
   */
  const patternOf = (options, moments) => {
    const said = moments.map(([from, to]) => (to ? format(options).formatRangeToParts(from, to) : format(options).formatToParts(from)))
    const shape = (parts) => JSON.stringify(parts.map(({ type, value, source }) => [type, source, type === 'literal' ? value : '']))
    if (new Set(said.map(shape)).size !== 1) throw new Error(`${language} ${JSON.stringify(options)}: written more ways than one:\n${[...new Set(said.map(shape))].join('\n')}`)
    return said[0].map(({ type, source }, index, parts) => {
      // A part there are two of is the earlier's and then the later's: Intl calls some of those shared.
      const alike = parts.filter((part) => part.type === type), later = alike.length > 1 ? parts[index] === alike[1] : source === 'endRange'
      const mark = type !== 'literal' && later ? "'" : ''
      const seen = said.map((parts, moment) => [value(parts[index]), moments[moment][later ? 1 : 0]])
      const list = (length, of) => {
        const words = Array.from({ length }, () => '')
        for (const [word, at] of seen) {
          if (words[of(at)] && words[of(at)] !== word) throw new Error(`${language}: ${words[of(at)]} and ${word} for one ${type}`)
          words[of(at)] = word
        }
        return listed(words)
      }
      if (type === 'literal' || type === 'era') {
        if (new Set(seen.map(([word]) => word)).size !== 1 || /[{}]/u.test(seen[0][0])) throw new Error(`${language}: ${type} ${seen[0][0]}`)
        return seen[0][0]
      }
      if (type === 'weekday') return `{E${list(7, (at) => at.getUTCDay())}${mark}}`
      if (type === 'dayPeriod') return `{a${list(24, (at) => at.getUTCHours())}${mark}}`
      if (type === 'month' && seen.some(([word]) => !/^\d+$/u.test(word))) return `{L${list(12, (at) => at.getUTCMonth())}${mark}}`
      const letter = PARTS[type]
      if (!letter || seen.some(([word]) => !/^\d+$/u.test(word))) throw new Error(`${language}: a part ${type} (${seen[0][0]})`)
      // The hour goes by the language's clock: "h" of twelve, "H" of 24.
      const named = letter === 'h' && !twelve && options.hourCycle !== 'h12' ? 'H' : letter
      const long = letter === 'y' ? seen.every(([word]) => word.length === 2) : seen.every(([word]) => word.length > 1)
      return `{${long ? named.repeat(2) : named}${mark}}`
    }).join('')
  }
  const cycle = format({ timeStyle: 'short' }).resolvedOptions().hourCycle
  if (!['h12', 'h23'].includes(cycle)) throw new Error(`${language}: a clock of ${cycle}`)
  const twelve = cycle === 'h12'

  // Every month, every day of the week and every hour is among the moments a pattern is read from, with a day, a
  // month, an hour of one digit where that is how they fall.
  const YEAR = Array.from({ length: 84 }, (_, day) => utc(2027, 1 + (day % 12), 1 + (day * 5) % 27, day % 24, 5 + day % 50))
  const DAY = Array.from({ length: 24 }, (_, hour) => hour)
  const pairs = (list, to) => list.map((from) => [from, to(from)]).filter(([, until]) => until)
  // Two times are in one half of the day or in two, whatever parts of it a language names besides (上午, 中午, 下午).
  const half = (hour) => hour < 12
  const table = { names }
  /** Two times of one day: in one half of it, in one hour, and in two halves. */
  const timesOf = (options) => {
    const on = (month, hour, minute) => utc(2027, month, 5 + month, hour, minute)
    const between = (hours) => hours.flatMap(([from, to]) => Array.from({ length: 12 }, (_, month) => [on(month + 1, from, 5), on(month + 1, to, 35)]))
    const hours = DAY.flatMap((from) => DAY.filter((to) => to > from).map((to) => [from, to]))
    const same = hours.filter(([from, to]) => !twelve || half(from) === half(to)), apart = hours.filter(([from, to]) => half(from) !== half(to))
    const weekly = (list) => [...between(list), ...Array.from({ length: 7 }, (_, day) => [utc(2027, 1, 4 + day, list[0][0], 5), utc(2027, 1, 4 + day, list[0][1], 35)])]
    return { h: patternOf(options, weekly(same)), m: patternOf(options, weekly(DAY.map((hour) => [hour, hour]))), ...(twelve ? { a: patternOf(options, weekly(apart)) } : {}) }
  }
  // What stands between two dates, each written whole: read off a style whose two are each as they are alone.
  table.apart = (() => {
    const [from, to] = [utc(2027, 1, 12, 9, 5), utc(2028, 3, 14, 15, 35)]
    for (const dateStyle of ['medium', 'short', 'long']) {
      const written = format({ dateStyle, timeStyle: 'short' }), [both, first, last] = [written.formatRange(from, to), written.format(from), written.format(to)]
      if (both.startsWith(first) && both.endsWith(last)) return both.slice(first.length, both.length - last.length)
    }
    throw new Error(`${language}: two dates are never each as they are alone`)
  })()
  for (const style of STYLES) {
    const day = { dateStyle: style }, moment = { dateStyle: style, timeStyle: 'short' }
    const single = patternOf(day, YEAR.map((at) => [at]))
    const later = {
      d: (at) => utc(2027, at.getUTCMonth() + 1, at.getUTCDate() + 1, (at.getUTCHours() * 5) % 24, 35),
      M: (at) => at.getUTCMonth() < 11 && utc(2027, at.getUTCMonth() + 2, 1 + (at.getUTCDate() * 7) % 27, (at.getUTCHours() * 5) % 24, 35),
      y: (at) => utc(2028, 1 + (at.getUTCMonth() * 5 + 3) % 12, 1 + (at.getUTCDate() * 7) % 27, (at.getUTCHours() * 5) % 24, 35),
    }
    const days = {
      d: patternOf(day, pairs(YEAR, later.d)), M: patternOf(day, pairs(YEAR, later.M)), y: patternOf(day, pairs(YEAR, later.y)),
    }
    const moments = patternOf(moment, [...pairs(YEAR, later.d), ...pairs(YEAR, later.M), ...pairs(YEAR, later.y)])
    // One that leaves out the month or the year its first day is in says another day: each stands whole then.
    const months = (pattern) => pattern.match(/\{(?:L\d+|MM?)'?\}/gu)?.length ?? 0, years = (pattern) => pattern.match(/\{yy?'?\}/gu)?.length ?? 0
    const whole = `${single}${table.apart}${single.replaceAll('}', "'}")}`
    for (const [name, says] of [['M', (pattern) => months(pattern) === 2], ['y', (pattern) => months(pattern) === 2 && years(pattern) === 2]]) {
      if (!says(days[name])) { console.log(`${language} ${style}: "${days[name]}" leaves out which ${name === 'M' ? 'month' : 'year'} it begins in; each day is written whole`); days[name] = whole; replaced.add(`${language} ${style} ${name}`) }
    }
    table[style] = { day: single, days, moment: patternOf(moment, YEAR.map((at) => [at])), moments, times: timesOf(moment) }
  }
  const clock = { timeStyle: 'short' }
  const hours = DAY.map((hour) => [utc(2027, 1, 12, hour, 5)])
  table.clock = patternOf(clock, hours)
  table.clocks = timesOf(clock)
  // As the pages' screens ask for them, by their parts and not by a style, which some languages write otherwise: a day
  // (web/src/components/database/dateUtils.ts fullDay), and a time (web/src/lib/i18n.ts shortTimeFields).
  const whole = { year: 'numeric', month: 'long', day: 'numeric' }
  table.whole = patternOf(whole, YEAR.map((at) => [at]))
  const asked = { hour: /\{(?:HH|hh)\}/u.test(table.clock) ? '2-digit' : 'numeric', minute: '2-digit' }
  table.time = patternOf(asked, hours)
  // A chosen 12-hour clock, as the language itself has one.
  table.twelve = patternOf({ hour: 'numeric', minute: '2-digit', hourCycle: 'h12' }, hours)
  // A month short, beside a day, and a day of the week alone.
  table.month = `{L${listed(Array.from({ length: 12 }, (_, month) => value(format({ month: 'short', day: 'numeric' }).formatToParts(utc(2027, month + 1, 12)).find((part) => part.type === 'month'))))}}`
  table.weekday = `{E${listed(Array.from({ length: 7 }, (_, day) => format({ weekday: 'long' }).format(utc(2027, 1, 3 + day))))}}`
  if (era) table.era = era
  // A list only a pattern that was replaced named is let go of.
  const named = new Set([...JSON.stringify({ ...table, names: [] }).matchAll(/\{[ELa](\d+)'?\}/gu)].map((found) => Number(found[1])))
  names.forEach((_, at) => { if (!named.has(at)) names[at] = [] })
  if (names.some((list) => list.includes('') && list.length !== 0 && !list.every((word) => word === ''))) throw new Error(`${language}: a name nothing was seen to say`)

  // ---- what the table says, as internal/datewords reads it ----
  const two = (number) => String(number).padStart(2, '0')
  const said = (pattern, from, to = from) => pattern.replace(/\{([A-Za-z]+)(\d*)('?)\}/gu, (_, letter, list, later) => {
    const at = later ? to : from, hour = at.getUTCHours()
    if (letter === 'E') return names[list][at.getUTCDay()]
    if (letter === 'L') return names[list][at.getUTCMonth()]
    if (letter === 'a') return names[list][hour]
    const number = { y: at.getUTCFullYear() + era, M: at.getUTCMonth() + 1, d: at.getUTCDate(), h: hour % 12 || 12, H: hour, m: at.getUTCMinutes() }[letter[0]]
    return letter === 'yy' ? two(number % 100) : letter.length > 1 ? two(number) : String(number)
  })
  const sameDay = (from, to) => from.toISOString().slice(0, 10) === to.toISOString().slice(0, 10)
  const times = (of, from, to) => {
    const [one, other] = [from, to].map((at) => at.getUTCHours())
    return of[twelve && half(one) !== half(other) ? 'a' : one !== other ? 'h' : 'm']
  }
  const range = (style, timed, from, to) => {
    const way = table[style]
    if (!timed) {
      if (sameDay(from, to)) return said(way.day, from)
      const apart = from.getUTCFullYear() !== to.getUTCFullYear() ? 'y' : from.getUTCMonth() !== to.getUTCMonth() ? 'M' : 'd'
      return said(way.days[apart], from, to)
    }
    if (!sameDay(from, to)) return said(way.moments, from, to)
    if (from.getTime() === to.getTime()) return said(way.moment, from)
    return said(times(way.times, from, to), from, to)
  }
  /** Holds what the table says against Intl's own, on days and times drawn from a hundred years. */
  const held = (count) => {
    let seed = 1
    const drawn = (most) => { seed = (seed * 48271) % 2147483647; return seed % most }
    for (let turn = 0; turn < count; turn += 1) {
      const from = utc(1970 + drawn(130), 1 + drawn(12), 1 + drawn(28), drawn(24), drawn(60))
      const to = new Date(from.getTime() + [0, 60_000 * drawn(60), 60_000 * drawn(1440), 86_400_000 * drawn(20), 86_400_000 * drawn(300), 86_400_000 * drawn(3000)][drawn(6)])
      for (const style of STYLES) for (const timed of [false, true]) {
        const options = { dateStyle: style, ...(timed ? { timeStyle: 'short' } : {}) }
        const [mine, its] = [range(style, timed, from, to), format(options).formatRange(from, to)]
        const apart = from.getUTCFullYear() !== to.getUTCFullYear() ? 'y' : 'M'
        if (mine !== its && !(replaced.has(`${language} ${style} ${apart}`) && !timed)) throw new Error(`${language} ${style}: "${mine}" for Intl's "${its}" (${from.toISOString()} ${to.toISOString()})`)
      }
      if (said(table.clock, from) !== format(clock).format(from)) throw new Error(`${language}: ${said(table.clock, from)} for ${format(clock).format(from)}`)
      if (sameDay(from, to) && from < to && said(times(table.clocks, from, to), from, to) !== format(clock).formatRange(from, to)) throw new Error(`${language}: times ${said(times(table.clocks, from, to), from, to)} for ${format(clock).formatRange(from, to)}`)
      if (said(table.whole, from) !== format(whole).format(from)) throw new Error(`${language}: ${said(table.whole, from)} for ${format(whole).format(from)}`)
      if (said(table.time, from) !== format(asked).format(from)) throw new Error(`${language}: ${said(table.time, from)} for ${format(asked).format(from)}`)
      const twelfth = format({ hour: 'numeric', minute: '2-digit', hourCycle: 'h12' }).format(from)
      if (said(table.twelve, from) !== twelfth) throw new Error(`${language}: ${said(table.twelve, from)} for ${twelfth}`)
    }
  }
  return { table, held }
}
/** The ranges written otherwise than Intl's, each day whole. */
const replaced = new Set()

function tables() {
  return Object.fromEntries(LANGUAGES.map((language) => {
    const { table, held } = writtenIn(language)
    held(400)
    return [language, table]
  }))
}

// ---- the time zones ----

/**
 * The name each time zone has in each language, by how far it is from UTC in minutes: a winter's and a summer's, as the
 * months of two years have them. Zones named alike everywhere stand together, and one a language only gives its distance
 * for has "" there.
 */
function zones() {
  const months = Array.from({ length: 24 }, (_, month) => new Date(Date.UTC(2026, month, 15, 12)))
  const part = (format, at) => format.formatToParts(at).find(({ type }) => type === 'timeZoneName')?.value ?? ''
  const all = zoneNames().map((zone) => {
    const distance = new Intl.DateTimeFormat('en-US', { timeZone: zone, timeZoneName: 'longOffset' }), seen = new Map()
    for (const at of months) {
      const [, sign, hours, minutes] = /^GMT(?:([+-])(\d{2}):(\d{2}))?$/u.exec(part(distance, at))
      const offset = (sign === '-' ? -1 : 1) * (Number(hours ?? 0) * 60 + Number(minutes ?? 0))
      if (!seen.has(offset)) seen.set(offset, at)
    }
    return { zone, seen }
  })
  const groups = new Map()
  for (const { zone, seen } of all) {
    const names = LANGUAGES.map((language) => {
      const [name, plain] = ['long', 'longOffset'].map((timeZoneName) => new Intl.DateTimeFormat(`${language}-u-nu-latn`, { timeZone: zone, timeZoneName }))
      return [...seen.values()].map((at) => (part(name, at) === part(plain, at) ? '' : part(name, at)))
    })
    const key = JSON.stringify([[...seen.keys()], names])
    if (!groups.has(key)) groups.set(key, { offsets: [...seen.keys()], names, zones: [] })
    groups.get(key).zones.push(zone)
  }
  const kept = [...groups.values()]
  return { zones: Object.fromEntries(kept.flatMap(({ zones }, at) => zones.map((zone) => [zone, at])).sort(([one], [other]) => (one < other ? -1 : 1))),
    offsets: kept.map(({ offsets }) => offsets), languages: Object.fromEntries(LANGUAGES.map((language, at) => [language, kept.map(({ names }) => names[at])])) }
}

// ---- the words ----

/** Where the server's words aren't the screens': its Korean names the week. */
const SERVERS = { ko: { next: '다음주 {{weekday}}', last: '지난주 {{weekday}}' } }

/** What the screens' own words say of a day near today, and where they put a chosen 12-hour clock's half of the day. */
function words() {
  const dateWords = read(join(root, 'web/src/lib/dateWords.ts'))
  const set = (name) => {
    const found = new RegExp(`const ${name} = new Set\\((\\[[^\\]]*\\])\\)`, 'u').exec(dateWords)
    if (!found) throw new Error(`web/src/lib/dateWords.ts has no ${name}`)
    return JSON.parse(found[1])
  }
  const [first, after] = [set('TWELVE_HOUR_PERIOD_FIRST'), set('TWELVE_HOUR_PERIOD_AFTER')]
  const english = JSON.parse(read(join(root, 'web/src/locales/en/dateUtils.json'))).relative
  return Object.fromEntries(LANGUAGES.map((language) => {
    const { today, yesterday, tomorrow, nextWeekday, lastWeekday } = { ...english, ...JSON.parse(read(join(root, `web/src/locales/${language}/dateUtils.json`))).relative }
    return [language, { today, yesterday, tomorrow, next: nextWeekday, last: lastWeekday, ...SERVERS[language], ...(first.includes(language) ? { period: 'first' } : after.includes(language) ? { period: 'after' } : {}) }]
  }))
}
const wordsText = () => lined({ from: 'web/src/locales, by scripts/generate-date-words.mjs' }, words())

if (process.argv[2] === '--write') {
  mkdirSync(folder, { recursive: true })
  writeFileSync(wordsFile, wordsText())
  if (process.versions.cldr?.split('.')[0] === CLDR) {
    const named = zones()
    writeFileSync(zonesFile, lined({ notice: NOTICE, source: `CLDR ${CLDR}`, digest: digestOf(JSON.stringify(named)), zones: named.zones, offsets: named.offsets }, named.languages))
    const languages = tables()
    writeFileSync(tablesFile, lined({ notice: NOTICE, source: `CLDR ${CLDR}`, digest: digestOf(JSON.stringify(languages)) }, languages))
    console.log(`Wrote how ${LANGUAGES.length} languages write a date, from CLDR ${process.versions.cldr}.`)
  } else console.log(`This Node has CLDR ${process.versions.cldr}: the tables stay as they are, of ${CLDR}.`)
} else if (process.argv[2] === '--check') {
  const { source, digest, languages } = JSON.parse(read(tablesFile))
  if (source !== `CLDR ${CLDR}` || digest !== digestOf(JSON.stringify(languages))) throw new Error('internal/datewords/tables.generated.json isn\'t what the script wrote; run --write')
  if (JSON.stringify(Object.keys(languages)) !== JSON.stringify(LANGUAGES)) throw new Error('internal/datewords/tables.generated.json hasn\'t the languages Leafen speaks; run --write')
  const named = JSON.parse(read(zonesFile))
  if (named.source !== `CLDR ${CLDR}` || named.digest !== digestOf(JSON.stringify({ zones: named.zones, offsets: named.offsets, languages: named.languages }))
    || JSON.stringify(Object.keys(named.languages)) !== JSON.stringify(LANGUAGES)) throw new Error('internal/datewords/zones.generated.json isn\'t what the script wrote; run --write')
  if (read(wordsFile) !== wordsText()) throw new Error('internal/datewords/words.generated.json isn\'t what the screens\' words say now; run --write')
  console.log(`Date words verified: ${LANGUAGES.length} languages.`)
} else throw new Error('Usage: node scripts/generate-date-words.mjs --write|--check')
