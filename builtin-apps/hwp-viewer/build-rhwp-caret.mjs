// Leafen's change to rhwp-studio's source for what is typed, pasted or
// deleted beside a picture, an equation or whatever else stands in the text as
// a letter does. The studio gave the engine the caret's place, which counts each of
// them, where the engine takes a place in letters: a letter typed after a
// picture went in one too far on, two pictures two too far, and one typed at
// the end of a paragraph with a picture in it, which looked right, took the
// picture to the paragraph's end in the saved file. studio-caret.ts turns the
// one into the other, and the studio's text commands ask it here. Backspace
// took out the letter after the one it was pressed for, and at the end of such
// a paragraph none; right after a picture or an equation it takes that out. An
// equation put in leaves the caret after it, as a picture does. build-rhwp.mjs
// runs it.
import { cpSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))

// Every one of them, where the same line stands at more than one place.
function patchAll(file, from, to) {
  const text = readFileSync(file, 'utf8')
  if (!text.includes(from) && !text.includes(to)) throw new Error(`${file} no longer holds ${JSON.stringify(from)}: carry Leafen's change over by hand`)
  writeFileSync(file, text.replaceAll(from, to))
}

/** `patch` replaces one piece of a source file, and stops when it isn't there. */
export function typeAtCaret(studio, patch) {
  cpSync(join(here, 'studio-caret.ts'), join(studio, 'src/engine/leafen-caret.ts'))
  const typing = join(studio, 'src/engine/command.ts')
  patch(typing, "import type { RollbackOutcome } from '../core/command-error';\n",
    "import type { RollbackOutcome } from '../core/command-error';\nimport { besideObject, caretLength, deleteChosen, holdsPicture, inLetters, insertBesideObject, lettersBefore } from './leafen-caret';\n")
  const effectsOf = (name, more) => `export function ${name}(\n  wasm: WasmBridge,\n  pos: DocumentPosition,\n${more}  text: string,\n): TextMutationEffects {\n`
  patch(typing, effectsOf('insertTextWithMutationEffects', ''), `${effectsOf('insertTextWithMutationEffects', '')}  if (text && besideObject(wasm, pos)) {
    insertBesideObject(wasm, pos, text);
    return IMMEDIATE_TEXT_MUTATION_EFFECTS;
  }
  if (!isNestedCell(pos)) pos = inLetters(wasm, pos);
`)
  const replaces = effectsOf('replaceTextWithMutationEffects', '  deleteCount: number,\n')
  patch(typing, replaces, `${replaces}  const caret = pos;
  if (!isNestedCell(pos)) pos = inLetters(wasm, pos);
  const pictured = holdsPicture(wasm, caret);
  if (deleteCount > 0 && (pictured || besideObject(wasm, caret))) {
    // Behind the letters it takes the place of, which stand by the object already, the place is one in letters.
    const effects = new TextMutationEffectAccumulator();
    const put = () => {
      if (text) effects.add(insertTextWithMutationEffects(wasm, { ...caret, charOffset: caret.charOffset + deleteCount }, text));
      effects.add(deleteTextWithMutationEffects(wasm, pos, deleteCount));
    };
    if (pictured) wasm.runInBatch(put);
    else put();
    return effects.consume();
  }
`)
  const quick = (count, text) => `canUseLocalBodyTextReplace(pos, ${count}, ${text})) {\n    return`
  patch(typing, `  if (${quick('deleteCount', 'text')}`, `  if (!besideObject(wasm, caret) && !pictured && ${quick('deleteCount', 'text')}`)
  for (const [count, text] of [['0', 'text'], ['count', "''"]]) patch(typing, `  } else if (${quick(count, text)}`, `  } else if (!holdsPicture(wasm, pos) && ${quick(count, text)}`)
  patch(typing, '  if (text.length > 0) effects.add(insertTextWithMutationEffects(wasm, pos, text));\n',
    '  if (text.length > 0) effects.add(insertTextWithMutationEffects(wasm, caret, text));\n')
  patch(typing, '      applyCharShapeModsToRange(wasm, this.position, this.position.charOffset, after.charOffset, this.charFormat);\n',
    `      const from = inLetters(wasm, this.position).charOffset;
      applyCharShapeModsToRange(wasm, this.position, from, from + charCount(this.text), this.charFormat);
`)
  patch(typing, `    const position = isCell(this.position) ? this.position : {
      ...this.position,
      charOffset: Math.min(
        this.position.charOffset,
        wasm.getParagraphLength(this.position.sectionIndex, this.position.paragraphIndex) - charCount(this.text),
      ),
    };
`, '    const position = isNestedCell(this.position) ? this.position : inLetters(wasm, this.position);\n')
  patch(typing, '    if (this.replacedText) doInsertTextImmediate(wasm, this.position, this.replacedText);\n',
    '    if (this.replacedText) doInsertTextImmediate(wasm, position, this.replacedText);\n')
  for (const letter of ["'\\n'", "'\\t'"]) {
    const does = (put, at) => `    ${put}(wasm, this.position, ${letter});
    const newPos = { ...this.position, charOffset: this.position.charOffset + 1 };
    return newPos;
  }

  undo(wasm: WasmBridge): DocumentPosition {
    doDeleteTextImmediate(wasm, ${at}, 1);
`
    patch(typing, does('doInsertTextImmediate', 'this.position'),
      does('insertTextWithMutationEffects', 'isNestedCell(this.position) ? this.position : inLetters(wasm, this.position)'))
  }
  // Backspace and Delete: the letter, by its place in letters; and what is chosen, with the objects among it.
  patch(typing, '      this.deletedText = doGetTextRange(wasm, this.position, this.count);\n    }\n', '      this.deletedText = doGetTextRange(wasm, at, this.count);\n    }\n')
  patch(typing, '    // 삭제 전 텍스트 보존\n    if (!this.deletedText) {', '    // 삭제 전 텍스트 보존\n    const at = isNestedCell(this.position) ? this.position : inLetters(wasm, this.position);\n    if (!this.deletedText) {')
  patch(typing, '      const start = this.position.charOffset;\n      const end = start + this.count;\n      const context',
    '      const start = lettersBefore(wasm, this.position);\n      const end = start + this.count;\n      const context')
  patch(typing, '        || touchesMemoAnchor(wasm.getMemoAnchors(), target, start, end)) {', '        || besideObject(wasm, this.position)\n        || touchesMemoAnchor(wasm.getMemoAnchors(), target, start, end)) {')
  patch(typing, 'deleteTextWithMutationEffects(wasm, this.position, this.count);', 'deleteTextWithMutationEffects(wasm, at, this.count);')
  patch(typing, '      doInsertTextImmediate(wasm, this.position, this.deletedText);\n',
    '      doInsertTextImmediate(wasm, isNestedCell(this.position) ? this.position : inLetters(wasm, this.position), this.deletedText);\n')
  patch(typing, `        wasm.deleteRangeInCellByPath(
          start.sectionIndex, start.parentParaIndex!, cellPathJson(start),
          cellParaIndexOf(start), start.charOffset, cellParaIndexOf(end), end.charOffset,
        );
`, '        deleteChosen(wasm, start, end);\n')
  patch(typing, `          wasm.deleteRange(
            start.sectionIndex, start.paragraphIndex, start.charOffset,
            end.paragraphIndex, end.charOffset,
          );
`, '          deleteChosen(wasm, start, end);\n')
  patch(typing, '          || start.charOffset > startLength || end.charOffset > endLength) {', '          || lettersBefore(wasm, start) > startLength || lettersBefore(wasm, end) > endLength) {')
  // A paragraph joined to the one before: where they met, for the caret and for undoing it.
  patch(typing, '    this.mergePointOffset = wasm.getParagraphLength(sec, para - 1);\n', '    this.mergePointOffset = wasm.getLogicalLength(sec, para - 1);\n')
  patch(typing, '    const result = JSON.parse(isNestedCell(pos)\n      ? wasm.mergeParagraphInCellByPath', '    const met = caretLength(wasm, cellParagraphPosition(pos, cpi - 1, 0));\n    const result = JSON.parse(isNestedCell(pos)\n      ? wasm.mergeParagraphInCellByPath')
  patch(typing, '    this.mergePointOffset = result.charOffset;\n', '    this.mergePointOffset = met;\n')
  // The looks of what is chosen, and those the toolbar tells of it.
  patch(typing, '      const from = p === first ? start.charOffset : 0;\n      let to = end.charOffset;\n', '      const from = p === first ? lettersBefore(wasm, start) : 0;\n      let to = lettersBefore(wasm, end);\n')
  const link = join(studio, 'src/engine/input-handler-hyperlink-delete.ts')
  patch(link, "import { showToast } from '@/ui/toast';\n", "import { showToast } from '@/ui/toast';\nimport { atLetters, letterAt } from './leafen-caret';\n")
  patch(link, "  const deleteOffset = pos.charOffset - (direction === 'backward' ? 1 : 0);\n",
    "  const deleteOffset = letterAt(self.wasm, { ...pos, charOffset: pos.charOffset - (direction === 'backward' ? 1 : 0) });\n")
  patch(link, '          return { ...pos, charOffset: link.start };\n', '          return atLetters(wasm, pos, link.start);\n')
  const written = join(studio, 'src/engine/input-handler-text.ts')
  const pressed = (before, does) => `${before}    if (charOffset > 0) {
      const deletePos = { ...pos, charOffset: charOffset - 1 };
      ${does}
`
  const backspace = "this.executeOperation({ kind: 'command', command: new DeleteTextCommand(deletePos, 1, 'backward') });"
  for (const before of ['  if (inCell) {\n', "    if (tryDeleteBodyFootnoteAtCursor.call(this, pos, 'backward')) return;\n"]) {
    patch(written, pressed(before, backspace), pressed(before, `const command = deletionAt(this.wasm, deletePos, 'backward');
      if (command && command !== 'left') this.executeOperation({ kind: 'command', command });`))
  }
  const ends = `    if (charOffset < paraLen) {
      this.executeOperation({ kind: 'command', command: new DeleteTextCommand(pos, 1, 'forward') });
    } else {
`
  for (const length of [`    const pathJson = useCellPath ? JSON.stringify(pos.cellPath) : '';
    const paraLen = useCellPath
      ? this.wasm.getCellParagraphLengthByPath(sec, ppi, pathJson)
      : this.wasm.getCellParagraphLength(sec, ppi, ci, cei, cpi);
`, "    if (tryDeleteBodyFootnoteAtCursor.call(this, pos, 'forward')) return;\n    const paraLen = this.wasm.getParagraphLength(sec, para);\n"]) {
    patch(written, `${length}${ends}`, `${length.replace(/    const paraLen[^;]*;\n/u, '')}    const command = deletionAt(this.wasm, pos, 'forward');
    if (command) {
      if (command !== 'left') this.executeOperation({ kind: 'command', command });
    } else {
`)
  }
  patch(written, "import type { NavigationKeyInput } from './navigation-keymap';\n",
    "import type { NavigationKeyInput } from './navigation-keymap';\nimport { deletionAt, inLetters } from './leafen-caret';\n")
  patch(written, '      const textAnchor = bodyLogical ? {\n        ...anchor,\n        charOffset: this.wasm.logicalToTextOffset(anchor.sectionIndex, anchor.paragraphIndex, anchor.charOffset),\n      } : anchor;\n',
    '      const textAnchor = inLetters(this.wasm, anchor);\n')
  // A letter put together after a picture at a paragraph's end laid the whole document out again at each of its steps.
  patch(written, `    try {
      this.wasm.runInBatch(() => {
        if (deleteCount > 0) this.wasm.deleteText(pos.sectionIndex, pos.paragraphIndex, scalar, deleteCount);
        if (text) this.wasm.insertTextLogical(pos.sectionIndex, pos.paragraphIndex, pos.charOffset, text);
      });
`, `    let effects: TextMutationEffects;
    try {
      effects = replaceTextWithMutationEffects(this.wasm, pos, deleteCount, text);
`)
  patch(written, '    return IMMEDIATE_TEXT_MUTATION_EFFECTS;\n  }\n  if (!this.cursor.isInHeaderFooter() && !this.cursor.isInFootnote()) {\n    return replaceText',
    '    return effects;\n  }\n  if (!this.cursor.isInHeaderFooter() && !this.cursor.isInFootnote()) {\n    return replaceText')
  // Typing over letters (the Insert key) reads those after the caret.
  patch(written, '      const read = this.getTextAt(pos, n);\n', '      const read = this.getTextAt(letters, n);\n')
  patch(written, '    const limit = graphemes(text).length;\n', '    const limit = graphemes(text).length;\n    const letters = inLetters(this.wasm, pos);\n')
  patch(written, '    let offset = pos.charOffset;\n    let logical = inBody ? logicalAt(offset) : 0;\n',
    '    let offset = letters.charOffset;\n    let logical = inBody ? pos.charOffset : 0;\n')
  patch(written, 'this.canDeleteTextInFormMode?.(pos, offset - pos.charOffset)', 'this.canDeleteTextInFormMode?.(letters, offset - letters.charOffset)')
  const handler = join(studio, 'src/engine/input-handler.ts')
  patch(handler, "import * as _text from './input-handler-text';\n", "import * as _text from './input-handler-text';\nimport { copiedObject, inLetters, lettersBefore } from './leafen-caret';\n")
  patch(handler, '      const from = p === first ? start.charOffset : 0;\n      const to = p === last\n        ? end.charOffset\n',
    '      const from = p === first ? lettersBefore(this.wasm, start) : 0;\n      const to = p === last\n        ? lettersBefore(this.wasm, end)\n')
  patch(handler, `    const textAnchor = this.compositionBodyLogical ? {
      ...anchor,
      charOffset: this.wasm.logicalToTextOffset(anchor.sectionIndex, anchor.paragraphIndex, anchor.charOffset),
    } : anchor;
`, '    const textAnchor = this.cursor.isInHeaderFooter() || this.cursor.isInFootnote() ? anchor : inLetters(this.wasm, anchor);\n')
  const pasting = join(studio, 'src/engine/input-handler-keyboard.ts')
  patch(pasting, "import { emitHeaderFooterModeChanged } from './header-footer-mode';\n",
    "import { emitHeaderFooterModeChanged } from './header-footer-mode';\nimport { copiedObject, copiedText, copyChosen, inLetters, pasteAtCaret, pasteCopied, pastesByCaret, pastObject } from './leafen-caret';\n")
  patch(pasting, '      if (isNestedCellPosition(p)) {\n        result = wasm.pasteInternalInCellByPath(',
    '      if (pastesByCaret(wasm, p)) {\n        result = pasteAtCaret(wasm, p);\n      } else if (isNestedCellPosition(p)) {\n        result = wasm.pasteInternalInCellByPath(')
  patch(pasting, '      if (isNestedCellPosition(p)) {\n        result = wasm.pasteHtmlInCellByPath(',
    '      if (p.parentParaIndex !== undefined && pastObject(wasm, p)) {\n        result = pasteAtCaret(wasm, p, htmlForCore);\n      } else if (isNestedCellPosition(p)) {\n        result = wasm.pasteHtmlInCellByPath(')
  // What was copied with a picture in it goes on in the line it is pasted in, and whole: the studio put its first paragraph in alone,
  // as a paragraph of its own.
  patch(pasting, '        const result = wasm.pasteControl(p.sectionIndex', '        const whole = pasteCopied(wasm, p);\n        if (whole) return whole;\n        const result = wasm.pasteControl(p.sectionIndex')
  const picked = '= this.wasm.copyControl(ref.sec, ref.ppi, ref.ci, cellPathJson);\n'
  patch(pasting, picked, `${picked}        copiedObject(this.wasm, ref);\n`)
  patch(pasting, "    if (JSON.parse(result).ok !== true) return false;\n\n    // 시스템", "    if (JSON.parse(result).ok !== true) return false;\n    copiedText(this.wasm, start, end);\n\n    // 시스템")
  patch(handler, picked, `${picked}          copiedObject(this.wasm, ref);\n`)
  const table = '            ref.sec, ref.ppi, target.controlIndex, target.ownerCellPathJson,\n          );\n          if (JSON.parse(result)'
  patch(handler, table, table.replace('          if', "          copiedObject(this.wasm, { ...ref, ci: target.controlIndex, type: 'table' });\n          if"))
  // Copy and Cut: what is chosen, by the caret's places; as HTML, which the engine tells in letters, by those.
  patch(pasting, '    let result: string;\n    if (isNestedCellPosition(start)) {\n      result = this.wasm.copySelectionInCellByPath(',
    '    let result: string;\n    const chosen = copyChosen(this.wasm, start, end);\n    if (chosen !== null) {\n      result = chosen;\n    } else if (isNestedCellPosition(start)) {\n      result = this.wasm.copySelectionInCellByPath(')
  patch(pasting, "      let html = '';\n      try {\n        if (isNestedCellPosition(start)) {\n          html = this.wasm.exportSelection",
    "      let html = '';\n      try {\n        const [from, to] = [inLetters(this.wasm, start), inLetters(this.wasm, end)];\n        if (isNestedCellPosition(start)) {\n          html = this.wasm.exportSelection")
  for (const [says, from, to] of [['exportSelectionInCellHtmlByPath', 'cellParaIndexOf(start)', 'cellParaIndexOf(end)'], ['exportSelectionInCellHtml', 'start.cellParaIndex!', 'end.cellParaIndex!'], ['exportSelectionHtml', 'start.paragraphIndex', 'end.paragraphIndex']]) {
    const before = {
      exportSelectionInCellHtmlByPath: '            start.sectionIndex, start.parentParaIndex!, JSON.stringify(start.cellPath),\n',
      exportSelectionInCellHtml: '            start.sectionIndex, start.parentParaIndex, start.controlIndex!, start.cellIndex!,\n',
      exportSelectionHtml: '            start.sectionIndex,\n',
    }[says]
    const at = (a, b) => `          html = this.wasm.${says}(\n${before}            ${from}, ${a}.charOffset,\n            ${to}, ${b}.charOffset,\n`
    patch(pasting, at('start', 'end'), at('from', 'to'))
  }
  // Find goes on from the caret, and shows what it found, whose places the engine tells in letters.
  const finding = join(studio, 'src/ui/find-dialog.ts')
  patch(finding, 'export function navigateToSearchHit(', "import { foundBetween, lettersBefore, replaceEverywhere, replaceFound } from '@/engine/leafen-caret';\n\nexport function navigateToSearchHit(")
  const shows = readFileSync(finding, 'utf8')
  const [spot, spotEnd] = ['  const startPos = cell\n', '  const endPos = { ...startPos, charOffset: hit.charOffset! + hit.length! };\n']
  if (shows.includes(spot) && shows.includes(spotEnd)) {
    patch(finding, shows.slice(shows.indexOf(spot), shows.indexOf(spotEnd) + spotEnd.length), '  const [startPos, endPos] = foundBetween((ih as any).wasm, hit, hit.length!);\n')
  } else if (!shows.includes('foundBetween((ih as any).wasm')) throw new Error(`${finding} no longer finds as it did: carry Leafen's change over by hand`)
  patch(finding, '    let fromChar = pos.charOffset;\n', '    let fromChar = lettersBefore(this.services.wasm, pos);\n')
  patch(finding, '    const applyReplace = (wasm: typeof this.services.wasm): ReplaceResult => {\n',
    '    const applyReplace = (wasm: typeof this.services.wasm): ReplaceResult => {\n      if (replaceFound(wasm, hit, hit.length!, newText)) return { ok: true };\n')
  patch(finding, '        result = wasm.replaceAll(query, newText, this.caseSensitiveCheck.checked);\n',
    '        result = replaceEverywhere(wasm, query, newText, this.caseSensitiveCheck.checked);\n')
  // The caret's own ways: to a paragraph's end, by words, and the block that grows (F3, Select all).
  const moving = join(studio, 'src/engine/cursor.ts')
  patch(moving, "import { cellAxisPath, cellPathForEdit, type FocusedCellCursorGeometry } from './command';\n",
    "import { cellAxisPath, cellPathForEdit, type FocusedCellCursorGeometry } from './command';\nimport { atLetters, caretLength, lettersBefore } from './leafen-caret';\n")
  patch(moving, `    const getParaLen = (paraIdx: number): number => {
      if (useCellPath) {
        const path = cellPath!;
        const p = path.map((e, i) => i < path.length - 1 ? e : { ...e, cellParaIndex: paraIdx });
        return this.wasm.getCellParagraphLengthByPath(sec, ppi!, JSON.stringify(p));
      }
      return this.wasm.getCellParagraphLength(sec, ppi!, ci!, cei!, paraIdx);
    };
`, '    const getParaLen = (paraIdx: number): number => caretLength(this.wasm, updateCellParaInPath(paraIdx));\n')
  patch(moving, '      const paraLen = this.wasm.getParagraphLength(sec, para);\n\n      if (direction === 1) {\n        if (pos.charOffset >= paraLen) {',
    '      const paraLen = this.wasm.getParagraphLength(sec, para);\n      const letters = lettersBefore(this.wasm, pos);\n\n      if (direction === 1) {\n        if (letters >= paraLen) {')
  patch(moving, '        const remaining = paraLen - pos.charOffset;\n        const text = this.wasm.getTextRange(sec, para, pos.charOffset, Math.min(remaining, 50));\n        const offset = findWordBoundaryForward(text);\n        this.position = { ...pos, charOffset: pos.charOffset + offset };',
    '        const remaining = paraLen - letters;\n        const text = this.wasm.getTextRange(sec, para, letters, Math.min(remaining, 50));\n        const offset = findWordBoundaryForward(text);\n        this.position = atLetters(this.wasm, pos, letters + offset);')
  patch(moving, '        const start = Math.max(0, pos.charOffset - 50);\n        const count = pos.charOffset - start;\n        const text = this.wasm.getTextRange(sec, para, start, count);\n        const offset = findWordBoundaryBackward(text);\n        this.position = { ...pos, charOffset: start + offset };',
    '        const start = Math.max(0, letters - 50);\n        const count = letters - start;\n        const text = this.wasm.getTextRange(sec, para, start, count);\n        const offset = findWordBoundaryBackward(text);\n        this.position = atLetters(this.wasm, pos, start + offset);')
  for (const of of ['Word', 'Sentence']) {
    const chosen = (at, start, end) => `At(text, ${at});\n        this.anchor = ${start};\n        this.position = ${end};\n`
    patch(moving, `        const { start, end } = find${of}${chosen('pos.charOffset', '{ ...pos, charOffset: start }', '{ ...pos, charOffset: end }')}`,
      `        const { start, end } = find${of}${chosen('lettersBefore(this.wasm, pos)', 'atLetters(this.wasm, pos, start)', 'atLetters(this.wasm, pos, end)')}`)
  }
  for (const [name, section, para] of [['paraLen', 'lastSec', 'lastPara'], ['paraLen', 'sec', 'lastPara'], ['lastParaLen', 'sec', 'paraCount - 1'], ['lastParaLen', 'lastSec', 'lastParaCount - 1'], ['prevLen', 'sec', 'ppi - 1'], ['len', 'pos.sectionIndex', 'pos.paragraphIndex']]) {
    const line = (door) => `const ${name} = this.wasm.${door}(${section}, ${para});\n`
    patchAll(moving, line('getParagraphLength'), line('getLogicalLength'))
  }
  patch(moving, '        // 문단 전체 선택\n        const paraLen = this.wasm.getParagraphLength(sec, para);\n', '        // 문단 전체 선택\n        const paraLen = this.wasm.getLogicalLength(sec, para);\n')
  const inserting = join(studio, 'src/command/commands/insert.ts')
  patch(inserting, "import { getObjectProps, setObjectProps, type ObjectPropsRef } from '@/engine/object-props';\n",
    "import { getObjectProps, setObjectProps, type ObjectPropsRef } from '@/engine/object-props';\nimport { insertEquationAt } from '@/engine/leafen-caret';\n")
  patch(inserting, `          result = wasm.insertEquation(
            pos.sectionIndex, pos.paragraphIndex, pos.charOffset,
            '', defaultFontSize, defaultColor,
          );
          if (!result.ok) throw new Error('[insert:equation] 삽입 실패');
          return pos;
`, `          const { made, after } = insertEquationAt(wasm, pos, (at) => wasm.insertEquation(
            pos.sectionIndex, pos.paragraphIndex, at,
            '', defaultFontSize, defaultColor,
          ));
          result = made;
          if (!result.ok) throw new Error('[insert:equation] 삽입 실패');
          return after;
`)
}
