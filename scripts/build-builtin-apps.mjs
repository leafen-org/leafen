#!/usr/bin/env node
// Builds the package files of Leafen's own apps from their sources: the
// built-in ones, each Go worker in builtin-apps/<app>/worker to
// internal/app/builtinapps/<app>/workers/main.wasm; those of Leafen's
// catalog (catalog-apps/<app>, the app's folder and its worker's source in
// one), each worker in catalog-apps/<app>/worker-source to
// catalog-apps/<app>/workers/main.wasm; the office's engines, in the office's
// repository, each its folder's own package as a catalog app is; and the
// shared screen modules (builtin-apps/shared-ui) an app's shared-ui.json names
// into its ui/. A built-in app's ui/ holds no copy of the app SDK's screen module
// (ui/leafen-app-sdk.js): the executable keeps it once and puts it in each
// built-in app's package (internal/app/app_platform_builtin_sdk.go), and
// --check fails on a copy left there. A catalog app's package comes from its
// folder alone (`leafen app build catalog-apps/<app>`; one with a
// build-package.mjs also takes files from elsewhere in the source), so its
// ui/ keeps that module, copied from sdk/app/dist/index.js; its worker's
// source isn't in worker/, which that command would build again, needing Go,
// but in worker-source/, so the package holds the wasm built here. A catalog
// app with neither a worker nor a shared-ui.json has its own build (its
// folder's README). With --check it builds them aside and fails when the
// committed files differ, or, in a Git checkout, when the repository a package
// is in ignores one of its files (a clone would build the app without it). The web build runs --check
// among its checks, so a change to a worker's source or to the Go helper it
// builds on fails the build until its workers are built again.
// Each worker is built as `leafen app build` builds one (internal/appbuild,
// run by scripts/build-app-worker), with the Go release its go.mod names,
// whatever Go the machine has: a wasm build is the same only from the same
// release, and --check must run anywhere. That release may not be older than
// the server's (go.mod): a worker left behind fails, in both modes.
//
//	node scripts/build-builtin-apps.mjs [--check]
import { execFileSync } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appEngines, appRepositories } from './app-repositories.mjs'
import { slashPath } from './source-paths.mjs'
import { isCheckout } from './tracked-files.mjs'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const builtinSources = join(product, 'builtin-apps')
const builtinPackages = join(product, 'internal/app/builtinapps')
const catalogApps = join(product, 'catalog-apps')
const sharedUI = join(builtinSources, 'shared-ui')
const sdkModule = join(product, 'sdk/app/dist/index.js')
// What a package holds at its top (appPackageTops in internal/app/app_platform_builtin.go).
const packageTops = new Set(['leafen-app.json', 'ui', 'workers', 'data', 'templates', 'site'])
const check = process.argv.includes('--check')
const aside = check ? mkdtempSync(join(tmpdir(), 'leafen-builtin-apps-')) : ''
let stale = false

function place(name) {
  return check ? join(aside, relative(product, name)) : name
}

// goRelease is a Go release's numbers ("go1.27.4" or "1.27" as [1, 27, 4]
// and [1, 27, 0]), to tell which is older.
function goRelease(name) {
  const [major, minor, patch] = name.replace(/^go/u, '').split('.').map(Number)
  return [major, minor, patch || 0]
}

function olderRelease(left, right) {
  const [a, b] = [goRelease(left), goRelease(right)]
  const index = a.findIndex((part, at) => part !== b[at])
  return index >= 0 && a[index] < b[index]
}

// The server's Go release, its go.mod's go line: a worker built with an
// older one carries a standard library Go may no longer fix (five workers
// were built with Go 1.24 after its support ended, the vault's encryption
// among them).
const serverGo = readFileSync(join(product, 'go.mod'), 'utf8').match(/^go (\d+\.\d+(?:\.\d+)?)\s*$/mu)?.[1] ?? ''

function compare(built, committed) {
  if (!check) return
  if (!existsSync(committed) || !readFileSync(built).equals(readFileSync(committed))) {
    console.error(`${relative(product, committed)} is stale; run node scripts/build-builtin-apps.mjs`)
    stale = true
  }
}

function folders(root) {
  return readdirSync(root, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((entry) => entry.name).sort()
}

// The apps this script builds: where each one's worker source and
// shared-ui.json are, where its package files go, and whether its ui/ keeps
// the SDK module.
const apps = [
  ...folders(builtinSources).filter((app) => app !== 'shared-ui')
    .map((app) => join(builtinSources, app))
    .map((source) => ({ source, worker: join(source, 'worker'), target: join(builtinPackages, relative(builtinSources, source)), sdk: false })),
  ...[...folders(catalogApps).map((app) => join(catalogApps, app))
    .filter((folder) => existsSync(join(folder, 'worker-source/go.mod')) || existsSync(join(folder, 'shared-ui.json'))),
  ...appEngines.map((engine) => join(product, engine))]
    .map((folder) => ({ source: folder, worker: join(folder, 'worker-source'), target: folder, sdk: true })),
]

try {
  for (const { source, worker, target, sdk } of apps) {
    const name = relative(product, source)
    if (!existsSync(join(target, 'leafen-app.json'))) {
      console.error(`${name} has no package folder at ${relative(product, target)}`)
      process.exit(1)
    }
    if (sdk && existsSync(join(target, 'worker/go.mod'))) {
      console.error(`${name}/worker would be built again by \`leafen app build\`: keep the source in worker-source/`)
      process.exit(1)
    }
    if (existsSync(join(worker, 'go.mod'))) {
      const workerName = relative(product, worker)
      const wasm = join(target, 'workers/main.wasm')
      mkdirSync(dirname(place(wasm)), { recursive: true })
      const toolchain = execFileSync('go', ['run', './scripts/build-app-worker', worker, place(wasm)], {
        cwd: product, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'],
      }).trim()
      if (!serverGo || olderRelease(toolchain, serverGo)) {
        console.error(`${workerName} builds with ${toolchain}, older than the server's go${serverGo}: ` +
          `set its go.mod's go line to the server's release, build again and raise the app's version`)
        stale = true
      }
      compare(place(wasm), wasm)
    }
    if (existsSync(join(target, 'ui'))) {
      const module = join(target, 'ui/leafen-app-sdk.js')
      mkdirSync(dirname(place(module)), { recursive: true })
      if (sdk) {
        copyFileSync(sdkModule, place(module))
        compare(place(module), module)
      } else if (existsSync(module)) {
        console.error(`${relative(product, module)} is a copy of the app SDK the executable already adds; remove it`)
        stale = true
      }
      const shared = join(source, 'shared-ui.json')
      for (const file of existsSync(shared) ? JSON.parse(readFileSync(shared, 'utf8')) : []) {
        // One with a folder in its name is kept elsewhere in the source, by its path from Leafen's top.
        const copy = join(target, 'ui', basename(file))
        copyFileSync(file.includes('/') ? join(product, file) : join(sharedUI, file), place(copy))
        compare(place(copy), copy)
      }
    }
  }
  if (check) {
    // Every package file is the product's, and the list of the built-in
    // ones the executable embeds beside them: none may be left out of Git.
    // A source tree without its history (the container image's web stage
    // copies none, and has no git) has no clone to leave a file out of, so
    // only the built files are compared.
    const listed = readdirSync(builtinPackages, { withFileTypes: true }).filter((entry) => entry.isFile())
      .map((entry) => join(builtinPackages, entry.name))
    const files = [...listed, ...apps.flatMap(({ target }) => readdirSync(target, { withFileTypes: true }).filter((entry) => packageTops.has(entry.name))
      .flatMap((entry) => entry.isFile() ? [join(target, entry.name)]
        : readdirSync(join(target, entry.name), { recursive: true, withFileTypes: true }).filter((item) => item.isFile())
          .map((item) => join(item.parentPath, item.name))))]
      .map((file) => slashPath(relative(product, file)))
    // An app's repository says for its own files; Leafen's leaves its whole folder out.
    const repositories = appRepositories.map(({ folder }) => folder)
    const repositoryOf = (file) => repositories.find((folder) => file.startsWith(`${folder}/`)) ?? ''
    for (const [repository, held] of Map.groupBy(files, repositoryOf)) {
      if (!isCheckout(repository)) continue
      const own = held.map((file) => (repository ? file.slice(repository.length + 1) : file))
      let ignored = ''
      // Named as arguments, a few hundred at a time: a list fed to a child's
      // stdin now and then never ends there (scripts/gofmt.mjs).
      for (let start = 0; start < own.length; start += 500) {
        try {
          ignored += execFileSync('git', ['check-ignore', '--', ...own.slice(start, start + 500)], { cwd: join(product, repository), encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] })
        } catch (error) {
          // git check-ignore exits 1 when it ignores none of them.
          if (error.status !== 1) throw error
        }
      }
      for (const file of ignored.split('\n').filter(Boolean)) {
        console.error(`${join(repository, file)} is ignored by Git; the app's package needs it committed`)
        stale = true
      }
    }
  }
} finally {
  if (aside) rmSync(aside, { recursive: true, force: true })
}
if (stale) process.exit(1)
