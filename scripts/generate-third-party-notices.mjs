#!/usr/bin/env node
// Builds the license notices of the software Leafen is distributed with —
// the packages bundled into its screens (every web app's: the documents',
// the messenger's, the drive's), the code adapted into them from
// other projects and the fonts they draw in, the Go modules linked into its
// executable and into its desktop apps and the code adapted into
// its Go source, and the libraries in the
// screens the executable carries (the built-in apps', the file preview's) — one
// file per edition, each naming only what that edition holds:
// web/notices/THIRD-PARTY-NOTICES.txt for Leafen with the app platform and
// web/notices/THIRD-PARTY-NOTICES-noapps.txt for a build tagged
// leafen_noapps (the Mac App Store's). The executable serves
// its edition's file at /THIRD-PARTY-NOTICES.txt (web/embed.go). With
// --check it fails when a committed file differs. A license the script can't
// name stops it, to be reviewed before anything ships with it. The license
// texts come from third-party-notices-licenses.mjs; the parts below are
// exported for a build that composes an edition of its own from them.
//
// Needs the messenger, the drive and the office in their folders
// (scripts/apps.sh), web/node_modules, the node_modules of another web app
// (webApps below) when it bundles a package the documents' screens don't, and
// the Go module cache.
//
//	node scripts/generate-third-party-notices.mjs [--check]
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { basename, dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appEngines, appScreens } from './app-repositories.mjs'
import { runDirectly } from './run-directly.mjs'
import { aboutLines, apacheAppendix, goModules, licenseOf, npmPackages, ownModule, problems, section } from './third-party-notices-licenses.mjs'
import { bundledData, bundledFaces } from './third-party-notices-screen-data.mjs'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const web = join(product, 'web')
// The web apps the program embeds the builds of, each built from a lock file
// and packages of its own (scripts/check-web-app-boundaries.mjs). The app
// platform's frame (platform-web/) bundles no package, only its own code and
// the shared one, so there is nothing of it to list; with a first package in
// its dependencies it joins these.
const webApps = ['web', ...appScreens]
const outputs = { full: join(web, 'notices', 'THIRD-PARTY-NOTICES.txt'), noapps: join(web, 'notices', 'THIRD-PARTY-NOTICES-noapps.txt') }
const check = process.argv.includes('--check')
// The packages bundled into every web app's build, each listed once: one
// that only a single app uses is in the notices as much as one they share.
// A package an app shares with one listed before it is read from there, so
// an app's own node_modules is needed only for the packages it alone has.
function screenPackages() {
  const entries = new Map()
  for (const app of webApps) {
    for (const entry of npmPackages(join(product, app), entries)) entries.set(entry.name, entry)
  }
  return [...entries.values()]
}

// The files a build with these tags embeds, as paths in the product: internal/app's, and, where the server
// program links them, the file preview's and the office's engine packages' — asked for by import path, as the
// office is a module of its own, which a ./ path from here doesn't reach.
const engineOwners = { 'office-editor': 'the office\'s Word, Excel and PowerPoint editors', 'hwp-viewer': 'the office\'s Hangul editor' }
const officeEngines = appEngines.map((folder) => [folder, engineOwners[basename(folder)] ?? 'the office'])
const embeddingPackages = ['internal/app/documentpreview', ...officeEngines.map(([folder]) => folder)]
export function embeddedFiles(tags) {
  const list = (format, target, ...more) => execFileSync('go', ['list', ...(tags ? ['-tags', tags] : []), ...more, '-f', format, target], {
    cwd: product, encoding: 'utf8', maxBuffer: 64 << 20, env: { ...process.env, GOFLAGS: '-mod=readonly' },
  }).split('\n').filter(Boolean)
  const linked = new Set(list('{{.ImportPath}}', './cmd/leafen', '-deps'))
  return new Set(['internal/app', ...embeddingPackages.filter((folder) => linked.has(`${ownModule}/${folder}`))]
    .flatMap((folder) => list('{{join .EmbedFiles "\\n"}}', `${ownModule}/${folder}`).map((file) => `${folder}/${file}`)))
}

// Libraries a screen the executable carries keeps in a vendor folder — a
// built-in app's (builtinapps/<app>/ui/vendor) or the file preview's
// (documentpreview/vendor) — each with its license: beside it as
// <name>-<version>-LICENSE.txt, or in its own <name>-<version>/ folder with
// its license files and those of what it bundles (any LICENSE…, NOTICE…,
// COPYING… or THIRD_PARTY… file, and every file under a licenses/ folder).
// Only those the build embeds are listed; with no embedded list (null), every
// one the folders hold.
function vendoredLibraries(embedded, folders) {
  const root = join(product, 'internal/app')
  const carried = (path) => {
    if (embedded === null) return true
    const own = relative(product, path)
    return [...embedded].some((file) => file === own || file.startsWith(`${own}/`))
  }
  const apacheOnly = (text, license) => license === 'Apache-2.0' && /limitations under the License\.$/.test(text)
  const entries = []
  const add = (owner, name, version, label, path) => {
    const text = readFileSync(path, 'utf8').replace(/\r\n/g, '\n').trim()
    const license = licenseOf(text)
    if (!license) problems.push(`${relative(root, path)}: name its license before shipping it`)
    if (!carried(path)) return
    entries.push({ name: `${name} ${version} (${owner}${label ? `: ${label}` : ''})`,
      text: apacheOnly(text, license) ? 'Licensed under the Apache License, Version 2.0 (its text is in the appendix).' : text })
  }
  for (const { owner, vendor } of folders) {
    if (!existsSync(vendor)) continue
    for (const entry of readdirSync(vendor, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
      const named = entry.name.match(entry.isDirectory() ? /^(.+)-(\d[^-]*)$/ : /^(.+)-(\d[^-]*)-LICENSE\.txt$/)
      if (!named) {
        if (/LICENSE/i.test(entry.name) || entry.isDirectory()) problems.push(`${relative(root, vendor)}/${entry.name}: name its library and version`)
        continue
      }
      if (!entry.isDirectory()) {
        add(owner, named[1], named[2], '', join(vendor, entry.name))
        continue
      }
      const folder = join(vendor, entry.name)
      const found = []
      const walk = (directory, inLicenses) => {
        for (const item of readdirSync(directory, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
          const path = join(directory, item.name)
          if (item.isDirectory()) walk(path, inLicenses || item.name === 'licenses')
          else if (inLicenses || /^(licen[cs]e|notice|copying|third[_-]party)/i.test(item.name)) found.push(path)
        }
      }
      walk(folder, false)
      if (!found.length) problems.push(`${relative(root, vendor)}/${entry.name}: no license file`)
      for (const path of found) add(owner, named[1], named[2], relative(folder, path) === 'LICENSE' ? '' : relative(folder, path), path)
    }
  }
  return entries
}

// The built-in apps' screens' libraries.
export function builtinAppLibraries(embedded) {
  const root = join(product, 'internal/app/builtinapps')
  const apps = readdirSync(root, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((entry) => [entry.name, join(root, entry.name)])
  return vendoredLibraries(embedded, apps.sort(([a], [b]) => a.localeCompare(b)).map(([app, folder]) => ({ owner: `the ${app} app`, vendor: join(folder, 'ui', 'vendor') })))
}

// The office's editors' libraries: the engines and fonts its engine packages carry.
export function officeEngineLibraries(embedded) {
  return vendoredLibraries(embedded, officeEngines.map(([folder, owner]) => ({ owner, vendor: join(product, folder, 'ui', 'vendor') })))
}

// The service web apps' screens' libraries (<app>/src/vendor — the drive's
// fonts, say), which their builds bundle into the screens the program carries.
export function serviceWebLibraries(apps = webApps.filter((app) => app !== 'web')) {
  return vendoredLibraries(null, apps
    .map((app) => ({ owner: `the ${basename(app).replace(/-web$/u, '')} screens`, vendor: join(product, app, 'src', 'vendor') })))
}

// The file preview's libraries, which draw Word, Excel and PowerPoint files.
export function filePreviewLibraries(embedded) {
  return vendoredLibraries(embedded, [{ owner: 'the file preview', vendor: join(product, 'internal/app/documentpreview/vendor') }])
}

// V8's math functions (src/base/ieee754.cc), which the formulas follow on the
// screen and in the program: FDLIBM's notice as V8 keeps it, then V8's own
// license.
function v8Math() {
  const text = (path) => readFileSync(path, 'utf8').replace(/\r\n/g, '\n').trim()
  return `${text(join(web, 'vendor-licenses/v8-13.6.233.8.LICENSE.fdlibm'))}\n\n${text(join(web, 'vendor-licenses/v8-13.6.233.8.LICENSE'))}`
}

// Code adapted from another project into the screens' own source rather than
// installed as a package, each with its project's license, which the file it
// is in also carries at its head; the license text is kept in
// web/vendor-licenses as that project's release has it.
export function adaptedCode() {
  const text = (path) => readFileSync(path, 'utf8').replace(/\r\n/g, '\n').trim()
  const v8 = v8Math()
  return [
    { name: 'canvas-confetti 1.9.4 (https://github.com/catdad/canvas-confetti: the button confetti\'s piece motion, adapted in web/src/lib/confettiBurst.ts)',
      text: text(join(web, 'vendor-licenses/canvas-confetti-1.9.4.LICENSE')) },
    { name: 'fuzzy 0.1.3 (https://github.com/mattyork/fuzzy: the list search\'s match score, adapted in web/src/lib/listSearch.ts)',
      text: text(join(web, 'vendor-licenses/fuzzy-0.1.3.LICENSE')) },
    { name: 'email-validator 2.0.4 (https://github.com/manishsaraan/email-validator: the list search\'s email address check, taken into web/src/lib/listSearch.ts)',
      text: text(join(web, 'vendor-licenses/email-validator-2.0.4.LICENSE')) },
    { name: 'moment 2.30.1 (https://github.com/moment/moment: the formulas\' date words and layouts, taken from its locale files into web/src/components/database/formulaLocales.generated.ts and, for English and Korean, web/src/components/database/formulaLocales.ts)',
      text: text(join(web, 'vendor-licenses/moment-2.30.1.LICENSE')) },
    { name: '@primer/octicons 19.44.0 (https://github.com/primer/octicons: GitHub\'s mark, taken into web/src/components/startScreen/PraiseCard.tsx)',
      text: text(join(web, 'vendor-licenses/octicons-19.44.0.LICENSE')) },
    // Its files' notice gives their copyright lines; the license is Apache-2.0's text.
    { name: 'react-aria 3.52.1 (https://github.com/adobe/react-spectrum: the page hold under a layer on an iPhone or iPad, adapted in web/src/lib/preventPageScroll.ts)',
      text: `Copyright 2020 Adobe. All rights reserved.\nCopyright 2024 Adobe. All rights reserved.\n\n${text(join(web, 'vendor-licenses/react-aria-3.52.1.LICENSE'))}` },
    { name: 'lodash-es 4.18.1 (https://github.com/lodash/lodash: the character pattern formulas count text by, taken into web/src/components/database/formulaCharacters.ts)',
      text: text(join(web, 'vendor-licenses/lodash-es-4.18.1.LICENSE')) },
    { name: 'prismjs 1.30.0 (https://github.com/PrismJS/prism: the code block colors of its default and dark themes, taken into web/src/components/editor/codeTheme.css)',
      text: text(join(web, 'vendor-licenses/prismjs-1.30.0.LICENSE')) },
    // Its file's notice gives the copyright line; the license is Apache-2.0's text.
    { name: 'pdfjs-dist 6.3.289 (https://github.com/mozilla/pdf.js: the text layer rules of web/text_layer_builder.css, published in pdfjs-dist\'s web/pdf_viewer.css, taken into web/src/components/editor/EditorPdfTextLayer.module.css)',
      text: `Copyright 2014 Mozilla Foundation\n\n${text(join(web, 'vendor-licenses/pdfjs-dist-6.3.289.LICENSE'))}` },
    { name: 'V8 13.6.233.8 (https://chromium.googlesource.com/v8/v8: the FDLIBM and FreeBSD msun math of src/base/ieee754.cc — pow, exp, log, log10, log2 and cbrt — ported for the formulas into web/src/components/database/formulaMath.ts)',
      text: v8 },
  ]
}

// Code adapted from another project into the program's own Go source, as
// adaptedCode() lists the screens'; its license text is kept in
// web/vendor-licenses too, and the file it is in carries it at its head.
export function adaptedProgramCode() {
  const text = (path) => readFileSync(path, 'utf8').replace(/\r\n/g, '\n').trim()
  const v8 = v8Math()
  return [
    { name: 'linkifyjs 4.3.3 (https://github.com/nfrasser/linkifyjs: its scanner and parser states, ported to Go in internal/app/database_property_link_find.go to find a link in a URL value)',
      text: text(join(web, 'vendor-licenses/linkifyjs-4.3.3.LICENSE')) },
    { name: 'lodash-es 4.18.1 (https://github.com/lodash/lodash: the character pattern formulas count text by, followed in internal/app/database_formula_characters.go)',
      text: text(join(web, 'vendor-licenses/lodash-es-4.18.1.LICENSE')) },
    { name: 'moment 2.30.1 (https://github.com/moment/moment: the formulas\' English and Korean date words and layouts, taken into internal/app/database_formula_locale.go)',
      text: text(join(web, 'vendor-licenses/moment-2.30.1.LICENSE')) },
    { name: 'prismjs 1.30.0 (https://github.com/PrismJS/prism: its tokenizer, ported to Go in internal/app/code_colors.go, and its grammars and default theme\'s colors, taken into internal/app/code_colors.generated.json for the code of exported files)',
      text: text(join(web, 'vendor-licenses/prismjs-1.30.0.LICENSE')) },
    { name: 'V8 13.6.233.8 (https://chromium.googlesource.com/v8/v8: the FDLIBM and FreeBSD msun math of src/base/ieee754.cc — pow, exp, log, log10, log2 and cbrt — ported for the formulas to Go in internal/app/database_formula_math.go and internal/app/database_formula_math_logs.go)',
      text: v8 },
  ]
}

// What the program's own Go packages carry beside code: PDFium, which the
// go-pdfium module has as a WebAssembly file with no license but its own, the
// font the server draws with, the hands it writes signatures in and the letters
// of a PDF's Korean, Japanese and Chinese fonts; with the app platform (apps), the
// JavaScript engine the code it is handed runs in, built from QuickJS and the
// C library it is built with (internal/hostedjs/quickjs), which a build
// without apps leaves out.
export function carriedByProgram(apps = true) {
  const text = (path) => readFileSync(join(product, path), 'utf8').replace(/\r\n/g, '\n').trim()
  return [
    { name: 'PDFium chromium/8111 (https://pdfium.googlesource.com/pdfium: in github.com/klippa-app/go-pdfium, run by internal/pdfpages)', text: text('internal/pdfpages/PDFium-LICENSES.txt') },
    { name: 'Noto Sans KR 2.004 (https://github.com/notofonts/noto-cjk: internal/hangulfont)', text: text('internal/hangulfont/NotoSansKR-LICENSE.txt') },
    // The hands a typed signature is written in, each file as published, only packed.
    ...[['Caveat', 'caveat', 'Caveat'], ['Nanum Pen Script', 'nanumpenscript', 'NanumPenScript'], ['Yomogi', 'yomogi', 'Yomogi'], ['Long Cang', 'longcang', 'LongCang']]
      .map(([name, from, file]) => ({
        name: `${name} (https://github.com/google/fonts/tree/d50d12f162efc7bde4ce60f64b03949c56c9f317/ofl/${from}: leafen-drive/drive/signing/hands)`,
        text: text(`leafen-drive/drive/signing/hands/${file}-LICENSE.txt`),
      })),
    { name: `Adobe's CMap resources (https://github.com/adobe-type-tools/mapping-resources-pdf: Adobe-Korea1-UCS2, Adobe-Japan1-UCS2, Adobe-GB1-UCS2 and Adobe-CNS1-UCS2 as pdf.js packs them, written out into internal/filetext/pdfletters)`,
      text: text('internal/filetext/pdfletters/LICENSE') },
    ...(apps ? [{ name: 'QuickJS-ng 0.18.0 and wasi-libc (https://github.com/quickjs-ng/quickjs, https://github.com/WebAssembly/wasi-libc: internal/hostedjs/quickjs/quickjs.wasm, run by internal/hostedjs)', text: text('internal/hostedjs/quickjs/QuickJS-LICENSES.txt') }] : []),
  ]
}

// The program's two editions, each written to its file (checked with --check).
function generate() {
  // Each edition's build embeds its own file (web/notices*.go), so listing the
  // build needs the file there; a new one starts empty.
  for (const output of Object.values(outputs)) {
    if (existsSync(output)) continue
    if (check) {
      console.error(`${relative(product, output)} is missing; run node scripts/generate-third-party-notices.mjs`)
      process.exit(1)
    }
    writeFileSync(output, '')
  }

  // The desktop module builds the desktop apps, and the Docker image's server
  // is cmd/leafen. The libraries the Linux app's AppImage carries beside the
  // program have their own list in it (scripts/package-desktop-linux.mjs).
  const desktopPlatforms = [['darwin', 'arm64'], ['darwin', 'amd64'], ['windows', 'amd64'], ['windows', 'arm64'], ['linux', 'amd64'], ['linux', 'arm64']]
  const serverPlatforms = [['linux', 'amd64'], ['linux', 'arm64']]
  const programModules = (tags, extra = []) => {
    return goModules([
      ...[...desktopPlatforms.map(([goos, goarch]) => [goos, goarch, tags]), ...extra].map((platform) => [join(product, 'desktop'), '.', ...platform]),
      ...serverPlatforms.map(([goos, goarch]) => [product, './cmd/leafen', goos, goarch, tags]),
    ])
  }
  const embedded = { full: embeddedFiles(''), noapps: embeddedFiles('leafen_noapps') }
  const screens = section('Leafen\'s screens (JavaScript packages bundled into its web clients)', screenPackages())
  const screenData = section('Leafen\'s screens (data bundled into the web client)', bundledData(web))
  const screenFaces = section('Leafen\'s screens (fonts bundled into its web clients)', bundledFaces(web))
  const screenCode = section('Leafen\'s screens (code adapted from other projects into the web client)', adaptedCode())
  const programCarries = section('The Leafen program (the libraries and the fonts its Go packages carry)', carriedByProgram())
  const programCarriesNoApps = section('The Leafen program (a library, the fonts and the letters\' tables its Go packages carry)', carriedByProgram(false))
  const programCode = section('The Leafen program (code adapted from other projects into its Go source)', adaptedProgramCode())
  const appendix = apacheAppendix()
  const about = aboutLines()
  const notices = {
    // Leafen is one program: its desktop apps (the desktop module's main) and its Docker image (cmd/leafen).
    full: [
      'Third-party software notices for Leafen',
      '',
      ...about,
      '',
      screens,
      '',
      screenData,
      '',
      screenFaces,
      '',
      screenCode,
      '',
      section('The Leafen program — its desktop apps and its Docker image (Go modules)',
        programModules('')),
      '',
      programCode,
      '',
      programCarries,
      '',
      section('Leafen\'s built-in apps (libraries in their screens, inside the program)', builtinAppLibraries(embedded.full)),
      '',
      section('Leafen\'s office (libraries of its editors, inside the program)', officeEngineLibraries(embedded.full)),
      '',
      section('Leafen\'s file preview (libraries in its screen, inside the program)', filePreviewLibraries(embedded.full)),
      '',
      section('Leafen\'s service screens (libraries their screens carry, inside the program)', serviceWebLibraries()),
      '',
      appendix,
    ].join('\n') + '\n',
    // The program without the app platform: the Mac App Store's edition and
    // any build tagged leafen_noapps. It carries no app
    // runtime and, of the built-in apps, only the PDF reader its file preview
    // draws with; the office and its editors it carries whole.
    noapps: [
      'Third-party software notices for Leafen without the app platform',
      '',
      ...about,
      '',
      screens,
      '',
      screenData,
      '',
      screenFaces,
      '',
      screenCode,
      '',
      section('The Leafen program without the app platform — its Mac App Store edition and any build tagged leafen_noapps (Go modules)',
        programModules('leafen_noapps', [['darwin', 'arm64', 'appstore,leafen_noapps'], ['darwin', 'amd64', 'appstore,leafen_noapps']])),
      '',
      programCode,
      '',
      programCarriesNoApps,
      '',
      section('Leafen\'s built-in apps (the libraries of their screens this edition carries, inside the program)', builtinAppLibraries(embedded.noapps)),
      '',
      section('Leafen\'s office (libraries of its editors, inside the program)', officeEngineLibraries(embedded.noapps)),
      '',
      section('Leafen\'s file preview (libraries in its screen, inside the program)', filePreviewLibraries(embedded.noapps)),
      '',
      section('Leafen\'s service screens (libraries their screens carry, inside the program)', serviceWebLibraries()),
      '',
      appendix,
    ].join('\n') + '\n',
  }

  if (problems.length) {
    console.error(problems.join('\n'))
    process.exit(1)
  }
  for (const [edition, output] of Object.entries(outputs)) {
    if (!check) {
      writeFileSync(output, notices[edition])
    } else if (!existsSync(output) || readFileSync(output, 'utf8') !== notices[edition]) {
      console.error(`${relative(product, output)} is stale; run node scripts/generate-third-party-notices.mjs`)
      process.exitCode = 1
    }
  }
}

// Run as a script (a path through a link included), not imported for its parts.
if (runDirectly(import.meta.url)) generate()
