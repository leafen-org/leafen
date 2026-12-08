#!/usr/bin/env node
// Puts the engines of the Office Editor app
// (catalog-apps/office-editor/ui/vendor) in place: the web builds of
// WordCraft, GridCraft and DeckCraft (MIT OR Apache-2.0,
// https://github.com/storytold), built here from each release's tag as its
// release built them (storytold/craft-common-actions' release workflow:
// `trunk build --release` in apps/<app>-web with the release's version, date
// and commit, and the craft-i18n and craft-fonts commits it took), with the
// crates their Cargo.lock pins raised where a pinned one has a known
// vulnerability, and Noto Sans KR (SIL OFL 1.1) as OpenType for the
// presentations' Hangul (their engine takes no WOFF2, which the word
// processor gets from the Hangul app), checked against its SHA-256. The
// release refreshed contributors/contributors.json from GitHub as it built,
// which it doesn't keep, so the About window's credits are the tag's. The
// source paths Rust keeps for its panic messages name /cargo and /build
// instead of this computer's folders. The WebAssembly and the fonts are kept
// gzip-compressed (the app unpacks them in the browser), so the package
// carries a third of their size; the rest is kept as built.
// Needs git, curl, cargo with the wasm32-unknown-unknown target, trunk
// 0.21.14 (the releases'), and the wasm-bindgen each lockfile names and
// wasm-opt, which trunk downloads unless they are on PATH (TRUNK_OFFLINE=true
// refuses that; TRUNK_TOOLS_WASM_OPT names the wasm-opt release, the
// releases' version_123 by default), and the network; downloads and
// checkouts stay in the work folder. A file name of an engine's build
// follows its module, so ui/craft-host.js names each build.
//
//	node catalog-apps/office-editor/build-craft.mjs <work folder>
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'

const here = dirname(fileURLToPath(import.meta.url))
const vendor = resolve(here, 'ui/vendor')
if (!process.argv[2]) throw new Error('Name a work folder.')
const work = resolve(process.argv[2])
// Each release's tag and commit, the date its build carries, and the
// craft-i18n and craft-fonts commits its web build took (none: the ones its
// dependencies hold, and no craft fonts).
const engines = [
  { app: 'wordcraft', version: '0.19.1', commit: '5d658dc033f3139926839bffd6ae0eef558c210c', date: '2026-11-25',
    i18n: 'e56d26244bbac099bfd42e23fb12f78a4be418a7', fonts: 'b076417b5880bd4154bd22f00695b1d28c6bea83' },
  { app: 'gridcraft', version: '0.20.0', commit: 'fc9fd456b70041e7beced6d295085b83349c3ea3', date: '2026-11-29' },
  { app: 'deckcraft', version: '0.20.0', commit: '99f845c691382f9d6e38d224cd19b617ac49096d', date: '2026-11-28' },
]
// The crates raised above each tag's lockfile, each to the first release that
// fixes what the pinned one has: serde_json 1.0.154 has RUSTSEC-2026-0649,
// RUSTSEC-2026-0650 and RUSTSEC-2026-0659.
const raised = [['serde_json', '1.0.157']]
const fonts = {
  folder: 'noto-sans-kr-2.004',
  files: [
    { name: 'NotoSansKR-Regular.otf', url: 'https://raw.githubusercontent.com/notofonts/noto-cjk/Sans2.004/Sans/SubsetOTF/KR/NotoSansKR-Regular.otf',
      sha256: '69975a0ac8472717870aefeab0a4d52739308d90856b9955313b2ad5e0148d68' },
    { name: 'NotoSansKR-Bold.otf', url: 'https://raw.githubusercontent.com/notofonts/noto-cjk/Sans2.004/Sans/SubsetOTF/KR/NotoSansKR-Bold.otf',
      sha256: '5a6ceb287ed2fc6cfc6213144ebea68cbd94b20fc9eb873d8486493bf02d9bda' },
  ],
  license: { name: 'LICENSE', url: 'https://raw.githubusercontent.com/notofonts/noto-cjk/Sans2.004/LICENSE',
    sha256: '6a73f9541c2de74158c0e7cf6b0a58ef774f5a780bf191f2d7ec9cc53efe2bf2' },
}
const run = (command, args, options = {}) => execFileSync(command, args, { stdio: 'inherit', ...options })
const sha256 = (file) => createHash('sha256').update(readFileSync(file)).digest('hex')
const fetchOnce = (file, url) => { if (!existsSync(file)) run('curl', ['-fL', '-o', file, url]) }
const gzip = (from, to) => writeFileSync(to, gzipSync(readFileSync(from), { level: 9 }))
const head = (folder) => execFileSync('git', ['-C', folder, 'rev-parse', 'HEAD'], { encoding: 'utf8' }).trim()
// A repository of storytold's at one commit, in folder.
function checkout(repository, commit, folder) {
  if (!existsSync(folder)) {
    mkdirSync(folder, { recursive: true })
    run('git', ['init', '-q', folder])
    run('git', ['-C', folder, 'fetch', '-q', '--depth', '1', `https://github.com/storytold/${repository}`, commit])
    run('git', ['-C', folder, 'checkout', '-q', 'FETCH_HEAD'])
  }
  if (head(folder) !== commit) throw new Error(`${folder} isn't ${repository} at ${commit}`)
}

const cargoHome = resolve(process.env.CARGO_HOME || join(homedir(), '.cargo'))
const flags = [...(process.env.RUSTFLAGS ?? '').split(/\s+/u).filter(Boolean),
  `--remap-path-prefix=${work}=/build`, `--remap-path-prefix=${cargoHome}=/cargo`]
const builds = {}
for (const { app, version, commit, date, i18n, fonts: fontsCommit } of engines) {
  const source = join(work, 'src', app)
  if (!existsSync(source)) run('git', ['clone', '-q', '--depth', '1', '--branch', `v${version}`, `https://github.com/storytold/${app}.git`, source])
  if (head(source) !== commit) throw new Error(`${source} isn't ${app} ${version} (${commit})`)
  const prefix = app.toUpperCase()
  const env = {
    ...process.env, CARGO_INCREMENTAL: '0', CARGO_ENCODED_RUSTFLAGS: flags.join('\x1f'),
    VERSION: version, BUILD_DATE: date, BUILD_SHA: commit,
    [`${prefix}_VERSION`]: version, [`${prefix}_BUILD_DATE`]: date, [`${prefix}_BUILD_SHA`]: commit,
    TRUNK_TOOLS_WASM_OPT: process.env.TRUNK_TOOLS_WASM_OPT || 'version_123',
  }
  for (const name of ['CRAFT_I18N_DIR', 'CRAFT_I18N_REQUIRED', 'CRAFT_FONTS_DIR', 'CRAFT_FONTS_REQUIRED', 'RUSTFLAGS']) delete env[name]
  if (i18n) {
    env.CRAFT_I18N_DIR = join(work, 'inputs', app, 'craft-i18n')
    env.CRAFT_I18N_REQUIRED = '1'
    checkout('craft-i18n', i18n, env.CRAFT_I18N_DIR)
  }
  if (fontsCommit) {
    env.CRAFT_FONTS_DIR = join(work, 'inputs', app, 'craft-fonts')
    env.CRAFT_FONTS_REQUIRED = '1'
    checkout('craft-fonts', fontsCommit, env.CRAFT_FONTS_DIR)
  } else if (existsSync(join(source, '../craft-fonts'))) {
    // A Craft app's own cargo settings may look for the fonts there.
    throw new Error(`${join(source, '../craft-fonts')} would put craft fonts in ${app}, whose release has none`)
  }
  for (const [crate, release] of raised) run('cargo', ['update', '--package', crate, '--precise', release], { cwd: source, env })
  const site = join(source, 'dist/web')
  rmSync(site, { recursive: true, force: true })
  run('trunk', ['build', '--release'], { cwd: join(source, 'apps', `${app}-web`), env })

  const build = readdirSync(site).map((name) => name.match(new RegExp(`^${app}-web-([0-9a-f]+)\\.js$`, 'u'))?.[1]).find(Boolean)
  if (!build) throw new Error(`${site} holds no ${app}-web-<build>.js`)
  const wasm = join(site, `${app}-web-${build}_bg.wasm`)
  const module = readFileSync(wasm).toString('latin1')
  for (const [crate, release] of raised) {
    if (!module.includes(`/${crate}-${release}/`)) throw new Error(`${wasm} doesn't name ${crate} ${release}`)
  }
  for (const folder of [cargoHome, work, homedir()].filter((path) => path.length > 1)) {
    if (module.includes(folder)) throw new Error(`${wasm} names ${folder}`)
  }
  builds[app] = build
  const target = join(vendor, `${app}-web-${version}`)
  rmSync(target, { recursive: true, force: true })
  mkdirSync(join(target, 'licenses'), { recursive: true })
  // The glue module and the snippet it imports as built; the WebAssembly
  // compressed; the tag's licenses, notice and list of the fonts and other
  // material the app carries (ATTRIBUTION.md), and the licenses of the craft
  // fonts a build embeds, as its release's packaging copies them. The page
  // and the icon stay out: the app has its own.
  cpSync(join(site, `${app}-web-${build}.js`), join(target, `${app}-web-${build}.js`))
  cpSync(join(site, 'snippets'), join(target, 'snippets'), { recursive: true })
  gzip(wasm, join(target, `${app}-web-${build}_bg.wasm.gz`))
  for (const file of ['LICENSE-APACHE', 'LICENSE-MIT', 'NOTICE', 'ATTRIBUTION.md']) {
    if (existsSync(join(source, file))) cpSync(join(source, file), join(target, file))
  }
  if (env.CRAFT_FONTS_DIR) {
    for (const font of readdirSync(join(env.CRAFT_FONTS_DIR, 'fonts'))) {
      const license = join(env.CRAFT_FONTS_DIR, 'fonts', font, 'OFL.txt')
      if (existsSync(license)) cpSync(license, join(target, 'licenses', `OFL-${font}.txt`))
    }
  }
  if (!readdirSync(join(target, 'licenses')).length) rmSync(join(target, 'licenses'), { recursive: true })
}

const fontDownloads = join(work, 'dl', 'fonts')
mkdirSync(fontDownloads, { recursive: true })
const fontTarget = join(vendor, fonts.folder)
rmSync(fontTarget, { recursive: true, force: true })
mkdirSync(fontTarget, { recursive: true })
for (const { name, url, sha256: want } of [...fonts.files, fonts.license]) {
  fetchOnce(join(fontDownloads, name), url)
  if (sha256(join(fontDownloads, name)) !== want) throw new Error(`${name} doesn't match its SHA-256`)
}
for (const { name } of fonts.files) gzip(join(fontDownloads, name), join(fontTarget, `${name}.gz`))
cpSync(join(fontDownloads, fonts.license.name), join(fontTarget, 'LICENSE'))
console.log(`Craft engines and fonts written to ${vendor}`)
const host = readFileSync(join(here, 'ui/craft-host.js'), 'utf8')
const unnamed = Object.entries(builds).filter(([app, build]) => !new RegExp(`app: "${app}", version: "[^"]+", build: "${build}"`, 'u').test(host))
if (unnamed.length) throw new Error(`ui/craft-host.js doesn't name these builds: ${unnamed.map(([app, build]) => `${app} ${build}`).join(', ')}`)
