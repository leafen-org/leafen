#!/usr/bin/env node
// Writes the regions Leafen adds to the spreadsheet's engine (GridCraft's
// crates/core/src/region/more.rs, a patch of craft-patches/gridcraft): every
// locale File › Settings offers a workbook, and the home of every language the
// screens speak, that the engine has none of its own for. A region's names,
// words and signs are the Unicode CLDR's, as this computer's Node holds them
// (its Intl, whose release the file names), and its day, time and amounts are
// written as the page's own formats write them (office-web/src/menus/
// sheetLocale.ts), so that a cell and the menus' samples say the same.
//
//	node catalog-apps/office-editor/craft-regions.mjs <gridcraft folder>
//
// Needs a Node with every locale's data (the official builds have it).
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { registerHooks } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const engine = process.argv[2]
if (!engine) throw new Error("Name the engine's folder.")
// The page's own files, as its build resolves them.
registerHooks({
  resolve(name, context, next) {
    const shared = '@leafen/shared-web/'
    const at = name.startsWith(shared) ? join(product, 'shared-web/src', name.slice(shared.length)) : name.startsWith('.') && context.parentURL?.endsWith('.ts')
      ? resolve(dirname(fileURLToPath(context.parentURL)), name) : ''
    return at && existsSync(`${at}.ts`) ? { url: new URL(`file://${at}.ts`).href, format: 'module-typescript', shortCircuit: true } : next(name, context)
  },
})
globalThis.document = { documentElement: { lang: 'en' } }
Object.defineProperty(globalThis, 'navigator', { value: { languages: [] }, configurable: true })
const page = (path) => import(join(product, path))
const { everyLocale } = await page('office-web/src/menus/sheetLocales.ts')
const { setWorkbookLocale, sheetFormats } = await page('office-web/src/menus/sheetLocale.ts')
const { hourParts, numberMarks } = await page('office-web/src/menus/localesUnheld.ts')
const { localeTag, sheetLocale } = await page('shared-web/src/workbookLocale.ts')
const { selectableAccountLanguagePreferences } = await page('shared-web/src/authWire.generated.ts')

// Windows' numbers for them ([MS-LCID]); 0x1000 for one that has none of its own.
const lcids = {
  'af-ZA': 0x0436, 'am-ET': 0x045e, 'ar-EG': 0x0c01, 'as-IN': 0x044d, 'az-AZ': 0x042c, 'be-BY': 0x0423, 'bg-BG': 0x0402, 'bn-BD': 0x0845, 'bn-IN': 0x0445,
  'ca-ES': 0x0403, 'cy-GB': 0x0452, 'da-DK': 0x0406, 'el-GR': 0x0408, 'en-AU': 0x0c09, 'en-CA': 0x1009, 'en-IE': 0x1809, 'es-AR': 0x2c0a, 'es-BO': 0x400a,
  'es-CL': 0x340a, 'es-CO': 0x240a, 'es-EC': 0x300a, 'es-MX': 0x080a, 'es-PY': 0x3c0a, 'es-UY': 0x380a, 'es-VE': 0x200a, 'fa-IR': 0x0429, 'fi-FI': 0x040b,
  'fil-PH': 0x0464, 'fr-CA': 0x0c0c, 'gu-IN': 0x0447, 'ha-NG': 0x0468, 'he-IL': 0x040d, 'hi-IN': 0x0439, 'hr-HR': 0x041a, 'hu-HU': 0x040e, 'hy-AM': 0x042b,
  'id-ID': 0x0421, 'ka-GE': 0x0437, 'kk-KZ': 0x043f, 'km-KH': 0x0453, 'kn-IN': 0x044b, 'lt-LT': 0x0427, 'lv-LV': 0x0426, 'mk-MK': 0x042f, 'ml-IN': 0x044c,
  'mn-MN': 0x0450, 'mr-IN': 0x044e, 'ms-MY': 0x043e, 'my-MM': 0x0455, 'nb-NO': 0x0414, 'ne-NP': 0x0461, 'nn-NO': 0x0814, 'or-IN': 0x0448, 'pa-IN': 0x0446,
  'pl-PL': 0x0415, 'ro-RO': 0x0418, 'si-LK': 0x045b, 'sk-SK': 0x041b, 'sl-SI': 0x0424, 'sq-AL': 0x041c, 'sr-RS': 0x281a, 'sv-SE': 0x041d, 'sw-TZ': 0x1000,
  'ta-IN': 0x0449, 'te-IN': 0x044a, 'th-TH': 0x041e, 'tr-TR': 0x041f, 'uk-UA': 0x0422, 'ur-PK': 0x0420, 'uz-UZ': 0x0443, 'vi-VN': 0x042a, 'zh-HK': 0x0c04,
}
// The short names of the months where a date is always written in figures: this computer's Intl never says them then.
const shortMonths = {
  'bg-BG': ['яну', 'фев', 'март', 'апр', 'май', 'юни', 'юли', 'авг', 'сеп', 'окт', 'ное', 'дек'],
  'lt-LT': ['saus.', 'vas.', 'kov.', 'bal.', 'geg.', 'birž.', 'liep.', 'rugp.', 'rugs.', 'spal.', 'lapkr.', 'gruod.'],
}
const has = [...readFileSync(join(engine, 'crates/core/src/region.rs'), 'utf8').matchAll(/^ +tag: "([^"]+)",$/gmu)].map(([, tag]) => tag)
const wanted = [...new Set([...everyLocale(), ...selectableAccountLanguagePreferences.filter((language) => language !== 'system').map((language) => localeTag(sheetLocale(language)))])].filter((tag) => !has.includes(tag)).sort()
const unnumbered = wanted.filter((tag) => !(tag in lcids))
if (unnumbered.length) throw new Error(`Windows' numbers of these aren't here: ${unnumbered.join(', ')}`)
if (wanted.some((tag) => !Intl.DateTimeFormat.supportedLocalesOf(tag).length)) throw new Error('This Node holds not every locale (its Intl is a small one).')

const text = (value) => `"${value.replaceAll('\\', '\\\\').replaceAll('"', '\\"')}"`
const char = (value) => (value === "'" || value === '’' ? "'\\''" : /\s/u.test(value) ? "'\\u{a0}'" : `'${value}'`)
const list = (values) => `[${values.map(text).join(', ')}]`
/** What a day is called in a tag's language: the part of it `options` ask for, alone or, `dated`, within a date. */
const named = (tag, type, options) => (at) =>
  new Intl.DateTimeFormat(tag, { ...options, calendar: 'gregory', numberingSystem: 'latn', timeZone: 'UTC' }).formatToParts(at).filter((part) => part.type === type).map(({ value }) => value).join('')
const months = Array.from({ length: 12 }, (_, month) => Date.UTC(2008, month, 5))
const days = Array.from({ length: 7 }, (_, day) => Date.UTC(2008, 8, 21 + day))
const digits = /^\d+$/u

function region(tag) {
  setWorkbookLocale(tag)
  const { date, time, currency, currencyRounded, symbol } = sheetFormats()
  const { group, decimal } = numberMarks(tag)
  const monthsAlone = months.map(named(tag, 'month', { month: 'long' }))
  const monthsDated = months.map(named(tag, 'month', { day: 'numeric', month: 'long' }))
  const shortDated = months.map(named(tag, 'month', { day: 'numeric', month: 'short', year: 'numeric' }))
  const shortAlone = months.map(named(tag, 'month', { month: 'short' }))
  const short = shortMonths[tag] ?? (shortDated.some((name) => digits.test(name)) ? shortAlone : shortDated)
  if (short.some((name) => digits.test(name))) throw new Error(`The short names of the months in ${tag} are figures; write them in shortMonths, from CLDR's ca-gregorian.json.`)
  const long = new Intl.DateTimeFormat(tag, { dateStyle: 'full', calendar: 'gregory', numberingSystem: 'latn', timeZone: 'UTC' }).formatToParts(months[0])
    .map(({ type, value }) => ({ weekday: 'dddd', day: value.length > 1 ? 'dd' : 'd', month: digits.test(value) ? 'm' : 'mmmm', year: 'yyyy' })[type] ?? (/^[ ,./-]*$/u.test(value) ? value : `"${value.replaceAll('"', '')}"`)).join('')
  const order = date.replace(/"[^"]*"/gu, '').replace(/[^ymd]/gu, '').replace(/(.)\1*/gu, '$1')
  const half = [false, true].map((afternoon) => hourParts(tag, afternoon).find((part) => part.type === 'dayPeriod')?.value
    ?? named(tag, 'dayPeriod', { hour: 'numeric', hour12: true })(Date.UTC(2008, 0, 5, afternoon ? 15 : 3)) ?? (afternoon ? 'PM' : 'AM')).map((word) => word.replace(/[\u200e\u200f\u061c]/gu, '').replace(/\s/gu, ' ').trim())
  // An hour's marks between its numbers in words (17 h 30) are typed as a colon.
  const clock = /"/u.test(time) ? 'hh:mm:ss' : time
  const sign = /(\d)\D*(\d)/u.exec(clock) ?? /[hs](\W)m/u.exec(clock)
  const separator = sign?.[1] === '.' ? '.' : ':'
  const minutes = clock.replace(/[.:]ss/u, '')
  const twenty4 = minutes.replace(/ ?AM\/PM ?/u, '')
  const thousands = new Intl.NumberFormat(tag, { numberingSystem: 'latn' }).format(1234567).split(/\d+/u).filter(Boolean).length === 2 && /^12\D34\D567$/u.test(new Intl.NumberFormat(tag, { numberingSystem: 'latn' }).format(1234567)) ? 'Indian' : 'Thousands'
  const name = new Intl.DisplayNames([tag], { type: 'language', languageDisplay: 'standard' }).of(tag)
  return `    Region {
        tag: ${text(tag)},
        name: ${text(name)},
        lcid: 0x${lcids[tag].toString(16).padStart(4, '0').toUpperCase()},
        decimal: ${char(decimal)},
        group: ${char(group)},
        grouping: Grouping::${thousands},
        date_order: DateOrder::${{ mdy: 'Mdy', dmy: 'Dmy', ymd: 'Ymd' }[order]},
        date_sep: ${char(/[dmy]+([^dmy"\s])/u.exec(date)?.[1] ?? '/')},
        time_sep: '${separator}',
        short_date: ${text(date)},
        long_date: ${text(long)},
        short_time: ${text(minutes)},
        long_time: ${text(clock)},
        datetime: ${text(`${date} ${twenty4}`)},
        months: ${list(monthsAlone)},
        months_abbr: ${list(short)},
        months_genitive: ${monthsDated.some((one, at) => one !== monthsAlone[at] && !digits.test(one)) ? `Some(${list(monthsDated)})` : 'None'},
        weekdays: ${list(days.map(named(tag, 'weekday', { weekday: 'long' })))},
        weekdays_abbr: ${list(days.map(named(tag, 'weekday', { weekday: 'short' })))},
        am_pm: ${list(half)},
        currency: ${text(symbol)},
        currency_format: ${text(currency)},
        currency_format_int: ${text(currencyRounded)},
    },`
}

const file = join(engine, 'crates/core/src/region/more.rs')
mkdirSync(dirname(file), { recursive: true })
writeFileSync(file, `//! The regions beyond the parent module's: each locale a workbook may be given, by its Unicode CLDR
//! conventions (release ${process.versions.cldr}, Unicode License v3), its short date in the order a spreadsheet of that
//! locale reads one typed. Made by Leafen's catalog-apps/office-editor/craft-regions.mjs; not edited by hand.

use super::{DateOrder, Grouping, Region};

#[rustfmt::skip]
pub(super) static MORE: [Region; ${wanted.length}] = [
${wanted.map(region).join('\n')}
];
`)
console.log(`${wanted.length} regions written to ${file}: ${wanted.join(' ')}`)
