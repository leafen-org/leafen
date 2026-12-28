// What a release names, anyone can fetch: Leafen's own commit, and the
// messenger's, the drive's and the office's, which its APP_COMMITS names. A
// release's build stamp lists those commits' histories (scripts/stamp-build.mjs),
// so one nobody outside has would put its name and its subjects, and those of
// every commit before it, into the program. This is the one place that says
// which commits a release may name; what makes one asks here: the desktop
// packages (scripts/package-desktop.mjs), the stamp itself (stamp-build.mjs
// --release) and, by the stamp, the release image, built by its workflow or by
// scripts/publish-image.sh. Builds that aren't released ask nothing.
//
// A commit may be named
// - when a branch of its public repository holds it, as this checkout last
//   fetched them (a remote whose address is that repository's), or
// - when whoever makes the release names it as the public one, before it is
//   pushed: --commit for Leafen's, --app-commits for the three. It must stand
//   on the public main fetched last, so that all before it is public but the
//   commits made for the release; where no public main is here, it must have
//   nothing before it: a repository's first.
//
// Anything else is refused, and so is an app whose public repository isn't
// known here: that can't be told from one nobody can fetch. Leafen's own
// checkout without a remote of the public repository — a copy published
// elsewhere — is let through, as its commits are its own to name.
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

/** Where the four are published, each by its name. */
export const publishedAt = 'https://github.com/leafen-org'

/** The apps' names and commits an APP_COMMITS holds. */
export function namedCommits(text) {
  return new Map(text.split('\n').map((line) => line.match(/^(\S+) ([0-9a-f]{40})$/u)).filter(Boolean).map(([, app, commit]) => [app, commit]))
}

function git(folder, ...args) {
  const result = spawnSync('git', ['-C', folder, ...args], { encoding: 'utf8', maxBuffer: 256 << 20 })
  return { ok: result.status === 0, said: (result.stdout ?? '').trim() }
}

// One address however it is written: git@host:path, ssh://git@host/path and
// https://host/path, with .git or without.
const address = (url) => url.replace(/^ssh:\/\/git@/u, 'https://').replace(/^git@([^:/]+):/u, 'https://$1/').replace(/\/+$/u, '').replace(/\.git$/u, '')

// The remotes of a repository that are its public one, by the address written
// in its settings.
function publicRemotes(folder, url) {
  return git(folder, 'config', '--get-regexp', '^remote\\..*\\.url$').said.split('\n').filter(Boolean)
    .map((line) => [line.slice('remote.'.length, line.indexOf('.url ')), line.slice(line.indexOf(' ') + 1)])
    .filter(([, written]) => address(written) === address(url)).map(([name]) => name)
}

// Why a commit may not be named, or '' when it may. isIt words the commit.
function refused({ folder, commit, url, named, unknownPasses, isIt }) {
  const remotes = publicRemotes(folder, url)
  const branches = remotes.flatMap((name) => git(folder, 'for-each-ref', '--format=%(refname)', `refs/remotes/${name}/`).said.split('\n').filter(Boolean))
  if (remotes.some((name) => git(folder, 'for-each-ref', '--contains', commit, '--format=%(refname)', `refs/remotes/${name}/`).said !== '')) return ''
  if (remotes.length === 0 && unknownPasses) return ''
  if (named) {
    const mains = remotes.map((name) => `refs/remotes/${name}/main`).filter((ref) => branches.includes(ref))
    if (mains.some((main) => git(folder, 'merge-base', '--is-ancestor', main, commit).ok)) return ''
    // As the commit itself says, not as a shallow history shows it.
    if (branches.length === 0 && !/^parent /mu.test(git(folder, 'cat-file', 'commit', commit).said.split('\n\n')[0])) return ''
    return branches.length > 0 ? `${named} names ${commit}, which doesn't stand on the public main of ${url} fetched last: its history would name commits nobody can fetch`
      : `${named} names ${commit}, and whether the commits before it are public can't be told: no branch of ${url} is here`
  }
  return branches.length > 0 ? `${isIt} isn't a commit of the public repository (${remotes.join(', ')})`
    : `whether ${isIt} is public can't be told: no branch of ${url} is here`
}

/**
 * Throws, saying which and why, unless a release may name these commits.
 *
 * @param {object} release
 * @param {string} release.repository Leafen's checkout, the three apps in their folders in it
 * @param {string} [release.commit] Leafen's public commit, named before it is pushed; HEAD's otherwise
 * @param {string} [release.appCommits] a file written as APP_COMMITS that names the three's likewise
 * @param {string} [release.at] where the four are published, unless at publishedAt
 */
export function checkReleaseCommits({ repository, commit = '', appCommits = '', at = publishedAt }) {
  const rev = commit || 'HEAD'
  const own = git(repository, 'rev-parse', '--verify', '--quiet', `${rev}^{commit}`).said
  if (!own) throw new Error(`${rev} is no commit of ${repository}`)
  const refusal = refused({
    folder: repository, commit: own, url: `${at}/leafen`, named: commit && '--commit', unknownPasses: true, isIt: rev,
  })
  if (refusal) throw new Error(`${refusal}: a release names its public commit, so pass --commit <the release's public commit>, whose tree is HEAD's`)

  const apps = namedCommits(git(repository, 'show', `${own}:APP_COMMITS`).said)
  if (apps.size === 0) throw new Error(`${rev} names no commit of the messenger, the drive and the office (APP_COMMITS)`)
  const given = appCommits ? namedCommits(readFileSync(appCommits, 'utf8')) : new Map()
  const refusals = [...apps].map(([app, wanted]) => {
    const folder = join(repository, app)
    if (!existsSync(join(folder, '.git')) || !git(folder, 'cat-file', '-e', `${wanted}^{commit}`).ok) return `${app}: ${wanted}, which APP_COMMITS names, isn't here: run sh scripts/apps.sh`
    if (appCommits && given.get(app) !== wanted) return `${app}: APP_COMMITS names ${wanted}, and ${appCommits} ${given.get(app) ?? 'none'}`
    const why = refused({
      folder, commit: wanted, url: `${at}/${app}`, named: appCommits && '--app-commits', unknownPasses: false, isIt: wanted,
    })
    return why && `${app}: ${why}`
  }).filter(Boolean)
  if (refusals.length) {
    throw new Error(`APP_COMMITS names commits a release may not:\n${refusals.join('\n')}\n` +
      "sh scripts/apps.sh --history fetches their public mains. Before the release's commits are pushed, --app-commits <file> names them, as --commit does Leafen's.")
  }
}
