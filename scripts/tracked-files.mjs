// Every file Leafen is made of, for the checks that read them all: what Git
// tracks in Leafen and in the messenger's, the drive's and the office's
// repositories inside it (scripts/app-repositories.mjs), by their paths from
// Leafen's top. A repository that is here without Git, as the Docker build's
// copy is, gives every file in its folder but those in the folders left out.
//
// A copy inside some other Git repository is no checkout: Git lists none of
// its files and calls that no error, and the check would have read nothing.
import { execFileSync } from 'node:child_process'
import { readdirSync, realpathSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appRepositories } from './app-repositories.mjs'
import { slashPath } from './source-paths.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const apps = appRepositories.map(({ folder }) => folder)

/** Whether a folder, by its path from Leafen's top, is the top of a Git checkout. */
export function isCheckout(folder) {
  const at = join(root, folder)
  try {
    const top = execFileSync('git', ['rev-parse', '--show-toplevel'], { cwd: at, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim()
    return realpathSync(top) === realpathSync(at)
  } catch {
    return false
  }
}

/** The files, those in a folder of a name in `leftOut` aside where there is no Git to say which are Leafen's. */
export function trackedFiles(leftOut) {
  return ['', ...apps].flatMap((folder) => {
    if (isCheckout(folder)) {
      const listed = execFileSync('git', ['ls-files', '-z'], { cwd: join(root, folder), encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 64 << 20 })
      return listed.split('\0').filter(Boolean).map((file) => (folder ? `${folder}/${file}` : file))
    }
    const files = []
    const walk = (directory) => {
      for (const entry of readdirSync(directory, { withFileTypes: true })) {
        const path = join(directory, entry.name)
        const name = slashPath(relative(root, path))
        if (entry.isDirectory()) {
          if (!leftOut.has(entry.name) && !apps.includes(name)) walk(path)
        } else if (entry.isFile()) {
          files.push(name)
        }
      }
    }
    walk(join(root, folder))
    return files
  })
}
