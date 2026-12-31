// A new data folder takes the new data folders' baseline
// (internal/app/schema_baseline_fresh.go) in one step: what the schema
// baseline (internal/app/schema_baseline.go) and every migration after it
// leave. Data with a history takes the migrations after its own one by one.
// The schema baseline stays as it is: a new migration changes nothing in it.
// The new data folders' baseline is stamped again with each new migration.
// This check fails when the schema baseline file isn't the one the Go code
// names — its format, version or the digest of the migrations it holds —
// when the migration list doesn't start with it, and when the new data
// folders' baseline doesn't name every migration of the list, in order,
// with their names and checksums. That a fresh database given it comes out
// as the migrations make one, and that the schema baseline still fits this
// build's PocketBase, shows with
//
//   go run ./cmd/leafen-schema-baseline
import { createHash } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  readNativeSchemaMigrationDefinitionsSource,
  readNativeSchemaMigrationImpactLedger,
} from './generate-schema-migration-impact.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const appRoot = join(root, 'internal', 'app')
const baselinePath = join(appRoot, 'schema_baseline.json')
const freshPath = join(appRoot, 'schema_baseline_fresh.json')

function fail(message) {
  process.stderr.write(`${message}\n`)
  process.exit(1)
}

const goSource = readFileSync(join(appRoot, 'schema_baseline.go'), 'utf8')
const constant = (name) => goSource.match(new RegExp(`\\b${name}\\s*=\\s*("?)([0-9a-f]+)\\1`, 'u'))?.[2]
const format = Number(constant('schemaBaselineFormat'))
const version = Number(constant('schemaBaselineVersion'))
const checksum = constant('schemaBaselineChecksum')
if (!format || !version || !checksum) fail('internal/app/schema_baseline.go no longer names the baseline\'s format, version and checksum')

let baseline
try {
  baseline = JSON.parse(readFileSync(baselinePath, 'utf8'))
} catch (error) {
  fail(`internal/app/schema_baseline.json doesn't read: ${error.message}`)
}
if (baseline.format !== format || baseline.version !== version || baseline.migrations !== checksum) {
  fail(`internal/app/schema_baseline.json is not the baseline schema_baseline.go names (format ${format}, version ${version}): ` +
    'it stays as it is; a new migration goes at the end of the migration list instead')
}
if (!Array.isArray(baseline.replaced) || baseline.replaced.length === 0 || !Array.isArray(baseline.create) || baseline.create.length === 0) {
  fail('internal/app/schema_baseline.json lacks what the baseline creates or what of PocketBase\'s it replaces')
}
const migrations = readNativeSchemaMigrationImpactLedger(readNativeSchemaMigrationDefinitionsSource())
const first = migrations[0]
if (first?.version !== version || first?.checksumIdentifier !== 'schemaBaselineChecksum') {
  fail(`the migration list doesn't start with the schema baseline, version ${version}`)
}

// Each migration's checksum constant, wherever in the package it is.
const checksums = new Map()
for (const name of readdirSync(appRoot).filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))) {
  for (const match of readFileSync(join(appRoot, name), 'utf8').matchAll(/\b([A-Za-z]\w*)\s*=\s*"([0-9a-f]{64})"/gu)) {
    checksums.set(match[1], match[2])
  }
}
// As productMigrationsDigest (internal/app/schema_migration_checks.go) names a list of migrations.
const digest = createHash('sha256')
for (const migration of migrations) {
  const value = checksums.get(migration.checksumIdentifier)
  if (!value) fail(`migration ${migration.version}'s checksum ${migration.checksumIdentifier} isn't a constant in internal/app`)
  digest.update(`${migration.version}\t${migration.name}\t${value}\n`)
}
const last = migrations.at(-1).version
const stampAgain = 'stamp it again from the product\'s root — go run ./cmd/leafen-schema-baseline -stamp ' +
  '(it builds the server, so after a web build) — and commit internal/app/schema_baseline_fresh.json; ' +
  'where two branches stamped it, stamp it again after merging them'
let fresh
try {
  fresh = JSON.parse(readFileSync(freshPath, 'utf8'))
} catch (error) {
  fail(`internal/app/schema_baseline_fresh.json doesn't read (${error.message}): ${stampAgain}`)
}
if (fresh.format !== format || fresh.version !== last || fresh.migrations !== digest.digest('hex')) {
  fail(fresh.version === last || typeof fresh.version !== 'number'
    ? `internal/app/schema_baseline_fresh.json, the new data folders' schema baseline, doesn't name the migrations to ${last} as the list has them: ${stampAgain}`
    : `internal/app/schema_baseline_fresh.json, the new data folders' schema baseline, holds the migrations to ${fresh.version}, and the list ends at ${last}: ${stampAgain}`)
}
if (!Array.isArray(fresh.create) || fresh.create.length === 0 || !Array.isArray(fresh.replaced) || !Array.isArray(fresh.rows)) {
  fail(`internal/app/schema_baseline_fresh.json lacks what it creates: ${stampAgain}`)
}
// A table checks no time the server's clock gives against another: what was made while a clock ran ahead
// couldn't be changed once it was put right (internal/app/time_order_checks_schema.go).
const timeOrder = /[`"]?\b(?:updated|revoked|restored|settled|completed|deleted|ended|last(?:_\w+)?)_at\b[`"]?\s*>=?\s*[`"]?\b(?:created|started|first|trashed|requested|begun)_at\b/u
for (const statement of fresh.create) {
  const held = statement.startsWith('CREATE TABLE') && statement.match(timeOrder)
  if (held) fail(`${statement.slice(0, 80).split('(')[0].trim()} checks one time against another (${held[0]}): hold it to 0 or more alone`)
}
// The smoke test that opens a folder from before the office's editors undoes
// every migration since, by name (internal/smoke/office_engines_undo_test.go):
// a new one it doesn't know stops it, minutes into the public checks.
const smokeRoot = join(root, 'internal', 'smoke')
const undone = new Set()
for (const name of readdirSync(smokeRoot).filter((file) => /^office_engines_undo.*_test\.go$/u.test(file))) {
  for (const match of readFileSync(join(smokeRoot, name), 'utf8').matchAll(/^\t"(native_\w+)":/gmu)) undone.add(match[1])
}
const since = migrations.findIndex((migration) => undone.has(migration.name))
const notUndone = since < 0 ? [] : migrations.slice(since).filter((migration) => !undone.has(migration.name))
if (since < 0) fail('internal/smoke/office_engines_undo_test.go no longer names what undoes each migration')
if (notUndone.length > 0) {
  fail(`undoneLater in internal/smoke/office_engines_undo_later_test.go lacks what undoes ${notUndone.map((migration) => `${migration.version} ${migration.name}`).join(', ')}: ` +
    'add its statements at the end, or nil with why where it leaves nothing to undo')
}
process.stdout.write(`schema baseline ${version}: ${baseline.create.length} objects; new data folders' baseline to ${last}: ${fresh.create.length} objects\n`)
