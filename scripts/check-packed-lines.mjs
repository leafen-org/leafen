// Code isn't packed onto fewer lines to keep a file under a size: a file
// grown too long is split by what its parts do, which packing only hides.
// This check refuses, in the hand-written Go, TypeScript and CSS (generated
// files and other projects' code kept here aside):
//
// - two imports on one line (Go import paths, TypeScript imports and
//   re-exports, CSS @import rules);
// - a line whose code runs past 200 characters.
//
// A line's code is what it holds from its first character to its last but
// for what its comments and strings say: a sentence, a URL, an icon's path
// data or a pattern packs nothing, so a long string or comment passes; the
// quotes count. SQL in a Go string is code — a string holding a table or a
// column as dbx writes them ({{table}}, [[column]]) or starting with a
// statement's keyword — so a query packed onto one line is found too.
//
// The 200: in the files far from any size limit (under 200 lines), where
// nothing pushes code together, fewer than 2 lines in 1,000 of each language
// hold more (Go 52 of 238,262 lines, TypeScript 66 of
// 228,787, CSS 51 of 41,822).
//
//   node scripts/check-packed-lines.mjs [file]...
//
// Without files it reads every tracked file (git ls-files; on a copy without
// git, such as the Docker build's, every file but node_modules and build
// output).

import { execFileSync } from 'node:child_process'
import { readdirSync, readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { runDirectly } from './run-directly.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const ts = createRequire(join(productRoot, 'web/package.json'))('typescript')

export const codeLimit = 200

const skippedFolders = new Set(['third_party', 'vendor', 'node_modules', 'dist', '.git'])
const sourceFormat = /\.(?:go|tsx?|css)$/u
// What a generator writes, and other projects' minified builds.
const generatedName = /\.generated\.|\.min\.css$/u
// Go's mark of a generated file, which other generators write too.
const generatedMark = /^\/\/ Code generated .* DO NOT EDIT\.$/mu

function trackedFiles() {
  try {
    const listed = execFileSync('git', ['ls-files', '-z'], { cwd: productRoot, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 64 << 20 })
    return listed.split('\0').filter(Boolean)
  } catch {
    const files = []
    const walk = (directory) => {
      for (const entry of readdirSync(directory, { withFileTypes: true })) {
        const path = join(directory, entry.name)
        if (entry.isDirectory()) {
          if (!skippedFolders.has(entry.name)) walk(path)
        } else if (entry.isFile()) {
          files.push(relative(productRoot, path).split(sep).join('/'))
        }
      }
    }
    walk(productRoot)
    return files
  }
}

/** Each line's first character's position. */
function lineStarts(text) {
  const starts = [0]
  for (let index = 0; index < text.length; index += 1) if (text[index] === '\n') starts.push(index + 1)
  return starts
}

/** The 1-based line of a position. */
function lineOf(starts, position) {
  let low = 0
  let high = starts.length - 1
  while (low < high) {
    const middle = (low + high + 1) >> 1
    if (starts[middle] <= position) low = middle
    else high = middle - 1
  }
  return low + 1
}

// A file is read into `words`, which marks the characters that are words
// (what a string or a comment says) rather than code, and the positions its
// imports start at.

const sqlInGo = /\{\{\w+\}\}|\[\[\w+\]\]|^\s*(?:SELECT|INSERT|UPDATE|DELETE|WITH|CREATE|ALTER|DROP|REPLACE)\s/u

/** Go: comments and strings, SQL aside; an import's path is its position. */
function readGo(text, words) {
  const imports = []
  let importing = 0 // 1 right after `import`, 2 inside `import (…)`
  let index = 0
  while (index < text.length) {
    const char = text[index]
    if (char === '/' && (text[index + 1] === '/' || text[index + 1] === '*')) {
      const end = text[index + 1] === '/' ? text.indexOf('\n', index) : text.indexOf('*/', index + 2) + 2
      const stop = end < 2 ? text.length : end
      words.fill(1, index, stop)
      index = stop
    } else if (char === '"' || char === '\'' || char === '`') {
      let end = index + 1
      while (end < text.length && text[end] !== char) {
        if (char !== '`' && text[end] === '\n') break
        end += char !== '`' && text[end] === '\\' ? 2 : 1
      }
      if (!sqlInGo.test(text.slice(index + 1, end))) words.fill(1, index + 1, end)
      if (importing && char === '"') imports.push(index)
      if (importing === 1) importing = 0
      index = end + 1
    } else if (/[A-Za-z_]/u.test(char)) {
      let end = index + 1
      while (end < text.length && /\w/u.test(text[end])) end += 1
      if (!importing && text.slice(index, end) === 'import') importing = 1
      index = end
    } else {
      if (importing === 1 && char === '(') importing = 2
      else if (importing === 2 && char === ')') importing = 0
      index += 1
    }
  }
  return imports
}

/** CSS: comments, strings and url()s; an @import rule is its position. */
function readCss(text, words) {
  const imports = []
  let index = 0
  while (index < text.length) {
    const char = text[index]
    if (char === '/' && text[index + 1] === '*') {
      const end = text.indexOf('*/', index + 2)
      const stop = end < 0 ? text.length : end + 2
      words.fill(1, index, stop)
      index = stop
    } else if (char === '"' || char === '\'') {
      let end = index + 1
      while (end < text.length && text[end] !== char && text[end] !== '\n') end += text[end] === '\\' ? 2 : 1
      words.fill(1, index + 1, end)
      index = end + 1
    } else if (/^url\(\s*[^"'\s)]/iu.test(text.slice(index, index + 6))) {
      const end = text.indexOf(')', index + 4)
      const stop = end < 0 ? text.length : end
      words.fill(1, index + 4, stop)
      index = stop
    } else {
      if (char === '@' && /^@import\b/iu.test(text.slice(index, index + 8))) imports.push(index)
      index += 1
    }
  }
  return imports
}

/** TypeScript: comments, strings' and templates' text, JSX text and patterns; an import or re-export is its position. */
function readTypeScript(path, text, words) {
  const kind = path.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  const source = ts.createSourceFile(path, text, ts.ScriptTarget.Latest, false, kind)
  const literal = new Uint8Array(text.length)
  const imports = []
  for (const statement of source.statements) {
    if (ts.isImportDeclaration(statement) || ts.isImportEqualsDeclaration(statement)
      || (ts.isExportDeclaration(statement) && statement.moduleSpecifier)) imports.push(ts.skipTrivia(text, statement.pos))
  }
  // A literal's text is words; its quotes, and a template's ${ and }, code.
  const visit = (node) => {
    const start = node.kind === ts.SyntaxKind.JsxText ? node.pos : ts.skipTrivia(text, node.pos)
    let inside = null
    switch (node.kind) {
      case ts.SyntaxKind.StringLiteral:
      case ts.SyntaxKind.NoSubstitutionTemplateLiteral:
      case ts.SyntaxKind.TemplateTail:
        inside = [start + 1, node.end - 1]
        break
      case ts.SyntaxKind.TemplateHead:
      case ts.SyntaxKind.TemplateMiddle:
        inside = [start + 1, node.end - 2]
        break
      case ts.SyntaxKind.RegularExpressionLiteral:
        inside = [start + 1, node.end]
        break
      case ts.SyntaxKind.JsxText:
        inside = [start, node.end]
        break
    }
    if (!inside) {
      ts.forEachChild(node, visit)
      return
    }
    literal.fill(1, start, node.end)
    words.fill(1, inside[0], inside[1])
  }
  visit(source)
  // The comments: what // or /* starts outside the literals.
  let index = 0
  while (index < text.length) {
    if (!literal[index] && text[index] === '/' && (text[index + 1] === '/' || text[index + 1] === '*')) {
      const end = text[index + 1] === '/' ? text.indexOf('\n', index) : text.indexOf('*/', index + 2) + 2
      const stop = end < 2 ? text.length : end
      words.fill(1, index, stop)
      index = stop
    } else {
      index += 1
    }
  }
  return imports
}

/** How long each line's code runs: from its first code character to its last, words left out. */
function codeLengths(text, words) {
  const lengths = []
  let length = 0
  let pending = 0
  for (let index = 0; index <= text.length; index += 1) {
    const char = text[index]
    if (index === text.length || char === '\n') {
      lengths.push(length)
      length = 0
      pending = 0
    } else if (words[index]) {
      continue
    } else if (char === ' ' || char === '\t' || char === '\r') {
      if (length) pending += 1
    } else {
      length += pending + 1
      pending = 0
    }
  }
  return lengths
}

/** What's packed in a file: each problem's line and what it is. */
export function checkFile(path, text) {
  const words = new Uint8Array(text.length)
  const imports = path.endsWith('.go') ? readGo(text, words)
    : path.endsWith('.css') ? readCss(text, words)
      : readTypeScript(path, text, words)
  const starts = lineStarts(text)
  const problems = []
  const importLines = new Set()
  for (const line of imports.map((position) => lineOf(starts, position))) {
    if (importLines.has(line)) problems.push({ line, what: 'two imports on one line' })
    importLines.add(line)
  }
  codeLengths(text, words).forEach((length, index) => {
    if (length > codeLimit) problems.push({ line: index + 1, what: `${length} characters of code on one line (at most ${codeLimit})` })
  })
  const seen = new Set()
  return problems
    .filter(({ line, what }) => !seen.has(`${line} ${what}`) && seen.add(`${line} ${what}`))
    .sort((left, right) => left.line - right.line)
}

/** The files the check reads, of the files given (paths from the product's folder). */
export function checkedFiles(files = trackedFiles()) {
  return files.filter((file) => sourceFormat.test(file)
    && !file.endsWith('.d.ts')
    && !generatedName.test(file)
    && !file.split('/').some((part) => skippedFolders.has(part)))
}

if (runDirectly(import.meta.url)) {
  const given = process.argv.slice(2)
  const found = []
  let read = 0
  for (const file of checkedFiles(given.length ? given : undefined)) {
    let text
    try {
      text = readFileSync(join(productRoot, file), 'utf8')
    } catch {
      continue
    }
    if (generatedMark.test(text.slice(0, 4000))) continue
    read += 1
    for (const problem of checkFile(file, text)) found.push(`${file}:${problem.line}: ${problem.what}`)
  }
  if (found.length) {
    console.error('Write these on lines of their own; a file grown too long is split by what its parts do:')
    console.error(found.join('\n'))
    process.exit(1)
  }
  console.log(`no packed lines in ${read} files`)
}
