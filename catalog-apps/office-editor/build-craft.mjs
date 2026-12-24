#!/usr/bin/env node
// Puts the engines of the Office Editor app
// (catalog-apps/office-editor/ui/vendor) in place: the web builds of
// WordCraft, GridCraft and DeckCraft (MIT OR Apache-2.0,
// https://github.com/storytold), built here from each release's tag as its
// release built them (storytold/craft-common-actions' release workflow:
// `trunk build --release` in apps/<app>-web with the release's version, date
// and commit, and the craft-i18n and craft-fonts commits it took), with the
// crates their Cargo.lock pins raised where a pinned one has a known
// vulnerability and Leafen's patches applied on the tag in name order
// (craft-patches/<app>/*.patch, each kept with the build in leafen-changes/;
// one that no longer applies stops the build), on the craft-i18n catalogs
// a build takes (craft-patches/craft-i18n/*.patch, kept there too) and, for an
// app whose `libs` says so, on the crates it shares with the other apps
// (craft-libs at the commit its Cargo.toml names, craft-patches/craft-libs/*.patch,
// kept there too: the build takes them all from that checkout), and Noto Sans KR (SIL OFL 1.1) as OpenType for the
// presentations' Hangul (their engine takes no WOFF2, which the word
// processor gets from the Hangul app), checked against its SHA-256. The
// release refreshed contributors/contributors.json from GitHub as it built,
// which it doesn't keep, so the About window's credits are the tag's. The
// source paths Rust keeps for its panic messages name /cargo and /build
// instead of this computer's folders. The WebAssembly is kept
// zstd-compressed, a fifth of its size, at level 19 with a window of 8 MB,
// the most a browser unpacks, and naming its size (the server answers it as
// the WebAssembly: internal/keptzstd); the fonts are kept zstd-compressed the
// same way, which the server answers as the fonts; the rest is kept as built.
// Needs git, curl, cargo with the wasm32-unknown-unknown target, trunk
// 0.21.14 (the releases'), and the wasm-bindgen each lockfile names and
// wasm-opt, which trunk downloads unless they are on PATH (TRUNK_OFFLINE=true
// refuses that; TRUNK_TOOLS_WASM_OPT names the wasm-opt release, the
// releases' version_123 by default), and the network; downloads and
// checkouts stay in the work folder. A file name of an engine's build
// follows its module, so ui/craft-host.js names each build.
//
//	node catalog-apps/office-editor/build-craft.mjs <work folder> [app …]
//
// Names of apps build only those (wordcraft, gridcraft, deckcraft). It ends
// with 0 where ui/craft-host.js names what was built, with 3 where all was
// built and it has yet to, saying the names to write there, and with 1 where
// the build failed.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { cpSync, existsSync, mkdirSync, readFileSync, realpathSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { constants, zstdCompressSync } from 'node:zlib'

const here = dirname(fileURLToPath(import.meta.url))
const vendor = resolve(here, 'ui/vendor')
if (!process.argv[2]) throw new Error('Name a work folder.')
mkdirSync(resolve(process.argv[2]), { recursive: true })
// By its real path, which is what Cargo names files by: a link to it left the folder's own name in an engine.
const work = realpathSync(resolve(process.argv[2]))
// Each release's tag and commit, the date its build carries, and the
// craft-i18n and craft-fonts commits its web build took (none: the ones its
// dependencies hold, and no craft fonts); `libs` the craft-libs commit it
// builds with, where Leafen's patches to those are for it (none: as its
// dependencies hold them).
const engines = [
  { app: 'wordcraft', version: '0.21.0', commit: '261c6192c03d90fe6de6ca2ccd4beae37f865159', date: '2026-12-09',
    i18n: '02f5956811881daad9ea25c87501671b1e140a97', fonts: 'b076417b5880bd4154bd22f00695b1d28c6bea83',
    libs: '21804e1e7e523b7d17d6ad6b80d401eee3e14320' },
  { app: 'gridcraft', version: '0.20.0', commit: 'fc9fd456b70041e7beced6d295085b83349c3ea3', date: '2026-11-29' },
  { app: 'deckcraft', version: '0.20.0', commit: '99f845c691382f9d6e38d224cd19b617ac49096d', date: '2026-11-28' },
]
// The crates raised above each tag's lockfile, each to the first release that
// fixes what the pinned one has: serde_json 1.0.154 has RUSTSEC-2026-0649,
// RUSTSEC-2026-0650 and RUSTSEC-2026-0659.
const raised = [['serde_json', '1.0.157']]
const only = process.argv.slice(3)
const unknown = only.filter((app) => !engines.some((engine) => engine.app === app))
if (unknown.length) throw new Error(`No engine is called ${unknown.join(', ')}.`)
// Leafen's patches to an app, in the order they are applied.
const patchesOf = (app) => {
  const folder = join(here, 'craft-patches', app)
  return existsSync(folder) ? readdirSync(folder).filter((name) => name.endsWith('.patch')).sort().map((name) => join(folder, name)) : []
}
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
const zstd = (from, to) => {
  const bytes = readFileSync(from)
  writeFileSync(to, zstdCompressSync(bytes, { pledgedSrcSize: bytes.length,
    params: { [constants.ZSTD_c_compressionLevel]: 19, [constants.ZSTD_c_windowLog]: 23, [constants.ZSTD_c_checksumFlag]: 1 } }))
}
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

// The files a repository has at its commit, then Leafen's patches on them: a file a patch adds is the patch's, left there
// by the build before, and goes first.
function patched(folder, patches) {
  run('git', ['-C', folder, 'checkout', '-q', '--', '.'])
  for (const patch of patches) {
    for (const [, path] of readFileSync(patch, 'utf8').matchAll(/^--- \/dev\/null\n\+\+\+ b\/(.+)$/gmu)) rmSync(join(folder, path), { force: true })
  }
  for (const patch of patches) run('git', ['-C', folder, 'apply', patch])
}
// Has an app's build take every craft-libs crate its lockfile names from a checkout of them, by its Cargo settings.
const libsAt = 'https://github.com/storytold/craft-libs'
function takeLibsFrom(folder, source, commit) {
  const locked = [...readFileSync(join(source, 'Cargo.lock'), 'utf8').matchAll(/^name = "([^"]+)"\nversion = "[^"]+"\nsource = "git\+([^?"]+)\?rev=([^#"]+)/gmu)]
    .filter(([, , from]) => from === libsAt)
  if (!locked.length || locked.some(([, , , rev]) => rev !== commit)) throw new Error(`${source} isn't locked to craft-libs ${commit}`)
  const manifests = ['crates', 'vendor'].flatMap((top) => readdirSync(join(folder, top)).map((name) => join(folder, top, name))).filter((path) => existsSync(join(path, 'Cargo.toml')))
  const at = new Map(manifests.map((path) => [/^name = "([^"]+)"/mu.exec(readFileSync(join(path, 'Cargo.toml'), 'utf8'))?.[1], path]))
  const crates = locked.map(([, name]) => name).sort().map((name) => {
    if (!at.has(name)) throw new Error(`${folder} has no crate ${name}`)
    return `${name} = { path = ${JSON.stringify(at.get(name))} }\n`
  })
  const settings = join(source, '.cargo/config.toml')
  mkdirSync(dirname(settings), { recursive: true })
  writeFileSync(settings, `${existsSync(settings) ? readFileSync(settings, 'utf8') : ''}\n[patch."${libsAt}"]\n${crates.join('')}`)
}

// The screens give a workbook no region its engine doesn't read, by a list of their own (they give it before any engine
// is there): it has to name the very regions of the engine built here.
function regionsAlike(source) {
  const tagsIn = (text, tag) => [...text.matchAll(tag)].map(([, name]) => name).sort()
  const read = ['region.rs', 'region/more.rs'].flatMap((file) => tagsIn(readFileSync(join(source, 'crates/core/src', file), 'utf8'), /^ +tag: "([^"]+)",$/gmu))
  const list = /WORKBOOK_REGIONS[^=]*= \[([^\]]*)\]/u.exec(readFileSync(resolve(here, '../../shared-web/src/workbookRegions.ts'), 'utf8'))?.[1] ?? ''
  const given = tagsIn(list, /"([^"]+)"/gu)
  const apart = [...read.filter((tag) => !given.includes(tag)), ...given.filter((tag) => !read.includes(tag))]
  if (!read.length || apart.length) throw new Error(`shared-web/src/workbookRegions.ts and the engine differ in these regions: ${apart.join(', ')}`)
}

const cargoHome = realpathSync(resolve(process.env.CARGO_HOME || join(homedir(), '.cargo')))
const flags = [...(process.env.RUSTFLAGS ?? '').split(/\s+/u).filter(Boolean),
  `--remap-path-prefix=${work}=/build`, `--remap-path-prefix=${cargoHome}=/cargo`]
const builds = {}
for (const { app, version, commit, date, i18n, fonts: fontsCommit, libs } of engines.filter(({ app }) => !only.length || only.includes(app))) {
  const source = join(work, 'src', app)
  if (!existsSync(source)) run('git', ['clone', '-q', '--depth', '1', '--branch', `v${version}`, `https://github.com/storytold/${app}.git`, source])
  if (head(source) !== commit) throw new Error(`${source} isn't ${app} ${version} (${commit})`)
  // The tag's files as released (the checkout is this script's: what a build
  // before left there, a patch or the raised lockfile, goes), then the patches.
  const patches = patchesOf(app)
  patched(source, patches)
  if (app === 'gridcraft') regionsAlike(source)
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
    // Its catalogs as at that commit, then Leafen's rows (craft-patches/craft-i18n).
    patched(env.CRAFT_I18N_DIR, patchesOf('craft-i18n'))
  }
  if (libs) {
    const shared = join(work, 'inputs', app, 'craft-libs')
    checkout('craft-libs', libs, shared)
    patched(shared, patchesOf('craft-libs'))
    takeLibsFrom(shared, source, libs)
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
  // compressed (named as the WebAssembly with .zst after it); the tag's licenses, notice and list of the fonts and other
  // material the app carries (ATTRIBUTION.md), and the licenses of the craft
  // fonts a build embeds, as its release's packaging copies them. The page
  // and the icon stay out: the app has its own.
  cpSync(join(site, `${app}-web-${build}.js`), join(target, `${app}-web-${build}.js`))
  cpSync(join(site, 'snippets'), join(target, 'snippets'), { recursive: true })
  zstd(wasm, join(target, `${app}-web-${build}_bg.wasm.zst`))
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
  const shared = [...(i18n ? ['craft-i18n'] : []), ...(libs ? ['craft-libs'] : [])].flatMap((from) => patchesOf(from).map((patch) => ({ patch, from })))
  if (patches.length || shared.length) {
    mkdirSync(join(target, 'leafen-changes'))
    for (const patch of patches) cpSync(patch, join(target, 'leafen-changes', patch.split('/').pop()))
    for (const { patch, from } of shared) cpSync(patch, join(target, 'leafen-changes', `${from}-${patch.split('/').pop()}`))
  }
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
for (const { name } of fonts.files) zstd(join(fontDownloads, name), join(fontTarget, `${name}.zst`))
cpSync(join(fontDownloads, fonts.license.name), join(fontTarget, 'LICENSE'))
console.log(`Craft engines and fonts written to ${vendor}`)
const host = readFileSync(join(here, 'ui/craft-host.js'), 'utf8')
const unnamed = Object.entries(builds).filter(([app, build]) => !new RegExp(`app: "${app}", version: "[^"]+", build: "${build}"`, 'u').test(host))
if (unnamed.length) {
  console.log(`Built, all of it: nothing failed. ui/craft-host.js still names the build before; write there: ${unnamed.map(([app, build]) => `${app} build: "${build}"`).join(', ')}`)
  process.exitCode = 3
}
