// English screen text writes typographic marks: an apostrophe is ’
// ("You’re", "{{name}}’s"), a quoted word or value “ ” (Leafen's own lines
// once wrote the typewriter ' and " in about 1,280 places, so one screen
// showed both). A straight mark stays only in what a
// person types or copies as it is — a command, a header, a JSON body, a
// formula (CODE_QUOTED).
// A copy to the clipboard is said "Copied …" ("Copied link to clipboard"); a
// line that says it after the thing ("Link copied", "… copied to clipboard")
// stays only where it is kept below (COPIED_AFTER_KEPT), and a failure
// ("couldn’t be copied") is no confirmation (the connection share's "Link
// copied" once came in beside "Copied link to clipboard" for the same
// button, seen by a test only).
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const directory = join(dirname(fileURLToPath(import.meta.url)), '..', 'src', 'locales', 'en')

// Lines whose straight " is code: the device code command, the restore API
// body and the recipient formula; and the quote block's search words, which
// hold the " a person types for it.
const CODE_QUOTED = new Set([
  'authGate.deviceCodeNoDeviceCommand',
  'authGate.setupRestoreAgentPromptApi', 'databaseView.recipientFormulaHelp',
  'slashMenu.searchWords.quote', 'workspaceSettingsDialog.apiKeyDesc',
])

// Lines whose "… copied" after the thing is kept: the signed-in link's and
// the search preview's "Link copied" and a data source's "{{name}} ID
// copied".
const COPIED_AFTER_KEPT = new Set(['authGate.signedInLink.copied', 'databaseView.dataSourceIdCopied',
  'searchDialog.highlights.copiedLink'])
const copiedAfter = /\bcopied(?: to (?:the )?clipboard)?\.?$/u
const copyFailure = /\b(?:couldn[’']t|could not|can[’']t|cannot)\b/u
const saysCopiedAfter = (value) => copiedAfter.test(value) && !copyFailure.test(value) && !/\bCopied\b/u.test(value)

const failures = []
const seen = new Set()
const quoted = new Set()
const lines = new Map()
function visit(value, path, key) {
  if (typeof value === 'string') {
    seen.add(key)
    lines.set(path, value)
    if (value.includes('"')) quoted.add(key)
    if (saysCopiedAfter(value) && !COPIED_AFTER_KEPT.has(path)) {
      failures.push(`${path}: say a copy as “Copied …” (“Copied link to clipboard”): ${value.slice(0, 80)}`)
    }
    if (value.includes("'")) {
      failures.push(`${path}: write an apostrophe as ’ and a quote as “ ” or ‘ ’: ${value.slice(0, 80)}`)
    }
    if (value.includes('"') && !CODE_QUOTED.has(key)) {
      failures.push(`${path}: quote a word or a value with “ ”: ${value.slice(0, 80)}`)
    }
    return
  }
  if (Array.isArray(value)) {
    value.forEach((child, index) => visit(child, `${path}[${index}]`, key))
  } else if (value && typeof value === 'object') {
    for (const [name, child] of Object.entries(value)) visit(child, `${path}.${name}`, key === path ? `${key}.${name}` : key)
  }
}

// Leafen's own apps' words are their manifests' (scripts/generate-builtin-app-words.mjs
// writes them here); an app's words change with its next version.
const APP_WORDS = 'builtinApps.json'
for (const file of readdirSync(directory).filter((name) => name.endsWith('.json') && !name.startsWith('_') && name !== APP_WORDS).sort()) {
  const namespace = file.replace(/\.json$/u, '')
  visit(JSON.parse(readFileSync(join(directory, file), 'utf8')), namespace, namespace)
}

// A named line that is gone (renamed or removed), or that no longer breaks
// the rule it is let off (no straight " any more, no "… copied"), would let a
// later line under its name skip the rule unseen, so every name above must
// still be a line that needs letting off.
for (const key of CODE_QUOTED) {
  if (!seen.has(key)) failures.push(`${key}: no such English line — take it off this check's list`)
  else if (!quoted.has(key)) failures.push(`${key}: holds no straight " — take it off this check's list`)
}
for (const path of COPIED_AFTER_KEPT) {
  if (!lines.has(path)) failures.push(`${path}: no such English line — take it off this check's list`)
  else if (!saysCopiedAfter(lines.get(path))) failures.push(`${path}: no longer says a copy after the thing — take it off this check's list`)
}

if (failures.length > 0) {
  console.error(`English copy rules failed:\n${failures.join('\n')}`)
  process.exit(1)
}
console.log('English copy rules verified.')
