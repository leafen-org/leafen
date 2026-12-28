#!/usr/bin/env node

// A field over a value kept elsewhere — a view's name, a setting, a line of a chart — has that value come again a moment
// after it is saved, and whenever someone else changes it. Put straight into the field it took the place of what was being
// typed: the letters since Enter were gone, or a name half written was the other person's (2026-12-28, some twenty
// fields). shared-web/src/typedOver.ts (useTypedOver) puts it in only where the field still says what was last kept there.
//
// So this check refuses, in the documents' screens, the messenger's, the drive's, the office's, the platform's and the
// layer they share:
//   - an effect that, as a value comes, sets the very state a field to write in shows (`value={typed}`), in the same part
//     of a file. One put in only as a ref allows (`writing.current !== "name" && setName(name)`) minds what is typed. An
//     empty text, a null or a yes or no it sets is a field emptied or opened, no value that came; what an answer sets in
//     a function inside the effect is not seen, and is its writer's to mind;
//   - a field drawn anew as its value comes, its `key` saying its `defaultValue`: the caret goes with the letters.
// A field that minds what is typed another way is listed below with how, by the words that set it; an entry that no
// longer matches one fails the check too.

import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import ts from 'typescript'

import { serviceScreens } from '../../scripts/app-repositories.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const sources = ['web/src', 'shared-web/src', ...serviceScreens.map((screens) => `${screens}/src`)]

// [file, words that set it, how it minds what is typed].
const ALLOWED = [
  ['web/src/components/database/CardRowTitle.tsx', 'setDraft(field.value)', 'what came is put together with what is typed first (rowNameTyped.ts)'],
  ['web/src/components/database/PropertyTextCells.tsx', 'setText(initial)', 'not while it is typed in: put in as the cell is left'],
  ['web/src/components/page/PageFindBar.tsx', 'setQuery(seededQuery)', 'the words chosen as the find bar was asked for, by the person'],
  ['web/src/components/settings/NetworkProxyForm.tsx', 'setURL(setting.url)', 'read once, and saved with its fields shut'],
  ['web/src/components/settings/NetworkProxyForm.tsx', 'setNoProxy(setting.noProxy)', 'read once, and saved with its fields shut'],
  ['web/src/components/settings/NetworkProxyForm.tsx', 'setUsername(setting.username)', 'read once, and saved with its fields shut'],
  ['leafen-messenger/messenger-web/src/ColorPick.tsx', 'setWords(hexOfHsv(hsv).slice(1))', 'the color picked in this very window'],
  ['leafen-messenger/messenger-web/src/CustomTheme.tsx', 'setWords(o.hex)', 'the color picked in this very window'],
  ['leafen-messenger/messenger-web/src/canvas/TextTools.tsx', 'setLink(String(editor.getAttributes("link").href ?? ""))', 'as the link\'s field opens'],
  ['leafen-office/office-web/src/RulesPanel.tsx', 'setTyped(value)', 'the panel\'s own rule being made, kept here at once and not sent'],
]

function files(directory) {
  return readdirSync(directory).flatMap((name) => {
    const path = join(directory, name)
    if (statSync(path).isDirectory()) return files(path)
    return /\.tsx$/u.test(name) && !/\.test\.tsx$/u.test(name) ? [path] : []
  })
}
const isFunction = (node) => ts.isArrowFunction(node) || ts.isFunctionExpression(node) || ts.isFunctionDeclaration(node)
const walk = (node, see) => { if (see(node) !== false) ts.forEachChild(node, (child) => walk(child, see)) }
/** Whether a call is made only as something a ref holds allows: `ref.current && set(…)`, `if (ref.current === …) set(…)`. */
function mindsARef(call, within, tree) {
  const asks = (node) => /\.current\b/u.test(node.getText(tree))
  for (let node = call; node !== within && node.parent; node = node.parent) {
    const { parent } = node
    if (ts.isBinaryExpression(parent) && parent.right === node && [ts.SyntaxKind.AmpersandAmpersandToken, ts.SyntaxKind.BarBarToken].includes(parent.operatorToken.kind) && asks(parent.left)) return true
    if ((ts.isIfStatement(parent) || ts.isConditionalExpression(parent)) && (parent.expression ?? parent.condition) !== node && asks(parent.expression ?? parent.condition)) return true
  }
  return false
}
const FIELD = /^(?:input|textarea)$|(?:Field|Input|Textarea|TextArea)$/u

function lateValues(text, file) {
  const tree = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX)
  const found = []
  // Every function that keeps a state and draws a field with it.
  walk(tree, (component) => {
    if (!isFunction(component) || !component.body) return
    const states = new Map(), fields = new Set(), effects = []
    walk(component.body, (node) => {
      if (ts.isVariableDeclaration(node) && ts.isArrayBindingPattern(node.name) && node.initializer && ts.isCallExpression(node.initializer)
        && /^(?:React\.)?useState$/u.test(node.initializer.expression.getText(tree)) && node.name.elements.length === 2) {
        const [value, set] = node.name.elements.map((one) => one.name?.getText(tree))
        states.set(set, value)
      }
      if ((ts.isJsxSelfClosingElement(node) || ts.isJsxOpeningElement(node)) && FIELD.test(node.tagName.getText(tree))) {
        const typed = node.attributes.properties.find((one) => ts.isJsxAttribute(one) && one.name.getText(tree) === 'type')?.initializer
        const kind = typed && ts.isStringLiteral(typed) ? typed.text : 'text'
        const value = node.attributes.properties.find((one) => ts.isJsxAttribute(one) && one.name.getText(tree) === 'value')?.initializer
        if (value && ts.isJsxExpression(value) && value.expression && !['checkbox', 'radio', 'range', 'color', 'file'].includes(kind)) {
          walk(value.expression, (one) => { if (ts.isIdentifier(one) && !(ts.isPropertyAccessExpression(one.parent) && one.parent.name === one)) fields.add(one.text) })
        }
      }
      if (ts.isCallExpression(node) && /^(?:React\.)?use(?:Layout)?Effect$/u.test(node.expression.getText(tree))) {
        const [act, on] = node.arguments
        if (act && isFunction(act) && on && ts.isArrayLiteralExpression(on) && on.elements.length) effects.push(act)
      }
    })
    for (const act of effects) walk(act.body, (node) => {
      if (isFunction(node)) return false
      if (!ts.isCallExpression(node) || !ts.isIdentifier(node.expression)) return
      const value = states.get(node.expression.text), given = node.arguments[0]
      if (!value || !fields.has(value) || !given || isFunction(given)) return
      if (ts.isStringLiteralLike(given) || [ts.SyntaxKind.NullKeyword, ts.SyntaxKind.FalseKeyword, ts.SyntaxKind.TrueKeyword].includes(given.kind) || given.getText(tree) === 'undefined') return
      if (mindsARef(node, act, tree)) return
      found.push({ at: node.getStart(tree), words: node.getText(tree) })
    })
  })
  // A field drawn anew as its value comes: `key` and `defaultValue` say the same thing.
  walk(tree, (node) => {
    if (!ts.isJsxSelfClosingElement(node) && !ts.isJsxOpeningElement(node) || !FIELD.test(node.tagName.getText(tree))) return
    const given = (name) => {
      const value = node.attributes.properties.find((one) => ts.isJsxAttribute(one) && one.name.getText(tree) === name)?.initializer
      return value && ts.isJsxExpression(value) ? value.expression : undefined
    }
    const key = given('key'), first = given('defaultValue')
    if (!key || !first) return
    const says = first.getText(tree).split(/\s*(?:\?\?|\|\|)\s*/u)[0]
    let same = false
    walk(key, (one) => { same ||= one.getText(tree) === says })
    if (same) found.push({ at: node.getStart(tree), words: `key={${key.getText(tree)}} defaultValue={${first.getText(tree)}}` })
  })
  // A part drawn inside another is walked with each.
  return [...new Map(found.map((one) => [one.at, one])).values()]
}

const used = new Set(), refused = []
for (const source of sources) for (const path of files(join(root, source))) {
  const file = relative(root, path), text = readFileSync(path, 'utf8')
  if (!/\b(?:use(?:Layout)?Effect\(|defaultValue=)/u.test(text)) continue
  for (const { at, words } of lateValues(text, path)) {
    const allowed = ALLOWED.findIndex(([place, held]) => place === file && words.includes(held))
    if (allowed >= 0) { used.add(allowed); continue }
    refused.push(`${file}:${text.slice(0, at).split('\n').length}: a value put into a field as it comes, over what is typed there — keep it with useTypedOver (shared-web/src/typedOver.ts), or list it here with how the field minds it\n  ${words}`)
  }
}
const stale = ALLOWED.filter((_, index) => !used.has(index)).map(([file, words]) => `${file}: nothing puts "${words}" into a field any more; take it off the list`)
if (refused.length || stale.length) {
  process.stderr.write(`${[...refused, ...stale].join('\n')}\n`)
  process.exit(1)
}
