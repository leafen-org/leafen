#!/usr/bin/env node

// A PDF's Korean, Japanese or Chinese font may name its letters by their
// numbers in one of Adobe's character collections alone (Adobe-Korea1,
// Adobe-Japan1, Adobe-GB1 and Adobe-CNS1), as a Mac saves a Korean one. Adobe
// publishes each collection's letters (Adobe-Korea1-UCS2 and the like), and
// pdf.js, which draws PDFs here, carries them packed for its own reading. The
// server's reader of a PDF's words (internal/filetext) and the import's
// (web/src/lib/pdfLetters.ts) read them from the tables written here out of
// that copy: a text for each collection, a letter a line, the first line's
// number 0. A number with no letter of Unicode's own — none given, a control
// character, one of the private use area, or the filler pdf.js's copy has for
// U+FFFD, a syllable twice — is an empty line.
//
// Copyright 1990-2009 Adobe Systems Incorporated, under the 3-clause BSD
// license, whose text comes with pdf.js's copy and is written beside the
// tables and into the third-party notices.
//
// Usage: node scripts/generate-pdf-letters.mjs [--check]

import { mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const vendor = join(root, 'internal/app/builtinapps/document-viewer/ui/vendor')
const pdfjs = readdirSync(vendor).filter((name) => name.startsWith('pdfjs-dist-'))
if (pdfjs.length !== 1) throw new Error(`one pdf.js is expected in ${vendor}: ${pdfjs.join(', ')}`)
const packed = join(vendor, pdfjs[0], 'cmaps')
const written = join(root, 'internal/filetext/pdfletters')

/** Reads pdf.js's packed form of a table: a byte for each group's kind, then its numbers, each told from the one before. */
class Packed {
  constructor(bytes) { this.bytes = bytes; this.at = 0 }

  number() {
    let value = 0
    for (;;) {
      const byte = this.bytes[this.at++]
      value = value * 128 + (byte & 0x7f)
      if (!(byte & 0x80)) return value
    }
  }

  /** A number written across a character's bytes, seven bits a byte, the last seven last. */
  wide(size) {
    let value = 0n
    for (;;) {
      const byte = this.bytes[this.at++]
      value = value << 7n | BigInt(byte & 0x7f)
      if (!(byte & 0x80)) return BigInt.asUintN(size * 8, value)
    }
  }

  signed(size) {
    const value = this.wide(size + 1)
    return value & 1n ? -(value >> 1n) - 1n : value >> 1n
  }

  whole(size) {
    let value = 0n
    for (let index = 0; index < size; index += 1) value = value << 8n | BigInt(this.bytes[this.at++])
    return value
  }
}

/** The letters a number's bytes give, UTF-16's as the tables have them. */
function letters(value, size) {
  let text = ''
  for (let shift = (size - 2) * 8; shift >= 0; shift -= 16) text += String.fromCharCode(Number(value >> BigInt(shift) & 0xffffn))
  return text
}

function tableOf(collection) {
  const source = new Packed(readFileSync(join(packed, `Adobe-${collection}-UCS2.bcmap`)))
  const table = []
  source.at = 1
  while (source.at < source.bytes.length) {
    const head = source.bytes[source.at++]
    const kind = head >> 5, following = Boolean(head & 0x10), size = (head & 15) + 1
    if (kind === 7) {
      if ((head & 0x1f) !== 0) throw new Error(`Adobe-${collection}-UCS2 builds on another table`)
      const length = source.number()
      source.at += length
      continue
    }
    const count = source.number()
    if (kind === 0) {
      for (let index = 0; index < count; index += 1) {
        if (index === 0) source.whole(size)
        else source.wide(size)
        source.wide(size)
      }
    } else if (kind === 4) {
      let number = 0n, value = 0n
      for (let index = 0; index < count; index += 1) {
        if (index === 0) [number, value] = [source.whole(2), source.whole(size)]
        else {
          number += 1n + (following ? 0n : source.wide(2))
          value = BigInt.asUintN(size * 8, value + 1n + source.signed(size))
        }
        table[Number(number)] = letters(value, size)
      }
    } else if (kind === 5) {
      let last = 0n
      for (let index = 0; index < count; index += 1) {
        const first = index === 0 ? source.whole(2) : last + 1n + (following ? 0n : source.wide(2))
        last = first + source.wide(2)
        const value = source.whole(size)
        for (let number = first; number <= last; number += 1n) table[Number(number)] = letters(value + number - first, size)
      }
    } else throw new Error(`Adobe-${collection}-UCS2 has a group of a kind not known here: ${kind}`)
  }
  return Array.from(table, (text) => (text && text.isWellFormed() && text !== '\ucdcd\ucdcd' && !/[\p{Cc}\p{Co}\ufffd]/u.test(text) ? text : ''))
}

const files = new Map(['Korea1', 'Japan1', 'GB1', 'CNS1'].map((collection) => [`Adobe-${collection}.txt`, tableOf(collection).join('\n')]))
files.set('LICENSE', readFileSync(join(packed, 'LICENSE'), 'utf8'))

if (process.argv.includes('--check')) {
  const stale = [...files].filter(([name, text]) => {
    try { return readFileSync(join(written, name), 'utf8') !== text } catch { return true }
  }).map(([name]) => name)
  if (stale.length > 0) {
    console.error(`${stale.join(', ')} in internal/filetext/pdfletters isn't pdf.js's copy: run node scripts/generate-pdf-letters.mjs`)
    process.exit(1)
  }
} else {
  mkdirSync(written, { recursive: true })
  for (const [name, text] of files) writeFileSync(join(written, name), text)
}
