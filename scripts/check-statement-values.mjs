// A query of several statements binds each statement's values as its own
// (2026-11-14). dbx writes a query's named values as SQLite's anonymous "?",
// which SQLite numbers within each statement, so a later statement took the
// values of the query's first names: a new page verification cancelled none
// of the last one's email deliveries, and a schema step restarted the page
// file pass with the row page icon pass's name. The server numbers such a
// query's values across it (internal/app/sqlite_statement_values.go); this
// check keeps the product's queries binding right without that as well. A
// query written in the code (its text's literal parts, as NewQuery gets them)
// whose later statement names values other than the query's first ones, in
// their order, fails: write that statement as its own query. Statements are
// told apart as SQLite does: not at a semicolon in a quote, a comment or a
// trigger's body.
//
// A database's rows, their values and its views are found by its page too:
// the indexes of their tables begin with the owner or the page, so SQL that
// finds them by their data source or property alone reads every one the
// server has — in a write, while every other write waits. Such SQL fails,
// wherever in the code its text is put together: narrow it with
// databaseSourceRowsSQL or databasePropertyValuesSQL
// (internal/app/database_source_rows.go), or name the page. SQL that means to
// read them all says why in a comment on the line above its table's, starting
// "reads every one:". A table named by a variable isn't seen.
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
// The apps' queries, in their repositories inside this folder, are read with the rest: it stops where one isn't here.
import './app-repositories.mjs'
import { relativeSlashPath } from './source-paths.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const skipped = new Set(['.git', 'node_modules', 'third_party', 'vendor', 'dist'])
// Stands for what the code adds between literal parts: no semicolon, quote
// or value of the SQL's own.
const opaque = '\u0001'

function goFiles(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) return skipped.has(entry.name) ? [] : goFiles(path)
    return entry.name.endsWith('.go') && !entry.name.endsWith('_test.go') ? [path] : []
  })
}

/** The SQL a NewQuery( call at `start` gets: its literal parts in order. */
function queryText(source, start) {
  let text = ''
  let between = false
  let depth = 1
  let index = start
  const literal = (value) => {
    if (between) text += opaque
    between = false
    text += value
  }
  while (index < source.length && depth > 0) {
    const char = source[index]
    if (char === '`') {
      const end = source.indexOf('`', index + 1)
      literal(source.slice(index + 1, end))
      index = end + 1
    } else if (char === '"') {
      let end = index + 1
      while (source[end] !== '"') end += source[end] === '\\' ? 2 : 1
      literal(source.slice(index + 1, end).replace(/\\(.)/gsu, (_, escaped) => ({ n: '\n', t: '\t' })[escaped] ?? escaped))
      index = end + 1
    } else if (char === '\'') {
      let end = index + 1
      while (source[end] !== '\'') end += source[end] === '\\' ? 2 : 1
      between = true
      index = end + 1
    } else if (source.startsWith('//', index)) {
      index = source.indexOf('\n', index) + 1 || source.length
    } else if (source.startsWith('/*', index)) {
      index = source.indexOf('*/', index) + 2
    } else {
      if (char === '(') depth++
      if (char === ')') depth--
      if (depth > 0 && !/[\s+]/u.test(char)) between = true
      index++
    }
  }
  return text
}

/** The named values of each statement of `sql`, in order. */
function statementValues(sql) {
  const statements = [[]]
  let words = [] // the statement's first words, to know a trigger
  let body = 0 // how deep in a trigger's BEGIN … END and its CASE … END
  let index = 0
  while (index < sql.length) {
    const char = sql[index]
    if (sql.startsWith('{{', index) || sql.startsWith('[[', index)) {
      // dbx's table and column names.
      index = sql.indexOf(char === '{' ? '}}' : ']]', index) + 2
    } else if (char === '\'' || char === '"') {
      let end = index + 1
      while (end < sql.length && !(sql[end] === char && sql[end + 1] !== char)) end += sql[end] === char ? 2 : 1
      index = end + 1
    } else if (char === '[') {
      index = sql.indexOf(']', index) + 1 || sql.length
    } else if (sql.startsWith('--', index)) {
      const end = sql.indexOf('\n', index)
      index = end < 0 ? sql.length : end
    } else if (sql.startsWith('/*', index)) {
      const end = sql.indexOf('*/', index + 2)
      index = end < 0 ? sql.length : end + 2
    } else if (sql.startsWith('{:', index)) {
      const end = sql.indexOf('}', index)
      statements.at(-1).push(sql.slice(index + 2, end))
      index = end + 1
    } else if (/[A-Za-z_]/u.test(char)) {
      const word = /^[A-Za-z_][A-Za-z0-9_]*/u.exec(sql.slice(index))[0].toUpperCase()
      if (words.length < 4) words.push(word)
      const trigger = words[0] === 'CREATE' && (words[1] === 'TRIGGER' || words[2] === 'TRIGGER')
      if (trigger && (word === 'BEGIN' || (body > 0 && word === 'CASE'))) body++
      if (trigger && body > 0 && word === 'END') body--
      index += word.length
    } else if (char === ';' && body === 0) {
      statements.push([])
      words = []
      index++
    } else {
      index++
    }
  }
  return statements
}

// The tables of a database's records: the column that names their data source
// or property, and those that find one without its page.
const databaseRecords = {
  leafen_database_rows: { by: 'data_source_id', keys: ['page_id', 'id'] },
  leafen_database_views: { by: 'data_source_id', keys: ['page_id', 'id', 'container_id'] },
  leafen_database_row_values: { by: 'property_id', keys: ['page_id', 'row_id'] },
}
const databaseRecordsRead = new RegExp(`\\b(?:FROM|JOIN) \\{\\{(${Object.keys(databaseRecords).join('|')})\\}\\}` +
  '(?:\\s+(?:AS\\s+)?(?:\\[\\[(\\w+)\\]\\]|(?!(?:ON|WHERE|SET|CROSS|JOIN|LEFT|INNER|INDEXED|ORDER|GROUP|LIMIT|UNION)\\b)([a-z]\\w*)\\b))?', 'gu')

/** What the SQL says of a table after its name at `start`, in a Go literal: to
 * the end of its query or its parentheses, through the literals and calls the
 * code joins to it. */
function restOfQuery(source, start) {
  let text = ''
  let inLiteral = true
  let calls = 0
  let depth = 0
  for (let index = start; index < source.length; index++) {
    const char = source[index]
    if (inLiteral) {
      if (char === '(') depth++
      if (char === ')') depth--
      if (depth < 0 || char === ';' || (depth === 0 && /^UNION\b/u.test(source.slice(index, index + 6)))) return text
      if (char === '`') inLiteral = false
      else text += char
    } else if (char === '`') {
      inLiteral = true
    } else {
      if (char === '(') calls++
      if (char === ')') calls--
      const goesOn = char !== '\n' || /\+\s*$/u.test(source.slice(start, index))
      if (calls < 0 || (calls === 0 && (char === ',' || char === '}' || !goesOn))) return text
      text += char
    }
  }
  return text
}

/** Where the source finds a database's records by their data source or property alone. */
function recordsWithoutTheirPage(source) {
  const lines = source.split('\n')
  return [...source.matchAll(databaseRecordsRead)].flatMap((match) => {
    const [, table, bracketed, bare] = match
    const { by, keys } = databaseRecords[table]
    const rest = restOfQuery(source, match.index + match[0].length)
    const name = bracketed ?? bare
    const own = name ? `(?:(?:\\[\\[${name}\\]\\]|\\b${name})\\.|(?<!\\.))` : '(?<!\\.)'
    const found = (column) => new RegExp(`${own}\\[\\[${column}\\]\\]\\s*(?:=(?!\\s*'')|IN\\b)`, 'u').test(rest)
    const line = source.slice(0, match.index).split('\n').length
    const narrowed = name && new RegExp(`\\bdatabase(?:SourceRows|PropertyValues)SQL\\([^,]*\\b${name}\\b`, 'u').test(rest)
    return !found(by) || narrowed || keys.some(found) || lines[line - 2]?.includes('reads every one:') ? [] : [{ line, table, by }]
  })
}

const problems = []
for (const path of goFiles(root)) {
  const source = readFileSync(path, 'utf8')
  for (const { line, table, by } of recordsWithoutTheirPage(source)) {
    problems.push(`${relativeSlashPath(root, path)}:${line} finds ${table} by ${by} alone, which reads every one the server has: ` +
      'narrow it with databaseSourceRowsSQL or databasePropertyValuesSQL (internal/app/database_source_rows.go), or name its page')
  }
  for (const match of source.matchAll(/\bNewQuery\(/gu)) {
    const statements = statementValues(queryText(source, match.index + match[0].length))
    const names = statements.flat()
    statements.slice(1).forEach((own, later) => {
      const taken = names.slice(0, own.length)
      if (own.some((name, position) => name !== taken[position])) {
        const line = source.slice(0, match.index).split('\n').length
        problems.push(`${relativeSlashPath(root, path)}:${line} statement ${later + 2} binds ${own.join(', ')} ` +
          `but takes the values of ${taken.join(', ')}: write it as its own query`)
      }
    })
  }
}

if (problems.length) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log('statement values ok')
