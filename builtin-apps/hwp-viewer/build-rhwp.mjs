#!/usr/bin/env node
// Puts rhwp into the office's Hangul engine package (this folder's ui/vendor):
// @rhwp/core's glue and @rhwp/editor as published, and rhwp-studio built from
// its source at the same tag with the WebAssembly built there too, as
// @rhwp/core's is but with the crates build-rhwp-wasm.mjs raises, keeping
// stable file names (so the viewer and the editor share one module) and
// leaving out the service worker, the sample documents, the CanvasKit
// renderer, the fonts the app doesn't list and the studio's AI helper. Needs git, npm, the network
// and what build-rhwp-wasm.mjs needs.
//
//	node builtin-apps/hwp-viewer/build-rhwp.mjs <work folder>
import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { constants, zstdCompressSync, zstdDecompressSync } from 'node:zlib'
import { typeAtCaret } from './build-rhwp-caret.mjs'
import { measureAtRest } from './build-rhwp-typing.mjs'
import { buildWasm, raised } from './build-rhwp-wasm.mjs'

const version = '0.9.2'
const here = dirname(fileURLToPath(import.meta.url))
const app = resolve(here, 'ui/vendor')
const work = resolve(process.argv[2] ?? '')
if (!process.argv[2]) throw new Error('Name a work folder.')
// The fonts the HWP fallbacks name (all SIL OFL 1.1), and since 0.9 the old Hangul one,
// which the studio asks for as it opens any document (Source Han Serif K's subset).
const fonts = ['NotoSansKR-Regular', 'NotoSansKR-Bold', 'NotoSansKR-ExtraLight', 'NotoSerifKR-Regular', 'NotoSerifKR-Bold',
  'NanumGothic-Regular', 'NanumGothic-Bold', 'NanumMyeongjo-Regular', 'NanumMyeongjo-Bold', 'Pretendard-Regular', 'Pretendard-Bold',
  'GowunBatang-Regular', 'GowunDodum-Regular', 'RHWPOldHangul-Regular']
// The studio's AI helper talks to AI providers from the page; Leafen's
// agents come in through its own connections instead, so the helper is
// built out (RHWP_WITHOUT_AI) and its SDK isn't even installed.
const leftOut = ['@anthropic-ai/sdk']
const run = (command, args, cwd, env = {}) => execFileSync(command, args, { cwd, stdio: 'inherit', env: { ...process.env, ...env } })

// Replaces one piece of a source file, stopping when it isn't there (the
// studio changed: carry the change over by hand).
function patch(file, from, to) {
  const text = readFileSync(file, 'utf8')
  if (text.includes(to)) return
  if (!text.includes(from)) throw new Error(`${file} no longer holds ${JSON.stringify(from)}: carry Leafen's change over by hand`)
  writeFileSync(file, text.replace(from, to))
}

// Takes packages out of the studio's install: out of its package.json and,
// with what only they need, out of its lockfile, so npm ci doesn't fetch
// them. A package anything else still names stays.
function withoutPackages(folder, names) {
  const manifest = JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8'))
  const lock = JSON.parse(readFileSync(join(folder, 'package-lock.json'), 'utf8'))
  const fields = ['dependencies', 'devDependencies', 'optionalDependencies', 'peerDependencies']
  const name = (path) => path.slice(path.lastIndexOf('node_modules/') + 'node_modules/'.length)
  for (const each of names) {
    for (const field of fields) {
      delete manifest[field]?.[each]
      delete lock.packages['']?.[field]?.[each]
    }
  }
  let gone = Object.keys(lock.packages).filter((path) => path && names.includes(name(path)))
  while (gone.length) {
    const wanted = new Set()
    for (const path of gone) for (const field of fields) Object.keys(lock.packages[path]?.[field] ?? {}).forEach((each) => wanted.add(each))
    for (const path of gone) delete lock.packages[path]
    const named = new Set(Object.values(lock.packages).flatMap((entry) => fields.flatMap((field) => Object.keys(entry[field] ?? {}))))
    gone = Object.keys(lock.packages).filter((path) => path && wanted.has(name(path)) && !named.has(name(path)))
  }
  writeFileSync(join(folder, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`)
  writeFileSync(join(folder, 'package-lock.json'), `${JSON.stringify(lock, null, 2)}\n`)
}

mkdirSync(work, { recursive: true })
for (const name of ['core', 'editor']) {
  if (!existsSync(join(work, name))) {
    run('npm', ['pack', `@rhwp/${name}@${version}`, '--silent'], work)
    mkdirSync(join(work, name))
    run('tar', ['-xzf', `rhwp-${name}-${version}.tgz`, '-C', name], work)
  }
}
const source = join(work, 'rhwp')
if (!existsSync(source)) {
  run('git', ['clone', '-q', '--depth', '1', '--branch', `v${version}`, '--filter=blob:none', '--sparse', 'https://github.com/edwardkim/rhwp.git', source], work)
  run('git', ['sparse-checkout', 'set', 'rhwp-studio', 'rhwp-shared', 'npm/editor', 'scripts', 'assets/fonts', 'src', 'crates', 'vendor', 'tools', 'bindings', 'saved'], source)
}
// The studio takes the WebAssembly build from ../pkg, built here from the
// tag's source with @rhwp/core's glue.
buildWasm(source, join(work, 'core/package/rhwp.js'))
const studio = join(source, 'rhwp-studio')
// Leafen's change: a host's notifySaved with a new file name (an HWP saved
// as HWPX, a copy kept) also refreshes the status line, which kept the old
// name until the file was opened again.
patch(join(studio, 'src/main.ts'), '  if (fileName) wasm.fileName = fileName;\n',
  '  if (fileName) {\n    wasm.fileName = fileName;\n    commandServices.refreshDocumentStatus();\n  }\n')
// Leafen's other changes, for a frame with no origin, which opens no window
// or print dialog and downloads nothing: where the page's bridge offers
// window.leafenHost (studio-bridge.js), the studio lays its print and its
// PDF out in the bridge's surface, whose print hands the pages to the app,
// and its print goes straight to that (Leafen's print window previews it);
// its downloads go to the app; its Save is the app's; and "save as"
// downloads under the name just chosen instead of asking it a second time.
const surface = join(studio, 'src/command/print-surface.ts')
patch(surface, 'export class PrintPreviewBlockedError extends Error {',
  `// Leafen: the bridge's surface (leafen-bridge.js), in a frame with no origin.
type LeafenPrintSurface = PrintSurface & PrintPreviewSurface;
function leafenPrintSurface(preview: boolean): LeafenPrintSurface | null {
  const host = (globalThis as { leafenHost?: { printSurface(preview: boolean): LeafenPrintSurface } }).leafenHost;
  return host ? host.printSurface(preview) : null;
}

export class PrintPreviewBlockedError extends Error {`)
patch(surface, '): Promise<PrintSurface> {\n  const hostDocument',
  '): Promise<PrintSurface> {\n  const leafen = leafenPrintSurface(false);\n  if (leafen) return leafen;\n  const hostDocument')
patch(surface, '): Promise<PrintPreviewSurface> {\n  const hostWindow',
  '): Promise<PrintPreviewSurface> {\n  const leafen = leafenPrintSurface(true);\n  if (leafen) return Promise.resolve(leafen);\n  const hostWindow')
const commands = join(studio, 'src/command/commands/file.ts')
patch(commands, "    await waitForPrintSurfaceReady(surface);\n    if (statusEl) statusEl.textContent = printReadyText('print');\n",
  `    await waitForPrintSurfaceReady(surface);
    if ((globalThis as { leafenHost?: unknown }).leafenHost) {
      const title = document.title;
      document.title = pdfPrintTitle(wasm.fileName);
      surface.window.print();
      document.title = title;
    }
    if (statusEl) statusEl.textContent = printReadyText('print');
`)
patch(commands, 'function downloadBlob(blob: Blob, fileName: string): void {\n',
  `function downloadBlob(blob: Blob, fileName: string): void {
  const leafen = (globalThis as { leafenHost?: { download(blob: Blob, fileName: string): void } }).leafenHost;
  if (leafen) {
    leafen.download(blob, fileName);
    return;
  }
`)
patch(commands, '    async execute(services) {\n      await saveCurrentDocument(services);\n',
  `    async execute(services) {
      const leafen = (globalThis as { leafenHost?: { save(): void } }).leafenHost;
      if (leafen) return leafen.save();
      await saveCurrentDocument(services);
`)
patch(commands, '    const downloadName = await promptFallbackName(saveName, format);\n',
  '    const downloadName = (globalThis as { leafenHost?: unknown }).leafenHost ? saveName : await promptFallbackName(saveName, format);\n')
// The app opens the studio in its embed profile (?chrome=embed), where the
// host holds the one document: no new document, File > Open or recent
// documents, no Edit > Compare (it loads the other document into the
// editor), and a dropped document file or a draft to restore opens nothing,
// so the app's Save can only write the page's own document back. The profile
// also drops the studio's own save, print and exports, which would only reach
// the device; where the bridge hands those to the app (window.leafenHost)
// they stay, as Save then is the app's and the rest go through Leafen.
patch(join(studio, 'src/ui/chrome-mode.ts'), "  'file:clear-recent',\n  'file:save',\n  'file:save-as',\n  'file:save-as-hwp',\n  'file:save-as-hwpx',\n  'file:export-html',\n  'file:export-doc',\n  'file:print-to-pdf',\n  'file:print',\n];\n",
  `  'file:clear-recent',
  // Leafen: kept where the page's bridge hands them to the host (leafen-bridge.js).
  ...((globalThis as { leafenHost?: unknown }).leafenHost ? [] : [
    'file:save',
    'file:save-as',
    'file:save-as-hwp',
    'file:save-as-hwpx',
    'file:export-html',
    'file:export-doc',
    'file:print-to-pdf',
    'file:print',
  ]),
];
`)
// And the studio's alert, confirm and prompt, which say nothing in such a
// frame (no allow-modals), show as its own dialogs there (studio-dialogs.ts):
// alert wherever it is called, confirm and prompt where the studio now waits
// for the answer.
cpSync(join(here, 'studio-dialogs.ts'), join(studio, 'src/ui/leafen-dialogs.ts'))
patch(join(studio, 'src/main.ts'), "import { MODAL_DIALOG_CLOSED_EVENT } from '@/ui/dialog';\n",
  "import { MODAL_DIALOG_CLOSED_EVENT } from '@/ui/dialog';\nimport '@/ui/leafen-dialogs';\n")
const asks = (file, names, changes) => {
  const path = join(studio, 'src/ui', file)
  patch(path, "import { t } from '../i18n/index.ts';\n", `import { t } from '../i18n/index.ts';\nimport { ${names} } from './leafen-dialogs';\n`)
  for (const [from, to] of changes) patch(path, from, to)
}
asks('style-dialog.ts', 'ask', [
  ['  private handleDelete(): void {\n', '  private async handleDelete(): Promise<void> {\n'],
  ["    if (!confirm(t('dialog.style.handleDelete.message.x2fd130', { p1: style.name }))) return;\n",
    "    if (!await ask(t('dialog.style.handleDelete.message.x2fd130', { p1: style.name }))) return;\n"],
])
asks('bookmark-dialog.ts', 'ask, askText', [
  ['  private doDelete(): void {\n', '  private async doDelete(): Promise<void> {\n'],
  ["    if (!confirm(t('dialog.bookmark.doDelete.message', { p1: bm.name }))) return;\n",
    "    if (!await ask(t('dialog.bookmark.doDelete.message', { p1: bm.name }))) return;\n"],
  ['  private doRename(): void {\n', '  private async doRename(): Promise<void> {\n'],
  ["    const newName = prompt('새 책갈피 이름:', bm.name);\n", "    const newName = await askText('새 책갈피 이름:', bm.name);\n"],
])
asks('history-dialog.ts', 'ask', [
  ["    if (!window.confirm(t('dialog.history.onClearAll.message'))) return;\n", "    if (!await ask(t('dialog.history.onClearAll.message'))) return;\n"],
])
asks('font-set-dialog.ts', 'ask', [
  ['  private onDelete(): void {\n', '  private async onDelete(): Promise<void> {\n'],
  ["    if (confirm(t('dialog.fontSet.onDelete.message', { p1: fs.name }))) {\n", "    if (await ask(t('dialog.fontSet.onDelete.message', { p1: fs.name }))) {\n"],
])
// Any other confirm or prompt would still say nothing there: stop, so it is
// carried over too. Only those of what the app's embed profile drops stay
// (Compare, and clearing the recent documents).
const dropped = ['const ok = window.confirm(', "if (!confirm(t('command.file.execute.message.xb74439'))) return;"]
for (const file of readdirSync(join(studio, 'src'), { recursive: true })) {
  if (!/\.tsx?$/u.test(file) || file.startsWith('dev') || file.endsWith('leafen-dialogs.ts')) continue
  for (const line of readFileSync(join(studio, 'src', file), 'utf8').split('\n').map((text) => text.trim())) {
    if (line.startsWith('*') || line.startsWith('//') || dropped.includes(line)) continue
    if (/(?<![\w$.])(?:window\.)?(?:confirm|prompt)\(/u.test(line)) throw new Error(`src/${file} asks through the browser: ${line}`)
  }
}
// The studio gives each font it loads to document.fonts, and writes a
// @font-face line beside it that reads the same bytes again from a blob:
// address. An app's frame takes its fonts from the app's own files, so each
// line was refused with an error in the console. The font in document.fonts
// already draws its name everywhere in the page, so no line is written, nor
// the second copy of the bytes made.
const fontLoader = join(studio, 'src/core/font-loader.ts')
patch(fontLoader, 'const resource = { bytes, cssUrl: URL.createObjectURL(new Blob([bytes])) };', "const resource = { bytes, cssUrl: '' };")
patch(fontLoader, 'if (!resource || !loadedFontFaceKeys.has(fontFaceKey(f))) return [];',
  'if (!resource?.cssUrl || !loadedFontFaceKeys.has(fontFaceKey(f))) return [];')
// What is typed or pasted goes in where the caret is beside a picture or an
// equation in the text.
typeAtCaret(studio, patch)
measureAtRest(studio, patch)
withoutPackages(studio, leftOut)
run('npm', ['ci', '--ignore-scripts', '--no-audit', '--no-fund'], studio)
writeFileSync(join(studio, 'leafen.vite.config.ts'), `import original from './vite.config';
// Relative paths, stable asset names and no service worker, for a frame under Leafen.
// The workers' builds keep the same names, so a worker's WebAssembly is the page's one file.
const plugins = (original.plugins ?? []).flat().filter((plugin) => !String(plugin?.name ?? '').startsWith('vite-plugin-pwa'));
const output = { assetFileNames: 'assets/[name][extname]', chunkFileNames: 'assets/[name].js', entryFileNames: 'assets/[name].js' };
const worker = { ...(original.worker ?? {}), rollupOptions: { output }, rolldownOptions: { output } };
export default { ...original, plugins, base: './', worker, build: { ...(original.build ?? {}), rollupOptions: { output }, rolldownOptions: { ...(original.build?.rolldownOptions ?? {}), output } } };
`)
// rhwp's own type check (tsc) isn't run here: it would check the AI helper
// this build leaves out, whose SDK isn't installed, and it writes no file.
run('npx', ['vite', 'build', '--config', 'leafen.vite.config.ts'], studio,
  { RHWP_WITHOUT_HWPCTRL: '1', RHWP_WITHOUT_AI: '1', RHWP_DISABLE_EXTERNAL_WEBFONTS: '1' })

const dist = join(studio, 'dist')
for (const each of leftOut) {
  const named = readdirSync(join(dist, 'assets')).filter((entry) => entry.endsWith('.js') && readFileSync(join(dist, 'assets', entry), 'utf8').includes(each))
  if (named.length) throw new Error(`${named.join(', ')} still name ${each}`)
}
// The version this one replaces goes.
for (const entry of readdirSync(app)) {
  if (/^rhwp-(core|editor|studio)-/u.test(entry) && !entry.endsWith(`-${version}`)) rmSync(join(app, entry), { recursive: true })
}
const target = join(app, `rhwp-studio-${version}`)
rmSync(target, { recursive: true, force: true })
mkdirSync(target, { recursive: true })
for (const entry of readdirSync(dist)) {
  if (['samples', 'fonts', 'sw.js', 'registerSW.js', 'manifest.webmanifest', 'rhwp.js', 'rhwp.d.ts', 'rhwp_bg.wasm.d.ts'].includes(entry) || entry.startsWith('workbox-')) continue
  cpSync(join(dist, entry), join(target, entry), { recursive: true })
}
for (const entry of readdirSync(join(target, 'assets'))) {
  if (entry.startsWith('canvaskit')) rmSync(join(target, 'assets', entry))
}
mkdirSync(join(target, 'fonts'))
for (const font of fonts) cpSync(join(dist, 'fonts', `${font}.woff2`), join(target, 'fonts', `${font}.woff2`))
cpSync(join(source, 'assets/fonts/FONTS.md'), join(target, 'fonts/FONTS.md'))
cpSync(join(source, 'assets/fonts/SourceHanSerifK-OFL.txt'), join(target, 'fonts/LICENSE-OFL-1.1.txt'))
// Leafen's formula font with its license, made from the tag's Latin Modern Math (formula-font/build-formula-font.py).
for (const file of ['LeafenFormula.woff2', 'LICENSE-GUST.txt', 'MANIFEST-LeafenFormula.txt']) cpSync(join(here, 'formula-font', file), join(target, 'fonts', file))
// The bridge first, so the studio takes the app's handshake in a frame with no origin; then what
// draws a formula's letters (studio-formulas.js), and what the office's menus, drawn over the
// studio in place of its own, ask of it (studio-menus.js).
const scripts = ['bridge', 'formulas', 'menus']
for (const script of scripts) cpSync(join(here, `studio-${script}.js`), join(target, `leafen-${script}.js`))
const page = join(target, 'index.html')
writeFileSync(page, readFileSync(page, 'utf8').replace('<head>\n', `<head>\n${scripts.map((script) => `  <script src="./leafen-${script}.js"></script>\n`).join('')}`))
cpSync(join(source, 'LICENSE'), join(target, 'LICENSE'))
// Its lists of crates name the raised ones' versions.
const withRaised = (from, to) => {
  let crates = readFileSync(from, 'utf8')
  for (const [crate, release] of raised) {
    const row = new RegExp(`^\\| ${crate} \\| [^|]+ \\|`, 'mu')
    if (!row.test(crates)) throw new Error(`${from} has no row for ${crate}`)
    crates = crates.replace(row, `| ${crate} | ${release} |`)
  }
  writeFileSync(to, crates)
}
withRaised(join(source, 'THIRD_PARTY_LICENSES.md'), join(target, 'THIRD_PARTY_LICENSES.md'))

const core = join(app, `rhwp-core-${version}`)
rmSync(core, { recursive: true, force: true })
mkdirSync(core, { recursive: true })
for (const file of ['rhwp.js', 'LICENSE']) cpSync(join(work, 'core/package', file), join(core, file))
// The notices of what the WebAssembly holds, as @rhwp/core publishes them,
// without ajv's (the studio's build tools), a page on where some code comes
// from, and the licenses of the web fonts but those of the font the
// WebAssembly carries (the Latin Modern Math subset it draws formulas with):
// the fonts the app keeps are the studio's, with their license there.
const notices = join(work, 'core/package/notices')
const fontLicenses = ['LatinModernMath-GUST-FONT-LICENSE.txt', 'LPPL-1.3c.txt']
cpSync(notices, join(core, 'notices'), {
  recursive: true,
  filter: (path) => {
    const own = relative(notices, path).split(sep).join('/')
    if (own === 'vendor/npm' || own.startsWith('vendor/npm/') || own === 'licenses/pdfium/README.md') return false
    return !own.startsWith('assets/fonts/licenses/') || fontLicenses.includes(own.slice('assets/fonts/licenses/'.length))
  },
})
withRaised(join(core, 'notices/THIRD_PARTY_LICENSES.md'), join(core, 'notices/THIRD_PARTY_LICENSES.md'))
// The app's own page names the folders by version: its script the modules, its style the fonts a reader's pages are drawn with.
const named = (file, pattern, to) => {
  const path = resolve(app, '..', file), text = readFileSync(path, 'utf8')
  if (!pattern.test(text)) throw new Error(`${path} no longer names rhwp's version`)
  writeFileSync(path, text.replace(pattern, to))
}
named('app.js', /^const VERSION = "[\d.]+";$/mu, `const VERSION = "${version}";`)
named('style.css', /(?<=\/rhwp-studio-)[\d.]+(?=\/fonts\/)/gu, version)
const editor = join(app, `rhwp-editor-${version}`)
rmSync(editor, { recursive: true, force: true })
mkdirSync(editor, { recursive: true })
for (const file of ['index.js', 'transport.js', 'document-agent-contract.js', 'password-save-contract.js']) cpSync(join(work, 'editor/package', file), join(editor, file))
cpSync(join(work, 'core/package/LICENSE'), join(editor, 'LICENSE'))
// The blank HWPX "새 문서" starts from: rhwp's own blank document (its
// built-in template), written as HWPX.
const rhwp = await import(pathToFileURL(join(core, 'rhwp.js')).href)
rhwp.initSync({ module: readFileSync(join(target, 'assets/rhwp_bg.wasm')) })
const blank = rhwp.HwpDocument.createEmpty()
blank.createBlankDocument()
const templates = resolve(app, '../../templates')
mkdirSync(templates, { recursive: true })
writeFileSync(join(templates, 'blank.hwpx'), blank.exportHwpx())
// The WebAssembly is kept zstd-compressed, named as it with .zst after it, as the Office Editor keeps its engines'
// (internal/keptzstd): the server answers its name from it — the bytes kept to a browser that takes zstd, the module
// unpacked to another —, 8.2 MB of its 29.1 MB where gzip makes 12.3 (0.9.2). Level 19, a window of 8 MB, the
// most a browser takes, its size and a checksum named; the bytes it unpacks to are the module's.
const module = join(target, 'assets/rhwp_bg.wasm')
const bytes = readFileSync(module)
const packed = zstdCompressSync(bytes, { pledgedSrcSize: bytes.length,
  params: { [constants.ZSTD_c_compressionLevel]: 19, [constants.ZSTD_c_windowLog]: 23, [constants.ZSTD_c_checksumFlag]: 1 } })
if (!zstdDecompressSync(packed).equals(bytes)) throw new Error(`${module} didn't come back whole from zstd`)
writeFileSync(`${module}.zst`, packed)
rmSync(module)
console.log(`rhwp ${version} is in ${app}`)
