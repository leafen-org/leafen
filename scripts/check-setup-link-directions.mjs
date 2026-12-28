// Nobody is sent to read the server's log for what lets them in, or for why
// an update didn't finish: almost nobody who must dig a code out of a log
// goes on. The setup link, its code and an away administrator's one-time
// code come from the window the install command ran in, from `leafen setup
// link`, from where a platform's or a NAS's own screen shows them, or from an
// agent asked for them (setup_link_command.go, SetupLinkPlaces.tsx); a failed
// update's reason from the server's page at its address and `leafen
// update-failure` (update_failure_reason.go). This check refuses a sentence
// that puts one of them in "the server log", "the logs" or a log command
// (`docker compose logs`, `docker logs`, `railway logs`), in what a person
// reads: the English and Korean catalogs, the server's strings, and the
// public docs. A click path to a screen named for its log
// ("Container Manager → … → Log") names a place, not "the log", and stays;
// so does a record's name and a log that says something else.
//
//   node scripts/check-setup-link-directions.mjs
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { appServers } from './app-repositories.mjs'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')

const generalLog = [
  /서버\s?로그/u,
  /컨테이너\s?로그/u,
  /(?<![→>]\s?)로그(?:에서|에 찍힌|를 (?:보|열|확인|찾))/u,
  /\b(?:the )?(?:server|container)(?:'s|’s)? logs?\b/iu,
  /\b(?:in|from|read|check|see) (?:the |its )logs?\b/iu,
  /\b(?:the|its) logs? (?:gives?|shows?|prints?|says?|has|holds)\b/iu,
  /\bdocker(?: compose)? logs\b/iu,
  /\brailway logs\b/iu,
]
const wayIn = [
  /설정 (?:링크|주소|코드)/u,
  /일회용 코드/u,
  /\bsetup (?:links?|address(?:es)?|URLs?|codes?)\b/iu,
  /\bone-time (?:login |sign-in |device )?codes?\b/iu,
  /#code=/u,
  /\bLEAFEN_SETUP_(?:LINK|CODE)\b/u,
  // Why something didn't work: a failed update's reason.
  /이유|오류/u,
  /\b(?:why|reasons?|errors? in full)\b/iu,
]

const failures = []
function check(where, text) {
  for (const sentence of text.split(/\n|(?<=[.!?。])\s+/u)) {
    const log = generalLog.find((pattern) => pattern.test(sentence))
    if (log && wayIn.some((pattern) => pattern.test(sentence))) {
      failures.push(`${where}: ${sentence.replace(/\s+/gu, ' ').trim().slice(0, 140)}`)
    }
  }
}

// The catalogs a person reads the screens in.
for (const language of ['ko', 'en']) {
  const directory = join(root, 'web', 'src', 'locales', language)
  for (const file of readdirSync(directory).filter((name) => name.endsWith('.json') && !name.startsWith('_')).sort()) {
    const visit = (value, path) => {
      if (typeof value === 'string') check(`web/src/locales/${language}/${file} ${path}`, value)
      else if (value && typeof value === 'object') for (const [key, child] of Object.entries(value)) visit(child, path ? `${path}.${key}` : key)
    }
    visit(JSON.parse(readFileSync(join(directory, file), 'utf8')), '')
  }
}

// What the server and its commands say: Go string literals, past comments.
const skipped = new Set(['node_modules', 'vendor', 'dist', 'testdata', '.git', 'third_party'])
function walk(directory, keep, visit) {
  if (!statSync(directory, { throwIfNoEntry: false })?.isDirectory()) return
  for (const name of readdirSync(directory)) {
    const path = join(directory, name)
    if (statSync(path).isDirectory()) {
      if (!skipped.has(name)) walk(path, keep, visit)
    } else if (keep(name)) {
      visit(path)
    }
  }
}
for (const source of ['internal', 'cmd', 'desktop', 'organization', ...appServers]) {
  walk(join(root, source), (name) => name.endsWith('.go') && !name.endsWith('_test.go'), (path) => {
    readFileSync(path, 'utf8').split('\n').forEach((line, index) => {
      if (/^\s*\/\//u.test(line)) return
      for (const literal of line.matchAll(/"((?:[^"\\]|\\.)*)"|`([^`]*)`/gu)) {
        check(`${relative(root, path)}:${index + 1}`, literal[1] ?? literal[2])
      }
    })
  })
}

// The public docs and the install files a person reads: each paragraph or
// list item as one text, fenced code left out (it is what is run, not where
// to look).
function prose(path) {
  const paragraphs = []
  let current = []
  let fenced = false
  for (const line of readFileSync(path, 'utf8').split('\n')) {
    if (/^\s*(?:```|~~~)/u.test(line)) {
      fenced = !fenced
      continue
    }
    if (fenced) continue
    if (/^\s*$/u.test(line) || /^\s*(?:[-*]|\d+\.)\s/u.test(line) || /^#/u.test(line)) {
      if (current.length) paragraphs.push(current.join(' '))
      current = []
    }
    if (!/^\s*$/u.test(line)) current.push(line.replace(/^\s*#\s?/u, '').trim())
  }
  if (current.length) paragraphs.push(current.join(' '))
  return paragraphs
}
const documents = ['README.md', 'MCP.md', 'compose.yaml', 'compose.source.yaml', join('scripts', 'run-self-hosted.sh')]
walk(join(root, 'docs'), (name) => name.endsWith('.md'), (path) => documents.push(relative(root, path)))
for (const document of documents) {
  if (!statSync(join(root, document), { throwIfNoEntry: false })) continue
  for (const paragraph of prose(join(root, document))) check(document, paragraph)
}

if (failures.length > 0) {
  console.error('A person is sent to the server log for a setup link, a one-time code or a reason; name `leafen setup link` or ' +
    '`leafen update-failure`, the screen that shows it, or an agent to ask instead (scripts/check-setup-link-directions.mjs):\n' +
    failures.join('\n'))
  process.exit(1)
}
console.log('No setup link, code or reason is left to the server log.')
