#!/usr/bin/env node
// The other projects' builds Leafen keeps in its tree as published rather
// than through a package manager — each in a folder of its own,
// <name>-<version>, under a vendor/ folder, with its license — are listed
// once, in scripts/vendored-libraries.json: the folder, the library and its
// version, where it was taken from with that file's SHA-256, what of it is
// kept, the npm packages it holds (itself and what it bundles, which the
// known-vulnerability check looks up in npm's advisories,
// scripts/check-vulnerabilities.mjs), the crates.io crates its WebAssembly is
// built from as the files name them (Rust keeps each crate's source path,
// …/registry/src/<index>/<name>-<version>/, for its panic messages, so a
// crate that keeps none isn't named; the same check looks them up in OSV) and
// the folder's own SHA-256 (each file's path, size and SHA-256 on a line, in
// path order, as an app package's fingerprint is). The web build runs this
// check: it fails when a vendor folder isn't listed, a listed one is gone, its
// files aren't the ones listed or its WebAssembly names other crates than
// those listed. Each library is kept once; a screen that also needs one takes it
// from there when it is built (the office's Word, Excel and PowerPoint engine
// package takes the file preview's light view,
// leafen-drive/drive/engine_packages.go). The messenger's, the drive's and the
// office's folders are read with Leafen's own, and the check stops where one
// isn't here (scripts/app-repositories.mjs).
//
//   node scripts/check-vendored-libraries.mjs [--write]
//
// --write puts each listed folder's SHA-256 and the crates its WebAssembly
// names in the list, after a library was updated by hand (with its version,
// source and source SHA-256); a folder not listed yet is to be listed by hand
// first.
import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gunzipSync, zstdDecompressSync } from 'node:zlib'
import './app-repositories.mjs'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const listFile = join(product, 'scripts/vendored-libraries.json')
const list = JSON.parse(readFileSync(listFile, 'utf8'))
const write = process.argv.includes('--write')

// What no vendored library is in: other projects' sources kept whole, the
// packages npm installs, history and what builds leave.
const skipped = new Set(['node_modules', '.git', 'third_party', 'dist', 'data', 'data-dev', 'coverage', '.experiments', 'bench-run', 'target'])

function vendorFolders(directory, found = []) {
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    if (!entry.isDirectory() || skipped.has(entry.name) || entry.name.startsWith('.')) continue
    const path = join(directory, entry.name)
    if (entry.name === 'vendor') {
      for (const library of readdirSync(path, { withFileTypes: true })) {
        if (library.isDirectory()) found.push(relative(product, join(path, library.name)).split(sep).join('/'))
      }
    } else vendorFolders(path, found)
  }
  return found
}

function files(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name)
    return entry.isDirectory() ? files(path) : entry.name === '.DS_Store' ? [] : [path]
  })
}

export function folderSHA256(folder) {
  const root = join(product, folder)
  const lines = files(root).map((path) => {
    const data = readFileSync(path)
    return `${relative(root, path).split(sep).join('/')}\0${statSync(path).size}\0${createHash('sha256').update(data).digest('hex')}\n`
  }).sort()
  return createHash('sha256').update(lines.join('')).digest('hex')
}

// The crates.io crates a folder's WebAssembly names, by name and version.
export function cratesNamed(folder) {
  const named = new Map()
  for (const path of files(join(product, folder))) {
    if (!/\.wasm(\.gz|\.zst)?$/u.test(path)) continue
    // A module kept compressed (the Office Editor app's) is read unpacked.
    const unpack = path.endsWith('.gz') ? gunzipSync : path.endsWith('.zst') ? zstdDecompressSync : (bytes) => bytes
    const text = unpack(readFileSync(path)).toString('latin1')
    for (const [, name, version] of text.matchAll(/registry\/src\/(?:index\.crates\.io|github\.com)-[0-9a-f]+\/([A-Za-z0-9_-]+?)-(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)\//gu)) {
      named.set(`${name}@${version}`, { name, version })
    }
  }
  return [...named.values()].sort((a, b) => a.name.localeCompare(b.name) || a.version.localeCompare(b.version))
}

const problems = []
const listed = new Map(list.libraries.map((library) => [library.folder, library]))
for (const folder of vendorFolders(product)) {
  if (!listed.has(folder)) problems.push(`${folder} isn't listed: add it to scripts/vendored-libraries.json with its version, source and source SHA-256`)
}
for (const library of list.libraries) {
  if (!existsSync(join(product, library.folder))) {
    problems.push(`${library.folder} is listed but not here`)
    continue
  }
  if (!library.folder.endsWith(`/${library.name.replace(/^@[^/]+\//u, '')}-${library.version}`) && !library.folder.endsWith(`-${library.version}`)) {
    problems.push(`${library.folder}: the folder doesn't name version ${library.version}`)
  }
  const sha256 = folderSHA256(library.folder)
  if (write) library.sha256 = sha256
  else if (sha256 !== library.sha256) problems.push(`${library.folder}: its files aren't the ones listed (SHA-256 ${sha256}); after updating it by hand, run node scripts/check-vendored-libraries.mjs --write`)
  const named = cratesNamed(library.folder)
  const key = ({ name, version }) => `${name}@${version}`
  if (write) {
    delete library.crates
    if (named.length) library.crates = named
    const { sha256: own } = library
    delete library.sha256
    library.sha256 = own
    continue
  }
  const listedCrates = new Set((library.crates ?? []).map(key))
  const namedCrates = new Set(named.map(key))
  const differ = [...[...namedCrates].filter((crate) => !listedCrates.has(crate)).map((crate) => `${crate} not listed`),
    ...[...listedCrates].filter((crate) => !namedCrates.has(crate)).map((crate) => `${crate} not in its WebAssembly`)]
  if (differ.length) problems.push(`${library.folder}: its WebAssembly's crates aren't the ones listed (${differ.join(', ')}); run node scripts/check-vendored-libraries.mjs --write`)
}

if (write && !problems.length) {
  writeFileSync(listFile, `${JSON.stringify(list, null, 2)}\n`)
  console.log(`Vendored libraries written: ${list.libraries.length} folders.`)
} else if (problems.length) {
  console.error('The vendored libraries and their list differ:')
  for (const problem of problems) console.error(`  ${problem}`)
  process.exit(1)
} else {
  console.log(`Vendored libraries verified: ${list.libraries.length} folders.`)
}
