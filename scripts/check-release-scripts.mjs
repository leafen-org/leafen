#!/usr/bin/env node

// The release and packaging scripts run as far as they go without compiling,
// signing or publishing, so a mistake only running them shows — a constant
// used before the line that declares it, which `node --check` passes — stops
// the web build (web/scripts/build.mjs runs this among its checks) rather
// than a release:
//
// - scripts/package-desktop.mjs --check for each package a release makes: the
//   macOS app with its disk image's window (one architecture: the two differ
//   only in what Go compiles), its store edition, and the Windows program with
//   its MSIX on both architectures;
// - scripts/release-checksums.mjs over two files of its own, its SHA256SUMS
//   read back;
// - scripts/stamp-build.mjs into a folder of its own, where the checkout has
//   its Git history (the Docker build's copy has none);
// - scripts/publish-image.sh --development --print, where a POSIX shell is.
//
// All of it is written in one temporary folder, removed after, failed or not.
// The phone apps are packaged by their Taskfiles with Xcode and the Android
// SDK, which a build check doesn't have; the public CI vets their Go.
//
//   node scripts/check-release-scripts.mjs

import { spawn, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const scripts = join(product, 'scripts')
const desktopPackages = [['darwin-arm64'], ['darwin-arm64', '--store'], ['windows-amd64', '--msix'], ['windows-arm64', '--msix']]

// A script run to its end, as { label, code, output }.
function run(label, command, args, env = process.env) {
  return new Promise((done) => {
    const child = spawn(command, args, { cwd: product, env, stdio: ['ignore', 'pipe', 'pipe'] })
    let output = ''
    child.stdout.on('data', (chunk) => { output += chunk })
    child.stderr.on('data', (chunk) => { output += chunk })
    child.on('error', (error) => done({ label, code: 1, output: `${output}${error.message}\n` }))
    child.on('close', (code, signal) => done({ label, code: code ?? (signal ? 1 : 0), output }))
  })
}

// Whether a program runs here: git in a copy without history, sh on Windows.
function runs(command, args) {
  return spawnSync(command, args, { cwd: product, stdio: 'ignore' }).status === 0
}

// SHA256SUMS as release-checksums.mjs writes it: a line a file, by name.
function checksums(files) {
  const named = files.map((file) => [basename(file), file]).sort(([a], [b]) => (a < b ? -1 : 1))
  return named.map(([name, file]) => `${createHash('sha256').update(readFileSync(file)).digest('hex')}  ${name}\n`).join('')
}

const work = mkdtempSync(join(tmpdir(), 'leafen-release-scripts-'))
try {
  // package-desktop.mjs works in the system's temporary folder: in this one,
  // what a check that fails leaves behind goes with it.
  const desktopEnv = { ...process.env, TMPDIR: work, TMP: work, TEMP: work }
  const checks = desktopPackages.map((target) => run(`package-desktop.mjs --check --target ${target.join(' ')}`,
    process.execPath, [join(scripts, 'package-desktop.mjs'), '--check', '--target', ...target], desktopEnv))

  const files = ['release-a.txt', 'release-b.txt'].map((name) => {
    const file = join(work, name)
    writeFileSync(file, `${name}\n`)
    return file
  })
  const sums = join(work, 'SHA256SUMS')
  checks.push(run('release-checksums.mjs', process.execPath, [join(scripts, 'release-checksums.mjs'), '--out', sums, ...files]).then((result) => {
    if (result.code !== 0 || readFileSync(sums, 'utf8') === checksums(files)) return result
    return { ...result, code: 1, output: `${result.output}its SHA256SUMS isn't one line a file, its SHA-256 and its name\n` }
  }))

  if (runs('git', ['rev-parse', '--verify', '--quiet', 'HEAD'])) {
    checks.push(run('stamp-build.mjs', process.execPath, [join(scripts, 'stamp-build.mjs'), '--out', join(work, 'build_stamp')]))
  }
  if (runs('sh', ['-c', ':'])) {
    checks.push(run('publish-image.sh --development --print', 'sh', [join(scripts, 'publish-image.sh'), '--development', '--print']))
  }

  const failed = (await Promise.all(checks)).filter((result) => result.code !== 0)
  for (const result of failed) process.stderr.write(`\n✗ ${result.label} (exit ${result.code})\n${result.output}`)
  if (failed.length) process.exitCode = 1
} finally {
  rmSync(work, { recursive: true, force: true })
}
