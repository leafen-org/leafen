#!/usr/bin/env node

// Two translated sentences set one after another meet with the gap the first
// one's end calls for — a space in most languages, none after a full-width
// stop as Japanese and Chinese write them — which joinSentences gives
// (shared-web/src/sentenceGap.ts). A plain space between two translations, in a
// template (`${t("a")} ${t("b")}`) or in markup ({t("a")} {t("b")}), leaves
// "。 " in those languages. A service's own check names its folder from
// Leafen's top (leafen-drive/drive-web): there the parts of a line joined by a plain space,
// `[t("a"), t("b")].join(" ")`, are found too.
//
// A sentence with a name, a link or a button drawn in it is drawn by
// sentencePlaces (shared-web/src/sentencePlaces.tsx), which marks each place as
// itself. Cut at one mark (`t("a", { b: "\\u0000" }).split("\\u0000")`), its
// places come in the order the code has them, and a language with another order
// gets their names the wrong way round.

import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { relativeSlashPath } from '../../scripts/source-paths.mjs'

const app = process.argv[2] ?? 'web'
const webRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..', app)
const sourceRoot = join(webRoot, 'src')

// A translation's call, then a plain space, then another's.
const JOINED = [/\$\{\s*t\([^`]*?\)\s*\} \$\{\s*t\(/u, /\{\s*t\([^{}]*?\)\s*\} \{\s*t\(/u,
  ...(app === 'web' ? [] : [/\bt\(.*\]\s*(?:\.filter\(Boolean\))?\.join\(" "\)/u])]

function sourceFiles(directory) {
  const files = []
  for (const name of readdirSync(directory)) {
    const path = join(directory, name)
    if (statSync(path).isDirectory()) {
      if (name !== 'locales' && name !== 'node_modules') files.push(...sourceFiles(path))
    } else if (/\.(ts|tsx)$/u.test(name) && !/\.(test|spec)\.tsx?$/u.test(name) && !name.endsWith('.d.ts')) {
      files.push(path)
    }
  }
  return files
}

// A sentence cut at a mark set in its places, in what is drawn (.tsx).
const CUT = /\bt\(.*\)\.split\((?:"\\u000\d"|"\{\w+\}")\)/u

const found = []
const cut = []
for (const path of sourceFiles(sourceRoot)) {
  const file = relativeSlashPath(webRoot, path)
  readFileSync(path, 'utf8').split('\n').forEach((line, index) => {
    if (JOINED.some((pattern) => pattern.test(line))) found.push(`${file}:${index + 1} ${line.trim()}`)
    if (path.endsWith('.tsx') && CUT.test(line)) cut.push(`${file}:${index + 1} ${line.trim()}`)
  })
}

if (found.length) {
  console.error(`Two translations joined by a plain space (${found.length}); join them with joinSentences (shared-web/src/sentenceGap.ts):\n${found.join('\n')}`)
  process.exit(1)
}

if (cut.length) {
  console.error(`A sentence cut at a mark in its places (${cut.length}); draw it with sentencePlaces (shared-web/src/sentencePlaces.tsx):\n${cut.join('\n')}`)
  process.exit(1)
}
