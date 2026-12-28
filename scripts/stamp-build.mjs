import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gzipSync } from 'node:zlib'
import { checkReleaseCommits, namedCommits } from './release-commits.mjs'

// What the server says of its own build (internal/app/server_build.go): the
// commit it is built from, that commit's time, when it was built and whether
// the source had changes beside the commit, and the commits before it, so a
// server can say what changed since the build it ran before. Run it right
// before every build of the server: the files it writes are ignored by Git
// and embedded by the build, and a stamp left from an earlier build would
// name that build's commit.
//
//   node scripts/stamp-build.mjs                      this checkout's HEAD
//   node scripts/stamp-build.mjs --commit <rev> --out <folder>/internal/app/build_stamp
//       a commit put out with git archive into <folder>, to build there
//   node scripts/stamp-build.mjs --release [--commit <rev>] [--app-commits <file>] [--public-at <address>]
//       for a build that goes out: stops, writing nothing, unless every commit
//       it would name is public (scripts/release-commits.mjs has the rule)
//
// A source put out with git archive carries its commit and the commit's time
// without this (build_stamp/archive.txt, export-subst), but no change list.
// Only the commits' subjects go in, of the commit stamped and those before
// it: a release stamps the public repository's commit, whose history is the
// public one (scripts/package-desktop.mjs --commit, scripts/publish-image.sh).
//
// The messenger, the drive and the office are repositories of their own
// (scripts/apps.sh), and which commit of each a commit of Leafen is built with
// is in its APP_COMMITS. So the commits that brought another of theirs carry
// it, and theirs are listed too, their subjects after the repository's name:
// a change of the messenger's is told as one of the documents' is. They are
// read from their folders in the repository; one that doesn't hold the commit
// is left out, and said so.

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const argument = (name) => {
  const at = process.argv.indexOf(name)
  return at > 0 ? process.argv[at + 1] : undefined
}
const repository = resolve(argument('--repo') ?? productRoot)
const commit = argument('--commit') ?? 'HEAD'
const out = resolve(argument('--out') ?? join(productRoot, 'internal', 'app', 'build_stamp'))
// Enough commits to reach a build that ran days before, at a busy project's pace.
const kept = Number(argument('--commits') ?? 8000)

const gitIn = (folder, ...args) => execFileSync('git', ['-C', folder, ...args], { encoding: 'utf8', maxBuffer: 256 << 20 })
const git = (...args) => gitIn(repository, ...args)
if (process.argv.includes('--release')) {
  try {
    checkReleaseCommits({ repository, commit: argument('--commit'), appCommits: argument('--app-commits'), at: argument('--public-at') })
  } catch (error) {
    console.error(`stamp-build: ${error.message}`)
    process.exit(1)
  }
}
const [hash, time] = git('show', '-s', '--format=%H %ct', commit).trim().split(' ')
const apps = appCommits([hash]).get(hash) ?? new Map()
// Changes beside the commit count only when the build is of the checkout itself:
// its own, and an app's folder at another commit than APP_COMMITS names, or changed.
const changed = (folder) => gitIn(folder, 'status', '--porcelain', '--untracked-files=no').trim() !== ''
const otherwise = ([app, commit]) => {
  const folder = join(repository, app)
  if (!existsSync(folder)) {
    console.error(`${app} isn't here: run sh scripts/apps.sh`)
    process.exit(1)
  }
  return gitIn(folder, 'rev-parse', 'HEAD').trim() !== commit || changed(folder)
}
const modified = !argument('--commit') && (changed(repository) || [...apps].some(otherwise))

// A repository's commits from one back, newest first: { short, parents, at, subject }.
const commitsFrom = (folder, commit, name = '') => gitIn(folder, 'log', '--topo-order', `--max-count=${kept}`, '--format=%h%x09%p%x09%ct%x09%s', '--abbrev=12', commit)
  .split('\n').filter(Boolean).map((line) => {
    const [short, parents, at, ...subject] = line.split('\t')
    return { short, parents: parents.trim().split(' ').filter(Boolean), at: Number(at), subject: `${name ? `${name}: ` : ''}${subject.join(' ')}` }
  })
const commits = commitsFrom(repository, hash)

// The commits that changed APP_COMMITS, by their short hash: the apps' commits each names.
const brought = appCommits(git('log', '--full-history', `--max-count=${kept}`, '--format=%H', hash, '--', 'APP_COMMITS').split('\n').filter(Boolean))
const named = new Map([...brought].map(([commit, held]) => [commit.slice(0, 12), [...held.values()].map((each) => each.slice(0, 12))]))
const histories = [commits]
for (const [app, commit] of apps) {
  try {
    histories.push(commitsFrom(join(repository, app), commit, app))
  } catch {
    console.warn(`${app}'s commits aren't listed: ${commit.slice(0, 12)} isn't in ${join(repository, app)} (sh scripts/apps.sh)`)
  }
}
// Each history keeps its own order; between them, the newer commit first.
const listed = []
while (histories.some((history) => history.length)) {
  const next = histories.filter((history) => history.length).reduce((newest, history) => (history[0].at > newest[0].at ? history : newest))
  listed.push(next.shift())
}
// One commit a line: its hash, its parents (commas between, "-" for none) and,
// after a "+", the apps' commits it brought, its time and its subject.
const lines = listed.map(({ short, parents, at, subject }) => {
  const theirs = named.get(short.slice(0, 12))
  return [short, `${parents.join(',') || '-'}${theirs ? `+${theirs.join(',')}` : ''}`, at, subject].join(' ')
})
mkdirSync(out, { recursive: true })
writeFileSync(join(out, 'stamp.json'), `${JSON.stringify({
  commit: hash, commitTime: Number(time), builtAt: Math.floor(Date.now() / 1000), modified,
  apps: Object.fromEntries(apps),
})}\n`)
writeFileSync(join(out, 'changes.txt.gz'), gzipSync(`${lines.join('\n')}\n`, { level: 9 }))
console.log(`stamped ${hash.slice(0, 12)}${modified ? ' (modified)' : ''} with ${lines.length} commits in ${out}`)

// What APP_COMMITS says at each of these commits: the apps' names and their
// commits. One from before it was there says nothing.
function appCommits(at) {
  const held = new Map()
  if (at.length === 0) return held
  const answer = execFileSync('git', ['-C', repository, 'cat-file', '--batch=%(objecttype) %(objectsize)'], {
    input: at.map((commit) => `${commit}:APP_COMMITS\n`).join(''), encoding: 'latin1', maxBuffer: 256 << 20,
  })
  let from = 0
  for (const commit of at) {
    const end = answer.indexOf('\n', from)
    const [kind, size] = answer.slice(from, end).split(' ')
    from = end + 1
    if (kind !== 'blob') continue
    const text = answer.slice(from, from + Number(size))
    from += Number(size) + 1
    held.set(commit, namedCommits(text))
  }
  return held
}
