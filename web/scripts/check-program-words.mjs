#!/usr/bin/env node

// What a program reads is no word of the screens: a date's picture
// ("dd/MM/yyyy"), a list of addresses' domains, a file's type, a colour or a
// size, a formula. Kept among the words it is translated with them, and a
// translator who writes the year's letter as their language does
// ("dd/MM/aaaa") has the letters written into people's documents, in that
// language alone, where no one who made it looks. So no English line is such
// a value whole, and no code hands a translation to what takes one: those
// come from the code, or from the browser's data of the language
// (leafen-office/office-web/src/menus/dateFormat.ts). A service names its folder
// from Leafen's top (leafen-office/office-web).

import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { relativeSlashPath } from '../../scripts/source-paths.mjs'

const app = process.argv[2] ?? 'web'
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..', app)
const english = join(root, 'src', 'locales', 'en')

const VALUES = [
  ['a date or time picture', /^(?=.*(?:yy|YY|dd|DD|MM|HH|hh))(?:[yYMdDhHms]{1,4}[\s.,/:-]*){2,}$/u],
  ['a list of domains', /^[\w-]+\.[a-z]{2,}(?:\s*,\s*[\w-]+\.[a-z]{2,})+$/u],
  ['a file type', /^(?:application|audio|font|image|text|video)\/[\w.+-]+$/u],
  ['a colour or a size', /^(?:#[\da-f]{3,8}|var\(--.*|\d+(?:\.\d+)?(?:px|r?em))$/iu],
  ['a formula', /^=[A-Z][A-Z.]*\(/u],
]
const HANDED = [
  /\b(?:format|numberFormat|dateFormat|timeFormat|picture|pattern|formula|mimeType)\s*:\s*t\(/u,
  /\bRegExp\(\s*t\(/u,
  /\bt\([^()]*\)\.split\("\s*[,;|]\s*"\)/u,
]

const found = []
const read = (file, words, before = '') => {
  for (const [key, value] of Object.entries(words)) {
    if (value && typeof value === 'object') read(file, value, `${before}${key}.`)
    else if (typeof value === 'string') {
      const [what] = VALUES.find(([, shape]) => shape.test(value)) ?? []
      if (what) found.push(`${file} ${before}${key}: "${value}" is ${what}`)
    }
  }
}
for (const name of readdirSync(english)) if (name.endsWith('.json')) read(name, JSON.parse(readFileSync(join(english, name), 'utf8')))

const walk = (directory) => {
  for (const name of readdirSync(directory)) {
    const path = join(directory, name)
    if (statSync(path).isDirectory()) {
      if (name !== 'locales' && name !== 'node_modules') walk(path)
    } else if (/\.tsx?$/u.test(name)) {
      readFileSync(path, 'utf8').split('\n').forEach((line, at) => {
        if (HANDED.some((shape) => shape.test(line))) found.push(`${relativeSlashPath(root, path)}:${at + 1} ${line.trim()}`)
      })
    }
  }
}
walk(join(root, 'src'))

if (found.length) {
  console.error(`What a program reads is kept among the screens' words (${found.length}); keep it in the code:\n${found.join('\n')}`)
  process.exit(1)
}
