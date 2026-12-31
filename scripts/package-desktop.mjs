#!/usr/bin/env node

// Packages the desktop app for one system, as Leafen's releases carry it
// (docs/release-lists.md "The desktop update list"): the macOS app bundle
// zipped, or the Windows program folder zipped — both `app-zip`, which the
// desktop update list names and the apps fetch to update themselves (the
// Microsoft Store's app is the store's to update) — or the Linux app's `.deb`
// and AppImage, with the `.zsync` an AppImage manager updates that by
// (scripts/package-desktop-linux.mjs), which the list doesn't name: the Linux
// app only says a newer version is out. On a computer that isn't Linux those
// are built in Docker. `--store` builds the edition for an app
// store's sandbox, which carries no app platform on its own server
// (desktop/store_appstore.go, leafen_noapps).
// It needs the messenger, the drive and the office in their folders
// (scripts/apps.sh) and the web builds first: the documents' (npm --prefix web
// run build) and each service's (serviceScreens, scripts/app-repositories.mjs).
//
//	node scripts/package-desktop.mjs [--target darwin-arm64] [--version 1.2.3] [--commit <rev>] [--app-commits <file>] [--out dist/desktop] [--store] [--msix] [--development]
//
// The server inside says which commit it is built from and what changed
// since the build before it (internal/app/server_build.go). A release names a
// commit of the public repository: --commit names the release's public commit,
// which may be made before it is pushed and must hold this checkout's files
// (its tree is HEAD's, with no change beside it). The messenger, the drive
// and the office are at the commits it names (APP_COMMITS), unchanged, and
// those are public too, or --app-commits names them before they are pushed, in
// a file written as APP_COMMITS (scripts/release-commits.mjs has the rule).
// Without --commit a package
// names HEAD, as a checkout of the public repository has it; a release from a
// checkout that has the public repository as a remote but whose HEAD isn't on
// it is refused, as it would name a commit nobody can fetch.
//
// The version defaults to web/package.json's, without a pre-release. A
// package is a release (leafen_release), which trusts only the production
// signing keys and won't start without them (internal/app/release_keys.go);
// --development packages a development build instead, whose version names
// "dev" (1.2.3-dev unless given), to try the packaging before they exist.
//
// macOS also gets a disk image (`dmg`) to download, holding the app and a
// link to Applications, its window laid out with the app beside the
// Applications folder (scripts/dmg-layout.mjs). The app is signed with the hardened runtime and
// desktop/build/darwin/entitlements.plist, by the Developer ID Application
// identity LEAFEN_MAC_SIGN_IDENTITY names (in the keychain), else ad hoc. With
// LEAFEN_MAC_NOTARY_PROFILE (a keychain profile `xcrun notarytool
// store-credentials` made) as well, Apple notarizes the app, whose ticket is
// stapled before it is zipped, and the signed disk image, stapled too.
// Neither secret is in the repository. The Windows program is not signed:
// Leafen has no Windows code signing certificate, and the store signs its
// package.
//
// Windows with `--msix` also gets the Microsoft Store's package (`msix`): the
// same program with full trust, its manifest desktop/build/windows/
// AppxManifest.xml and the icons beside it, packed by makemsix (Microsoft's
// msix-packaging, on PATH or at LEAFEN_MAKEMSIX). Its identity is Partner
// Center's — LEAFEN_MSIX_IDENTITY_NAME, LEAFEN_MSIX_PUBLISHER and
// LEAFEN_MSIX_PUBLISHER_DISPLAY_NAME — else a development one, to install
// with a test certificate; the store signs what it is given.
// Each file is printed with its kind, SHA-256 and size, for the release and
// its desktop update list (which takes each system's `app-zip`).
// `--check` makes no package and needs no web build: the same steps run with
// empty stand-ins for the programs Go would compile and for actool's icon,
// nothing is signed, packed or zipped, and what goes beside the program — the
// app's Info.plist and entitlements, the disk image's window (on macOS, in a
// folder), the MSIX's manifest — is written to the temporary folder, linted
// on macOS and removed (scripts/check-release-scripts.mjs, a web build check).

import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { chmodSync, copyFileSync, cpSync, existsSync, mkdirSync, readdirSync, readFileSync, renameSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { serviceScreens } from './app-repositories.mjs'
import { makeDiskImage } from './dmg-layout.mjs'
import { macInfoPlist } from './mac-info-plist.mjs'
import { linuxBuildEnvironment, linuxPackages, linuxPackagesInDocker } from './package-desktop-linux.mjs'
import { checkReleaseCommits } from './release-commits.mjs'
import { writeSystemAskStrings } from './system-ask-words.mjs'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const args = process.argv.slice(2)
const option = (name, fallback) => {
  const at = args.indexOf(name)
  return at >= 0 && args[at + 1] ? args[at + 1] : fallback
}
const hostTarget = `${process.platform === 'win32' ? 'windows' : process.platform}-${process.arch === 'x64' ? 'amd64' : process.arch}`
const target = option('--target', hostTarget)
const [goos, goarch] = target.split('-')
const development = args.includes('--development')
const baseVersion = JSON.parse(readFileSync(join(product, 'web', 'package.json'), 'utf8')).version.replace(/-.*$/u, '') || '0.0.0'
const version = option('--version', development ? `${baseVersion}-dev` : baseVersion)
const out = resolve(product, option('--out', join('dist', 'desktop')))
const store = args.includes('--store')
const msix = args.includes('--msix')
const check = args.includes('--check')
const releaseCommit = option('--commit', '')
const releaseAppCommits = option('--app-commits', '')
const appId = 'org.leafen.app'

if (!['darwin', 'windows', 'linux'].includes(goos) || !['arm64', 'amd64'].includes(goarch)) fail(`unknown target ${target}`)
if (goos === 'darwin' && process.platform !== 'darwin' && !check) fail('a macOS build needs macOS (with Xcode 26 or later, whose actool makes the icon)')
// The window's row of tabs is a page of its own (window-tabs.html), a second
// bundle that `npm run build` makes and a bare `vite build` doesn't: without
// it the row would draw the start screen and open nothing.
if (!check && !['index.html', 'window-tabs.html'].every((page) => existsSync(join(product, 'web', 'dist', page)))) fail('build the web first: npm --prefix web run build')
// The app's own server serves every service's screens too, each its own web
// build, which the program embeds: without one the program is built all the
// same and answers its pages with a note that says so. So no package goes
// without them, a development one neither.
for (const screens of serviceScreens) {
  if (!check && !existsSync(join(product, screens, 'dist', 'index.html'))) fail(`build the service's screens first: npm --prefix ${screens} run build`)
}
if (goos === 'linux' && store) fail('--store builds for an app store: the Mac or the Windows app')
if (msix && (goos !== 'windows' || store)) fail('--msix packages the Windows app: --target windows-amd64 or windows-arm64, without --store')
if (development && !/-.*dev/iu.test(version)) fail(`a development package's version names "dev" (${baseVersion}-dev.1), not ${version}: it would refuse to start`)

function fail(message) {
  console.error(`package-desktop: ${message}`)
  process.exit(1)
}

function git(...gitArgs) {
  const result = spawnSync('git', ['-C', product, ...gitArgs], { encoding: 'utf8' })
  return result.status === 0 ? result.stdout.trim() : ''
}

// A release's messenger, drive and office are the commits its own commit
// names, with no change beside them: whoever fetches it gets these.
function appsAsNamed() {
  const apps = spawnSync('sh', [join(product, 'scripts', 'apps.sh'), '--check'], { encoding: 'utf8' })
  if (apps.status !== 0) fail(`the messenger, the drive or the office isn't at the commit APP_COMMITS names:\n${(apps.stderr || apps.error?.message || '').trim()}`)
}

// stamp-build.mjs's arguments: the commit the package names (see the head).
// A development package may name any; a release's are public, all four.
function stampedCommit() {
  if (releaseCommit) {
    const tree = git('rev-parse', '--verify', '--quiet', `${releaseCommit}^{tree}`)
    if (!tree) fail(`--commit ${releaseCommit} is no commit of this repository`)
    if (tree !== git('rev-parse', 'HEAD^{tree}')) fail(`--commit ${releaseCommit} doesn't hold this checkout's files: its tree isn't HEAD's`)
    if (git('status', '--porcelain', '--untracked-files=no') !== '') fail(`this checkout has changes beside HEAD, which --commit ${releaseCommit} doesn't hold`)
  }
  if (!development) attempt(() => checkReleaseCommits({ repository: product, commit: releaseCommit, appCommits: releaseAppCommits }))
  if (!development || releaseCommit) appsAsNamed()
  return [...(releaseCommit ? ['--commit', releaseCommit] : []), ...(development ? [] : ['--release', ...(releaseAppCommits ? ['--app-commits', resolve(releaseAppCommits)] : [])])]
}

function run(command, commandArgs, options = {}) {
  const result = spawnSync(command, commandArgs, { stdio: options.quiet ? 'pipe' : 'inherit', encoding: 'utf8', timeout: 1_800_000, ...options })
  if (result.status !== 0) fail(`${command} ${commandArgs.join(' ')} failed${result.error ? ` (${result.error.message})` : ''}${result.stderr ? `: ${result.stderr.trim()}` : ''}`)
  return result
}

// attempt runs a part of another script and says what it couldn't do.
function attempt(does) {
  try {
    return does()
  } catch (error) {
    return fail(error.message)
  }
}

function sizeOf(path) {
  const info = statSync(path)
  if (!info.isDirectory()) return info.size
  return readdirSync(path).reduce((total, name) => total + sizeOf(join(path, name)), 0)
}

// Checked before anything is built or written; a check names no commit.
const stampArguments = check || args.includes('--stamped') ? [] : stampedCommit()
// On another computer the Linux packages are built in Docker, from this
// checkout, stamped here where its Git history is (--stamped).
const inDocker = goos === 'linux' && process.platform !== 'linux' && !check
const megabytes = (bytes) => `${(bytes / 1048576).toFixed(1)} MB`
const work = join(tmpdir(), `leafen-desktop-${process.pid}`)
rmSync(work, { recursive: true, force: true })
mkdirSync(work, { recursive: true })
if (!check) mkdirSync(out, { recursive: true })

// The program, with the release's version and without the build machine's
// paths, named as the app finds it when it updates (desktop/program_name.go).
const programName = readFileSync(join(product, 'desktop', 'program_name.go'), 'utf8').match(/const desktopProgram = "([^"]+)"/u)?.[1] || fail('desktop/program_name.go names no program')
const executable = goos === 'windows' ? `${programName}.exe` : programName
const program = join(work, executable)
const ldflags = [`-X leafen.org/leafen/internal/app.leafenReleaseVersion=${version}`, '-s', '-w', ...(goos === 'windows' ? ['-H=windowsgui'] : [])]
const tags = [...(store ? ['appstore', 'leafen_noapps'] : []), ...(development ? [] : ['leafen_release'])]
// A Mac program runs on the oldest macOS Go supports (13), its C and
// Objective-C parts too: left alone they take the build machine's version
// and the program would not open on an older Mac. The flags, not only the
// variable, keep the build cache from handing back parts built otherwise.
const macMinimum = '13.0'
const macTarget = goos === 'darwin' ? {
  MACOSX_DEPLOYMENT_TARGET: macMinimum,
  CGO_CFLAGS: `${process.env.CGO_CFLAGS ?? '-O2 -g'} -mmacosx-version-min=${macMinimum}`,
  CGO_LDFLAGS: `${process.env.CGO_LDFLAGS ?? ''} -mmacosx-version-min=${macMinimum}`.trim(),
} : {}
// The server inside says what build it is and what changed since the one before (internal/app/server_build.go).
if (!check && !args.includes('--stamped')) run(process.execPath, [join(product, 'scripts', 'stamp-build.mjs'), ...stampArguments])
if (inDocker) {
  rmSync(work, { recursive: true, force: true })
  attempt(() => linuxPackagesInDocker(product, goarch, out, ['--target', target, '--version', version, ...(development ? ['--development'] : [])]))
  process.exit(0)
}
// A Windows program says its version in its version resource — its file's
// properties, the task manager — so the release's version goes into the
// resource Go links (desktop/rsrc_windows_*.syso, made by go-winres from
// desktop/build/windows/winres.json), which is put back as it was after.
const resource = join(product, 'desktop', `rsrc_windows_${goarch}.syso`)
const keptResource = goos === 'windows' && !check ? readFileSync(resource) : null
try {
  if (keptResource) {
    const numeric = version.replace(/[-+].*$/u, '')
    run('go', ['run', 'github.com/tc-hib/go-winres@v0.3.3', 'make', '--in', join('build', 'windows', 'winres.json'), '--arch', goarch,
      '--out', 'rsrc', '--file-version', numeric, '--product-version', version], { cwd: join(product, 'desktop') })
  }
  // Go would also write this checkout's own commit into the program's build
  // information (vcs.revision): the stamp above names the commit instead.
  if (check) {
    writeFileSync(program, '')
  } else {
    run('go', ['build', '-trimpath', '-buildvcs=false', ...(tags.length ? ['-tags', tags.join(',')] : []), '-ldflags', ldflags.join(' '), '-o', program, '.'], {
      cwd: join(product, 'desktop'),
      env: { ...process.env, GOOS: goos, GOARCH: goarch, CGO_ENABLED: goos === 'windows' ? '0' : '1', ...macTarget, ...(goos === 'linux' ? attempt(() => linuxBuildEnvironment(goarch)) : {}) },
    })
  }
} finally {
  if (keptResource) writeFileSync(resource, keptResource)
}
// On Windows the program has a console program beside it, named as it is
// with .com, which PowerShell and cmd run for the bare name: a terminal waits
// for it and shows what the program says (desktop/console/main.go).
const consoleProgram = join(work, `${programName}.com`)
if (goos === 'windows' && check) writeFileSync(consoleProgram, '')
else if (goos === 'windows') {
  run('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', consoleProgram, './console'], {
    cwd: join(product, 'desktop'),
    env: { ...process.env, GOOS: goos, GOARCH: goarch, CGO_ENABLED: '0' },
  })
}

// Beside the program: its license, its notice and the third-party notices of
// its edition (scripts/generate-third-party-notices.mjs), as the program
// serves them.
const notices = [[join(product, 'LICENSE'), 'LICENSE'], [join(product, 'NOTICE'), 'NOTICE'],
  [join(product, 'web', 'notices', store ? 'THIRD-PARTY-NOTICES-noapps.txt' : 'THIRD-PARTY-NOTICES.txt'), 'THIRD-PARTY-NOTICES.txt']]

const name = `leafen-desktop-${version}-${goos}-${goarch}${store ? '-store' : ''}`
let artifact = ''
let kind = ''
// Files beside the update list's one, as [kind, file]: the macOS disk image,
// the Microsoft Store's package, the AppImage and its .zsync.
let extra = []
if (goos === 'darwin') {
  const app = join(work, 'Leafen.app')
  mkdirSync(join(app, 'Contents', 'MacOS'), { recursive: true })
  mkdirSync(join(app, 'Contents', 'Resources'), { recursive: true })
  copyFileSync(program, join(app, 'Contents', 'MacOS', executable))
  chmodSync(join(app, 'Contents', 'MacOS', executable), 0o755)
  for (const [file, named] of notices) copyFileSync(file, join(app, 'Contents', 'Resources', named))
  writeFileSync(join(app, 'Contents', 'Info.plist'), macInfoPlist({ executable, appId, version, minimum: macMinimum, languages: catalogLanguages() }))
  // Why it asks for the location, the camera and the microphone, in each language that says it (the Info.plist's is English).
  writeSystemAskStrings(join(app, 'Contents', 'Resources'), ['location', 'computerCamera', 'microphone'])
  macIcon(join(app, 'Contents', 'Resources'))
  kind = 'app-zip'
  if (check) {
    macCheck(app)
  } else {
    const { identity, profile } = macRelease()
    macSign(app, identity)
    artifact = join(out, `${name}.zip`)
    rmSync(artifact, { force: true })
    run('ditto', ['-c', '-k', '--sequesterRsrc', '--keepParent', app, artifact])
    if (profile) {
      // The update list's zip carries the stapled app, which the app's own
      // update checks (desktop/update_fetch.go) and Gatekeeper accept offline.
      macNotarize(artifact, profile)
      run('xcrun', ['stapler', 'staple', app])
      rmSync(artifact, { force: true })
      run('ditto', ['-c', '-k', '--sequesterRsrc', '--keepParent', app, artifact])
    }
    if (!store) {
      const image = join(out, `${name}.dmg`)
      macDiskImage(app, image)
      if (identity) run('codesign', ['--force', '--timestamp', '--sign', identity, image], { quiet: true })
      if (profile) {
        macNotarize(image, profile)
        run('xcrun', ['stapler', 'staple', image])
      }
      extra.push(['dmg', image])
    }
  }
} else if (goos === 'linux') {
  [[kind, artifact], ...extra] = attempt(() => linuxPackages({ product, program, notices, version, goarch, name, work, out, check }))
} else {
  const folder = join(work, 'Leafen')
  mkdirSync(folder, { recursive: true })
  copyFileSync(program, join(folder, executable))
  copyFileSync(consoleProgram, join(folder, `${programName}.com`))
  for (const [file, named] of notices) copyFileSync(file, join(folder, named))
  artifact = join(out, `${name}.zip`)
  kind = 'app-zip'
  if (!check) {
    rmSync(artifact, { force: true })
    if (process.platform === 'win32') {
      run('powershell', ['-NoProfile', '-Command', `Compress-Archive -Path '${folder}' -DestinationPath '${artifact}'`])
    } else {
      // Without macOS's extended attributes, which would arrive as ._ files.
      run('ditto', ['-c', '-k', '--norsrc', '--noextattr', '--keepParent', folder, artifact])
    }
  }
  if (msix) extra.push(['msix', windowsPackage(folder, join(out, `${name}.msix`))])
}

if (check) console.log(`package-desktop: checked ${name}${msix ? ' with its MSIX' : ''}`)
else console.log(JSON.stringify([[kind, artifact], ...extra].map(([each, file]) => ({
  os: goos, arch: goarch, kind: each, file, sha256: createHash('sha256').update(readFileSync(file)).digest('hex'), size: statSync(file).size,
  sizes: { program: megabytes(sizeOf(program)), artifact: megabytes(statSync(file).size) },
})), null, 2))
rmSync(work, { recursive: true, force: true })

// The languages the app has a catalog for (web/src/locales), every one of
// which it offers; the systems' own lists of the app's languages name them.
function catalogLanguages() {
  return readdirSync(join(product, 'web', 'src', 'locales'), { withFileTypes: true })
    .filter((entry) => entry.isDirectory()).map((entry) => entry.name).sort()
}

// The app's icon, by Xcode's actool from the full-bleed picture
// (desktop/build/appicon.png) as a one-layer Icon Composer icon with no glass,
// shine, shadow or see-through: macOS 26 and later cut it to their own
// rounded square from the catalog (Assets.car, CFBundleIconName), as a full
// square .icns is cut; earlier macOS, which cuts no shape and would show a
// square with corners, takes the flat images actool cuts and sets in Apple's
// icon grid from the same picture (the catalog's and Leafen.icns).
function macIcon(resources) {
  const icon = join(work, 'Leafen.icon')
  mkdirSync(join(icon, 'Assets'), { recursive: true })
  copyFileSync(join(product, 'desktop', 'build', 'appicon.png'), join(icon, 'Assets', 'appicon.png'))
  writeFileSync(join(icon, 'icon.json'), JSON.stringify({
    fill: 'automatic',
    groups: [{
      layers: [{ glass: false, 'image-name': 'appicon.png', name: 'appicon' }],
      shadow: { kind: 'none', opacity: 0 }, specular: false, translucency: { enabled: false, value: 0 },
    }],
    'supported-platforms': { squares: 'shared' },
  }, null, 2))
  // A check stands in an empty file for the icon actool makes, by the name Info.plist gives it.
  if (check) {
    writeFileSync(join(resources, 'Leafen.icns'), '')
    return
  }
  run('xcrun', ['actool', icon, '--compile', resources, '--app-icon', 'Leafen', '--platform', 'macosx', '--target-device', 'mac',
    '--minimum-deployment-target', macMinimum, '--output-partial-info-plist', join(work, 'icon-info.plist')], { quiet: true })
}

// The signing identity and notarization profile the environment names, each
// said when it is missing; a profile without an identity can't notarize.
function macRelease() {
  const identity = process.env.LEAFEN_MAC_SIGN_IDENTITY || ''
  const profile = process.env.LEAFEN_MAC_NOTARY_PROFILE || ''
  if (!identity) {
    console.error('package-desktop: LEAFEN_MAC_SIGN_IDENTITY is not set: signed ad hoc and not notarized, so macOS warns when the downloaded app opens')
    if (profile) fail('LEAFEN_MAC_NOTARY_PROFILE needs LEAFEN_MAC_SIGN_IDENTITY: Apple notarizes only Developer ID signatures')
    return { identity, profile }
  }
  if (!run('security', ['find-identity', '-v', '-p', 'codesigning'], { quiet: true }).stdout.includes(identity)) {
    fail('LEAFEN_MAC_SIGN_IDENTITY names no signing identity in the keychain (security find-identity -v -p codesigning lists them)')
  }
  if (!profile) console.error('package-desktop: LEAFEN_MAC_NOTARY_PROFILE is not set: signed but not notarized, so macOS warns when the downloaded app opens')
  return { identity, profile }
}

// The app signed with the hardened runtime and its entitlements — the app
// platform's, Location Services, the camera and the microphone; the store
// edition's, the last three alone — by the identity or ad hoc. Ad hoc it runs as the release
// does, but opens without a warning only on the Mac that built it.
function macEntitlements() {
  return join(product, 'desktop', 'build', 'darwin', store ? 'entitlements-store.plist' : 'entitlements.plist')
}

function macSign(app, identity) {
  const signing = identity ? ['--timestamp', '--sign', identity] : ['--sign', '-']
  const entitlements = ['--entitlements', macEntitlements()]
  run('codesign', ['--force', '--options', 'runtime', ...entitlements, ...signing, app], { quiet: true })
  run('codesign', ['--verify', '--strict', app], { quiet: true })
}

// A check's last macOS steps, signing nothing: the entitlements the app would
// be signed with go beside it, and on macOS both property lists are linted
// and the disk image's window is laid out in a folder, no image made.
function macCheck(app) {
  const entitlements = join(work, 'entitlements.plist')
  copyFileSync(macEntitlements(), entitlements)
  if (process.platform !== 'darwin') return
  const strings = readdirSync(join(app, 'Contents', 'Resources')).filter((each) => each.endsWith('.lproj'))
    .map((each) => join(app, 'Contents', 'Resources', each, 'InfoPlist.strings'))
  for (const file of [join(app, 'Contents', 'Info.plist'), entitlements, ...strings]) run('plutil', ['-lint', file], { quiet: true })
  if (!store) macDiskImage(app, join(work, `${name}.dmg`))
}

// Apple's notarization of a zip or disk image, waiting for its verdict, which
// is printed with the submission's id (for the release's record, and for
// `xcrun notarytool log <id>` later); a refusal prints Apple's log of why.
function macNotarize(file, profile) {
  const submitted = spawnSync('xcrun', ['notarytool', 'submit', file, '--keychain-profile', profile, '--wait', '--output-format', 'json'],
    { encoding: 'utf8', timeout: 3_600_000 })
  let verdict = {}
  try {
    verdict = JSON.parse(submitted.stdout)
  } catch {
    // notarytool printed no verdict: its error is on stderr.
  }
  if (verdict.id) console.error(`package-desktop: notarization of ${basename(file)}: ${verdict.status || 'no verdict'} (submission ${verdict.id})`)
  if (verdict.status === 'Accepted') return
  const log = verdict.id ? spawnSync('xcrun', ['notarytool', 'log', verdict.id, '--keychain-profile', profile], { encoding: 'utf8' }) : null
  fail(`Apple did not notarize ${file} (${verdict.status || submitted.stderr?.trim() || submitted.error?.message})${log ? `: ${log.stdout || log.stderr}` : ''}`)
}

// The disk image people download: the app and a link to Applications to drag
// it onto, compressed.
function macDiskImage(app, image) {
  try {
    makeDiskImage(app, image, work, { check })
  } catch (error) {
    fail(error.message)
  }
}

// Each of the app's languages (web/src/locales) as the MSIX names it, every
// tag checked twice: it is on the Microsoft Store's list of supported
// languages, and Windows installs a package that lists it (2026-11-19, Windows
// 11 26300). Windows refuses the bare "ha" and "uz" the store's list also
// carries, so Hausa and Uzbek name their script, as Serbian (Cyrillic) and
// Azerbaijani (Latin) do. Burmese (null) is not on the store's list: the store
// distributes no package for a language it does not list and may hold the
// submission back for it, so the package leaves it out while the app still
// offers it inside. This is the only list: a language the app gains stops the
// packaging until its tag is checked both ways and added here.
function storeLanguages() {
  const storeLanguageTags = {
    af: 'af', am: 'am', ar: 'ar', az: 'az-latn', bg: 'bg', bn: 'bn', cs: 'cs', da: 'da', de: 'de', el: 'el',
    en: 'en-us', es: 'es', fa: 'fa', fi: 'fi', fil: 'fil', fr: 'fr', gu: 'gu', ha: 'ha-latn', he: 'he', hi: 'hi',
    hr: 'hr', hu: 'hu', id: 'id', it: 'it', ja: 'ja', kk: 'kk', km: 'km', kn: 'kn', ko: 'ko-kr', ml: 'ml',
    mr: 'mr', ms: 'ms', my: null, nb: 'nb', ne: 'ne', nl: 'nl', pa: 'pa', pl: 'pl', 'pt-BR': 'pt-br',
    'pt-PT': 'pt-pt', ro: 'ro', ru: 'ru', si: 'si', sk: 'sk', sl: 'sl', sr: 'sr-cyrl', sv: 'sv', sw: 'sw',
    ta: 'ta', te: 'te', th: 'th', tr: 'tr', uk: 'uk', ur: 'ur', uz: 'uz-latn', vi: 'vi', 'zh-Hans': 'zh-hans',
    'zh-Hant': 'zh-hant',
  }
  // The package's languages, English first as its default.
  const tags = catalogLanguages().map((language) => {
    if (!Object.hasOwn(storeLanguageTags, language)) fail(`web/src/locales/${language} has no checked Microsoft Store language tag: check one against the store's list of supported languages and a Windows install, then add it to storeLanguageTags`)
    return storeLanguageTags[language]
  }).filter(Boolean)
  return ['en-us', ...tags.filter((tag) => tag !== 'en-us')]
}

// The Microsoft Store's package: the program folder with its manifest and
// icons (desktop/build/windows), packed by makemsix. Its version is the
// release's in the store's four numbers, the last 0 (the store's own), or
// LEAFEN_MSIX_VERSION's when the store needs a package above one it already
// has while the program keeps the release's version; without Partner
// Center's identity it carries a development one (CN=Leafen Development),
// which installs only with a test certificate of that name.
function windowsPackage(folder, file) {
  const identity = {
    identityName: process.env.LEAFEN_MSIX_IDENTITY_NAME || '',
    publisher: process.env.LEAFEN_MSIX_PUBLISHER || '',
    publisherDisplayName: process.env.LEAFEN_MSIX_PUBLISHER_DISPLAY_NAME || '',
  }
  if (Object.values(identity).some((value) => !value)) {
    console.error('package-desktop: LEAFEN_MSIX_IDENTITY_NAME, LEAFEN_MSIX_PUBLISHER and LEAFEN_MSIX_PUBLISHER_DISPLAY_NAME are not all set: the MSIX carries a development identity, for a test install only')
    Object.assign(identity, { identityName: 'LeafenDevelopment.Leafen', publisher: 'CN=Leafen Development', publisherDisplayName: 'Leafen Development' })
  }
  const numbers = version.replace(/-.*$/u, '').split('.').map(Number)
  if (numbers.length !== 3 || numbers.some((each) => !Number.isInteger(each) || each < 0 || each > 65535)) fail(`an MSIX version is three numbers up to 65535, not ${version}`)
  const packageVersion = process.env.LEAFEN_MSIX_VERSION || `${numbers.join('.')}.0`
  const packageNumbers = packageVersion.split('.')
  if (packageNumbers.length !== 4 || packageNumbers.some((each) => !/^\d{1,5}$/u.test(each) || Number(each) > 65535) || Number(packageNumbers[3]) !== 0) fail(`an MSIX version (LEAFEN_MSIX_VERSION) is four numbers up to 65535, the last 0, which the store keeps for itself: not ${packageVersion}`)
  // The console program goes in as an .exe of its own, which the manifest's
  // alias names leafen-desktop: a package's programs run only by an alias.
  const consoleExecutable = `${programName}-console.exe`
  const values = { ...identity, version: packageNumbers.map(Number).join('.'), architecture: goarch === 'amd64' ? 'x64' : 'arm64', program: executable, console: consoleExecutable }
  const source = join(product, 'desktop', 'build', 'windows')
  const layout = join(work, 'msix')
  cpSync(folder, layout, { recursive: true })
  renameSync(join(layout, `${programName}.com`), join(layout, consoleExecutable))
  mkdirSync(join(layout, 'Assets'))
  for (const icon of ['Square44x44Logo.png', 'Square150x150Logo.png', 'StoreLogo.png']) copyFileSync(join(source, icon), join(layout, 'Assets', icon))
  const escape = (text) => text.replace(/&/gu, '&amp;').replace(/</gu, '&lt;').replace(/>/gu, '&gt;').replace(/"/gu, '&quot;')
  const resources = storeLanguages().map((language) => `<Resource Language="${language}" />`).join('\n    ')
  writeFileSync(join(layout, 'AppxManifest.xml'), readFileSync(join(source, 'AppxManifest.xml'), 'utf8')
    .replace('{{resources}}', resources)
    .replace(/\{\{(\w+)\}\}/gu, (_, key) => key in values ? escape(values[key]) : fail(`the MSIX manifest asks for ${key}, which the script doesn't give`)))
  // A check packs nothing; on macOS its manifest is linted.
  if (check) {
    if (process.platform === 'darwin') run('xmllint', ['--noout', join(layout, 'AppxManifest.xml')], { quiet: true })
    return file
  }
  const makemsix = process.env.LEAFEN_MAKEMSIX || 'makemsix'
  rmSync(file, { force: true })
  // makemsix prints its own progress; a failure says what it refused.
  run(makemsix, ['pack', '-d', layout, '-p', file], { quiet: true })
  return file
}
