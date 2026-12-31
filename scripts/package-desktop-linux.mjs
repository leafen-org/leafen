// The Linux desktop app's packages (scripts/package-desktop.mjs --target
// linux-amd64): the program built against Ubuntu 24.04's GTK 4 and WebKitGTK
// 6.0, a `.deb` that has apt bring those, and an AppImage that carries them
// for the other distributions, with the `.zsync` file its newer versions are
// fetched by (scripts/appimage-updates.mjs).
//
// Both are built on Linux from a folder of Ubuntu's files for the target
// (LEAFEN_LINUX_SYSROOT, desktop/build/linux/sysroot.sh), so either
// architecture builds on either. It needs Go, Node, the target's gcc
// (gcc-x86-64-linux-gnu or gcc-aarch64-linux-gnu, or the computer's own),
// binutils, dpkg-dev, libglib2.0-bin, patchelf, pkg-config, squashfs-tools
// and zsync. On another system the same runs in Docker, in the builder
// desktop/build/linux/Dockerfile makes with all of it.

import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { appendFileSync, chmodSync, copyFileSync, cpSync, existsSync, lstatSync, mkdirSync, readdirSync, readFileSync, realpathSync, rmSync, statSync, symlinkSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'
import { appImageEntry, checkAppImage, checkEntry, checkZsync, latestAppImage, makeZsync, sayWhereUpdatesAre, updateInformation } from './appimage-updates.mjs'

const appId = 'org.leafen.app'
const triplets = { amd64: 'x86_64-linux-gnu', arm64: 'aarch64-linux-gnu' }

// The AppImage runtime (https://github.com/AppImage/type2-runtime, MIT): the
// small program at the file's start that opens the rest of it, by the
// system's FUSE (fusermount3), or unpacked where there is none. Pinned by its
// release file's number and SHA-256.
const runtimes = {
  amd64: { label: 'x86_64', id: '657374641', sha256: '617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46' },
  arm64: { label: 'aarch64', id: '657373827', sha256: '9a72a744d221576c9347ec074243acc5c3c7568896b12714e0e82e9f0bf47900' },
}

// Libraries every desktop has and an AppImage leaves to it: the C library and
// the compiler's, the graphics drivers' side and the windowing system's, and
// the fonts' configuration, which belong together with the computer's own
// drivers, server and files (the AppImage project's own list, without those
// nothing here uses).
const computersOwn = new Set(['ld-linux-x86-64.so.2', 'ld-linux-aarch64.so.1', 'libc.so.6', 'libm.so.6', 'libdl.so.2', 'libpthread.so.0',
  'librt.so.1', 'libresolv.so.2', 'libutil.so.1', 'libanl.so.1', 'libstdc++.so.6', 'libgcc_s.so.1', 'libGL.so.1', 'libEGL.so.1', 'libGLX.so.0',
  'libGLdispatch.so.0', 'libOpenGL.so.0', 'libGLESv2.so.2', 'libdrm.so.2', 'libgbm.so.1', 'libglapi.so.0', 'libvulkan.so.1', 'libX11.so.6', 'libX11-xcb.so.1',
  'libxcb.so.1', 'libxcb-dri2.so.0', 'libxcb-dri3.so.0', 'libxcb-glx.so.0', 'libwayland-client.so.0', 'libfontconfig.so.1', 'libfreetype.so.6', 'libexpat.so.1',
  'libz.so.1', 'libasound.so.2', 'libpulse.so.0', 'libjack.so.0', 'libpipewire-0.3.so.0', 'libICE.so.6', 'libSM.so.6', 'libcom_err.so.2', 'libgpg-error.so.0', 'libudev.so.1', 'libsystemd.so.0'])

function run(command, args, options = {}) {
  const result = spawnSync(command, args, { encoding: 'utf8', stdio: options.show ? 'inherit' : 'pipe', timeout: 3_600_000, maxBuffer: 1 << 28, ...options })
  if (result.status !== 0) throw new Error(`${command} ${args.slice(0, 6).join(' ')} failed${result.error ? ` (${result.error.message})` : ''}${result.stderr ? `: ${result.stderr.trim()}` : ''}`)
  return result.stdout ?? ''
}

// ---- Building ----

// linuxBuildEnvironment is what Go builds the program with: the target's
// compiler and pkg-config over the folder of Ubuntu's files.
export function linuxBuildEnvironment(goarch) {
  const root = sysroot(goarch)
  const triplet = triplets[goarch]
  const own = process.arch === (goarch === 'amd64' ? 'x64' : 'arm64')
  const gcc = spawnSync(`${triplet}-gcc`, ['--version']).status === 0 ? `${triplet}-gcc` : own ? 'gcc' : ''
  if (!gcc) throw new Error(`the ${goarch} build needs ${triplet}-gcc (Debian's and Ubuntu's gcc-${goarch === 'amd64' ? 'x86-64' : 'aarch64'}-linux-gnu)`)
  const libraries = join(root, 'usr', 'lib', triplet)
  return {
    CC: gcc, CGO_ENABLED: '1',
    CGO_CFLAGS: `-O2 -g --sysroot=${root}`,
    CGO_LDFLAGS: `--sysroot=${root} -Wl,-rpath-link,${libraries} -Wl,--as-needed`,
    PKG_CONFIG_SYSROOT_DIR: root,
    PKG_CONFIG_LIBDIR: `${join(libraries, 'pkgconfig')}:${join(root, 'usr', 'share', 'pkgconfig')}`,
  }
}

function sysroot(goarch) {
  const root = process.env.LEAFEN_LINUX_SYSROOT ? resolve(process.env.LEAFEN_LINUX_SYSROOT) : ''
  if (!root || !existsSync(join(root, '.leafen-sysroot'))) throw new Error('LEAFEN_LINUX_SYSROOT names no folder desktop/build/linux/sysroot.sh made')
  const made = readFileSync(join(root, '.leafen-sysroot'), 'utf8').trim()
  if (made !== goarch) throw new Error(`LEAFEN_LINUX_SYSROOT holds ${made}'s files, not ${goarch}'s`)
  return root
}

// linuxPackagesInDocker builds the packages in the builder, on a Mac or
// Windows computer: the checkout as it stands, stamped here, where its Git
// history is.
export function linuxPackagesInDocker(product, goarch, out, args) {
  const image = `leafen-desktop-linux-builder:${goarch}`
  run('docker', ['build', '--build-arg', `LEAFEN_ARCH=${goarch}`, '-t', image, join(product, 'desktop', 'build', 'linux')], { show: true })
  const modules = run('go', ['env', 'GOMODCACHE'], { cwd: product }).trim() || join(homedir(), 'go', 'pkg', 'mod')
  const downloads = join(modules, 'cache', 'download')
  mkdirSync(out, { recursive: true })
  run('docker', ['run', '--rm', '-v', `${product}:/leafen`, '-v', `${out}:/out`, '-v', 'leafen-desktop-linux-go:/go',
    ...(existsSync(downloads) ? ['-v', `${downloads}:/modules:ro`, '-e', 'GOPROXY=file:///modules,https://proxy.golang.org,direct'] : []),
    image, 'node', 'scripts/package-desktop.mjs', ...args, '--out', '/out', '--stamped'], { show: true })
}

// ---- Packages ----

// linuxPackages lays out the installed app and makes the .deb and the
// AppImage of it, and the AppImage's .zsync, as [kind, file].
export function linuxPackages({ product, program, notices, version, goarch, name, work, out, check }) {
  const source = join(product, 'desktop', 'build', 'linux')
  const layout = (root, place) => {
    const folder = join(root, place)
    mkdirSync(folder, { recursive: true })
    const share = join(root, 'usr', 'share')
    mkdirSync(join(share, 'applications'), { recursive: true })
    copyFileSync(join(source, `${appId}.desktop`), join(share, 'applications', `${appId}.desktop`))
    for (const size of [256, 512]) {
      const icons = join(share, 'icons', 'hicolor', `${size}x${size}`, 'apps')
      mkdirSync(icons, { recursive: true })
      copyFileSync(join(source, `icon-${size}.png`), join(icons, `${appId}.png`))
    }
    const documents = join(share, 'doc', 'leafen')
    mkdirSync(documents, { recursive: true })
    for (const [file, named] of notices) copyFileSync(file, join(documents, named === 'LICENSE' ? 'copyright' : named))
    copyFileSync(program, join(folder, basename(program)))
    chmodSync(join(folder, basename(program)), 0o755)
    return folder
  }
  const deb = join(out, `${name}.deb`)
  const image = join(out, `${name}.AppImage`)
  debian({ source, layout, program, version, goarch, work, file: deb, check })
  appImage({ layout, program, version, goarch, work, file: image, check })
  if (!updateInformation(version, goarch)) return [['deb', deb], ['appimage', image]]
  // Made last, of the file as it is published.
  const zsync = join(out, `${latestAppImage(goarch)}.zsync`)
  if (!check) {
    makeZsync(image, zsync, goarch)
    checkZsync(zsync, image, goarch)
  }
  return [['deb', deb], ['appimage', image], ['zsync', zsync]]
}

// The program's libraries as Debian's and Ubuntu's packages name them, by the
// name the program asks for; the C library by the newest version it uses.
const packagesOf = {
  'libgtk-4.so.1': 'libgtk-4-1 (>= 4.14)', 'libwebkitgtk-6.0.so.4': 'libwebkitgtk-6.0-4 (>= 2.44)', 'libjavascriptcoregtk-6.0.so.1': 'libjavascriptcoregtk-6.0-1 (>= 2.44)',
  'libsoup-3.0.so.0': 'libsoup-3.0-0', 'libglib-2.0.so.0': 'libglib2.0-0t64 (>= 2.80)', 'libgobject-2.0.so.0': 'libglib2.0-0t64 (>= 2.80)', 'libgio-2.0.so.0': 'libglib2.0-0t64 (>= 2.80)',
  'libgdk_pixbuf-2.0.so.0': 'libgdk-pixbuf-2.0-0', 'libcairo.so.2': 'libcairo2', 'libpango-1.0.so.0': 'libpango-1.0-0', 'libX11.so.6': 'libx11-6',
}

function debianDepends(program) {
  const needed = librariesOf(program).filter((library) => !/^(?:ld-linux|libc\.so|libm\.so|libdl\.so|libpthread\.so|libresolv\.so|librt\.so)/u.test(library))
  const unknown = needed.filter((library) => !packagesOf[library])
  if (unknown.length) throw new Error(`no Debian package is known for ${unknown.join(', ')}: add it to packagesOf`)
  const versions = [...run('readelf', ['-V', '-W', program]).matchAll(/GLIBC_(\d+)\.(\d+)/gu)].map((match) => [Number(match[1]), Number(match[2])])
  const [major, minor] = versions.sort((a, b) => b[0] - a[0] || b[1] - a[1])[0] ?? [2, 38]
  return [...new Set([`libc6 (>= ${major}.${minor})`, ...needed.map((library) => packagesOf[library])]), 'xdg-utils'].sort()
}

function debian({ source, layout, program, version, goarch, work, file, check }) {
  const root = join(work, 'deb')
  layout(root, join('usr', 'lib', 'leafen'))
  mkdirSync(join(root, 'usr', 'bin'), { recursive: true })
  symlinkSync(`../lib/leafen/${basename(program)}`, join(root, 'usr', 'bin', basename(program)))
  // postinst puts the profile in place and postrm takes it away: one of
  // dpkg's own configuration files would stay behind the removed app, to be
  // loaded at every start of the computer.
  copyFileSync(join(source, 'apparmor'), join(root, 'usr', 'lib', 'leafen', 'apparmor'))
  const control = join(root, 'DEBIAN')
  mkdirSync(control)
  const depends = check ? ['libc6'] : debianDepends(program)
  // A version with a pre-release comes before the release in Debian's order too.
  writeFileSync(join(control, 'control'), [
    'Package: leafen', `Version: ${version.replace('-', '~')}`, `Architecture: ${goarch}`, 'Maintainer: Leafen <hello@leafen.org>',
    `Installed-Size: ${Math.ceil(folderSize(root) / 1024)}`, `Depends: ${depends.join(', ')}`,
    'Recommends: gnome-keyring | kwalletmanager, gstreamer1.0-libav, gstreamer1.0-gl, xdg-desktop-portal',
    'Section: editors', 'Priority: optional', 'Homepage: https://leafen.org',
    'Description: Pages, messenger, drive and office on your own computer',
    ' Leafen keeps your notes, documents, databases, messages and files on this',
    ' computer and serves them to your other devices. It works without the',
    ' internet, and AI agents can work in it beside you.', ''].join('\n'))
  for (const script of ['postinst', 'postrm']) {
    copyFileSync(join(source, script), join(control, script))
    chmodSync(join(control, script), 0o755)
  }
  openToAll(root)
  if (check) return
  rmSync(file, { force: true })
  run('dpkg-deb', ['--root-owner-group', '-Zzstd', '-z15', '--build', root, file])
}

// ---- The AppImage ----

function librariesOf(file) {
  return [...run('readelf', ['-d', '-W', file]).matchAll(/\(NEEDED\)[^\n]*\[([^\]]+)\]/gu)].map((match) => match[1])
}

const isProgram = (file) => readFileSync(file, { flag: 'r' }).subarray(0, 4).equals(Buffer.from([0x7f, 0x45, 0x4c, 0x46]))

// appImage carries the app with the libraries its window needs, what those
// load as they run, and WebKit's own programs, each finding the others beside
// itself, so nothing is said in the environment that the programs the app
// starts would hear (desktop/launch_linux.go).
function appImage({ layout, program, version, goarch, work, file, check }) {
  const root = join(work, 'AppDir')
  const bin = layout(root, join('usr', 'bin'))
  const says = { version, goarch, architecture: runtimes[goarch].label }
  const entry = join('usr', 'share', 'applications', `${appId}.desktop`)
  writeFileSync(join(root, entry), appImageEntry(readFileSync(join(root, entry), 'utf8'), says))
  checkEntry(readFileSync(join(root, entry), 'utf8'), says)
  const libraries = join(root, 'usr', 'lib')
  const share = join(root, 'usr', 'share')
  mkdirSync(libraries, { recursive: true })
  symlinkSync(`usr/bin/${basename(program)}`, join(root, 'AppRun'))
  symlinkSync(entry, join(root, `${appId}.desktop`))
  symlinkSync(`usr/share/icons/hicolor/256x256/apps/${appId}.png`, join(root, `${appId}.png`))
  symlinkSync(`${appId}.png`, join(root, '.DirIcon'))
  if (check) return
  const from = sysroot(goarch)
  const system = join(from, 'usr', 'lib', triplets[goarch])
  const copy = (place, to, keep = () => true) => {
    const found = join(system, place)
    if (!existsSync(found)) throw new Error(`${found} isn't there`)
    cpSync(found, join(libraries, to), { recursive: true, dereference: true, filter: (path) => lstatSync(path).isDirectory() || keep(basename(path)) })
  }
  const plugins = (names) => (file) => names.some((name) => file === `libgst${name}.so`)
  copy('webkitgtk-6.0', 'webkitgtk-6.0', (each) => each !== 'MiniBrowser')
  copy('gtk-4.0', 'gtk-4.0', (each) => each.endsWith('.so'))
  copy('gdk-pixbuf-2.0/2.10.0/loaders', '', (each) => each === 'libpixbufloader-svg.so')
  copy('gio/modules', 'gio/modules', (each) => /^lib(?:gio|dconf)/u.test(each))
  copy('gstreamer-1.0', 'gstreamer-1.0', plugins(['alsa', 'app', 'audioconvert', 'audiofx', 'audiomixer', 'audioparsers', 'audiorate', 'audioresample', 'autodetect',
    'coreelements', 'flac', 'gio', 'isomp4', 'matroska', 'mpg123', 'ogg', 'opengl', 'opus', 'playback', 'pulseaudio', 'rtp', 'rtpmanager', 'subparse', 'theora', 'typefindfunctions',
    'video4linux2', 'videoconvertscale', 'videofilter', 'videorate', 'volume', 'vorbis', 'vpx', 'wavparse']))
  copyFileSync(join(from, 'usr', 'lib', triplets[goarch], 'gstreamer1.0', 'gstreamer-1.0', 'gst-plugin-scanner'), join(libraries, 'gstreamer-1.0', 'gst-plugin-scanner'))
  // gdk-pixbuf reads which loaders there are from a list with their places:
  // one that names no folder is found as any library is, beside the others.
  mkdirSync(join(libraries, 'gdk-pixbuf-2.0'), { recursive: true })
  writeFileSync(join(libraries, 'gdk-pixbuf-2.0', 'loaders.cache'), ['"libpixbufloader-svg.so"', '"svg" 6 "gdk-pixbuf" "Scalable Vector Graphics" "LGPL"',
    '"image/svg+xml" "image/svg" "image/svg-xml" "image/vnd.adobe.svg+xml" "text/xml-svg" "image/svg+xml-compressed" ""', '"svg" "svgz" "svg.gz" ""',
    '" <svg" "*    " 100', '" <!DOCTYPE svg" "*             " 100', '', ''].join('\n'))
  carryLibraries(system, libraries, [join(bin, basename(program)), ...programsIn(libraries)])
  sayWhatIsCarried(from, share, libraries)
  webKitPrograms(libraries, `/usr/lib/${triplets[goarch]}/webkitgtk-6.0`)
  findEachOther(root, libraries)
  // The settings GTK and WebKit read, compiled here, and GTK's own icons:
  // GTK's settings are its version's own, and the desktop's are for a computer
  // without them, whose own come first (desktop/launch_linux.go).
  for (const [schemas, held] of [[join(share, 'leafen', 'schemas'), /^org\.gtk\.gtk4\./u], [join(share, 'glib-2.0', 'schemas'), /^(?!org\.gtk\.)/u]]) {
    mkdirSync(schemas, { recursive: true })
    for (const each of readdirSync(join(from, 'usr', 'share', 'glib-2.0', 'schemas'))) {
      if (/\.(?:xml|override)$/u.test(each) && held.test(each)) copyFileSync(join(from, 'usr', 'share', 'glib-2.0', 'schemas', each), join(schemas, each))
    }
    run('glib-compile-schemas', [schemas])
  }
  for (const theme of ['Adwaita', 'hicolor']) {
    cpSync(join(from, 'usr', 'share', 'icons', theme), join(share, 'icons', theme), { recursive: true, force: false, verbatimSymlinks: true })
  }
  openToAll(root)
  const files = join(work, 'app.squashfs')
  run('mksquashfs', [root, files, '-noappend', '-root-owned', '-comp', 'zstd', '-Xcompression-level', '19', '-b', '1M', '-mkfs-time', '0', '-no-xattrs', '-quiet', '-no-progress'])
  const runtime = appImageRuntime(goarch)
  copyFileSync(runtime, file)
  appendFileSync(file, readFileSync(files))
  sayWhereUpdatesAre(file, says)
  chmodSync(file, 0o755)
  checkAppImage(file, { runtime, entry, ...says })
}

function programsIn(folder) {
  return readdirSync(folder, { withFileTypes: true, recursive: true }).filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name)).filter(isProgram)
}

// carryLibraries copies every library the programs ask for, and those ask for
// in turn, but the computer's own. A few are in a folder of their own beside
// the one that asks for them.
function carryLibraries(system, libraries, programs) {
  const waiting = [...programs]
  const apart = new Map(readdirSync(system, { withFileTypes: true }).filter((entry) => entry.isDirectory())
    .flatMap((entry) => readdirSync(join(system, entry.name)).map((file) => [file, join(system, entry.name, file)])))
  while (waiting.length) {
    for (const library of librariesOf(waiting.pop())) {
      const carried = join(libraries, library)
      if (computersOwn.has(library) || existsSync(carried)) continue
      const found = [join(system, library), apart.get(library) ?? ''].find((each) => existsSync(each))
      if (!found) throw new Error(`${library} isn't among Ubuntu's files (desktop/build/linux/sysroot.sh)`)
      copyFileSync(realpathSync(found), carried)
      chmodSync(carried, 0o755)
      waiting.push(carried)
    }
  }
}

// sayWhatIsCarried puts the license of each Ubuntu package the AppImage
// carries files of beside them, with a list of the packages, their versions
// and where their sources are.
function sayWhatIsCarried(from, share, libraries) {
  const owners = new Map()
  for (const list of readdirSync(join(from, '.packages')).filter((name) => name.endsWith('.files'))) {
    for (const file of readFileSync(join(from, '.packages', list), 'utf8').split('\n')) {
      if (!file.endsWith('/')) owners.set(basename(file), [...owners.get(basename(file)) ?? [], list.replace(/\.files$/u, '')])
    }
  }
  // A library's own file is named by its whole version, and the name programs
  // ask for is a link to it in the same package.
  const carried = new Set(['adwaita-icon-theme', 'hicolor-icon-theme', 'gsettings-desktop-schemas'])
  for (const file of [...programsIn(libraries)]) {
    const names = owners.get(basename(file))
    if (!names) throw new Error(`no package is known for ${basename(file)}`)
    carried.add(names[0])
  }
  const lines = []
  for (const name of [...carried].sort()) {
    const [, version, source, sourceVersion] = readFileSync(join(from, '.packages', `${name}.named`), 'utf8').trim().split(' ')
    const license = join(from, 'usr', 'share', 'doc', name, 'copyright')
    if (!existsSync(license)) throw new Error(`${name} has no copyright file`)
    const folder = join(share, 'doc', name)
    mkdirSync(folder, { recursive: true })
    copyFileSync(realpathSync(license), join(folder, 'copyright'))
    lines.push(`${name} ${version}`, `  license: usr/share/doc/${name}/copyright`, `  source: https://launchpad.net/ubuntu/+source/${source}/${sourceVersion}`)
  }
  writeFileSync(join(share, 'doc', 'leafen', 'CARRIED-LIBRARIES.txt'), [
    'What this AppImage carries from Ubuntu 24.04 beside Leafen\'s own program:',
    'the libraries its window needs, each under its own license. Leafen changes',
    'none of them but where they look for each other, and in WebKitGTK\'s the',
    'folder its programs are in (scripts/package-desktop-linux.mjs in Leafen\'s',
    'source). To use other versions, unpack this file (--appimage-extract) and put',
    'them in the place of those in usr/lib.', '', ...lines, ''].join('\n'))
}

// webKitPrograms has WebKit's library start its programs from the folder
// beside it: the folder is written into the library, an address of the
// computer it was built on, and becomes one from where the app runs
// (desktop/launch_linux.go), filled with zeros to its length. Only the whole
// of it is changed: the folder its page's part is in starts the same and is
// said to the library otherwise.
function webKitPrograms(libraries, folder) {
  const library = join(libraries, 'libwebkitgtk-6.0.so.4')
  const bytes = readFileSync(library)
  const before = Buffer.from(`${folder}\0`)
  const after = Buffer.alloc(before.length)
  after.write('././webkitgtk-6.0/')
  let changed = 0
  for (let at = bytes.indexOf(before); at >= 0; at = bytes.indexOf(before, at + before.length)) {
    after.copy(bytes, at)
    changed++
  }
  if (!changed) throw new Error(`${library} names no ${folder}`)
  writeFileSync(library, bytes)
}

// findEachOther has every program and library look for its libraries in the
// AppImage's folder of them, by where it is itself.
function findEachOther(root, libraries) {
  for (const each of programsIn(join(root, 'usr'))) {
    const up = dirname(each).slice(libraries.length).split('/').filter(Boolean).map(() => '..').join('/')
    const place = each.startsWith(`${libraries}/`) ? (up ? `$ORIGIN/${up}` : '$ORIGIN') : '$ORIGIN/../lib'
    run('patchelf', ['--force-rpath', '--set-rpath', place, each])
  }
}

function appImageRuntime(goarch) {
  const { id, sha256 } = runtimes[goarch]
  const cache = process.env.LEAFEN_APPIMAGE_RUNTIME_CACHE || join(homedir(), '.cache', 'leafen-appimage')
  const file = join(cache, `runtime-${goarch}-${sha256.slice(0, 12)}`)
  if (!existsSync(file)) {
    mkdirSync(cache, { recursive: true })
    run('curl', ['-sSL', '--fail', '-H', 'Accept: application/octet-stream', '-o', file, `https://api.github.com/repos/AppImage/type2-runtime/releases/assets/${id}`])
  }
  if (createHash('sha256').update(readFileSync(file)).digest('hex') !== sha256) {
    rmSync(file, { force: true })
    throw new Error(`the AppImage runtime ${id} isn't the one pinned here`)
  }
  return file
}

function folderSize(folder) {
  return readdirSync(folder, { withFileTypes: true, recursive: true }).filter((entry) => entry.isFile())
    .reduce((total, entry) => total + statSync(join(entry.parentPath, entry.name)).size, 0)
}

// openToAll gives every folder and file the modes an installed program's have,
// whatever the builder's own.
function openToAll(root) {
  chmodSync(root, 0o755)
  for (const entry of readdirSync(root, { withFileTypes: true, recursive: true })) {
    const path = join(entry.parentPath, entry.name)
    if (entry.isSymbolicLink()) continue
    chmodSync(path, entry.isDirectory() || statSync(path).mode & 0o100 ? 0o755 : 0o644)
  }
}
