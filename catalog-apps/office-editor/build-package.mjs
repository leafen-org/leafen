#!/usr/bin/env node
// Packs the Office Editor's package for the app catalog: this folder's package
// files, with the ones it takes from elsewhere in Leafen's source, which keeps
// each once — the file preview's light view (internal/app/documentpreview:
// light.js, its sheet view, the cell formats it draws and its style — the
// files named light* — and the engines in vendor/, each beside its license),
// which the app reads a file with where it doesn't edit it.
// They are the package's own files, so its fingerprint and signature cover
// them. The same source packs the same bytes, and the same files the
// office carries as its Word, Excel and PowerPoint engines
// (internal/drive/engine_packages.go).
//
//	node catalog-apps/office-editor/build-package.mjs [<package.leafenapp>] [--leafen <leafen binary>]
//
// Without --leafen it packs with this source's own `leafen app build`.
import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const product = resolve(here, '../..')
const args = process.argv.slice(2)
const flag = args.indexOf('--leafen')
const leafen = flag < 0 ? '' : resolve(args.splice(flag, 2)[1] ?? '')
const manifest = JSON.parse(readFileSync(join(here, 'leafen-app.json'), 'utf8'))
const out = resolve(args[0] ?? `${manifest.slug}-${manifest.version}.leafenapp`)

const stage = mkdtempSync(join(tmpdir(), 'leafen-office-editor-'))
try {
  // The folders `leafen app build` packs; the rest here stays out.
  for (const item of ['leafen-app.json', 'ui', 'templates']) cpSync(join(here, item), join(stage, item), { recursive: true })
  const borrow = (from, to) => {
    const target = join(stage, 'ui', to)
    if (existsSync(target)) throw new Error(`ui/${to} is the app's own; it would be borrowed over`)
    cpSync(from, target, { recursive: true })
  }
  const preview = join(product, 'internal/app/documentpreview')
  // The light view's own files are named light*, beside it at the folder's top.
  for (const file of readdirSync(preview, { withFileTypes: true })) {
    if (file.isFile() && file.name.startsWith('light')) borrow(join(preview, file.name), file.name)
  }
  mkdirSync(join(stage, 'ui/vendor'), { recursive: true })
  for (const name of readdirSync(join(preview, 'vendor'))) borrow(join(preview, 'vendor', name), join('vendor', name))
  const build = ['app', 'build', stage, '--output', out]
  if (leafen) execFileSync(leafen, build, { stdio: 'inherit' })
  else execFileSync('go', ['run', './cmd/leafen', ...build], { cwd: product, stdio: 'inherit' })
} finally {
  rmSync(stage, { recursive: true, force: true })
}
