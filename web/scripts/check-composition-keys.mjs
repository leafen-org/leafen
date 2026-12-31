#!/usr/bin/env node

// Korean, Japanese, Chinese, Vietnamese, a Mac's ⌥ accents and a phone
// keyboard's words are typed through an input method's composition, and
// browsers end a composition differently: macOS Chrome's Korean ends each
// syllable and starts the next in one key press, and sends an Enter typed
// while composing as keydown 229, compositionend and keydown 13 together;
// Safari ends a composition before the key that ended it, which then says it
// composes nothing and is 229 alone. A field that looked at a composition its
// own way, or sent on Enter straight away, sent a comment with the words up
// to its last pause; one that closed on any Escape lost what was written with
// the letter the Escape let go of.
//
// So one file meets compositions for every app's screens on the server —
// shared-web/src/fieldKeyBoundary.ts — and this check refuses, anywhere else
// in the documents' screens, the messenger's, the drive's, the office's, the
// platform's and the layer they share:
//   - a composition check of its own: `isComposing`, keyCode or which 229,
//     the "Process" key, an editor view's `composing` (imeComposing instead);
//   - a key compared with Enter (fieldEnter or fieldKey instead, which leave
//     the input method its keys and publish a field's words before the key
//     sends, confirms or moves). Enter named beside Space, or heard by the
//     very element pressed (its target the current target), presses a button,
//     a row or a card: Space in a field is a letter, so no words are there;
//   - a key compared with Escape where the element that hears it is a field or
//     holds one (fieldEscape instead, or imeComposing asked before), drawn
//     there or by a function or a part of the same file. A field that comes
//     from a part of another file is seen only by a name that ends as a
//     field's does; one under any other name is its writer's to mind.
// A line that must do otherwise is listed below with the reason, by the
// words it holds; an entry that no longer matches a line fails the check too.
//
// The office's engines keep their keys in scripts of their own packages, which
// take no module of the screens' and are no part of this.

import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import ts from 'typescript'

import { serviceScreens } from '../../scripts/app-repositories.mjs'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const sources = ['web/src', 'shared-web/src', ...serviceScreens.map((screens) => `${screens}/src`)]
const BOUNDARY = 'shared-web/src/fieldKeyBoundary.ts'

const COMPOSITION = [
  [/\.isComposing\b|[{,]\s*isComposing\s*[,}]/u, 'an isComposing check'],
  [/\bisComposingKeyEvent\b/u, 'the old isComposingKeyEvent'],
  [/\b(?:keyCode|which)\s*[!=]==?\s*229\b|\b229\s*[!=]==?\s*[\w$.?]*\b(?:keyCode|which)\b/u, 'a keyCode 229 check'],
  [/["'`]Process["'`]/u, 'the "Process" key'],
  [/\b[\w$]*[vV]iew\)?\??\.composing\b/u, "an editor view's composing"],
]
const ENTER = [
  /\.(?:key|code)\s*[!=]==?\s*["'`](?:Numpad)?Enter["'`]/u,
  /["'`](?:Numpad)?Enter["'`]\s*[!=]==?\s*[\w$.?]*\b(?:key|code)\b/u,
  /(?:^|[^.\w$])key\s*[!=]==?\s*["'`]Enter["'`]/u,
  /\bcase\s+["'`]Enter["'`]/u,
]
const PRESSES = /[!=]==\s*" "|\bevent\.target === event\.currentTarget\b/u

const MESSENGER = 'leafen-messenger/messenger-web/src', DRIVE = 'leafen-drive/drive-web/src', OFFICE = 'leafen-office/office-web/src'
const ROW = 'a row or a card the key opens, no words written in it'
const LIST = "the list's own key, no words written where it is heard"
const BESIDE = 'asks what a key does to the document as its engine has it, on the safe side; it takes no key itself'

// [file, words on the line, why it may].
const ALLOWED = [
  ['web/src/components/library/LibraryRowEdits.tsx', 'if (key === "Enter") onEnter?.(name.page)',
    "the name editor's own word for how it closed, its Enter already through the boundary (RenameTitleField)"],
  ['shared-web/src/typedValues.ts', '(event.nativeEvent as InputEvent).isComposing', "an edit's own word for whether it is the composition's, with no key in it"],
  [`${MESSENGER}/ChannelDialog.tsx`, 'event.key === "Enter" && event.repeat', 'holds back a key kept down since the window opened, whoever it is'],
  [`${MESSENGER}/WorkObject.tsx`, 'event.key === "Enter" && open()', ROW],
  [`${MESSENGER}/UnreadsPage.tsx`, 'if (event.key === "Enter" && !event.shiftKey', LIST],
  [`${MESSENGER}/list/ListTable.tsx`, 'if (event.altKey && event.key !== "Enter") return;', LIST],
  [`${MESSENGER}/list/ListTable.tsx`, 'else if (event.shiftKey && event.key === "Enter")', LIST],
  [`${MESSENGER}/activityKeys.ts`, 'event.key === "Enter" && !target.closest(', LIST],
  [`${MESSENGER}/SnippetCreate.tsx`, 'else if (event.key === "Enter") (event.preventDefault(), field', "the field's frame, which the keys are on once the field is left"],
  [`${DRIVE}/views/workspacePicking.ts`, 'if (event.key !== "Enter" && !by) return;', LIST],
  [`${DRIVE}/views/AppFiles.tsx`, 'if (event.key === "Enter") open(place);', ROW],
  [`${DRIVE}/files/listKeys.ts`, 'if (command && event.key === "Enter" && current)', LIST],
  [`${DRIVE}/files/listKeys.ts`, 'if (event.key === "Enter" && current)', LIST],
  [`${DRIVE}/captions/CaptionPicker.tsx`, 'event.key === "Enter" && choose(file)', ROW],
  [`${DRIVE}/dialogs/pickerPlaces.tsx`, 'else if (event.key === "Enter") {', LIST],
  [`${DRIVE}/dialogs/dialogKeyboard.ts`, 'else if (held.current && event.key === "Enter")', 'holds back a key kept down since the window opened, whoever it is'],
  [`${DRIVE}/dialogs/dialogKeyboard.ts`, 'if (answer && event.key === "Enter" && !event.repeat', 'a round button among choices'],
  [`${DRIVE}/dialogs/FilePicker.tsx`, 'else if (event.key === "Enter") choose();', LIST],
  [`${DRIVE}/Menu.tsx`, 'case "Enter":', "a menu's own key; a field in one keeps its keys"],
  [`${DRIVE}/drives/SharedDrives.tsx`, 'event.key === "Enter" ? open(drive)', ROW],
  [`${DRIVE}/preview/ArchiveView.tsx`, 'if (event.key !== "Enter") return;', ROW],
  [`${OFFICE}/Home.tsx`, 'role="link" tabIndex={0} onClick={() => open(file)}', ROW],
  [`${OFFICE}/OpenFile.tsx`, 'event.key === "Enter" && open(file)', ROW],
  [`${OFFICE}/LinkedObjects.tsx`, 'event.key === "Enter" && pick(row.link)', ROW],
  [`${OFFICE}/entered.ts`, 'if (event.key !== "Enter" || !(event.metaKey || event.ctrlKey)', '⌘Enter ends the letter being put together itself, and sends it with the rest'],
  [`${OFFICE}/drafts.ts`, 'if (event.key === "Enter" && (onMac ? event.metaKey : event.ctrlKey)) done();', '⌘Enter sends the letter being put together with the rest'],
  [`${OFFICE}/menus/SlideDrawing.tsx`, 'if (event.key !== "Escape" && event.key !== "Enter") return;', 'a line being drawn, no words written in it'],
  [`${OFFICE}/menus/here.ts`, 'const others = showPlaying() || (event.key === "Enter"', BESIDE],
  [`${OFFICE}/menus/here.ts`, 'if (guard && (event.key === "Enter" || event.key === "Escape"))', BESIDE],
  [`${OFFICE}/menus/slideKeys.ts`, 'if (state === "boxed") return key === "Enter"', BESIDE],
  [`${OFFICE}/menus/slideKeys.ts`, '(key === "Enter" && (enterPlace.maybe ?', BESIDE],
  [`${OFFICE}/menus/slideKeys.ts`, 'const enter = event.key === "Enter", takes = enter || deletes.has(event.key);', BESIDE],
  [`${OFFICE}/menus/slideKeys.ts`, '(deletes.has(key) || key === "Enter")', 'comes after imeComposing, asked as the function begins'],
  [`${OFFICE}/cellInHand.ts`, '"CapsLock", "Process"]', BESIDE],
  [`${OFFICE}/cellKeys.ts`, 'event.key !== "Process" && (event.key.length > 1', BESIDE],
]

function sourceFiles(directory) {
  const files = []
  for (const name of readdirSync(directory)) {
    const path = join(directory, name)
    if (statSync(path).isDirectory()) files.push(...sourceFiles(path))
    else if (/\.tsx?$/u.test(name) && !name.includes('.generated.')) files.push(path)
  }
  return files
}

// A line's code: a line of a comment holds none, and a trailing comment is
// left off where no quote is open before it.
function code(line) {
  const trimmed = line.trim()
  if (trimmed.startsWith('//') || trimmed.startsWith('*') || trimmed.startsWith('/*')) return ''
  let quote = null
  for (let index = 0; index < line.length; index += 1) {
    const char = line[index]
    if (quote) {
      if (char === '\\') index += 1
      else if (char === quote) quote = null
    } else if (char === '"' || char === "'" || char === '`') quote = char
    else if (char === '/' && line[index + 1] === '/') return line.slice(0, index)
  }
  return line
}

// Where the keys of an element are heard, by what is written in it.
const isFunction = (node) => ts.isArrowFunction(node) || ts.isFunctionExpression(node) || ts.isFunctionDeclaration(node) || ts.isMethodDeclaration(node)
const isElement = (node) => ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)
const attribute = (element, name) => element.attributes.properties.find((one) => ts.isJsxAttribute(one) && one.name.getText() === name)
const wordsTyped = new Set(['text', 'search', 'email', 'url', 'tel'])
function takesWords(element) {
  const name = element.tagName.getText(), type = attribute(element, 'type')?.initializer
  if (attribute(element, 'readOnly') && !attribute(element, 'readOnly').initializer) return false
  if (name === 'input') return !type || !ts.isStringLiteral(type) || wordsTyped.has(type.text)
  return name === 'textarea' || /^(?!Switch|Colou?r)[A-Z]\w*(?:Field|Input|Textarea|Search)$/u.test(name)
}
/** What a file names, by its name: the functions and parts it draws with, and what they are kept as. */
function namedIn(source) {
  const named = new Map()
  const visit = (node) => {
    if ((ts.isFunctionDeclaration(node) || ts.isVariableDeclaration(node)) && node.name && ts.isIdentifier(node.name)) {
      const drawn = ts.isFunctionDeclaration(node) ? node.body : node.initializer
      if (drawn) named.set(node.name.text, [...named.get(node.name.text) ?? [], drawn])
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return named
}
/** The first field in what is drawn there, the element itself among it, and what the file's own parts named there draw. */
function fieldIn(node, named, tried = new Set()) {
  if (isElement(node) && takesWords(node)) return node
  // A handler draws nothing.
  if (ts.isJsxAttribute(node) && /^on[A-Z]/u.test(node.name.getText())) return undefined
  const part = isElement(node) ? node.tagName : ts.isCallExpression(node) ? node.expression : ts.isJsxExpression(node) ? node.expression : null
  if (part && ts.isIdentifier(part) && !tried.has(part.text)) {
    tried.add(part.text)
    for (const drawn of named.get(part.text) ?? []) {
      const field = fieldIn(drawn, named, tried)
      if (field) return field
    }
  }
  return ts.forEachChild(node, (child) => fieldIn(child, named, tried))
}
const binds = (name, wanted) => ts.isIdentifier(name) ? name.text === wanted : name.elements.some((one) => !ts.isOmittedExpression(one) && binds(one.name, wanted))

/** Each comparison with Escape heard where words are written, that the input method's own Escape passes. */
function escapes(path, text) {
  const source = ts.createSourceFile(path, text, ts.ScriptTarget.Latest, true, path.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS)
  const heardBy = new Map(), compared = [], found = [], drawnWith = namedIn(source)
  const isEscape = (node) => ts.isStringLiteral(node) && node.text === 'Escape'
  const visit = (node) => {
    if (ts.isJsxAttribute(node) && /^onKey(?:Down|Up)(?:Capture)?$/u.test(node.name.getText()) && node.initializer?.expression) {
      const heard = node.initializer.expression
      const name = ts.isIdentifier(heard) ? heard.text : heard
      heardBy.set(name, [...heardBy.get(name) ?? [], node.parent.parent])
    }
    if (ts.isBinaryExpression(node) && /^[!=]==?$/u.test(node.operatorToken.getText())) {
      if (isEscape(node.right)) compared.push([node, node.left])
      else if (isEscape(node.left)) compared.push([node, node.right])
    }
    if (ts.isCaseClause(node) && isEscape(node.expression)) compared.push([node, node.parent.parent.expression])
    ts.forEachChild(node, visit)
  }
  visit(source)
  for (const [node, key] of compared) {
    const event = key.getText(source).split(/[.?]/u)[0]
    let handler = node.parent
    while (handler && !(isFunction(handler) && handler.parameters.some(({ name }) => binds(name, event)))) handler = handler.parent
    if (!handler) continue
    const named = ts.isFunctionDeclaration(handler) ? handler.name?.text
      : ts.isVariableDeclaration(handler.parent) ? handler.parent.name.getText()
        : ts.isCallExpression(handler.parent) && ts.isVariableDeclaration(handler.parent.parent) ? handler.parent.parent.name.getText() : handler
    const field = (heardBy.get(named) ?? []).map((element) => fieldIn(ts.isJsxOpeningElement(element) ? element.parent : element, drawnWith)).find(Boolean)
    if (!field) continue
    // Asked before it, or in the same line; a way out for every other key first, anywhere in the handler.
    const leaves = ts.isBinaryExpression(node) && node.operatorToken.getText().startsWith('!')
    const until = leaves ? handler.getEnd() : Math.max(text.indexOf('\n', node.getEnd()), node.getEnd())
    if (/\b(?:imeComposing|fieldKey|fieldEscape|routeOverlayKeyDown)\(|\bevent\.target !== event\.currentTarget\b/u.test(text.slice(handler.getStart(), Math.min(until, handler.getEnd())))) continue
    found.push(source.getLineAndCharacterOfPosition(node.getStart()).line)
  }
  return new Set(found)
}

const problems = []
const used = new Set()
for (const path of sources.flatMap((folder) => sourceFiles(join(root, folder)))) {
  const file = relative(root, path).split('\\').join('/')
  if (file === BOUNDARY) continue
  const whole = readFileSync(path, 'utf8')
  const closes = whole.includes('Escape') ? escapes(path, whole) : new Set()
  whole.split('\n').forEach((line, index) => {
    const text = code(line)
    if (!text) return
    const found = COMPOSITION.filter(([pattern]) => pattern.test(text)).map(([, what]) => what)
    if (ENTER.some((pattern) => pattern.test(text)) && !PRESSES.test(text)) found.push('a key compared with Enter')
    if (closes.has(index)) found.push('a key compared with Escape where words are written')
    if (!found.length) return
    const allowed = ALLOWED.findIndex(([at, words]) => at === file && line.includes(words))
    if (allowed >= 0) { used.add(allowed); return }
    problems.push(`${file}:${index + 1}: ${found.join(', ')} — use ${BOUNDARY} (imeComposing, fieldKey, fieldEnter, fieldEscape)\n    ${line.trim()}`)
  })
}
ALLOWED.forEach(([file, words], index) => {
  if (!used.has(index)) problems.push(`check-composition-keys.mjs: the allowed line "${words}" is no longer in ${file}`)
})

if (problems.length) {
  console.error(`Keys and compositions outside the boundary (${problems.length}):\n${problems.join('\n')}`)
  process.exit(1)
}
