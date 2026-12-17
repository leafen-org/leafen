// The services beside the documents — the messenger, the drive and the
// office editors — speak their originals' APIs to their screens: Slack's Web
// API, Google Drive's API and its editors'. What a resource's calls carry is
// written once, with the original's own names, in
// contracts/<service>-<resource>-wire.json; from each this writes the Go the
// service's server answers with and the TypeScript its screens read the
// answers by, as the documents' generators do for theirs, so neither side
// changes alone.
//
//   node scripts/generate-service-wire.mjs [--check]
//
// A contract holds:
//
// - methods: the calls, each by the name the original's API gives it
//   ("conversations.list", "files.list"), with the records of what it asks
//   (request) and answers (answer), and its HTTP method and path where the
//   original is called by those (http). The Go has each name as
//   <goName>Method (with <goName>HTTPMethod and <goName>Path); the TypeScript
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
//   out only when nil (omitzero).
// - bounds and errors, as the page contracts have them; about, a record's or
//   a field's note, which both sides carry as a comment.
//
// Where a service's server and screens are is below (services); a contract
// whose resource the screens of another service read too names them in
// screens. A record may hold another contract's of the same service (a
// conversation its newest message): the Go shares one package, and the
// TypeScript imports it from that contract's file, which every screen of
// this contract must have too. A Go type of a package (json.RawMessage) has
// the package imported. --check says which written file is not what its
// contract makes, and which a contract no longer there left behind.

import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { gofmt } from './gofmt.mjs'
import { wireOptionalTag } from './wire-field-tag.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const contracts = join(productRoot, 'contracts')
const self = 'scripts/generate-service-wire.mjs'

/** Where each service's server code and screens are. */
export const services = {
  messenger: { goDir: 'internal/messenger', goPackage: 'messenger', tsDir: 'messenger-web/src' },
  drive: { goDir: 'internal/drive/v3', goPackage: 'v3', tsDir: 'drive-web/src' },
  office: { goDir: 'internal/drive/v3', goPackage: 'v3', tsDir: 'office-web/src' },
}

const contractName = /^(messenger|drive|office)-([a-z][a-z0-9]*(?:-[a-z0-9]+)*)-wire\.json$/u
const identifier = /^[A-Za-z_][A-Za-z0-9_]*$/u

/** The packages a record's Go types may name, by the name they are used by. */
const goPackages = { json: 'encoding/json', time: 'time' }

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
function readContract(name) {
  const [, service, resource] = name.match(contractName)
  const source = readFileSync(join(contracts, name), 'utf8')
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
      if (key in method && !recordNames.has(method[key])) fail(name, `${method.name}'s ${key} ${method[key]} is no record here`)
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
    }
    unique(name, record.fields.map(({ jsonName }) => jsonName), `${record.tsName} field`)
    unique(name, record.fields.map(({ goName }) => goName), `${record.tsName} Go field`)
  }
  const screens = contract.screens ?? [service]
  if (!Array.isArray(screens) || !screens.includes(service) || screens.some((one) => !services[one])) {
    fail(name, `screens must name ${service} and other services`)
  }
  const at = services[service]
  return {
    file: name,
    service,
    resource,
    contract,
    digest: createHash('sha256').update(source).digest('hex'),
    goPackage: at.goPackage,
    goPath: join(at.goDir, `${resource.replaceAll('-', '_')}_wire.generated.go`),
    tsPaths: screens.map((one) => join(services[one].tsDir, `${camel(resource)}Wire.generated.ts`)),
  }
}

function comment(lines, about, indent) {
  if (typeof about !== 'string' || !about) return
  for (const line of about.split('\n')) lines.push(`${indent}// ${line}`.trimEnd())
}

function renderGo(read) {
  const { contract } = read
  const lines = [
    `// Code generated by ${self}. DO NOT EDIT.`,
    `// Contract: contracts/${read.file}`,
    `// Contract SHA-256: ${read.digest}`,
    '',
    `package ${read.goPackage}`,
    '',
  ]
  const used = new Set((contract.records ?? []).flatMap((record) => record.fields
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
  constants('The methods, by the names the original API gives them.', (contract.methods ?? []).flatMap((method) => [
    [`${method.goName}Method`, JSON.stringify(method.name)],
    ...(method.http ? [[`${method.goName}HTTPMethod`, JSON.stringify(method.http.method)], [`${method.goName}Path`, JSON.stringify(method.http.path)]] : []),
  ]))
  constants('What the live line tells, by type.', (contract.events ?? []).map((event) => [`${event.goName}Event`, JSON.stringify(event.type)]))
  constants('Bounds.', (contract.bounds ?? []).map((bound) => [bound.goName, String(bound.value)]))
  constants('Error codes.', (contract.errors ?? []).map((error) => [error.goName, JSON.stringify(error.value)]))
  for (const record of contract.records ?? []) {
    comment(lines, record.about, '')
    lines.push(`type ${record.goName} struct {`)
    for (const field of record.fields) {
      comment(lines, field.about, '\t')
      lines.push(`\t${field.goName} ${field.goType} \`json:"${field.jsonName}${field.keepsEmpty ? ',omitzero' : wireOptionalTag(field)}"\``)
    }
    lines.push('}', '')
  }
  const formatted = gofmt(`${lines.join('\n').trimEnd()}\n`)
  if (formatted.status !== 0) throw new Error(`${read.file}: ${formatted.stderr || 'gofmt failed'}`)
  return formatted.stdout
}

function renderTypeScript(read, imported) {
  const { contract } = read
  const prefix = camel(read.resource)
  const Prefix = pascal(read.resource)
  const lines = [
    `// Code generated by ${self}. DO NOT EDIT.`,
    `// Contract: contracts/${read.file}`,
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
    lines.push(`export type ${record.tsName} = {`)
    for (const field of record.fields) {
      if (field.about) lines.push(`  /** ${field.about.replaceAll('\n', '\n   * ')} */`)
      lines.push(`  ${field.jsonName}${field.optional ? '?' : ''}: ${field.tsType};`)
    }
    lines.push('};', '')
  }
  // A method that answers nothing but ok answers {}.
  block(`/** What each method asks, by its name. */\nexport type ${Prefix}Requests = {`,
    methods.filter((method) => method.request).map((method) => `${JSON.stringify(method.name)}: ${method.request};`))
  block(`/** What each method answers besides ok, by its name. */\nexport type ${Prefix}Answers = {`,
    methods.map((method) => `${JSON.stringify(method.name)}: ${method.answer ?? '{}'};`))
  block(`/** What the live line tells, by type. */\nexport type ${Prefix}Events = {`,
    (contract.events ?? []).map((event) => `${JSON.stringify(event.type)}: ${event.record};`))
  return `${lines.join('\n').trimEnd()}\n`
}

/** TypeScript's own names a field's type may use. */
const typeScriptNames = new Set(['Array', 'Partial', 'ReadonlyArray', 'Record'])

/** The records of other contracts a contract's TypeScript uses, by the file
 * each is imported from (without its extension). Each must be of a contract
 * whose Go is in the same package and whose TypeScript every screen of this
 * one has. */
function importedBy(read, reads) {
  const own = new Set((read.contract.records ?? []).map(({ tsName }) => tsName))
  const imported = new Map()
  for (const record of read.contract.records ?? []) {
    for (const field of record.fields) {
      // A name inside a string literal ("PENDING") is a value, not a record.
      for (const [name] of field.tsType.replace(/"[^"]*"|'[^']*'/gu, '').matchAll(/\b[A-Z][A-Za-z0-9_]*\b/gu)) {
        if (own.has(name) || typeScriptNames.has(name)) continue
        const from = reads.find((other) => other !== read && (other.contract.records ?? []).some(({ tsName }) => tsName === name))
        if (!from) fail(read.file, `${record.tsName}.${field.jsonName}: no contract has ${name}`)
        if (services[from.service].goDir !== services[read.service].goDir) fail(read.file, `${name} of ${from.file} is of another Go package`)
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
  const folders = new Set(Object.values(services).flatMap(({ goDir, tsDir }) => [goDir, tsDir]))
  const found = []
  for (const folder of folders) {
    const full = join(productRoot, folder)
    if (!existsSync(full)) continue
    for (const entry of readdirSync(full)) {
      if (!/_wire\.generated\.go$|Wire\.generated\.ts$/u.test(entry)) continue
      const path = join(folder, entry)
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
  const names = readdirSync(contracts).filter((name) => contractName.test(name)).sort()
  const reads = names.map(readContract)
  // Two contracts writing into one Go package or one file would collide.
  const byPackage = new Map()
  const paths = new Map()
  for (const read of reads) {
    for (const path of [read.goPath, ...read.tsPaths]) {
      if (paths.has(path)) throw new Error(`${read.file} and ${paths.get(path)} both write ${path}`)
      paths.set(path, read.file)
    }
    const at = services[read.service].goDir
    const names = byPackage.get(at) ?? new Map()
    const { contract } = read
    const declared = [
      ...(contract.methods ?? []).flatMap((method) => [`${method.goName}Method`, ...(method.http ? [`${method.goName}HTTPMethod`, `${method.goName}Path`] : [])]),
      ...(contract.events ?? []).map((event) => `${event.goName}Event`),
      ...(contract.bounds ?? []).map((bound) => bound.goName),
      ...(contract.errors ?? []).map((error) => error.goName),
      ...(contract.records ?? []).map((record) => record.goName),
    ]
    for (const goName of declared) {
      if (names.has(goName)) throw new Error(`${read.file} and ${names.get(goName)} both declare ${goName} in ${at}`)
      names.set(goName, read.file)
    }
    byPackage.set(at, names)
  }
  for (const read of reads) {
    emit(read.goPath, renderGo(read), check)
    const typescript = renderTypeScript(read, importedBy(read, reads))
    for (const path of read.tsPaths) emit(path, typescript, check)
  }
  const stale = leftBehind(new Set(paths.keys()))
  for (const path of stale) process.stderr.write(`generated output of no contract: ${relative(productRoot, join(productRoot, path))}\n`)
  if (stale.length > 0) process.exitCode = 1
} catch (error) {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`)
  process.exitCode = 1
}
