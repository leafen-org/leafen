// The services beside the documents — the messenger, the drive and the
// office editors — speak to their screens the APIs programs already know:
// Slack's Web API, the Google Drive API and its editors'. What a resource's
// calls carry is written once, with that API's own names, in
// contracts/<service>-<resource>-wire.json of the service's repository (the
// directory's in Leafen's own contracts/); from each this writes the Go the
// service's server answers with and the TypeScript its screens read the
// answers by, as the documents' generators do for theirs, so neither side
// changes alone.
//
//   node scripts/generate-service-wire.mjs [--check]
//
// A contract holds:
//
// - methods: the calls, each by the name its API gives it
//   ("conversations.list", "files.list"), with the records of what it asks
//   (request) and answers (answer — a list of them for a call that answers
//   in one shape or another, as a message shared now or for later), and its
//   HTTP method and path where the API is called by those (http). The
//   Go has each name as <goName>Method (with <goName>HTTPMethod and
//   <goName>Path); the TypeScript
//   has them as <resource>Methods, and the records each asks and answers as
//   <Resource>Requests and <Resource>Answers, by its name.
// - events: what the server tells the screens on its live line, by their
//   type, each with the record it is; <goName>Event in the Go, and
//   <Resource>Events in the TypeScript.
// - records: the objects themselves, field by field, as the page contracts
//   write them (scripts/wire-field-tag.mjs). A field the answer leaves out
//   when there is nothing in it is optional; one that must be written as
//   false or 0 where it is written at all is a pointer, as these services'
//   answers are written by encoding/json, whose omitempty leaves a false out.
//   A list or map written wherever it is set, empty too, is keepsEmpty: left
//   out only when nil (omitzero). A number written as a string, as Google's
//   APIs write an int64 ("size": "512"), is asString: the Go keeps the number
//   and writes it so (,string).
// - bounds and errors, as the page contracts have them; about, a record's or
//   a field's note, which both sides carry as a comment.
//
// Where a service's contracts, server and screens are is below (services) — the
// office's server, for its own routes beside the drive's API (its editors'
// files, the WOPI host they save through), the drive's package that serves
// it (leafen-drive/drive); the directory among them, the organization's units, people and settings that
// the drive's admin console reads as Google's Directory API and policies
// (internal/directory/v1, which the drive mounts); a contract
// whose resource the screens of another service read too names them in
// screens, and one the drive's and the office's screens read through the
// code they share (shared-web) names drive-shared — the documents' screens
// read it there too. A record may take type
// parameters (typeParameters), the TypeScript's alone, for what its screens
// ask of what they stand for — a change's file, with the fields a list
// shows — each unknown where none is given; the Go has each field's own
// type. A record may hold another contract's of the same service (a
// conversation its newest message): the Go shares one package, and the
// TypeScript imports it from that contract's file, which every screen of
// this contract must have too. A Go type of a package (json.RawMessage) has
// the package imported. A record whose Go is a package's own type, which
// writes itself in that shape (a data protection rule's condition, the
// expression package's), names it in goType: only its TypeScript is
// written, and the Go fields that hold it name that type.
//
// A contract's Go goes into the service's package, or into one inside its
// server code that it names by its folder (goPackage) — the messenger's live
// line, realtime, tells what it is told from there. Code beside the service
// that reads its answers as any client does, through its API and not its
// package (the documents asking the drive for room), names the records it
// reads in readers, or those it asks with (the drive's agent tools, which
// change the directory through its API): each reader's folder, by its path from
// the top of the repository the contract is in, and package
// get those records, and those they hold, in a file of their own — of another
// contract's records, those it writes into that package itself, by its own
// reader there or as its service's. A client names the routes it asks at
// too (methods, by their names), or those alone, as the drive's agent tools
// do, and has their paths to put its values in. A reader that answers in the
// same shape itself, as the service's beside it (the directory, whose
// administrators' log and refusals are the drive's in shape), says so
// (answers), and gets the routes of the methods it answers in the same way; one
// that reads in that shape what the service is asked, for the service and
// others beside it (the logs' conditions), says that (takes). What
// is written names its contract, and the folder it is read in, by the path from
// the top of the repository it is written in. --check says which written file
// is not what its contract makes, and which a contract no longer there left
// behind.

import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, posix, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appRepositories, everyContract } from './app-repositories.mjs'
import { gofmt } from './gofmt.mjs'
import { wireOptionalTag } from './wire-field-tag.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const self = 'scripts/generate-service-wire.mjs'

const [messenger, drive, office] = ['leafen-messenger', 'leafen-drive', 'leafen-office'].map((name) => appRepositories.find(({ folder }) => folder === name))

/** Where each service's contracts, server code and screens are. */
export const services = {
  messenger: { contracts: messenger.contracts, goDir: messenger.server, goPackage: 'messenger', tsDir: `${messenger.screens}/src` },
  drive: { contracts: drive.contracts, goDir: `${drive.server}/v3`, goPackage: 'v3', tsDir: `${drive.screens}/src` },
  office: { contracts: office.contracts, goDir: drive.server, goPackage: 'drive', tsDir: `${office.screens}/src` },
  'drive-shared': { goDir: `${drive.server}/v3`, goPackage: 'v3', tsDir: 'shared-web/src' },
  directory: { contracts: 'contracts', goDir: 'internal/directory/v1', goPackage: 'v1', tsDir: `${drive.screens}/src` },
}

/** The repository a path from Leafen's top is in, by its folder; '' for Leafen's own. */
const repositoryOf = (path) => appRepositories.find(({ folder }) => path === folder || path.startsWith(`${folder}/`))?.folder ?? ''
/** A path from Leafen's top as a file at `from` names it: from the top of the repository that file is in. */
const namedFrom = (from, path) => posix.relative(repositoryOf(from), path)

const contractName = /^(messenger|drive|office|directory)-([a-z][a-z0-9]*(?:-[a-z0-9]+)*)-wire\.json$/u
const identifier = /^[A-Za-z_][A-Za-z0-9_]*$/u
const packageName = /^[a-z][a-z0-9]*$/u

/** The packages a record's Go types may name, by the name they are used by. */
const goPackages = { appdoc: `leafen.org/leafen/${messenger.server}/appdoc`, directory: 'leafen.org/leafen/internal/directory',
  dlp: `leafen.org/leafen/${drive.server}/dlp`, json: 'encoding/json', listdoc: `leafen.org/leafen/${messenger.server}/listdoc`, time: 'time',
  workflowdoc: `leafen.org/leafen/${messenger.server}/workflowdoc` }

const camel = (words) => words.replace(/-([a-z0-9])/gu, (_, letter) => letter.toUpperCase())
const pascal = (words) => camel(words).replace(/^[a-z]/u, (letter) => letter.toUpperCase())

function fail(file, message) {
  throw new Error(`${file}: ${message}`)
}

function unique(file, values, label) {
  const seen = new Set()
  for (const value of values) {
    if (seen.has(value)) fail(file, `${label} ${value} is given twice`)
    seen.add(value)
  }
}

function list(file, contract, key) {
  const value = contract[key] ?? []
  if (!Array.isArray(value)) fail(file, `${key} must be a list`)
  return value
}

/** A contract read and checked, with where its outputs go. */
function readContract({ name, folder, path }) {
  const [, service, resource] = name.match(contractName)
  if (folder !== services[service].contracts) fail(path, `a contract of the ${service}'s is in ${services[service].contracts}`)
  const source = readFileSync(join(productRoot, path), 'utf8')
  const contract = JSON.parse(source)
  if (contract.schemaVersion !== 1) fail(name, 'schemaVersion must be 1')
  if (contract.name !== `${service}-${resource}`) fail(name, `name must be ${service}-${resource}`)
  const methods = list(name, contract, 'methods')
  const events = list(name, contract, 'events')
  const records = list(name, contract, 'records')
  const bounds = list(name, contract, 'bounds')
  const errors = list(name, contract, 'errors')
  if (methods.length + events.length + records.length === 0) fail(name, 'holds no methods, events or records')
  const named = (things, label, keys) => {
    for (const thing of things) {
      for (const key of keys) {
        if (typeof thing[key] !== 'string' || !thing[key]) fail(name, `a ${label} has no ${key}`)
      }
      for (const key of ['goName', 'tsName']) {
        if (key in thing && !identifier.test(thing[key])) fail(name, `${label} ${thing[key]} isn't a name`)
      }
    }
    unique(name, things.map(({ goName }) => goName), `Go ${label}`)
    if (things.every(({ tsName }) => tsName)) unique(name, things.map(({ tsName }) => tsName), `TypeScript ${label}`)
  }
  named(methods, 'method', ['goName', 'tsName', 'name'])
  named(events, 'event', ['goName', 'type', 'record'])
  named(records, 'record', ['goName', 'tsName'])
  named(bounds, 'bound', ['goName', 'tsName'])
  named(errors, 'error', ['goName', 'tsName', 'value'])
  unique(name, methods.map((method) => method.name), 'method name')
  unique(name, events.map((event) => event.type), 'event type')
  const recordNames = new Set(records.map(({ tsName }) => tsName))
  for (const method of methods) {
    for (const key of ['request', 'answer']) {
      const given = key === 'answer' && Array.isArray(method[key]) ? method[key] : [method[key]]
      for (const one of key in method ? given : []) {
        if (!recordNames.has(one)) fail(name, `${method.name}'s ${key} ${one} is no record here`)
      }
    }
    if ('http' in method && (typeof method.http?.method !== 'string' || typeof method.http?.path !== 'string')) {
      fail(name, `${method.name}'s http needs a method and a path`)
    }
  }
  for (const event of events) {
    if (!recordNames.has(event.record)) fail(name, `event ${event.type}'s record ${event.record} is no record here`)
  }
  for (const bound of bounds) {
    if (!Number.isFinite(bound.value)) fail(name, `bound ${bound.goName} needs a number`)
  }
  for (const record of records) {
    if (!Array.isArray(record.fields)) fail(name, `record ${record.tsName} needs fields`)
    if ('goType' in record && !(typeof record.goType === 'string' && goPackages[record.goType.split('.')[0]] && /^[a-z][a-z0-9]*\.[A-Z][A-Za-z0-9]*$/u.test(record.goType))) {
      fail(name, `record ${record.tsName}'s goType names a type of a known package`)
    }
    const parameters = record.typeParameters ?? []
    if (!Array.isArray(parameters) || parameters.some((one) => typeof one !== 'string' || !identifier.test(one) || recordNames.has(one))) {
      fail(name, `record ${record.tsName}'s typeParameters must be names of no record`)
    }
    unique(name, parameters, `${record.tsName} type parameter`)
    for (const field of record.fields) {
      for (const key of ['goName', 'jsonName', 'goType', 'tsType']) {
        if (typeof field[key] !== 'string' || !field[key]) fail(name, `a field of ${record.tsName} has no ${key}`)
      }
      // keepsZero is the documents' omitempty under encoding/json/v2, which
      // writes a false; these answers' encoding/json leaves it out.
      if (field.keepsZero) fail(name, `${record.tsName}.${field.jsonName}: a field written at false or 0 is a pointer here`)
      if (field.keepsEmpty && (!field.optional || !/^(\[\]|map\[)/u.test(field.goType))) {
        fail(name, `${record.tsName}.${field.jsonName}: keepsEmpty is for an optional list or map`)
      }
      if (field.asString && !(/^u?int(8|16|32|64)?$/u.test(field.goType) && field.tsType === 'string')) {
        fail(name, `${record.tsName}.${field.jsonName}: asString is for a Go number the TypeScript reads as a string`)
      }
    }
    unique(name, record.fields.map(({ jsonName }) => jsonName), `${record.tsName} field`)
    unique(name, record.fields.map(({ goName }) => goName), `${record.tsName} Go field`)
  }
  const screens = contract.screens ?? [service]
  if (!Array.isArray(screens) || !screens.includes(service) || screens.some((one) => !services[one])) {
    fail(name, `screens must name ${service} and other services`)
  }
  const at = services[service]
  const goPackage = contract.goPackage ?? at.goPackage
  if (contract.goPackage !== undefined && (!packageName.test(goPackage) || goPackage === at.goPackage)) {
    fail(name, 'goPackage names a package inside the service\'s server code, by its folder')
  }
  const goDir = contract.goPackage === undefined ? at.goDir : posix.join(at.goDir, goPackage)
  const readers = list(name, contract, 'readers').map((reader) => {
    const readerDir = typeof reader?.goDir === 'string' && reader.goDir ? posix.join(repositoryOf(path), reader.goDir) : ''
    if (!readerDir || readerDir.startsWith('..') || readerDir.startsWith(at.goDir) || !packageName.test(reader.goPackage ?? '')) {
      fail(name, 'a reader names a folder outside the service\'s server code and its package')
    }
    const wanted = Array.isArray(reader.records) ? reader.records : []
    if ('answers' in reader && reader.answers !== true) fail(name, `a reader in ${reader.goDir} answers, or says nothing of it`)
    if ('takes' in reader && (reader.takes !== true || reader.answers)) fail(name, `a reader in ${reader.goDir} takes, or says nothing of it`)
    const routes = reader.methods ?? []
    if ('methods' in reader && (!Array.isArray(routes) || routes.length === 0
      || routes.some((one) => !methods.some((method) => method.name === one && method.http)))) {
      fail(name, `a reader in ${reader.goDir} names methods of this contract that have routes`)
    }
    // A client may name the routes it asks at alone.
    if ((wanted.length === 0 && (reader.answers === true || routes.length === 0)) || wanted.some((one) => !recordNames.has(one))) {
      fail(name, `a reader in ${reader.goDir} names records of this contract`)
    }
    // A reader that names only what methods ask with sends those.
    const asks = wanted.every((one) => methods.some((method) => method.request === one))
    return { goDir: readerDir, goPackage: reader.goPackage, records: held(records, wanted), answers: reader.answers === true, takes: reader.takes === true, asks,
      methods: methods.filter((method) => routes.includes(method.name)),
      goPath: posix.join(readerDir, `${service}_${resource.replaceAll('-', '_')}_wire.generated.go`) }
  })
  return {
    file: name,
    path,
    service,
    resource,
    contract,
    digest: createHash('sha256').update(source).digest('hex'),
    goPackage,
    goDir,
    goPath: posix.join(goDir, `${resource.replaceAll('-', '_')}_wire.generated.go`),
    readers,
    tsPaths: screens.map((one) => posix.join(services[one].tsDir, `${camel(resource)}Wire.generated.ts`)),
  }
}

/** The records named, and those they hold of the same contract, in the contract's order. */
function held(records, wanted) {
  const byName = new Map(records.map((record) => [record.goName, record]))
  const kept = new Set()
  const take = (record) => {
    if (kept.has(record)) return
    kept.add(record)
    for (const field of record.fields) {
      for (const [type] of field.goType.matchAll(/\b[A-Za-z_][A-Za-z0-9_]*\b/gu)) {
        if (byName.has(type)) take(byName.get(type))
      }
    }
  }
  for (const one of wanted) take(records.find(({ tsName }) => tsName === one))
  return records.filter((record) => kept.has(record))
}

function comment(lines, about, indent) {
  if (typeof about !== 'string' || !about) return
  for (const line of about.split('\n')) lines.push(`${indent}// ${line}`.trimEnd())
}

function renderGo(read, reader) {
  const contract = reader ? { records: reader.records, methods: reader.methods } : read.contract
  const written = reader ? reader.goPath : read.goPath
  const lines = [
    `// Code generated by ${self}. DO NOT EDIT.`,
    `// Contract: ${namedFrom(written, read.path)}`,
    `// Contract SHA-256: ${read.digest}`,
    '',
    `package ${reader ? reader.goPackage : read.goPackage}`,
    '',
  ]
  if (reader) {
    const readIn = namedFrom(written, reader.goDir)
    const client = reader.records.length === 0 ? '' : reader.asks ? 'the records it asks with' : 'the records it reads of its answers'
    lines.splice(3, 0, reader.answers ? `// The records ${readIn} answers in too, in the service's shape.`
      : reader.takes ? `// The records ${readIn} reads what is asked in, in the service's shape.`
      : reader.methods.length > 0 ? `// The routes ${readIn} asks the service at${client ? `, and ${client}` : ''}, as a client.`
        : reader.asks ? `// The records ${readIn} asks the service with, as a client.`
          : `// The records ${readIn} reads of the service's answers, as a client.`)
  }
  const used = new Set((contract.records ?? []).filter((record) => !record.goType).flatMap((record) => record.fields
    .flatMap((field) => [...field.goType.matchAll(/\b([a-z][a-z0-9]*)\.[A-Z]/gu)].map((match) => match[1]))))
  for (const name of used) {
    if (!goPackages[name]) throw new Error(`${read.file}: no package is known by ${name}`)
  }
  if (used.size > 0) lines.push('import (', ...[...used].map((name) => goPackages[name]).sort().map((path) => `\t${JSON.stringify(path)}`), ')', '')
  const constants = (heading, entries) => {
    if (entries.length === 0) return
    lines.push(`// ${heading}`, 'const (')
    for (const [goName, value] of entries) lines.push(`\t${goName} = ${value}`)
    lines.push(')', '')
  }
  constants('The methods, by the names the API gives them.', (contract.methods ?? []).flatMap((method) => [
    [`${method.goName}Method`, JSON.stringify(method.name)],
    ...(method.http ? [[`${method.goName}HTTPMethod`, JSON.stringify(method.http.method)], [`${method.goName}Path`, JSON.stringify(method.http.path)]] : []),
  ]))
  constants('What the live line tells, by type.', (contract.events ?? []).map((event) => [`${event.goName}Event`, JSON.stringify(event.type)]))
  constants('Bounds.', (contract.bounds ?? []).map((bound) => [bound.goName, String(bound.value)]))
  constants('Error codes.', (contract.errors ?? []).map((error) => [error.goName, JSON.stringify(error.value)]))
  for (const record of contract.records ?? []) {
    // A package's own type is that package's to write.
    if (record.goType) continue
    comment(lines, record.about, '')
    lines.push(`type ${record.goName} struct {`)
    for (const field of record.fields) {
      comment(lines, field.about, '\t')
      lines.push(`\t${field.goName} ${field.goType} \`json:"${field.jsonName}${field.keepsEmpty ? ',omitzero' : wireOptionalTag(field)}${field.asString ? ',string' : ''}"\``)
    }
    lines.push('}', '')
  }
  const formatted = gofmt(`${lines.join('\n').trimEnd()}\n`)
  if (formatted.status !== 0) throw new Error(`${read.file}: ${formatted.stderr || 'gofmt failed'}`)
  return formatted.stdout
}

function renderTypeScript(read, imported, written) {
  const { contract } = read
  const prefix = camel(read.resource)
  const Prefix = pascal(read.resource)
  const lines = [
    `// Code generated by ${self}. DO NOT EDIT.`,
    `// Contract: ${namedFrom(written, read.path)}`,
    `// Contract SHA-256: ${read.digest}`,
    '',
  ]
  for (const [from, names] of [...imported].sort(([a], [b]) => a.localeCompare(b))) {
    lines.push(`import type { ${[...names].sort().join(', ')} } from "./${from}";`)
  }
  if (imported.size > 0) lines.push('')
  const methods = contract.methods ?? []
  const block = (opening, entries, closing = '};') => {
    if (entries.length === 0) return
    lines.push(opening, ...entries.map((entry) => `  ${entry}`), closing, '')
  }
  block(`export const ${prefix}Methods = {`, methods.map((method) => `${method.tsName}: ${JSON.stringify(method.name)},`), '} as const;')
  block(`export const ${prefix}Routes = {`, methods.filter((method) => method.http)
    .map((method) => `${method.tsName}: { method: ${JSON.stringify(method.http.method)}, path: ${JSON.stringify(method.http.path)} },`), '} as const;')
  block(`export const ${prefix}Bounds = {`, (contract.bounds ?? []).map((bound) => `${bound.tsName}: ${bound.value},`), '} as const;')
  block(`export const ${prefix}ErrorCodes = {`, (contract.errors ?? []).map((error) => `${error.tsName}: ${JSON.stringify(error.value)},`), '} as const;')
  for (const record of contract.records ?? []) {
    if (record.about) lines.push(`/** ${record.about.replaceAll('\n', '\n * ')} */`)
    const parameters = (record.typeParameters ?? []).map((one) => `${one} = unknown`)
    lines.push(`export type ${record.tsName}${parameters.length > 0 ? `<${parameters.join(', ')}>` : ''} = {`)
    for (const field of record.fields) {
      if (field.about) lines.push(`  /** ${field.about.replaceAll('\n', '\n   * ')} */`)
      lines.push(`  ${typeScriptKey(field.jsonName)}${field.optional ? '?' : ''}: ${field.tsType};`)
    }
    lines.push('};', '')
  }
  // A method that answers nothing but ok answers {}.
  block(`/** What each method asks, by its name. */\nexport type ${Prefix}Requests = {`,
    methods.filter((method) => method.request).map((method) => `${JSON.stringify(method.name)}: ${method.request};`))
  block(`/** What each method answers besides ok, by its name. */\nexport type ${Prefix}Answers = {`,
    methods.map((method) => `${JSON.stringify(method.name)}: ${[method.answer ?? '{}'].flat().join(' | ')};`))
  block(`/** What the live line tells, by type. */\nexport type ${Prefix}Events = {`,
    (contract.events ?? []).map((event) => `${JSON.stringify(event.type)}: ${event.record};`))
  return `${lines.join('\n').trimEnd()}\n`
}

/** A field's name as a TypeScript key: quoted where it isn't a name (an
 * operation's "@type"). */
const typeScriptKey = (name) => (/^[A-Za-z_$][A-Za-z0-9_$]*$/u.test(name) ? name : JSON.stringify(name))

/** TypeScript's own names a field's type may use. */
const typeScriptNames = new Set(['Array', 'Omit', 'Partial', 'ReadonlyArray', 'Record'])

/** The records of other contracts a contract's TypeScript uses, by the file
 * each is imported from (without its extension). Each must be of a contract
 * whose Go is in the same package and whose TypeScript every screen of this
 * one has. */
function importedBy(read, reads) {
  const own = new Set((read.contract.records ?? []).map(({ tsName }) => tsName))
  const imported = new Map()
  for (const record of read.contract.records ?? []) {
    const parameters = new Set(record.typeParameters ?? [])
    for (const field of record.fields) {
      // A name inside a string literal ("PENDING") is a value, not a record.
      for (const [name] of field.tsType.replace(/"[^"]*"|'[^']*'/gu, '').matchAll(/\b[A-Z][A-Za-z0-9_]*\b/gu)) {
        if (own.has(name) || typeScriptNames.has(name) || parameters.has(name)) continue
        // Of contracts of more than one package with the name, this package's.
        const having = reads.filter((other) => other !== read && (other.contract.records ?? []).some(({ tsName }) => tsName === name))
        const from = having.find((other) => other.goDir === read.goDir) ?? having[0]
        if (!from) fail(read.file, `${record.tsName}.${field.jsonName}: no contract has ${name}`)
        if (from.goDir !== read.goDir) fail(read.file, `${name} of ${from.file} is of another Go package`)
        const folders = new Set(from.tsPaths.map(dirname))
        if (read.tsPaths.some((path) => !folders.has(dirname(path)))) fail(read.file, `${name} of ${from.file} isn't written for every screen of this`)
        const file = `${camel(from.resource)}Wire.generated`
        imported.set(file, (imported.get(file) ?? new Set()).add(name))
      }
    }
  }
  return imported
}

function emit(path, expected, check) {
  const full = join(productRoot, path)
  if (check) {
    const actual = existsSync(full) ? readFileSync(full, 'utf8') : ''
    if (actual !== expected) {
      process.stderr.write(`stale generated output: ${path}\n`)
      process.exitCode = 1
    }
    return
  }
  mkdirSync(dirname(full), { recursive: true })
  writeFileSync(full, expected)
}

/** The files this wrote before that no contract makes now. */
function leftBehind(made) {
  const folders = new Set([...Object.values(services).flatMap(({ goDir, tsDir }) => [goDir, tsDir]), ...[...made].map(dirname)])
  const found = []
  for (const folder of folders) {
    const full = join(productRoot, folder)
    if (!existsSync(full)) continue
    for (const entry of readdirSync(full)) {
      if (!/_wire\.generated\.go$|Wire\.generated\.ts$/u.test(entry)) continue
      const path = posix.join(folder, entry)
      if (made.has(path)) continue
      if (readFileSync(join(productRoot, path), 'utf8').startsWith(`// Code generated by ${self}.`)) found.push(path)
    }
  }
  return found
}

try {
  const check = process.argv.slice(2).includes('--check')
  const unknown = process.argv.slice(2).filter((argument) => argument !== '--check')
  if (unknown.length > 0) throw new Error(`unknown argument: ${unknown.join(' ')}`)
  const contracts = everyContract()
  // Leafen's own contracts hold other calls too; an app's repository only its service's.
  const stray = contracts.find(({ name, folder }) => folder !== 'contracts' && !contractName.test(name))
  if (stray) fail(stray.path, 'an app\'s contracts are each named <service>-<resource>-wire.json')
  const reads = contracts.filter(({ name }) => contractName.test(name)).map(readContract)
  // Two contracts writing into one Go package or one file would collide.
  const byPackage = new Map()
  const paths = new Map()
  for (const read of reads) {
    for (const path of [read.goPath, ...read.tsPaths, ...read.readers.map(({ goPath }) => goPath)]) {
      if (paths.has(path)) throw new Error(`${read.file} and ${paths.get(path)} both write ${path}`)
      paths.set(path, read.file)
    }
    const at = read.goDir
    const names = byPackage.get(at) ?? new Map()
    const { contract } = read
    for (const reader of read.readers) {
      // What a reader gets is this contract's alone: a record of another isn't written beside it,
      // but may be held where that contract writes it into the same package itself.
      const others = new Set(reads.filter((other) => other !== read).flatMap((other) => (other.contract.records ?? []).map(({ goName }) => goName)))
      const there = new Set(reads.filter((other) => other !== read).flatMap((other) => [
        ...(other.goDir === reader.goDir ? (other.contract.records ?? []).filter((record) => !record.goType) : []),
        ...other.readers.filter((theirs) => theirs.goDir === reader.goDir).flatMap((theirs) => theirs.records),
      ]).map(({ goName }) => goName))
      for (const record of reader.records) {
        for (const field of record.fields) {
          for (const [type] of field.goType.matchAll(/\b[A-Za-z_][A-Za-z0-9_]*\b/gu)) {
            if (others.has(type) && !there.has(type)) throw new Error(`${read.file}: ${record.tsName}.${field.jsonName}, read in ${reader.goDir}, holds another contract's ${type}`)
          }
        }
      }
      const theirs = byPackage.get(reader.goDir) ?? new Map()
      const routes = reader.methods.flatMap((method) => [`${method.goName}Method`, ...(method.http ? [`${method.goName}HTTPMethod`, `${method.goName}Path`] : [])])
      for (const goName of [...routes, ...reader.records.map((record) => record.goName)]) {
        if (theirs.has(goName)) throw new Error(`${read.file} and ${theirs.get(goName)} both declare ${goName} in ${reader.goDir}`)
        theirs.set(goName, read.file)
      }
      byPackage.set(reader.goDir, theirs)
    }
    const declared = [
      ...(contract.methods ?? []).flatMap((method) => [`${method.goName}Method`, ...(method.http ? [`${method.goName}HTTPMethod`, `${method.goName}Path`] : [])]),
      ...(contract.events ?? []).map((event) => `${event.goName}Event`),
      ...(contract.bounds ?? []).map((bound) => bound.goName),
      ...(contract.errors ?? []).map((error) => error.goName),
      ...(contract.records ?? []).filter((record) => !record.goType).map((record) => record.goName),
    ]
    for (const goName of declared) {
      if (names.has(goName)) throw new Error(`${read.file} and ${names.get(goName)} both declare ${goName} in ${at}`)
      names.set(goName, read.file)
    }
    byPackage.set(at, names)
  }
  for (const read of reads) {
    emit(read.goPath, renderGo(read), check)
    for (const reader of read.readers) emit(reader.goPath, renderGo(read, reader), check)
    const imported = importedBy(read, reads)
    for (const path of read.tsPaths) emit(path, renderTypeScript(read, imported, path), check)
  }
  const stale = leftBehind(new Set(paths.keys()))
  for (const path of stale) process.stderr.write(`generated output of no contract: ${path}\n`)
  if (stale.length > 0) process.exitCode = 1
} catch (error) {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`)
  process.exitCode = 1
}
