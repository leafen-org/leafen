#!/usr/bin/env node

// A line of words that begins or ends with a space is a piece of a sentence:
// the code sets it beside a name, a link or a button and joins the rest, in
// the order one language has them ("Owned by " + name), and a language with
// another order can only leave a piece empty. A sentence is one line, with a
// {value} where something is drawn (shared-web/src/sentencePlaces.tsx), so no
// Korean or English line has a space at its ends but the ones named here.
//
// Nor does code or a style make a line's letters small or capital: a German
// noun is capital inside a sentence too, and a Turkish i has its own capital.
// The catalog has the words as each place shows them (a small label drawn in
// capitals, text-transform: uppercase, is a look and stays).
//
//   node web/scripts/check-word-pieces.mjs <web app>

import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const app = process.argv[2] ?? 'web'
const source = join(resolve(dirname(fileURLToPath(import.meta.url)), '..', '..', app), 'src')
const locales = join(source, 'locales')

// Not pieces: words a person goes on typing after, and a line of a text for an agent, set in by its spaces.
const WHOLE = new Set([
  'messenger:inviteOpening',
  'serverConsole:remoteChoice.prompt.ownDomain.valuePortHeld',
  'serverConsole:remoteChoice.prompt.ownDomain.valuePortHeld_away',
  // A page plugin's line whose link to its source stands after it.
  'appScreens:vault.webVaultNotice',
])

function* lines(words, key = '') {
  if (typeof words === 'string') yield [key, words]
  else if (words && typeof words === 'object') for (const [name, inner] of Object.entries(words)) yield* lines(inner, key ? `${key}.${name}` : name)
}

const found = []
for (const language of ['en', 'ko']) {
  const folder = join(locales, language)
  for (const file of readdirSync(folder)) {
    if (!file.endsWith('.json') || file === '_meta.json') continue
    const bundle = file.slice(0, -'.json'.length)
    for (const [key, words] of lines(JSON.parse(readFileSync(join(folder, file), 'utf8')))) {
      if (words !== words.trim() && !WHOLE.has(`${bundle}:${key}`)) found.push(`${language} ${bundle}:${key} ${JSON.stringify(words)}`)
    }
  }
}

const cased = []
for (const entry of readdirSync(source, { recursive: true })) {
  const file = String(entry)
  if (/^locales[\\/]/u.test(file) || !/\.(?:tsx?|css)$/u.test(file)) continue
  readFileSync(join(source, file), 'utf8').split('\n').forEach((line, at) => {
    if (file.endsWith('.css') ? /text-transform:\s*(?:lowercase|capitalize)/u.test(line)
      : /\bt\((?:[^()]|\([^()]*\))*\)\)?\.(?:to(?:Locale)?(?:Lower|Upper)Case\(|replace\(\/\^\.)|labels\.[\w.[\]]+\.to(?:Locale)?(?:Lower|Upper)Case\(/u.test(line)
        && !/includes\(|indexOf\(|\bkeys\b/u.test(line)) cased.push(`${app}/src/${file}:${at + 1} ${line.trim().slice(0, 140)}`)
  })
}
if (cased.length) {
  console.error(`A translated word's letters made small or capital here (${cased.length}); give the place its own line in the catalog:\n${cased.join('\n')}`)
  process.exit(1)
}

if (found.length) {
  console.error(`Pieces of a sentence, with a space at an end (${found.length}); make the sentence one line with a {value} where something is drawn (shared-web/src/sentencePlaces.tsx):\n${found.join('\n')}`)
  process.exit(1)
}
