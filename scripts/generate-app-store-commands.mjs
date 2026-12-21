#!/usr/bin/env node
// Writes the commands an app's store takes (internal/appkv/commands.json, the
// one list of them, which the store itself goes by) where people and agents
// who make apps read them: the two guides and the SDK's types. With --check it
// fails when one of them says another list.
//
//	node scripts/generate-app-store-commands.mjs [--check]
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const check = process.argv.includes('--check')
const names = JSON.parse(readFileSync(resolve(product, 'internal/appkv/commands.json'), 'utf8')).map((command) => command.name)
if (!names.length || new Set(names).size !== names.length) throw new Error('internal/appkv/commands.json lists no commands, or one twice')

// Words in lines of so many characters at most, each after the first led by lead.
function wrapped(first, words, { lead = first, width = 80 } = {}) {
  const lines = [first]
  for (const word of words) {
    const last = lines.length - 1
    if (`${lines[last]} ${word}`.length <= width) lines[last] += ` ${word}`
    else lines.push(`${lead} ${word}`)
  }
  return lines.join('\n')
}
const listed = (quote) => names.map((name, index) => `${quote}${name}${quote}${index < names.length - 1 ? ',' : '.'}`)
const sentence = (indent) => {
  const [first, ...rest] = wrapped('Its commands are', listed('`'), { lead: '', width: 80 - indent.length }).split('\n')
  return [first, ...rest.map((line) => indent + line.trim())].join('\n')
}

// The Go helper is compiled into the built-in apps' workers, whose bytes hold
// its line numbers: in lines of 100 its comment stays as long as it was when
// they were built. One that grows a line has them built again (build-builtin-apps.mjs).
const places = [
  ['docs/platform-apps.md', /Its commands are `[^.]*\./u, () => sentence('')],
  ['docs/apps.md', /Its commands are `[^.]*\./u, () => sentence('  ')],
  ['sdk/app/go/leafen/leafen.go', /\/\/ Its commands are [^.]*\./u, () => wrapped('// Its commands are', listed(''), { lead: '//', width: 100 })],
  ['sdk/app/src/types.ts', /export type KVCommand =\n[^;]*;/u, () => `export type KVCommand =\n${wrapped(' ', names.map((name) => `| "${name}"`))};`],
]
let stale = false
for (const [path, place, text] of places) {
  const file = resolve(product, path), held = readFileSync(file, 'utf8')
  if (held.match(new RegExp(place.source, 'gu'))?.length !== 1) throw new Error(`${path} has no one place for the store's commands`)
  const next = held.replace(place, text)
  if (next === held) continue
  if (check) { console.error(`${path} lists other commands than the store takes; run node scripts/generate-app-store-commands.mjs`); stale = true } else writeFileSync(file, next)
}
if (stale) process.exit(1)
