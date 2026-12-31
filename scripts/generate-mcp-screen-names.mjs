// Writes the names of the screens an agent's texts send its person to, in
// each language the web app's catalogs have them, for the server
// (mcp_screen_names.go): an agent tells a person where to press in the words
// of that person's own screen. A language without a name shows the English.
// It writes the services' names beside them, as the service chooser says
// them, which the server calls each service by in a person's language
// (app.Service's Names): what a page's file opens in, a page's history, the
// server's list of its services. And the names the server gives what it
// makes for someone (server_generated_names.go), in the languages but English
// and Korean, which stand there; the same for what Leafen's own apps name
// their data, and for a plugin's places. And, for the web, what a new
// status's groups are named in every language (statusGroupNames.generated.ts)
// and what a new sprint is (newSprintNames.generated.ts).
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gofmt } from './gofmt.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const locales = resolve(productRoot, 'web/src/locales')
const output = resolve(productRoot, 'internal/app/mcp_screen_names.generated.go')
const groupsOutput = resolve(productRoot, 'web/src/components/database/statusGroupNames.generated.ts')
const sprintsOutput = resolve(productRoot, 'web/src/lib/newSprintNames.generated.ts')
const check = process.argv.includes('--check')

// Each screen name, by the catalog entry the screen draws it from.
const screens = {
  connectAgent: ['sidebar', 'connectAgent'],
  settings: ['sidebar', 'settings'],
  preferences: ['workspaceSettingsDialog', 'preferencesTitle'],
  // Preferences' last section, which holds the row below.
  install: ['desktopBackground', 'finishSkippedSection'],
  finishSkipped: ['desktopBackground', 'finishSkipped'],
  agents: ['workspaceSettingsDialog', 'navAiConnections'],
  agentsMore: ['workspaceSettingsDialog', 'agents.more'],
  agentsOtherComputer: ['workspaceSettingsDialog', 'agents.otherComputer'],
  agentsConnected: ['workspaceSettingsDialog', 'agents.connectedTitle'],
  // A connected agent's row menu's way to its own page.
  agentsOpenPage: ['workspaceSettingsDialog', 'agents.openPage'],
  // An MCP token's page's switch for every page.
  tokenAllPages: ['workspaceSettingsDialog', 'developerTools.mcpToken.allPages'],
  connections: ['workspaceSettingsDialog', 'navIntegrations'],
  people: ['workspaceSettingsDialog', 'navPeople'],
  importedPeople: ['importedPeopleMapping', 'title'],
  general: ['workspaceSettingsDialog', 'navGeneral'],
  import: ['workspaceSettingsDialog', 'navImports'],
  // What a move from a Leafen file says it comes from (notion_migration_source.go).
  leafenFile: ['importDialog', 'archive.sourceName'],
  workspaceMove: ['workspaceSettingsDialog', 'move.title'],
  workspaceMoveOut: ['workspaceSettingsDialog', 'move.outTitle'],
  workspaceMoveIn: ['workspaceSettingsDialog', 'move.inTitle'],
  // The server management page, which holds the server's sections below.
  serverAdmin: ['serverConsole', 'page.title'],
  serverBackups: ['serverConsole', 'nav.data'],
  serverEmail: ['serverConsole', 'nav.email'],
  serverSignIn: ['serverConsole', 'nav.providers'],
  serverSSO: ['workspaceSettingsDialog', 'serverSSO.connectionsTitle'],
  serverMap: ['serverConsole', 'nav.map'],
  serverApps: ['serverConsole', 'nav.apps'],
  serverUsers: ['serverConsole', 'nav.users'],
  accountSecurity: ['workspaceSettingsDialog', 'navAccountSecurity'],
  serverStandby: ['serverConsole', 'nav.standby'],
  serverRemoteAccess: ['serverConsole', 'nav.tunnel'],
  serverRestore: ['serverConsole', 'nav.restore'],
  serverGeneral: ['serverConsole', 'nav.general'],
  // Server › General's section for the commercial license file.
  commercialLicense: ['serverConsole', 'license.title'],
  serverMove: ['serverConsole', 'serverMove.title'],
  serverMoveIn: ['serverConsole', 'serverMove.inOpen'],
  standbyAdd: ['serverConsole', 'standby.add'],
  standbyJoin: ['serverConsole', 'standby.joinTitle'],
  standbyTakeOver: ['serverConsole', 'standby.takeOver'],
  standbyKeepApart: ['serverConsole', 'replication.keepApart'],
  // The sign-in screen's way in with a signed-in device's code, and its
  // agent's approval right under it.
  signInEnterCode: ['authGate', 'enterCode'],
  signInAgent: ['authGate', 'agentSignIn'],
  addDevice: ['workspaceSettingsDialog', 'addDevice'],
}

const catalogs = new Map()
const read = (language, namespace) => {
  const key = `${language}/${namespace}`
  if (!catalogs.has(key)) {
    const file = resolve(locales, language, `${namespace}.json`)
    catalogs.set(key, existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : {})
  }
  return catalogs.get(key)
}
const entry = (language, [namespace, path]) => {
  const value = path.split('.').reduce((at, part) => (at && typeof at === 'object' ? at[part] : undefined), read(language, namespace))
  return typeof value === 'string' && value.trim() ? value.trim() : ''
}

const languages = readdirSync(locales, { withFileTypes: true }).filter((item) => item.isDirectory()).map((item) => item.name).sort()
const missing = Object.entries(screens).filter(([, source]) => !entry('en', source)).map(([name]) => name)
if (missing.length) {
  console.error(`mcp screen names missing in English: ${missing.join(', ')}`)
  process.exit(1)
}
const rows = languages.map((language) => [language, Object.entries(screens).map(([name, source]) => [name, entry(language, source)]).filter(([, label]) => label)])
  .filter(([, names]) => names.length).map(([language, names]) => {
  // The values line up as gofmt lines them up.
  const width = Math.max(...names.map(([name]) => JSON.stringify(name).length)) + 1
  const line = ([name, label]) => `\t\t${`${JSON.stringify(name)}:`.padEnd(width)} ${JSON.stringify(label)},`
  return `\t${JSON.stringify(language)}: {\n${names.map(line).join('\n')}\n\t},`
})
// Each service's name, by the service's name on the server and the catalog entry the service chooser draws it from.
const services = {
  pages: ['desktopLanding', 'pages'],
  messenger: ['desktopLanding', 'messenger'],
  drive: ['desktopLanding', 'drive'],
  office: ['desktopLanding', 'office'],
}
const missingServices = Object.entries(services).filter(([, source]) => !entry('en', source)).map(([name]) => name)
if (missingServices.length) {
  console.error(`service names missing in English: ${missingServices.join(', ')}`)
  process.exit(1)
}
const serviceRows = Object.entries(services).map(([name, source]) => {
  const said = languages.map((language) => [language, entry(language, source)]).filter(([, label]) => label)
  return `\t${JSON.stringify(name)}: {${said.map(([language, label]) => `${JSON.stringify(language)}: ${JSON.stringify(label)}`).join(', ')}},`
})
// What the server names what it makes for someone, by the field of its generatedNames that holds it.
const made = {
  ParentItem: ['databaseView', 'parentItemPropertyName'],
  SubItems: ['databaseView', 'subitems'],
  ParentTask: ['databaseView', 'parentTaskName'],
  SubTasks: ['databaseView', 'subtasks'],
  ParentPage: ['databaseView', 'parentPageName'],
  SubPages: ['databaseView', 'subpages'],
  BlockedBy: ['databaseView', 'dependencyNames.blockedBy'],
  Blocking: ['databaseView', 'dependencyNames.blocking'],
  // The date the dependencies shift, made with them.
  Date: ['common', 'generated.propertyNames.date'],
  Checked: ['databaseView', 'checked'],
  RelatedTo: ['databaseView', 'layoutTabRelatedTo'],
  UntitledDatabase: ['databaseTitles', 'inlineDatabasePlaceholder'],
  UntitledPage: ['pageHeader', 'untitled'],
  'Wiki.Page': ['common', 'generated.wikiNames.page'],
  'Wiki.Owner': ['common', 'generated.wikiNames.owner'],
  'Wiki.Tags': ['common', 'generated.wikiNames.tags'],
  'Wiki.Verification': ['common', 'generated.wikiNames.verification'],
  'Wiki.LastEditedTime': ['common', 'generated.wikiNames.lastEditedTime'],
  'Wiki.AllPages': ['common', 'generated.wikiNames.allPages'],
  'Wiki.PagesIOwn': ['common', 'generated.wikiNames.pagesIOwn'],
  'Wiki.ParentItem': ['common', 'generated.wikiNames.parentItem'],
  'Wiki.SubItems': ['common', 'generated.wikiNames.subItems'],
  'Status.NotStarted': ['common', 'generated.statusOptions.todo'],
  'Status.InProgress': ['common', 'generated.statusOptions.doing'],
  'Status.Done': ['common', 'generated.statusOptions.done'],
  'Status.ToDo': ['common', 'generated.statusGroups.todo'],
  'Status.Complete': ['common', 'generated.statusGroups.complete'],
  'Sprints.Page': ['databaseTasks', 'sprints'],
  'Sprints.Board': ['databaseTasks', 'sprintBoardPage'],
  'Sprints.Name': ['databaseTasks', 'sprintNames.name'],
  'Sprints.Status': ['databaseTasks', 'sprintNames.status'],
  'Sprints.Dates': ['databaseStarters', 'dates'],
  'Sprints.Tasks': ['databaseStarters', 'tasks'],
  'Sprints.Sprint': ['databaseTasks', 'sprintNames.sprint'],
  'Sprints.SprintID': ['databaseTasks', 'sprintNames.id'],
  'Sprints.TotalTasks': ['databaseTasks', 'sprintNames.totalTasks'],
  'Sprints.CompletedTasks': ['databaseTasks', 'sprintNames.completedTasks'],
  'Sprints.AllSprints': ['databaseTasks', 'sprintNames.all'],
  'Sprints.Timeline': ['databaseView', 'viewTypes.timeline'],
  'Sprints.CurrentSprint': ['databaseTasks', 'incompleteKeepShort'],
  'Sprints.Planning': ['databaseTasks', 'sprintNames.planning'],
  'Sprints.Backlog': ['databaseView', 'sprintBacklogGroup'],
  'Sprints.Current': ['databaseTasks', 'sprintNames.current'],
  'Sprints.Next': ['databaseTasks', 'sprintNames.next'],
  'Sprints.Future': ['databaseTasks', 'sprintNames.future'],
  'Sprints.Last': ['databaseTasks', 'sprintNames.last'],
  'Sprints.Past': ['databaseTasks', 'sprintNames.past'],
  'Sprints.ToDo': ['common', 'generated.statusGroups.todo'],
  'Sprints.InProgress': ['common', 'generated.statusGroups.inProgress'],
  'Sprints.Complete': ['common', 'generated.statusGroups.complete'],
  'Sprints.Title': ['databaseTasks', 'sprintNames.title'],
  'Sprints.NewSprint': ['databaseView', 'newSprint'],
  'Sprints.ByStatus': ['databaseTasks', 'sprintNames.byStatus'],
  'Sprints.ByAssignee': ['databaseTasks', 'sprintNames.byAssignee'],
  'Sprints.PlanningNotes': ['databaseTasks', 'sprintNames.planningNotes'],
  'Sprints.Relations': ['pageLayout', 'relationsHeading'],
}
const missingMade = Object.entries(made).filter(([, source]) => !entry('en', source)).map(([name]) => name)
if (missingMade.length) {
  console.error(`names the server gives missing in English: ${missingMade.join(', ')}`)
  process.exit(1)
}
// The ones with a value in them, as fmt takes them; one that left its value out isn't taken.
const values = { RelatedTo: { '{{database}}': '%[1]s', '{{property}}': '%[2]s' }, 'Sprints.Title': { '{{number}}': '%d' } }
const formatted = (name, label) => {
  if (!label || !values[name]) return label
  if (Object.keys(values[name]).some((value) => !label.includes(value))) return ''
  return Object.entries(values[name]).reduce((text, [value, verb]) => text.replace(value, verb), label.replaceAll('%', '%%'))
}
const groupTypes = { Wiki: 'wikiDatabaseNames', Status: 'generatedStatusNames', Sprints: 'generatedSprintNames' }
const madeRows = languages.filter((language) => language !== 'en' && language !== 'ko').flatMap((language) => {
  const said = Object.entries(made).map(([name, source]) => [name, formatted(name, entry(language, source))]).filter(([, label]) => label)
  const fields = (within) => said.filter(([name]) => (name.includes('.') ? name.split('.')[0] : '') === within)
    .map(([name, label]) => `${name.split('.').at(-1)}: ${JSON.stringify(label)}`).join(', ')
  // A wiki, a status or a sprint database is named in one language: its names wait for the last of them.
  const whole = (group) => Object.entries(made).every(([name, source]) => !name.startsWith(`${group}.`) || formatted(name, entry(language, source)))
  const groups = Object.entries(groupTypes).filter(([group]) => whole(group)).map(([group, type]) => `\n\t\t${group}: ${type}{${fields(group)}},`)
  return said.length ? [`\t${JSON.stringify(language)}: {\n\t\t${fields('')},${groups.join('')}\n\t},`] : []
})
// What an app of Leafen's own names its data, and the places a plugin's data goes, in the languages but English and Korean.
const flat = (node) => Object.entries(node ?? {}).filter(([, value]) => typeof value === 'string' && value.trim())
const others = languages.filter((language) => language !== 'en' && language !== 'ko')
const dataRows = Object.entries(read('en', 'builtinApps')).filter(([, app]) => app.dataNames).map(([slug, app]) => {
  const rows = others.flatMap((language) => {
    const own = read(language, 'builtinApps')[slug]?.dataNames ?? {}
    const said = flat(app.dataNames).filter(([key]) => typeof own[key] === 'string' && own[key].trim())
      .map(([key, english]) => `${JSON.stringify(english)}: ${JSON.stringify(own[key].trim())}`)
    return said.length ? [`\t\t${JSON.stringify(language.toLowerCase())}: {${said.join(', ')}},`] : []
  })
  return rows.length ? `\t${JSON.stringify(slug)}: {\n${rows.join('\n')}\n\t},` : ''
}).filter(Boolean)
const places = { ViewOnly: 'viewOnly', Shared: 'shared', Kept: 'kept', Mine: 'mine' }
const missingPlaces = Object.values(places).filter((key) => !entry('en', ['common', `generated.appPlaces.${key}`]))
if (missingPlaces.length) {
  console.error(`app places missing in English: ${missingPlaces.join(', ')}`)
  process.exit(1)
}
const placeRows = others.flatMap((language) => {
  const said = Object.entries(places).map(([name, key]) => [name, entry(language, ['common', `generated.appPlaces.${key}`])]).filter(([, label]) => label)
  return said.length ? [`\t${JSON.stringify(language)}: {${said.map(([name, label]) => `${name}: ${JSON.stringify(label)}`).join(', ')}},`] : []
})
const source = `// Code generated by scripts/generate-mcp-screen-names.mjs. DO NOT EDIT.

package app

var mcpScreenNames = map[string]map[string]string{
${rows.join('\n')}
}

// serviceScreenNames are the services' names as the service chooser says them
// in each language the web speaks (desktopLanding), by service and language.
var serviceScreenNames = map[string]map[string]string{
${serviceRows.join('\n')}
}

// generatedNamesElsewhere are the names the server gives what it makes for
// someone in each language but English and Korean (server_generated_names.go),
// by language; one left out reads in English.
var generatedNamesElsewhere = map[string]generatedNames{
${madeRows.join('\n')}
}

// appDataOwnWords are what the data of Leafen's own apps is named in each
// language but English and Korean, which its setup files hold, by the app's
// slug, the language and the English name (app_platform_data_names.go).
var appDataOwnWords = map[string]map[string]map[string]string{
${dataRows.join('\n')}
}

// appPlaceWordsIn are the places a plugin's data goes in each language but
// English and Korean (app_platform_names.go).
var appPlaceWordsIn = map[string]appPlaceWords{
${placeRows.join('\n')}
}
`
const laidOut = gofmt(source)
if (laidOut.status !== 0) {
  console.error(`gofmt: ${laidOut.stderr}`)
  process.exit(1)
}
// What a new status's three groups are named in every language, as they are matched: in small letters.
const groupNames = Object.fromEntries(['todo', 'inProgress', 'complete'].map((stage) => [stage,
  [...new Set(languages.map((language) => entry(language, ['common', `generated.statusGroups.${stage}`]).toLowerCase()).filter(Boolean))].sort()]))
const groupsSource = `// Generated by scripts/generate-mcp-screen-names.mjs. Do not edit.

/** What Leafen names a new status's three groups in each of its languages, in small letters, by where the group stands. */
export const STATUS_GROUP_NAMES = {
${Object.entries(groupNames).map(([stage, names]) => `  ${stage}: [\n    ${names.map((name) => JSON.stringify(name)).join(', ')},\n  ],`).join('\n')}
} as const;
`
// What a sprint made from a Sprints database's own template is called until it is named, in the language of whoever turned sprints on.
const sprintNames = [...new Set(languages.map((language) => entry(language, made['Sprints.NewSprint'])).filter(Boolean))].sort()
const sprintsSource = `// Generated by scripts/generate-mcp-screen-names.mjs. Do not edit.

/** What Leafen calls a new sprint in each of its languages. */
export const NEW_SPRINT_NAMES: ReadonlySet<string> = new Set([
  ${sprintNames.map((name) => JSON.stringify(name)).join(', ')},
]);
`
for (const [file, generated] of [[output, laidOut.stdout], [groupsOutput, groupsSource], [sprintsOutput, sprintsSource]]) {
  if (!check) writeFileSync(file, generated)
  else if (!existsSync(file) || readFileSync(file, 'utf8') !== generated) {
    console.error(`stale generated output: ${relative(productRoot, file)} (run node scripts/generate-mcp-screen-names.mjs)`)
    process.exit(1)
  }
}
