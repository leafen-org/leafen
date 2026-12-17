#!/usr/bin/env node
// A version of one of Leafen's own apps is one package. A server that
// installed the app moves to a newer version only — the executable's own,
// for a built-in app, or the catalog's — and serves each version's files at an
// address of that version, kept a year: files changed under the same version
// never reach a server that installed it. So each app's package files, as its
// package takes them, are fingerprinted, and the check fails when they changed
// while the version stayed, against the fingerprint kept for that version in
// scripts/app-package-versions.json. A changed app gets a new version, which
// --write keeps there with its fingerprint; an app's version that has no
// fingerprint kept there fails the check until it has.
//
// The packages: each built-in app's folder in internal/app/builtinapps, with
// the app SDK's screen module the executable adds to its ui/
// (internal/app/app_platform_builtin_sdk.go); the office's Hangul engine's
// folder in builtin-apps, which holds its package itself; each catalog app's
// folder in catalog-apps, the office's Word, Excel and PowerPoint engine's
// (office-editor) with the file preview's light view it takes from
// internal/app/documentpreview (its build-package.mjs,
// internal/drive/engine_packages.go). A package holds its manifest
// and its ui/, workers/, data/, templates/ and site/ folders, no hidden file,
// and no signature, which a release adds.
//
//	node scripts/check-app-package-versions.mjs [--write]
import { createHash } from 'node:crypto'
import { existsSync, readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const recordFile = join(product, 'scripts/app-package-versions.json')
const tops = new Set(['leafen-app.json', 'ui', 'workers', 'data', 'templates', 'site'])
const sdkModule = join(product, 'sdk/app/dist/index.js')
const preview = join(product, 'internal/app/documentpreview')
const write = process.argv.includes('--write')

// files lists a folder's package files: their paths in the package and where they are.
function files(folder) {
  const found = new Map()
  const walk = (at, inside) => {
    for (const entry of readdirSync(at, { withFileTypes: true })) {
      if (entry.name.startsWith('.')) continue
      const path = inside ? `${inside}/${entry.name}` : entry.name
      if (!inside && !tops.has(entry.name)) continue
      if (entry.isDirectory()) walk(join(at, entry.name), path)
      else if (entry.isFile()) found.set(path, join(at, entry.name))
    }
  }
  walk(folder, '')
  return found
}

// The light view's files the Office Editor takes, at its ui/: those named light* and the engines in vendor/.
function lightView(found) {
  for (const entry of readdirSync(preview, { withFileTypes: true })) {
    if (entry.isFile() && entry.name.startsWith('light')) found.set(`ui/${entry.name}`, join(preview, entry.name))
  }
  const vendor = join(preview, 'vendor')
  const walk = (at) => {
    for (const entry of readdirSync(at, { withFileTypes: true })) {
      if (entry.name.startsWith('.')) continue
      if (entry.isDirectory()) walk(join(at, entry.name))
      else found.set(`ui/vendor/${relative(vendor, join(at, entry.name)).split('\\').join('/')}`, join(at, entry.name))
    }
  }
  walk(vendor)
}

// Each app's source folder (as the record names it), its version and its package files.
function packages() {
  const found = []
  const builtins = join(product, 'internal/app/builtinapps')
  for (const entry of readdirSync(builtins, { withFileTypes: true })) {
    const folder = join(builtins, entry.name)
    if (!entry.isDirectory() || !existsSync(join(folder, 'leafen-app.json'))) continue
    const held = files(folder)
    if (existsSync(join(folder, 'ui')) && statSync(join(folder, 'ui')).isDirectory() && !held.has('ui/leafen-app-sdk.js')) {
      held.set('ui/leafen-app-sdk.js', sdkModule)
    }
    found.push({ folder, held })
  }
  const sources = join(product, 'builtin-apps')
  for (const entry of readdirSync(sources, { withFileTypes: true })) {
    const folder = join(sources, entry.name)
    if (entry.isDirectory() && existsSync(join(folder, 'leafen-app.json'))) found.push({ folder, held: files(folder) })
  }
  const catalog = join(product, 'catalog-apps')
  for (const entry of readdirSync(catalog, { withFileTypes: true })) {
    const folder = join(catalog, entry.name)
    if (!entry.isDirectory() || !existsSync(join(folder, 'leafen-app.json'))) continue
    const held = files(folder)
    if (entry.name === 'office-editor') lightView(held)
    found.push({ folder, held })
  }
  return found.map(({ folder, held }) => {
    const lines = [...held.keys()].sort().map((path) => `${path}\0${createHash('sha256').update(readFileSync(held.get(path))).digest('hex')}\n`)
    return {
      name: relative(product, folder).split('\\').join('/'),
      version: JSON.parse(readFileSync(join(folder, 'leafen-app.json'), 'utf8')).version,
      fingerprint: createHash('sha256').update(lines.join('')).digest('hex'),
    }
  })
}

// Whether version a comes after b, each as numbers between dots.
function later(a, b) {
  const [x, y] = [a, b].map((version) => String(version).split(/[.+-]/u).map((part) => Number(part) || 0))
  for (let at = 0; at < Math.max(x.length, y.length); at += 1) {
    if ((x[at] ?? 0) !== (y[at] ?? 0)) return (x[at] ?? 0) > (y[at] ?? 0)
  }
  return false
}

const record = existsSync(recordFile) ? JSON.parse(readFileSync(recordFile, 'utf8')) : {}
const problems = []
let changed = false
for (const { name, version, fingerprint } of packages()) {
  const kept = record[name] ?? {}
  if (kept[version] === fingerprint) continue
  if (kept[version]) {
    problems.push(`${name}: its package files changed but its version is still ${version}; raise "version" in its leafen-app.json and run node scripts/check-app-package-versions.mjs --write`)
    continue
  }
  const newest = Object.keys(kept).reduce((top, seen) => (later(seen, top) ? seen : top), '')
  if (newest && !later(version, newest)) {
    problems.push(`${name}: version ${version} isn't after ${newest}, the newest kept; raise "version" in its leafen-app.json past it`)
    continue
  }
  if (!write) {
    problems.push(`${name}: version ${version} has no fingerprint kept; run node scripts/check-app-package-versions.mjs --write`)
    continue
  }
  record[name] = { ...kept, [version]: fingerprint }
  changed = true
}
if (changed) {
  const sorted = Object.fromEntries(Object.keys(record).sort().map((name) => [name, record[name]]))
  writeFileSync(recordFile, `${JSON.stringify(sorted, null, 2)}\n`)
  console.log(`kept the new versions' fingerprints in ${relative(product, recordFile)}`)
}
if (problems.length) {
  for (const problem of problems) console.error(problem)
  process.exit(1)
}
