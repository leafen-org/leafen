// The engines' own shortcuts, for the Keyboard shortcuts window (src/menus/KeysWindow.tsx): made of the command
// table (src/menus/command-coverage.json) whenever that is made (scripts/command-coverage.mjs), or on its own:
//   node scripts/engine-keys.mjs
// Each kind's commands an engine answers a shortcut for, by the part of the window they stand in (a menu of the
// bar's, or its Navigation and Comments), with their Korean and English names. Those of the engine's own
// windows and programs — mail merge, its windows, its app, Python — are left out, as are the keys the page
// itself answers or the browser keeps (a new window, closing the tab).
import { readFileSync, realpathSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const out = `${root}/src/menus/engine-keys.json`

const left = /^(mailings|window|app|python|pivot|animation|media|tools\.search)\.?/
/** Keys any text box answers, which the window doesn't list: typing, moving and leaving. */
const plain = /^(Shift\+)?(Enter|Tab|Backspace|Delete|Escape|Left|Right|Up|Down|Home|End|PageUp|PageDown|Space)$/
const pageKeys = new Set(['file.new', 'file.open', 'file.close', 'file.saveAs', 'file.print', 'file.printPreview'])
/** The part of the window a command's shortcut stands in, by what the command is. */
function partOf(kind, id) {
  const [head] = id.split('.')
  if (/^(review|comment)\./.test(id) && /comment/i.test(id)) return 'keys.comments'
  if (/^(caret|selection|sheet|slide)\./.test(id) && /(next|previous|prev|first|last|left|right|up|down|home|end|page|go|corner|word|line|start)/i.test(id)) return 'keys.navigate'
  if (head === 'caret') return 'keys.navigate'
  if (['format', 'font', 'para', 'style', 'outline', 'home'].includes(head)) return 'menu.format'
  if (['edit', 'select', 'text', 'clipboard', 'range', 'cell', 'selection'].includes(head)) return 'menu.edit'
  if (['insert', 'references', 'equation', 'hf'].includes(head)) return 'menu.insert'
  if (['view', 'zoom', 'show'].includes(head)) return kind === 'pptx' && head === 'show' ? 'menu.slide' : 'menu.view'
  if (head === 'file') return 'menu.file'
  if (head === 'slide' && kind === 'pptx') return 'menu.slide'
  if (head === 'arrange' && kind === 'pptx') return 'menu.arrange'
  if (['data', 'formulas'].includes(head) && kind === 'xlsx') return 'menu.data'
  return 'menu.tools'
}

/** The table as a file: a command to a line, as the packed-lines check reads it. */
export const written = (kinds) => `{\n${Object.entries(kinds).map(([kind, list]) => ` "${kind}": [\n${list.map((one) => `  ${JSON.stringify(one)}`).join(',\n')}\n ]`).join(',\n')}\n}\n`

export function engineKeysOf(table) {
  const kinds = {}
  for (const kind of ['docx', 'xlsx', 'pptx']) {
    kinds[kind] = Object.entries(table[kind] ?? {}).flatMap(([id, command]) => {
      if (left.test(id) || pageKeys.has(id) || !command.reach) return []
      const keys = command.reach.filter((place) => place.startsWith('keys:')).flatMap((place) => place.slice(5).split(' / ')).filter((keys) => !plain.test(keys))
      return keys.length ? [{ keys, ko: command.ko ?? command.label, en: command.label, part: partOf(kind, id) }] : []
    })
  }
  return kinds
}

// As scripts/run-directly.mjs says it, which this app's folder doesn't import.
if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const table = JSON.parse(readFileSync(`${root}/src/menus/command-coverage.json`, 'utf8'))
  const kinds = engineKeysOf(table)
  writeFileSync(out, written(kinds))
  console.log(Object.entries(kinds).map(([kind, list]) => `${kind} ${list.length}`).join(', '))
}
