#!/usr/bin/env node
// Looks for known vulnerabilities in what Leafen is built from, as the public
// CI does (.github/workflows/ci.yml, job "Known vulnerabilities"):
//
// - Go: govulncheck (golang.org/x/vuln) over the server (./... and the
//   messenger, the drive and the office, Go modules of their own), the desktop
//   app as Windows builds it (./desktop, GOOS=windows without cgo, as its go
//   vet) and Ygo, a module of its own (third_party/ygo). It reads the Go
//   vulnerability database; a vulnerability fails the check when the code
//   calls what it names, and one only in a module or package Leafen requires
//   is listed beside.
// - npm: npm audit over the lockfiles, the web build's, the messenger's
//   screens', the drive's screens', the office
//   editors', the app platform's frame's (platform-web), the
//   browser walk's (e2e) and the Yjs packages Ygo's tests load, and over the
//   npm packages the vendored libraries hold (scripts/vendored-libraries.json),
//   as a lockfile made for it in a temporary folder. It reads npm's
//   advisories; one at high or critical fails the check, lower ones are listed.
// - Rust: the crates.io crates of every Cargo.lock in the four repositories, and those
//   the vendored libraries' WebAssembly is built from (their crates in
//   scripts/vendored-libraries.json), looked up in OSV, which carries
//   RustSec's advisories and GitHub's. A vulnerability fails the check, as
//   cargo audit fails; an informational advisory — a crate unmaintained or
//   unsound, a notice — is listed.
// - GitHub: the security advisories a vendored library's own repository
//   publishes (its advisories in scripts/vendored-libraries.json: the
//   repository and the package names it holds), which reach neither npm's
//   advisories nor OSV — rhwp's and the Office Editor's engines file theirs
//   there. One that names a package the library holds and whose affected
//   versions take in the library's version fails the check, whatever its
//   severity, as a vulnerability in a crate does; one that names another
//   package of the repository (its browser extension, say) is listed.
//
// An advisory that doesn't reach Leafen, or has no fixed version yet, is
// kept in scripts/vulnerability-exceptions.json by its id (GO-…, GHSA-…,
// RUSTSEC-…; an alias names it too) with the reason; it is listed as such and
// doesn't fail the check. One no longer found is named, to take out.
//
//   node scripts/check-vulnerabilities.mjs [--govulncheck <program>] [--only go|npm|crates|github] [--osv <address>] [--github <address>]
//
// --govulncheck names the program (default: govulncheck on PATH, else in
// `go env GOPATH`/bin); the go on PATH must be the release go.mod names.
// --osv is OSV's API (default https://api.osv.dev), --github GitHub's
// (default https://api.github.com), which it asks with the token in
// GITHUB_TOKEN or GH_TOKEN when there is one (more answers an hour; the
// token goes to GitHub's own address only).
import { execFileSync, spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appRepositories, serviceScreens } from './app-repositories.mjs'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const args = process.argv.slice(2)
const option = (name) => {
  const at = args.indexOf(name)
  return at >= 0 ? args[at + 1] : undefined
}
const only = option('--only')
// The messenger, the drive and the office, repositories of their own in their
// folders here: what they are built from is looked at as the rest is.
const apps = appRepositories.map(({ folder }) => folder)
const exceptions = new Map(JSON.parse(readFileSync(join(product, 'scripts/vulnerability-exceptions.json'), 'utf8')).exceptions
  .map((exception) => [exception.id, exception.reason]))
const seen = new Set()
let failed = false

// A finding: the advisory's id, what it is in, and whether it fails the check;
// an exception may name it by an alias.
function report(id, line, fails, aliases = []) {
  for (const each of [id, ...aliases]) seen.add(each)
  const reason = [id, ...aliases].map((each) => exceptions.get(each)).find(Boolean)
  if (fails && !reason) failed = true
  console.log(`${fails && !reason ? 'FAIL' : '    '}  ${id}  ${line}${reason ? `\n        kept as an exception: ${reason}` : ''}`)
}

function govulncheckProgram() {
  const named = option('--govulncheck')
  if (named) return named
  const onPath = spawnSync('govulncheck', ['-version'], { stdio: 'ignore' })
  if (onPath.status === 0) return 'govulncheck'
  return join(execFileSync('go', ['env', 'GOPATH'], { encoding: 'utf8' }).trim(), 'bin', 'govulncheck')
}

// govulncheck -format json writes one JSON object after another.
function jsonObjects(text) {
  const objects = []
  let depth = 0, start = -1, inString = false, escaped = false
  for (let at = 0; at < text.length; at++) {
    const char = text[at]
    if (inString) {
      if (escaped) escaped = false
      else if (char === '\\') escaped = true
      else if (char === '"') inString = false
    } else if (char === '"') inString = true
    else if (char === '{' && depth++ === 0) start = at
    else if (char === '}' && --depth === 0) objects.push(JSON.parse(text.slice(start, at + 1)))
  }
  return objects
}

function checkGo() {
  const program = govulncheckProgram()
  const targets = [
    { name: 'the server', cwd: product, patterns: ['./...', ...apps.map((app) => `leafen.org/leafen/${app}/...`)], env: {} },
    { name: 'the desktop app (as Windows builds it)', cwd: product, patterns: ['./desktop'], env: { GOOS: 'windows', CGO_ENABLED: '0' } },
    { name: 'Ygo', cwd: join(product, 'third_party/ygo'), patterns: ['./...'], env: { GOWORK: 'off' } },
  ]
  for (const target of targets) {
    console.log(`govulncheck: ${target.name}`)
    const run = spawnSync(program, ['-format', 'json', ...target.patterns], {
      cwd: target.cwd, env: { ...process.env, ...target.env }, encoding: 'utf8', maxBuffer: 256 << 20,
    })
    if (run.status !== 0) {
      console.log(`FAIL  govulncheck didn't run (exit ${run.status ?? run.error?.message}):\n${run.stderr.trim()}`)
      failed = true
      continue
    }
    const summaries = new Map()
    const findings = new Map()
    for (const message of jsonObjects(run.stdout)) {
      if (message.osv) summaries.set(message.osv.id, message.osv.summary ?? '')
      if (!message.finding) continue
      const { osv, fixed_version: fixed, trace = [] } = message.finding
      const at = trace[0] ?? {}
      const level = at.function ? 2 : at.package ? 1 : 0
      const known = findings.get(osv)
      if (!known || level > known.level) findings.set(osv, { level, at, fixed, trace })
    }
    for (const [id, { level, at, fixed, trace }] of findings) {
      const where = level === 2 ? `called: ${trace.map((frame) => frame.function && `${frame.package}.${frame.receiver ? `${frame.receiver.replace(/^\*/u, '')}.` : ''}${frame.function}`).filter(Boolean).reverse().join(' → ')}`
        : level === 1 ? 'in a package the code imports, not called' : 'in a module the code requires, not called'
      report(id, `${at.module}@${at.version} (${fixed ? `fixed in ${fixed}` : 'no fixed version'}): ${summaries.get(id) ?? ''}\n        ${where}`, level === 2)
    }
    if (!findings.size) console.log('      none')
  }
}

// A lockfile of the npm packages the vendored libraries hold, for npm audit:
// one folder per package version, as npm audit reads one version a name.
function vendoredLockfiles() {
  const versions = new Map()
  for (const library of JSON.parse(readFileSync(join(product, 'scripts/vendored-libraries.json'), 'utf8')).libraries) {
    for (const { name, version } of library.npm) versions.set(`${name}@${version}`, { name, version })
  }
  const rounds = []
  for (const held of versions.values()) {
    const round = rounds.find((each) => !each.has(held.name)) ?? (rounds.push(new Map()), rounds.at(-1))
    round.set(held.name, held.version)
  }
  return rounds.map((round, at) => {
    const folder = mkdtempSync(join(tmpdir(), 'leafen-vendored-audit-'))
    const dependencies = Object.fromEntries(round)
    const packages = { '': { name: 'leafen-vendored-libraries', version: '0.0.0', dependencies } }
    for (const [name, version] of round) packages[`node_modules/${name}`] = { version }
    writeFileSync(join(folder, 'package.json'), JSON.stringify({ name: 'leafen-vendored-libraries', version: '0.0.0', private: true, dependencies }))
    writeFileSync(join(folder, 'package-lock.json'), JSON.stringify({ name: 'leafen-vendored-libraries', version: '0.0.0', lockfileVersion: 3, requires: true, packages }))
    return { label: `the vendored libraries' npm packages${rounds.length > 1 ? ` (${at + 1} of ${rounds.length})` : ''} (scripts/vendored-libraries.json)`, folder, made: true }
  })
}

function checkNpm() {
  const lockfiles = [
    ...['web', ...serviceScreens, 'e2e', 'third_party/ygo/testutil'].map((folder) => ({ label: `${folder}/package-lock.json`, folder: join(product, folder) })),
    ...vendoredLockfiles(),
  ]
  for (const { label, folder, made } of lockfiles) {
    console.log(`npm audit: ${label}`)
    const run = spawnSync('npm', ['audit', '--package-lock-only', '--json'], { cwd: folder, encoding: 'utf8', maxBuffer: 64 << 20 })
    if (made) rmSync(folder, { recursive: true, force: true })
    let audit
    try {
      audit = JSON.parse(run.stdout)
    } catch {
      audit = { error: { summary: run.stderr.trim() || `exit ${run.status}` } }
    }
    if (audit.error) {
      console.log(`FAIL  npm audit didn't run: ${audit.error.summary ?? JSON.stringify(audit.error)}`)
      failed = true
      continue
    }
    const advisories = new Map()
    for (const [name, vulnerability] of Object.entries(audit.vulnerabilities ?? {})) {
      for (const via of vulnerability.via ?? []) {
        if (typeof via !== 'object') continue
        const id = via.url?.match(/GHSA-[\w-]+/u)?.[0] ?? String(via.source)
        advisories.set(`${id} ${name}`, { id, name, via, nodes: vulnerability.nodes ?? [] })
      }
    }
    for (const { id, name, via, nodes } of advisories.values()) {
      report(id, `${name} ${via.range} (${via.severity}): ${via.title}${nodes.length ? ` — ${nodes.join(', ')}` : ''}`, ['high', 'critical'].includes(via.severity))
    }
    if (!advisories.size) console.log('      none')
  }
}

// The crates.io crates the tree holds: each tracked Cargo.lock's, and those a
// vendored library's WebAssembly is built from — each with where it is.
function heldCrates() {
  const held = new Map()
  const add = (name, version, where) => {
    const key = `${name}@${version}`
    if (!held.has(key)) held.set(key, { name, version, where: [] })
    held.get(key).where.push(where)
  }
  const locks = ['', ...apps].flatMap((folder) => {
    try {
      return execFileSync('git', ['-C', join(product, folder), 'ls-files', '-z', '--', 'Cargo.lock', '**/Cargo.lock'], { encoding: 'utf8' })
        .split('\0').filter(Boolean).map((lock) => (folder ? `${folder}/${lock}` : lock))
    } catch {
      return [] // Not a checkout: no lockfile is tracked.
    }
  })
  for (const lock of locks) {
    for (const block of readFileSync(join(product, lock), 'utf8').split(/^\[\[package\]\]$/mu).slice(1)) {
      const field = (key) => block.match(new RegExp(`^${key} = "([^"]*)"`, 'mu'))?.[1] ?? ''
      if (/^(registry|sparse)\+https:\/\/(github\.com\/rust-lang\/crates\.io-index|index\.crates\.io\/)/u.test(field('source'))) add(field('name'), field('version'), lock)
    }
  }
  for (const library of JSON.parse(readFileSync(join(product, 'scripts/vendored-libraries.json'), 'utf8')).libraries) {
    for (const { name, version } of library.crates ?? []) add(name, version, library.folder)
  }
  return [...held.values()]
}

async function osvAnswer(path, body) {
  const answer = await fetch(`${option('--osv') ?? 'https://api.osv.dev'}${path}`,
    body ? { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) } : {})
  if (!answer.ok) throw new Error(`${path} answered ${answer.status}`)
  return answer.json()
}

async function checkCrates() {
  const held = heldCrates()
  console.log(`OSV: ${held.length} crates.io crates (the tree's Cargo.lock files, the vendored libraries' WebAssembly)`)
  const found = new Map()
  try {
    for (let at = 0; at < held.length; at += 1000) {
      const part = held.slice(at, at + 1000)
      const { results = [] } = await osvAnswer('/v1/querybatch', { queries: part.map(({ name, version }) => ({ package: { ecosystem: 'crates.io', name }, version })) })
      results.forEach((result, index) => {
        for (const { id } of result.vulns ?? []) found.set(id, [...(found.get(id) ?? []), part[index]])
      })
    }
    // RustSec's id first: GitHub's for the same advisory is its alias.
    const done = new Set()
    for (const id of [...found.keys()].sort((a, b) => Number(b.startsWith('RUSTSEC-')) - Number(a.startsWith('RUSTSEC-')) || a.localeCompare(b))) {
      if (done.has(id)) continue
      const advisory = await osvAnswer(`/v1/vulns/${encodeURIComponent(id)}`)
      const aliases = (advisory.aliases ?? []).filter((alias) => alias !== id)
      for (const each of [id, ...aliases]) done.add(each)
      if (advisory.withdrawn) continue
      const crates = new Map([id, ...aliases].flatMap((each) => found.get(each) ?? []).map((crate) => [`${crate.name}@${crate.version}`, crate]))
      for (const crate of crates.values()) {
        const affected = (advisory.affected ?? []).find((entry) => entry.package?.ecosystem === 'crates.io' && entry.package?.name === crate.name)
        const informational = affected?.database_specific?.informational ?? ''
        const fixed = (affected?.ranges ?? []).flatMap((range) => range.events ?? []).map((event) => event.fixed).filter(Boolean)
        report(id, `${crate.name}@${crate.version} (${informational ? `${informational}, ` : ''}${fixed.length ? `fixed in ${fixed.join(', ')}` : 'no fixed version'}): ${(advisory.summary ?? '').trim()}${aliases.length ? ` (${aliases.join(', ')})` : ''}\n        in ${crate.where.join(', ')}`, !informational, aliases)
      }
    }
  } catch (error) {
    console.log(`FAIL  OSV didn't answer: ${error.message}`)
    failed = true
    return
  }
  if (!found.size) console.log('      none')
}

// Two versions in order, as semantic versioning orders them: -1, 0 or 1.
function compareVersions(a, b) {
  const parse = (version) => {
    const [core, pre = ''] = version.replace(/^v/u, '').split('+')[0].split(/-(.*)/su)
    return { numbers: core.split('.').map(Number), pre }
  }
  const x = parse(a), y = parse(b)
  for (let at = 0; at < Math.max(x.numbers.length, y.numbers.length); at++) {
    const difference = (x.numbers[at] ?? 0) - (y.numbers[at] ?? 0)
    if (difference) return Math.sign(difference)
  }
  if (x.pre === y.pre) return 0
  if (!x.pre || !y.pre) return x.pre ? -1 : 1
  return x.pre.localeCompare(y.pre, 'en', { numeric: true })
}

// Whether a version is in an advisory's affected versions as GitHub writes
// them: constraints joined by commas (">= 0.8.2, < 0.8.7"), a bare version
// for that one, alternatives by "||", none for every version; undefined when
// they can't be read.
function inRange(version, range) {
  const text = String(range ?? '').trim()
  if (!text) return true
  const results = text.split('||').map((alternative) => alternative.split(',').map((constraint) => {
    const read = constraint.trim().match(/^(>=|<=|>|<|=)?\s*v?(\d+(?:\.\d+)*(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)$/u)
    if (!read) return undefined
    const order = compareVersions(version, read[2])
    return { '>=': order >= 0, '<=': order <= 0, '>': order > 0, '<': order < 0, '=': order === 0, undefined: order === 0 }[read[1]]
  }))
  if (results.some((each) => each.includes(undefined))) return undefined
  return results.some((each) => each.every(Boolean))
}

async function githubAnswer(path) {
  const address = option('--github') ?? 'https://api.github.com'
  const token = process.env.GITHUB_TOKEN || process.env.GH_TOKEN
  const headers = { accept: 'application/vnd.github+json', 'x-github-api-version': '2022-11-28' }
  if (token && address === 'https://api.github.com') headers.authorization = `Bearer ${token}`
  const found = []
  for (let next = `${address}${path}`; next;) {
    const answer = await fetch(next, { headers })
    if (!answer.ok) throw new Error(`${path} answered ${answer.status}`)
    found.push(...await answer.json())
    next = answer.headers.get('link')?.match(/<([^>]+)>;\s*rel="next"/u)?.[1]
  }
  return found
}

async function checkRepositoryAdvisories() {
  const libraries = JSON.parse(readFileSync(join(product, 'scripts/vendored-libraries.json'), 'utf8')).libraries.filter((library) => library.advisories)
  const repositories = [...new Set(libraries.map((library) => library.advisories.repository))]
  console.log(`GitHub: the security advisories of ${repositories.length} repositories (the vendored libraries' own, scripts/vendored-libraries.json)`)
  const findings = new Map()
  const finding = (key, made) => findings.get(key) ?? (findings.set(key, { ...made, where: new Set() }), findings.get(key))
  try {
    for (const repository of repositories) {
      const from = libraries.filter((library) => library.advisories.repository === repository)
      for (const advisory of await githubAnswer(`/repos/${repository}/security-advisories?state=published&per_page=100`)) {
        if (advisory.withdrawn_at || advisory.state !== 'published') continue
        for (const { package: named = {}, vulnerable_version_range: range, patched_versions: patched } of advisory.vulnerabilities ?? []) {
          for (const library of from) {
            const affects = inRange(library.version, range)
            if (affects === false) continue
            // A package none of the repository's libraries hold is listed once.
            const ours = library.advisories.packages.includes(named.name)
            if (!ours && from.some((each) => each.advisories.packages.includes(named.name))) continue
            const made = finding(`${advisory.ghsa_id} ${named.ecosystem}/${named.name} ${ours ? library.version : repository}`,
              { advisory, named, range, patched, affects, ours, version: library.version, repository })
            made.where.add(ours ? library.folder : `the libraries from ${repository}`)
          }
        }
      }
    }
  } catch (error) {
    console.log(`FAIL  GitHub didn't answer: ${error.message}`)
    failed = true
    return
  }
  for (const { advisory, named, range, patched, affects, ours, version, repository, where } of findings.values()) {
    const aliases = [advisory.cve_id, ...(advisory.identifiers ?? []).map((each) => each.value)].filter((each) => each && each !== advisory.ghsa_id)
    const what = affects === undefined ? `affected versions "${range}" not read` : `affected ${range || 'in every version'}`
    const line = `${named.name ?? '?'} ${version} (${advisory.severity ?? 'no severity'}, ${what}, ${patched ? `fixed in ${patched}` : 'no fixed version'}): ${(advisory.summary ?? '').trim()}` +
      `\n        in ${[...where].join(', ')} — ${advisory.html_url ?? repository}` +
      (ours ? '' : `\n        names ${named.ecosystem ?? '?'}/${named.name ?? '?'}, a package none of them holds (their advisories' packages)`)
    report(advisory.ghsa_id, line, ours, [...new Set(aliases)])
  }
  if (!findings.size) console.log('      none')
}

const parts = only ? [only] : ['go', 'npm', 'crates', 'github']
if (parts.includes('go')) checkGo()
if (parts.includes('npm')) checkNpm()
if (parts.includes('crates')) await checkCrates()
if (parts.includes('github')) await checkRepositoryAdvisories()
for (const id of exceptions.keys()) {
  if (!seen.has(id) && !only) console.log(`note  ${id} is kept as an exception but no longer found: take it out of scripts/vulnerability-exceptions.json`)
}
if (failed) {
  console.log('Known vulnerabilities found: update what they name, or keep one that doesn\'t reach Leafen in scripts/vulnerability-exceptions.json with the reason.')
  process.exit(1)
}
console.log('No known vulnerability fails the check.')
