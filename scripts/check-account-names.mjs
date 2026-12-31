// A deleted account keeps no name and an address of the server's own
// (internal/app/account_basics.go), so code that names whoever a record says
// by their name, else their email, shows people that address: the read log,
// a deadline's confirmations and an agent's inbox each did, written one by
// one (2026-12-28). And an address isn't a name everyone may read: a restricted
// member and a guest see others' names, never their addresses. The server's
// code takes a name from accountNameSQL (their own name, or none) or, where the
// reader may be shown the address, from accountNameOrEmailSQL, accountNameShownSQL
// or accountNameFor; and an address to show from accountEmailSQL or
// visibleAccountEmail. SQL or Go that falls from a name to an email of its own
// fails here.
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { relativeSlashPath } from './source-paths.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const boundary = 'internal/app/account_basics.go'

const written = [
  // COALESCE(NULLIF(trim([[user]].[[name]]), ''), [[user]].[[email]] …
  /NULLIF\(\s*(?:trim\(\s*)?(?:MAX\()?[^()'`]*\[\[name\]\][)\s]*,\s*''\s*\)\s*,\s*(?:NULLIF\(\s*)?(?:trim\(\s*)?(?:MAX\()?[^()'`,]*\[\[email\]\]/giu,
  // firstNonempty(strings.TrimSpace(person.GetString("name")), person.Email() …
  /firstNon[eE]mpty(?:String)?\([^\n]*?(\w+)\.GetString\("name"\)\)?,\s*\1\.(?:Email\(\)|GetString\("email"\))/gu,
  // name := … person.GetString("name") … ; if name == "" { name = … person.Email() …
  /(\w+) :?= [^\n]*\.GetString\("name"\)\)?\s*if \1 == "" \{\s*\1(?:, _, _)? = [^\n]*(?:\.Email\(\)|GetString\("email"\))/gu,
  // if name := … person.GetString("name") … ; return person.GetString("email")
  /(\w+)\.GetString\("name"\)[^\n]*\{\s*return \w+(?:, nil)?\s*\}\s*return \1\.(?:Email\(\)|GetString\("email"\))/gu,
]

function goFiles(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) return goFiles(path)
    // A schema step reads the accounts as they were at its version.
    return entry.name.endsWith('.go') && !entry.name.endsWith('_test.go') && !entry.name.endsWith('_schema.go') ? [path] : []
  })
}

const failures = []
for (const path of ['internal', 'organization'].flatMap((folder) => goFiles(join(root, folder)))) {
  const name = relativeSlashPath(root, path)
  if (name === boundary) continue
  const source = readFileSync(path, 'utf8')
  for (const shape of written) {
    for (const found of source.matchAll(shape)) {
      failures.push(`${name}:${source.slice(0, found.index).split('\n').length}: ${found[0].replace(/\s+/gu, ' ').slice(0, 120)}`)
    }
  }
}
if (failures.length) {
  console.error(`An account named by its name, else its email, written by hand (use accountNameSQL, accountNameShownSQL or accountNameFor, ${boundary}):\n${failures.join('\n')}`)
  process.exit(1)
}
console.log('account names: each from the one place that knows a deleted account')
