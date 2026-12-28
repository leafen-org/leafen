// Leafen's public tree holds no line that points at its maintainers' own
// notes, which this repository doesn't carry. The names to look for are not
// written here: a maintainer's build names lists of them, kept outside this
// repository, and the check reads every tracked file for them. A comment
// gives a decision's reason in words and keeps the note's name or number out.
//
// It reads every tracked file, of Leafen's and of the messenger's, the
// drive's and the office's repositories (git ls-files; on a copy without git,
// such as the Docker build's, every file but node_modules and build output:
// scripts/tracked-files.mjs), except other projects' code kept here
// (third_party and vendor folders).
//
//   node scripts/check-private-doc-markers.mjs [--markers <file>]...
//
// The lists are each --markers file and each file LEAFEN_PRIVATE_MARKERS
// names (joined by the system's path list separator). A list holds one
// regular expression a line, matched in either case, or written /source/flags
// to give its own flags; a line starting with # is a comment, and the comment
// right above a pattern says what it finds. A line a list finds is named by
// that comment and the list's line, never by its text. With no list there is
// nothing to look for: the check says so and passes.
import { readFileSync } from 'node:fs'
import { delimiter, dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { trackedFiles } from './tracked-files.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')

const skippedFolders = new Set(['third_party', 'vendor'])
// Formats that hold no text are not read (about a third of the tree's bytes);
// any other file with a NUL byte near its start is taken as binary too.
const binaryFormats = /\.(?:woff2?|ttf|otf|wasm|png|jpe?g|gif|webp|ico|icns|pdf|zip|gz|jar|mp3|mp4|webm)$/iu
const walkSkipped = new Set([...skippedFolders, '.git', 'node_modules', 'dist'])

function listsGiven() {
  const lists = []
  process.argv.slice(2).forEach((arg, index, args) => {
    if (arg !== '--markers') return
    if (!args[index + 1]) {
      console.error('--markers needs a file')
      process.exit(2)
    }
    lists.push(args[index + 1])
  })
  for (const list of (process.env.LEAFEN_PRIVATE_MARKERS || '').split(delimiter)) {
    if (list.trim()) lists.push(list.trim())
  }
  return lists
}

function readList(list) {
  const markers = []
  let said = ''
  readFileSync(list, 'utf8').split('\n').forEach((line, index) => {
    const source = line.trim()
    if (!source) {
      said = ''
      return
    }
    if (source.startsWith('#')) {
      said = source.replace(/^#+\s*/u, '')
      return
    }
    const literal = /^\/(.+)\/([dgimsuvy]*)$/u.exec(source)
    const pattern = literal
      ? new RegExp(literal[1], literal[2].replace('g', '').replace('y', '') + (/[uv]/u.test(literal[2]) ? '' : 'u'))
      : new RegExp(source, 'iu')
    markers.push({ what: `${said || 'a name'} (line ${index + 1} of ${list})`, pattern })
  })
  return markers
}

const lists = listsGiven()
const markers = lists.flatMap(readList)
if (!markers.length) {
  console.log('no private marker list given (--markers or LEAFEN_PRIVATE_MARKERS): nothing to look for')
  process.exit(0)
}

const problems = []
for (const file of trackedFiles(walkSkipped)) {
  if (binaryFormats.test(file) || file.split('/').some((part) => skippedFolders.has(part))) continue
  let bytes
  try {
    bytes = readFileSync(join(productRoot, file))
  } catch {
    continue
  }
  // A file with a NUL byte near its start is binary, as git and grep take it.
  if (bytes.subarray(0, 8000).includes(0)) continue
  const text = bytes.toString('utf8')
  if (!markers.some(({ pattern }) => pattern.test(text))) continue
  text.split('\n').forEach((line, index) => {
    for (const { what, pattern } of markers) {
      if (pattern.test(line)) problems.push(`${file}:${index + 1}: ${what}`)
    }
  })
}

if (problems.length) {
  console.error("These lines point at the maintainers' own notes, which this repository doesn't carry.")
  console.error('Give the reason in words and leave the name or number out:')
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`no private note markers (${markers.length} from ${lists.length} list${lists.length === 1 ? '' : 's'})`)
