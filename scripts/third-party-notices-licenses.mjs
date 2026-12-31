// The license texts Leafen's third-party notices are made of
// (scripts/generate-third-party-notices.mjs, which writes the program's two
// editions): a package's or a module's license read from where it is
// installed, a license named by its words or stopped to be reviewed, the
// npm packages a web app's lock file installs and the Go modules a build
// links, the notices' sections, what they say first and their appendix. A
// build that composes an edition of its own — the phone apps', from what
// each app carries — takes them from here.
import { execFileSync } from 'node:child_process'
import { existsSync, readFileSync, readdirSync, realpathSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const web = join(product, 'web')
export const ownModule = 'leafen.org/leafen'
export const licenseFile = /^(licen[cs]e|copying|notice|patents)([._-][a-z0-9.]+)?$/i


// The license a text grants, by its words; anything else is reviewed first.
export function licenseOf(original) {
  const text = original.replace(/\s+/g, ' ')
  if (/Apache License\s+Version 2\.0/i.test(text)) return 'Apache-2.0'
  if (/Licensed under the Apache License,? Version 2\.0/i.test(text)) return 'Apache-2.0 (its text in the appendix)'
  if (/Mozilla Public License,? (version|v\.?)?\s*2\.0/i.test(text)) return 'MPL-2.0'
  // elkjs (in Mermaid 12) is offered under EPL-2.0 or GPL-3.0-or-later; its file holds the EPL's text.
  if (/Eclipse Public License - v 2\.0/i.test(text)) return 'EPL-2.0'
  if (/SIL OPEN FONT LICENSE Version 1\.1/i.test(text)) return 'OFL-1.1'
  if (/Blue Oak Model License/i.test(text)) return 'BlueOak-1.0.0'
  if (/Permission is hereby granted, free of charge|Licensed under the MIT license/i.test(text)) return 'MIT'
  if (/Permission to use, copy, modify, (and\/or|and) distribute this software for any purpose/i.test(text)) return 'ISC-like'
  if (/Redistribution and use in source and binary forms/i.test(text)) return 'BSD'
  if (/This is free and unencumbered software released into the public domain/i.test(text)) return 'Unlicense'
  if (/Creative Commons (Legal Code|Zero|CC0)|^CC0 1\.0 Universal/i.test(text)) return 'CC0-1.0'
  if (/The author disclaims copyright to this source code|has been dedicated to the public\s+domain/i.test(text)) return 'public domain'
  if (/Additional IP Rights Grant \(Patents\)/i.test(text)) return 'patent grant'
  // rhwp 0.9.2's image crates (zune-jpeg, jpeg-encoder) carry the zlib license and the IJG terms beside MIT and Apache-2.0.
  if (/Permission is granted to anyone to use this software for any purpose, including commercial applications, and to alter it and redistribute it freely/i.test(text)) return 'Zlib'
  if (/\bIJG License\b|Independent JPEG Group/i.test(text)) return 'IJG'
  // rhwp 0.9.2's math font (Latin Modern Math): the GUST Font License, which is the LPPL with a clause, and the LPPL's own text.
  if (/GUST Font License/i.test(text)) return 'GUST Font License (LPPL-1.3c)'
  if (/The LaTeX Project Public License/i.test(text) && /LPPL Version 1\.3c/i.test(text)) return 'LPPL-1.3c'
  // A fork's short NOTICE that names its original's license (rhwp's hayro forks), its license texts beside it.
  if (/\bLicense: (?:Apache-2\.0|MIT)(?: OR (?:Apache-2\.0|MIT))?\b/.test(text) && text.length < 4000) return 'notice'
  if (/^\s*(Copyright|This product includes|[A-Za-z0-9 .,-]+ Copyright)/i.test(text) && text.length < 4000) return 'notice'
  return ''
}

export const problems = []

export function readLicenses(directory, label) {
  try {
    return licenseTexts(directory, label)
  } catch (error) {
    problems.push(error.message)
    return ''
  }
}

// headOf is the comment a source file begins with, without its marks.
function headOf(path) {
  const lines = readFileSync(path, 'utf8').replace(/\r\n/g, '\n').split('\n').filter((line) => !/^"use strict";?$/.test(line))
  const end = lines.findIndex((line) => !line.startsWith('//'))
  return lines.slice(0, end).map((line) => line.replace(/^\/\/ ?/, '')).join('\n').trim()
}

function licenseTexts(directory, label) {
  // A logo's license covers artwork Leafen doesn't ship; a source file named
  // so (tailscale.com's license_test.go) is code.
  const files = readdirSync(directory).filter((name) => licenseFile.test(name) && !/logo/i.test(name) && !/\.(go|js|mjs|ts|py|rs|c|h)$/i.test(name)).sort()
  const texts = files.map((name) => readFileSync(join(directory, name), 'utf8').replace(/\r\n/g, '\n').trim())
  // A few packages keep their license in their README's License section.
  const readme = readdirSync(directory).find((name) => /^readme(\.md)?$/i.test(name))
  if (!texts.length && readme) {
    const section = readFileSync(join(directory, readme), 'utf8').replace(/\r\n/g, '\n').match(/^#+ *Licen[cs]e *\n([\s\S]*?)(?=\n#+ |(?![\s\S]))/im)?.[1]?.trim()
    if (section && licenseOf(section) && licenseOf(section) !== 'notice') texts.push(section)
  }
  // Protobuf-ES keeps its two at the head of its source: its own, and the
  // one of the code it has from Google's.
  if (!texts.length && directory.replaceAll('\\', '/').endsWith('/@bufbuild/protobuf')) {
    for (const name of ['dist/cjs/index.js', 'dist/cjs/google/varint.js']) texts.push(headOf(join(directory, name)))
  }
  const kinds = texts.map(licenseOf)
  if (!texts.length) throw new Error(`no license file: ${label}`)
  const unknown = kinds.findIndex((kind) => !kind)
  if (unknown >= 0) throw new Error(`review the license of ${label} (${files[unknown]})`)
  if (!kinds.some((kind) => kind !== 'notice' && kind !== 'patent grant')) throw new Error(`no license text, only notices: ${label}`)
  return texts.join('\n\n')
}


// The bundled web packages: every package the screens' dependencies need.
// The npm packages a lock file installs at a root, with their licenses,
// leaving out those already listed (by name and version).
export function npmPackages(root, listed = new Map()) {
  const lock = JSON.parse(readFileSync(join(root, 'package-lock.json'), 'utf8'))
  const located = (name, parent) => {
    for (;;) {
      const path = `${parent ? `${parent}/` : ''}node_modules/${name}`
      if (lock.packages[path]) return path
      if (!parent) return ''
      const index = parent.lastIndexOf('/node_modules/')
      parent = index < 0 ? '' : parent.slice(0, index)
    }
  }
  const seen = new Set()
  // pdf.js draws in Node with @napi-rs/canvas; the screens draw on the
  // browser's own canvas, so it and its builds aren't shipped.
  const nodeOnly = new Set(['node_modules/@napi-rs/canvas'])
  const visit = (path) => {
    if (!path || seen.has(path) || nodeOnly.has(path)) return
    seen.add(path)
    const entry = lock.packages[path]
    for (const name of [...Object.keys(entry.dependencies ?? {}), ...Object.keys(entry.optionalDependencies ?? {})]) visit(located(name, path))
  }
  for (const name of Object.keys(lock.packages[''].dependencies ?? {})) {
    const path = located(name, '')
    if (!path) throw new Error(`missing locked dependency: ${name}`)
    visit(path)
  }
  const entries = []
  for (const path of [...seen].sort()) {
    const locked = `${lock.packages[path].name ?? path.slice(path.lastIndexOf('node_modules/') + 'node_modules/'.length)} ${lock.packages[path].version}`
    if (listed.has(locked)) continue
    const directory = join(root, path)
    // Optional packages for other platforms aren't installed or shipped.
    if (!existsSync(directory)) {
      if (lock.packages[path].optional) continue
      const app = relative(product, root)
      throw new Error(`not installed: ${app}/${path} (npm --prefix ${app} ci --ignore-scripts)`)
    }
    const pkg = JSON.parse(readFileSync(join(directory, 'package.json'), 'utf8'))
    if (pkg.version !== lock.packages[path].version) throw new Error(`installed version differs from the lock: ${pkg.name}`)
    let text = ''
    // The client-only 0.0.1 tarball declares MIT and leaves its LICENSE out:
    // the upstream React repository's (v19.2.4) stands in.
    if (pkg.name === 'client-only' && pkg.version === '0.0.1') text = readFileSync(join(web, 'vendor-licenses/client-only-0.0.1.LICENSE'), 'utf8').trim()
    // @wailsio/runtime declares MIT and leaves its LICENSE out: the Wails
    // repository's (v3.1.0) stands in.
    else if (pkg.name === '@wailsio/runtime' && pkg.version === '3.1.0') text = readFileSync(join(web, 'vendor-licenses/wailsio-runtime-3.1.0.LICENSE'), 'utf8').trim()
    else if (existsSync(join(root, 'vendor-licenses', `${pkg.name.replace(/^@/u, '').replace('/', '__')}-${pkg.version}.LICENSE`))) {
      text = readFileSync(join(root, 'vendor-licenses', `${pkg.name.replace(/^@/u, '').replace('/', '__')}-${pkg.version}.LICENSE`), 'utf8').trim()
    } else text = readLicenses(directory, `${pkg.name} ${pkg.version}`)
    // DOMPurify keeps its copyright line in its build.
    if (pkg.name === 'dompurify') text = `${readFileSync(join(directory, 'dist/purify.es.mjs'), 'utf8').split('\n')[0]}\n\n${text}`
    entries.push({ name: `${pkg.name} ${pkg.version}`, text })
    // The PDF pages load pdfjs-dist's legacy build, which carries core-js's
    // newer JavaScript methods inside it for browsers without them, at the
    // release its store names; that release's license is kept in
    // web/vendor-licenses (3.51.0's: core-js 3.50.0's text, the same terms).
    if (pkg.name === 'pdfjs-dist') {
      const coreJs = readFileSync(join(directory, 'legacy/build/pdf.mjs'), 'utf8').match(/__core-js_shared__[\s\S]{0,300}?version: '([\d.]+)'/u)?.[1]
      const license = join(web, `vendor-licenses/core-js-${coreJs}.LICENSE`)
      if (!coreJs || !existsSync(license)) problems.push(`pdfjs-dist ${pkg.version}: keep the license of the core-js its legacy build carries in web/vendor-licenses`)
      else entries.push({ name: `core-js ${coreJs} (inside pdfjs-dist ${pkg.version}'s legacy build)`, text: readFileSync(license, 'utf8').trim() })
      // And what unpacks its scanned pictures with no WebAssembly, two scripts
      // made from others' code (web/scripts/pdf-picture-scripts.mjs).
      for (const [name, files] of [['OpenJPEG', ['LICENSE_PDFJS_OPENJPEG', 'LICENSE_OPENJPEG']], ['PDFium\'s JBIG2 decoder', ['LICENSE_PDFJS_JBIG2', 'LICENSE_JBIG2']]]) {
        entries.push({ name: `${name} (inside pdfjs-dist ${pkg.version}'s wasm folder)`, text: files.map((file) => readFileSync(join(directory, 'wasm', file), 'utf8').trim()).join('\n\n') })
      }
    }
  }
  return entries
}

// The Go modules linked into the builds, each a folder, a package pattern,
// its platforms and build tags, and the overlay its build reads, if any. A
// module go.mod replaces is listed as what is built: another project's module
// under its own path and version, with the one it stands in for beside it
// (LiveKit's forks of two pion modules), or Leafen's copy in the repository.
// A linked package that keeps a license of its own between it and its module's
// root — code a module carries from another project, as go-keyring 0.2.7 took
// shellescape in — has that text after the module's. go names folders as PWD
// does, so it is given the folder's path with every link followed, as this
// module's own is: from a shell in a linked folder the path of a copy climbed
// out of the repository.
export function goModules(builds) {
  const modules = new Map()
  const packages = new Map()
  for (const [folder, pattern, goos, goarch, tags, overlay] of builds) {
    const cwd = realpathSync(folder)
    const listed = execFileSync('go', ['list', '-deps', ...(tags ? ['-tags', tags] : []), ...(overlay ? ['-overlay', overlay] : []), '-f',
      '{{.Dir}}\t{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}\t{{with .Replace}}{{.Path}}\t{{.Dir}}\t{{.Version}}{{end}}{{end}}', pattern], {
      cwd, encoding: 'utf8', maxBuffer: 64 << 20,
      env: { ...process.env, PWD: cwd, GOOS: goos, GOARCH: goarch, CGO_ENABLED: '1', GOFLAGS: '-mod=readonly' },
    })
    for (const line of listed.split('\n')) {
      const [packageDirectory, path, version, directory, replacement, replacedDirectory, replacedVersion] = line.split('\t')
      if (!path || path === ownModule || path.startsWith(`${ownModule}/`)) continue
      const copy = replacement && (replacement.startsWith('.') || replacement.startsWith('/'))
      const name = copy ? `${path} (Leafen's modified copy, ${relative(product, replacedDirectory)})`
        : replacement ? `${replacement} ${replacedVersion} (built in place of ${path} ${version})` : `${path} ${version}`
      modules.set(name, replacedDirectory || directory)
      if (!packages.has(name)) packages.set(name, new Set())
      packages.get(name).add(packageDirectory)
    }
  }
  return [...modules].sort(([left], [right]) => left.localeCompare(right))
    .map(([name, directory]) => {
      const own = readLicenses(directory, name)
      return { name, text: [own, ...carriedLicenses(directory, packages.get(name), name, own)].join('\n\n') }
    })
}

// The license texts kept in the folders from each package up to, not
// including, its module's root, each under the folder it covers.
function carriedLicenses(root, packageDirectories, label, own) {
  const folders = new Set()
  for (let directory of packageDirectories) {
    while (directory && directory !== root && relative(root, directory) && !relative(root, directory).startsWith('..')) {
      folders.add(directory)
      directory = dirname(directory)
    }
  }
  return [...folders].sort().flatMap((folder) => {
    if (!readdirSync(folder).some((name) => licenseFile.test(name) && !/logo/i.test(name) && !/\.(go|js|mjs|ts|py|rs|c|h)$/i.test(name))) return []
    const text = readLicenses(folder, `${label} ${relative(root, folder)}`)
    return text && text !== own ? [`${relative(root, folder)}:\n\n${text}`] : []
  })
}

// Packages under the same license text are listed together.
export function section(title, entries) {
  const groups = new Map()
  for (const { name, text } of entries) groups.set(text, [...(groups.get(text) ?? []), name])
  return `${'='.repeat(72)}\n${title}\n${'='.repeat(72)}\n\n` +
    [...groups].map(([text, names]) => `${names.join('\n')}\n\n${text}`).join(`\n\n${'-'.repeat(72)}\n\n`)
}


// The Apache License's text, which the entries that name it refer to.
export function apacheAppendix() {
  return section('Appendix: the Apache License, Version 2.0, which the entries above that name it refer to',
    [{ name: 'Apache License, Version 2.0', text: readFileSync(join(product, 'sdk/app/LICENSE'), 'utf8').trim() }])
}

// What the notices say first: Leafen's license, then what an edition carries
// that its entries don't say — the documents' screens' changes to packages
// they bundle, the modified Go module and the device country data, each
// where the edition carries it (the program carries all three).
export function aboutLines({ documentsScreens = true, ygo = true, deviceCountries = true } = {}) {
  return [
    'Leafen is licensed under AGPL-3.0-only. It is distributed with the software',
    'below, each under its own license, listed with the license text it comes',
    ...(documentsScreens ? [
      'with. Leafen batches DOM selection snapshots in the bundled @tiptap/react',
      'contentDOM attachment helper; DOMPurify is used under its Apache-2.0 option.',
    ] : ['with.']),
    ...(ygo ? [
      'The Go modules github.com/reearth/ygo and github.com/benbjohnson/litestream are',
      'Leafen\'s modified copies; the changes are listed in the LEAFEN_UPSTREAM.md of',
      'third_party/ygo and third_party/litestream of Leafen\'s source.',
    ] : []),
    ...(deviceCountries ? [
      'A device\'s country comes from DB-IP\'s IP to Country Lite (https://db-ip.com),',
      'under CC BY 4.0 (https://creativecommons.org/licenses/by/4.0/): IP Geolocation',
      'by DB-IP.',
    ] : []),
  ]
}
