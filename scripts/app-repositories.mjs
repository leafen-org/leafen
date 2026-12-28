// The messenger, the drive and the office are repositories of their own that
// Leafen is built with, each in the folder of its name at Leafen's top
// (scripts/apps.sh brings them in). Leafen's checks and generators read their
// files as they read Leafen's own, and take where those are from here, by
// scripts/app-repositories.json, so none keeps a list of its own.
//
// A check that walks a folder finds nothing wrong in one that isn't there. So
// importing this ends the script when a folder named there is missing, and
// says how to bring it in: no check passes without having seen the apps.
import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const listed = JSON.parse(readFileSync(join(root, 'scripts/app-repositories.json'), 'utf8')).repositories

/** Each app's repository: its folder, and what Leafen reads of it, all by their paths from Leafen's top. */
export const appRepositories = listed.map(({ folder, screens, server, contracts, engines }) => ({
  folder,
  screens: `${folder}/${screens}`,
  server: server && `${folder}/${server}`,
  contracts: `${folder}/${contracts}`,
  engines: engines.map((engine) => `${folder}/${engine}`),
}))

const absent = appRepositories.flatMap(({ folder, screens, server, contracts, engines }) =>
  existsSync(join(root, folder)) ? [`${screens}/package.json`, server, contracts, ...engines].filter((path) => path && !existsSync(join(root, path))) : [folder])
if (absent.length > 0) {
  console.error(`Leafen is built with the messenger, the drive and the office, and ${absent.join(', ')} ${absent.length > 1 ? "aren't" : "isn't"} here: ` +
    'run sh scripts/apps.sh, which brings them in.')
  process.exit(1)
}
// The commits are named for the same repositories, or one of them would be built with and never read.
const pinned = readFileSync(join(root, 'APP_COMMITS'), 'utf8').split('\n').filter((line) => line && !line.startsWith('#')).map((line) => line.split(' ')[0])
if (pinned.toSorted().join() !== appRepositories.map(({ folder }) => folder).toSorted().join()) {
  console.error(`APP_COMMITS names ${pinned.join(', ')}, and scripts/app-repositories.json ${appRepositories.map(({ folder }) => folder).join(', ')}: name the same repositories in both.`)
  process.exit(1)
}

/** The apps' screens, each a web app of its own. */
export const appScreens = appRepositories.map(({ screens }) => screens)

/** Every service's screens beside the documents': the apps' and the app platform's frame, which is Leafen's own. */
export const serviceScreens = [...appScreens, 'platform-web']

/** The apps' server code, in Go. */
export const appServers = appRepositories.map(({ server }) => server).filter(Boolean)

/** The office's engines' folders, each with its package, as an app of the catalog has it. */
export const appEngines = appRepositories.flatMap(({ engines }) => engines)

/** Every contract, Leafen's own and the apps', in the order of their names: its file's name, the folder it is in and its path. */
export function everyContract() {
  const found = ['contracts', ...appRepositories.map(({ contracts }) => contracts)].flatMap((folder) =>
    readdirSync(join(root, folder)).filter((name) => name.endsWith('.json')).map((name) => ({ name, folder, path: `${folder}/${name}` })))
  found.sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))
  const twice = found.find(({ name }, at) => name === found[at + 1]?.name)
  if (twice) throw new Error(`${twice.name} is in ${found.filter(({ name }) => name === twice.name).map(({ folder }) => folder).join(' and ')}: a contract is in one place`)
  return found
}
