// What an AppImage manager (AppImageUpdate, AppManager and the others that
// read the same) finds Leafen's newer versions by, and fetches only what
// changed with (scripts/package-desktop-linux.mjs makes the AppImage):
//
// - the update information, one line in the AppImage's own `.upd_info`
//   section: which GitHub release to look in, and for which file;
// - that file, a `.zsync` beside each release's AppImage: a checksum of each
//   of its blocks, by which a manager takes those the older file has from it
//   and the others from the release, and the SHA-1 of the whole;
// - the X-AppImage lines of the desktop entry the AppImage carries: its name,
//   version, architecture and addresses.
//
// Each is read back from the files as they are handed over, and a package
// where one says something else isn't made: a mistake here would leave every
// copy of that version without its next one.

import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { closeSync, openSync, readFileSync, readSync, rmSync, statSync, writeSync } from 'node:fs'
import { basename } from 'node:path'

const owner = 'leafen-org'
const repository = 'leafen'

// A release carries the AppImage under a name without its version too, the
// one Leafen's pages link to. A manager writes the new version under the name
// the `.zsync` gives, so with this one the file stays where it was, and the
// launchers that open it do too.
export const latestAppImage = (goarch) => `leafen-desktop-linux-${goarch}.AppImage`

// updateInformation is the line that says where the newer versions are, in
// the form AppImages have for one on GitHub: the newest release, by a file
// whose name is the same in each. A version with a pre-release says none, for
// the newest release may be older than it.
export function updateInformation(version, goarch) {
  return version.includes('-') ? '' : `gh-releases-zsync|${owner}|${repository}|latest|${latestAppImage(goarch)}.zsync`
}

// entryLines are the desktop entry's own of an AppImage, which a package has
// none of.
function entryLines(version, goarch, architecture) {
  return [
    'X-AppImage-Name=Leafen', `X-AppImage-Version=${version}`, `X-AppImage-Arch=${architecture}`, 'X-AppImage-Homepage=https://leafen.org',
    ...(updateInformation(version, goarch) ? [`X-AppImage-UpdateURL=https://github.com/${owner}/${repository}`] : []),
  ]
}

// appImageEntry is the desktop entry with those lines, at its end: it has one
// group.
export function appImageEntry(entry, { version, goarch, architecture }) {
  return `${entry.trimEnd()}\n${entryLines(version, goarch, architecture).join('\n')}\n`
}

// checkEntry holds the entry an AppImage carries to its version.
export function checkEntry(entry, { version, goarch, architecture }) {
  const said = entry.split('\n').filter((line) => line.startsWith('X-AppImage-'))
  const meant = entryLines(version, goarch, architecture)
  if (said.join('\n') !== meant.join('\n')) throw new Error(`the AppImage's desktop entry says ${said.join(', ') || 'nothing of itself'}, not ${meant.join(', ')}`)
}

function bytesOf(file, at, length) {
  const bytes = Buffer.alloc(length)
  const open = openSync(file, 'r')
  try {
    if (readSync(open, bytes, 0, length, at) !== length) throw new Error(`${file} ends early`)
  } finally {
    closeSync(open)
  }
  return bytes
}

// The runtime at the AppImage's start is an ELF program of 64 bits, its
// section headers last, and the app's files begin where it ends.
function runtimeOf(image) {
  const head = bytesOf(image, 0, 64)
  if (!head.subarray(0, 5).equals(Buffer.from([0x7f, 0x45, 0x4c, 0x46, 2]))) throw new Error(`${image} doesn't start with the AppImage runtime`)
  const [at, size, count, names] = [Number(head.readBigUInt64LE(0x28)), head.readUInt16LE(0x3a), head.readUInt16LE(0x3c), head.readUInt16LE(0x3e)]
  const headers = bytesOf(image, at, size * count)
  const header = (index) => ({
    name: headers.readUInt32LE(index * size), at: Number(headers.readBigUInt64LE(index * size + 24)), length: Number(headers.readBigUInt64LE(index * size + 32)),
  })
  const words = bytesOf(image, header(names).at, header(names).length)
  const section = Array.from({ length: count }, (_, index) => header(index))
    .find((each) => words.toString('latin1', each.name, words.indexOf(0, each.name)) === '.upd_info')
  if (!section) throw new Error('the AppImage runtime has no place for the update information')
  return { end: at + size * count, section, information: bytesOf(image, section.at, section.length) }
}

// sayWhereUpdatesAre writes the update information into the AppImage, in the
// place its runtime keeps for it: nothing moves, and no other byte changes.
export function sayWhereUpdatesAre(image, { version, goarch }) {
  const said = Buffer.from(updateInformation(version, goarch))
  const { section } = runtimeOf(image)
  if (said.length >= section.length) throw new Error(`the update information is ${said.length} bytes, and the AppImage has room for ${section.length - 1}`)
  const file = openSync(image, 'r+')
  try {
    writeSync(file, said, 0, said.length, section.at)
  } finally {
    closeSync(file)
  }
}

// makeZsync writes the `.zsync` of the finished AppImage. It names the file
// beside it, so it holds wherever the two are published together.
export function makeZsync(image, file, goarch) {
  const name = latestAppImage(goarch)
  rmSync(file, { force: true })
  const made = spawnSync('zsyncmake', ['-f', name, '-u', name, '-o', file, image], { encoding: 'utf8', timeout: 600_000 })
  if (made.status !== 0) throw new Error(`zsyncmake failed${made.error ? ` (${made.error.message})` : ''}${made.stderr ? `: ${made.stderr.trim()}` : ''}`)
}

// checkAppImage reads the finished files back: the runtime is the one pinned
// but for its line, the line is the one meant, and the entry inside is this
// version's.
export function checkAppImage(image, { runtime, version, goarch, architecture, entry }) {
  const pinned = readFileSync(runtime)
  const { end, section, information } = runtimeOf(image)
  const said = information.toString('utf8', 0, information.indexOf(0))
  if (said !== updateInformation(version, goarch) || information.subarray(said.length).some((byte) => byte !== 0)) {
    throw new Error(`the AppImage says its updates are at ${JSON.stringify(said)}, not ${JSON.stringify(updateInformation(version, goarch))}`)
  }
  const carried = bytesOf(image, 0, pinned.length)
  information.fill(0).copy(carried, section.at)
  if (end !== pinned.length || !carried.equals(pinned)) throw new Error('the AppImage\'s runtime was changed beside its update information')
  const files = spawnSync('unsquashfs', ['-o', String(end), '-cat', image, entry], { encoding: 'utf8', timeout: 600_000 })
  if (files.status !== 0) throw new Error(`the AppImage's ${entry} can't be read${files.error ? ` (${files.error.message})` : ''}: ${files.stderr?.trim()}`)
  checkEntry(files.stdout, { version, goarch, architecture })
}

// checkZsync holds the `.zsync` to the AppImage as it is published: its own
// lines are text, up to an empty one.
export function checkZsync(file, image, goarch) {
  const bytes = readFileSync(file)
  const lines = new Map(bytes.toString('latin1', 0, bytes.indexOf('\n\n')).split('\n').map((line) => [line.slice(0, line.indexOf(': ')), line.slice(line.indexOf(': ') + 2)]))
  const meant = {
    Filename: latestAppImage(goarch), URL: latestAppImage(goarch), Length: String(statSync(image).size),
    'SHA-1': createHash('sha1').update(readFileSync(image)).digest('hex'),
  }
  for (const [name, value] of Object.entries(meant)) {
    if (lines.get(name) !== value) throw new Error(`${basename(file)} says ${name} is ${lines.get(name)}, and the AppImage's is ${value}`)
  }
}
