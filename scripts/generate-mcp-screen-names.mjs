// Writes the names of the screens an agent's texts send its person to, in
// each language the web app's catalogs have them, for the server
// (mcp_screen_names.go): an agent tells a person where to press in the words
// of that person's own screen. A language without a name shows the English.
// It writes the services' names beside them, as the service chooser says
// them, which the server calls each service by in a person's language
// (app.Service's Names): what a page's file opens in, a page's history, the
// server's list of its services.
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gofmt } from './gofmt.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const locales = resolve(productRoot, 'web/src/locales')
const output = resolve(productRoot, 'internal/app/mcp_screen_names.generated.go')
const check = process.argv.includes('--check')

// Each screen name, by the catalog entry the screen draws it from.
const screens = {
  connectAgent: ['sidebar', 'connectAgent'],
  settings: ['sidebar', 'settings'],
  preferences: ['workspaceSettingsDialog', 'preferencesTitle'],
  // Preferences' last section, which holds the row below.
  install: ['desktopBackground', 'finishSkippedSection'],
  finishSkipped: ['desktopBackground', 'finishSkipped'],
  features: ['workspaceSettingsDialog', 'navFeaturesGroup'],
  agents: ['workspaceSettingsDialog', 'navAiConnections'],
  agentsMore: ['workspaceSettingsDialog', 'agents.more'],
  agentsOtherComputer: ['workspaceSettingsDialog', 'agents.otherComputer'],
  agentsConnected: ['workspaceSettingsDialog', 'agents.connectedTitle'],
  // A connected agent's row menu's way to its own page.
  agentsOpenPage: ['workspaceSettingsDialog', 'agents.openPage'],
  connections: ['workspaceSettingsDialog', 'navIntegrations'],
  workspace: ['workspaceSettingsDialog', 'navWorkspaceGroup'],
  general: ['workspaceSettingsDialog', 'navGeneral'],
  import: ['workspaceSettingsDialog', 'navImports'],
  workspaceMove: ['workspaceSettingsDialog', 'move.title'],
  workspaceMoveOut: ['workspaceSettingsDialog', 'move.outTitle'],
  workspaceMoveIn: ['workspaceSettingsDialog', 'move.inTitle'],
  server: ['workspaceSettingsDialog', 'navServerGroup'],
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
`
const formatted = gofmt(source)
if (formatted.status !== 0) {
  console.error(`gofmt: ${formatted.stderr}`)
  process.exit(1)
}
const generated = formatted.stdout
if (check) {
  if (!existsSync(output) || readFileSync(output, 'utf8') !== generated) {
    console.error('stale generated output: internal/app/mcp_screen_names.generated.go (run node scripts/generate-mcp-screen-names.mjs)')
    process.exit(1)
  }
} else writeFileSync(output, generated)
