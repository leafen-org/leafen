// Leafen: which letter the caret stands by. The build puts this file among
// the studio's (src/engine/leafen-caret.ts), and what puts in the text what
// is typed or pasted, or takes out of it what the caret is by or what is
// chosen, asks it (build-rhwp-caret.mjs's changes).
//
// The studio's caret counts what stands in the text as a letter does — a
// picture, an equation, a note's mark — as one place. The engine's ways in
// that are quick (they lay out the page typed on, and the others once the
// typing rests) count the letters alone. Given the caret's own place, they
// put a letter typed after a picture one letter too far on, took out the
// letter after the one Backspace was pressed for, and put one typed at the
// end of a paragraph with a picture in it past its last letter, which showed
// there and took the picture to the paragraph's end in the saved file.
import { normalizeTextNewlines } from '@/core/text-newlines';
import type { ControlPlace, DocumentPosition, SearchResult } from '@/core/types';
import type { WasmBridge } from '@/core/wasm-bridge';
import { cellParaIndexOf, cellPathForEdit, DeleteTextCommand, FragmentDeleteCommand, type EditCommand } from './command';
import { controlPlaceOf } from './control-place';
import { getObjectProps, type ObjectPropsRef } from './object-props';

/** What of the engine the studio has no way of its own to. */
interface Engine {
  pasteHtmlTextLogical(section: number, para: number, caret: number, html: string): string;
  pasteHtmlInCellByPathLogical(section: number, parent: number, path: string, caret: number, html: string): string;
  pasteInternalLogical(section: number, para: number, caret: number): string;
  pasteInternalInCellByPathLogical(section: number, parent: number, path: string, caret: number): string;
  deleteRangeLogical(section: number, para: number, caret: number, endPara: number, endCaret: number): string;
  copySelectionLogical(section: number, para: number, caret: number, endPara: number, endCaret: number): string;
  copySelectionInCellByPathLogical(section: number, parent: number, path: string, para: number, caret: number, endPara: number, endCaret: number): string;
}

const engine = (wasm: WasmBridge): Engine => (wasm as unknown as { doc: Engine }).doc;
const pathOf = (pos: DocumentPosition): string => JSON.stringify(cellPathForEdit(pos));
const count = (text: string): number => [...text].length;
const inCell = (pos: DocumentPosition): boolean => pos.parentParaIndex !== undefined;
const by = (pos: DocumentPosition, places: number): DocumentPosition => ({ ...pos, charOffset: pos.charOffset + places });

/** How many letters of its paragraph stand before the caret. */
export function lettersBefore(wasm: WasmBridge, pos: DocumentPosition): number {
  if (!pos.charOffset) return 0;
  if (pos.parentParaIndex === undefined) return wasm.logicalToTextOffset(pos.sectionIndex, pos.paragraphIndex, pos.charOffset);
  return count(wasm.getTextInCellByPath(pos.sectionIndex, pos.parentParaIndex, pathOf(pos), 0, pos.charOffset, true));
}

/** The same place, counted in letters. */
export const inLetters = (wasm: WasmBridge, pos: DocumentPosition): DocumentPosition => ({ ...pos, charOffset: lettersBefore(wasm, pos) });

/** Whether anything but letters stands before the caret in its paragraph. */
export const pastObject = (wasm: WasmBridge, pos: DocumentPosition): boolean => lettersBefore(wasm, pos) < pos.charOffset;

/** The caret's place after that many letters of its paragraph, before what else stands in the text there. */
export function atLetters(wasm: WasmBridge, pos: DocumentPosition, letters: number): DocumentPosition {
  let at = { ...pos, charOffset: letters };
  // Each step goes on by the letters still missing: an object passed is one missing the more. The bound is for a place past the last.
  for (let steps = 0, missing = letters; missing > 0 && steps < 10_000; steps += 1) {
    missing = letters - lettersBefore(wasm, at);
    at = { ...at, charOffset: at.charOffset + missing };
  }
  return at;
}

/** The number in letters of the letter right after a place of the caret's; -1 where none stands there. */
export function letterAt(wasm: WasmBridge, pos: DocumentPosition): number {
  if (pos.charOffset < 0) return -1;
  const letters = lettersBefore(wasm, pos);
  return lettersBefore(wasm, by(pos, 1)) > letters ? letters : -1;
}

/** Whether what stands right before the caret is no letter: a place in letters there says only one side of it. */
export const besideObject = (wasm: WasmBridge, pos: DocumentPosition): boolean =>
  pos.charOffset > 0 && lettersBefore(wasm, by(pos, -1)) === lettersBefore(wasm, pos);

/**
 * Whether the paragraph is one of the body's with a picture in its text. The engine keeps how it laid such a one out till it lays the
 * document out again, and draws it by that: a letter put in the quick way pushed the last one out of sight, and one taken out so
 * stopped the engine for good. Its letters go in and out as Enter does, the document laid out at once.
 */
export function holdsPicture(wasm: WasmBridge, pos: DocumentPosition): boolean {
  const { sectionIndex: section, paragraphIndex: para } = pos;
  if (inCell(pos) || wasm.getLogicalLength(section, para) === wasm.getParagraphLength(section, para)) return false;
  return wasm.getControlTextPositions(section, para).some((_, control) => {
    try { return Boolean(wasm.getPictureProperties(section, para, control)); } catch { return false; }
  });
}

/**
 * Puts text in right after an object. The engine's way in at a caret puts it past all that stand together there, so between two
 * the engine's paste, which alone tells them apart, puts a letter in first: the text goes in behind it, looking as it does, and
 * the letter is taken out.
 */
export function insertBesideObject(wasm: WasmBridge, pos: DocumentPosition, text: string): void {
  const { sectionIndex: section, paragraphIndex: para, parentParaIndex: parent, charOffset: caret } = pos;
  const path = parent === undefined ? '' : pathOf(pos);
  const put = (at: number): unknown => (parent === undefined ? wasm.insertTextLogical(section, para, at, text)
    : wasm.insertTextInCellByPath(section, parent, path, at, text, true));
  const next = by(pos, 1);
  const letters = lettersBefore(wasm, pos);
  if (lettersBefore(wasm, next) > letters || (parent === undefined && caret >= wasm.getLogicalLength(section, para))) {
    put(caret);
    return;
  }
  wasm.runInBatch(() => {
    if (parent === undefined) engine(wasm).pasteHtmlTextLogical(section, para, caret, '<p>x</p>');
    else engine(wasm).pasteHtmlInCellByPathLogical(section, parent, path, caret, '<p>x</p>');
    put(caret + 1);
    if (parent === undefined) wasm.deleteText(section, para, letters, 1);
    else wasm.deleteTextInCellByPath(section, parent, path, caret, 1, true);
  });
}

/** Pastes what the studio copied, or HTML in a cell, at the caret; answers as the engine does, with the caret's place after it. */
export function pasteAtCaret(wasm: WasmBridge, pos: DocumentPosition, html?: string): string {
  const { sectionIndex: section, paragraphIndex: para, parentParaIndex: parent, charOffset: caret } = pos;
  // What stands after the caret stands after what is pasted: an object pasted last, which the engine's answer, in letters, doesn't tell of, is behind the caret.
  const after = caretLength(wasm, pos) - caret;
  const pasted = JSON.parse(!inCell(pos) ? engine(wasm).pasteInternalLogical(section, para, caret)
    : html === undefined ? engine(wasm).pasteInternalInCellByPathLogical(section, parent!, pathOf(pos), caret)
      : engine(wasm).pasteHtmlInCellByPathLogical(section, parent!, pathOf(pos), caret, html));
  if (!pasted.ok || typeof pasted.charOffset !== 'number') return JSON.stringify(pasted);
  const path = inCell(pos) ? cellPathForEdit(pos) : [];
  const last = { ...path[path.length - 1], cellParaIndex: pasted.cellParaIdx };
  const ends = inCell(pos) ? { ...pos, ...(pasted.cellParaIdx !== undefined && { cellPath: [...path.slice(0, -1), last] }) }
    : { ...pos, paragraphIndex: pasted.paraIdx ?? para };
  return JSON.stringify({ ...pasted, charOffset: caretLength(wasm, ends) - after });
}

/**
 * What was copied last: whether the objects of its first paragraph stand in the text, whether it has more paragraphs, and whether an
 * object is among what is copied of its last.
 */
type Copied = { inText: boolean; several: boolean; object: boolean };
const copied = new WeakMap<WasmBridge, Copied>();

/** Whether what is pasted at the caret, or what stands before it, says that a place in letters isn't the caret's. */
export const pastesByCaret = (wasm: WasmBridge, pos: DocumentPosition): boolean => pastObject(wasm, pos) || copied.get(wasm)?.object === true;

/** Notes what is copied of the text, from a place of the caret's to another. */
export function copiedText(wasm: WasmBridge, start: DocumentPosition, end: DocumentPosition): void {
  const several = start.paragraphIndex !== end.paragraphIndex || (inCell(start) && cellParaIndexOf(start) !== cellParaIndexOf(end));
  const [from, to] = [lettersBefore(wasm, start), several ? Infinity : lettersBefore(wasm, end)];
  const place = controlPlaceOf(start);
  let inText = true;
  // The paragraph's objects, from its last: the engine finds the nearest before a place in letters, then the one before it.
  for (let before = -1; inText;) {
    const { type, ci, charPos = 0, place: own } = wasm.findNearestControlAt(place, 0x7fff_ffff, before, false);
    if (type === 'none' || !samePlace(own, place)) break;
    inText = charPos < from || charPos > to || asLetter(wasm, start, type, ci);
    before = ci;
  }
  const [first, last] = several ? [0, lettersBefore(wasm, end)] : [start.charOffset, to - from];
  copied.set(wasm, { inText, several, object: last < end.charOffset - first });
}

/** Notes that an object chosen by itself is copied. */
export function copiedObject(wasm: WasmBridge, ref: ObjectPropsRef): void {
  let inText = false;
  try { inText = getObjectProps(wasm, ref).treatAsChar === true; } catch { /* a table, or one in a table's cell: over the page, as far as is told */ }
  copied.set(wasm, { inText, several: false, object: true });
}

/**
 * Pastes in the body what was copied with an object in its first paragraph; null for the studio's own way, which puts that one
 * paragraph in as one of its own: right for a table, or an object over the page, and for nothing else. What stands in the text goes
 * on in the line, as it was chosen; several paragraphs that begin with a table go in whole, from a line of their own.
 */
export function pasteCopied(wasm: WasmBridge, pos: DocumentPosition): DocumentPosition | null {
  const what = copied.get(wasm);
  if (!what?.inText && !what?.several) return null;
  let at = pos;
  if (!what.inText && pos.charOffset > 0) {
    wasm.splitParagraph(pos.sectionIndex, pos.paragraphIndex, pos.charOffset);
    at = { ...pos, paragraphIndex: pos.paragraphIndex + 1, charOffset: 0 };
  }
  const { ok, paraIdx, charOffset } = JSON.parse(pasteAtCaret(wasm, at));
  return ok ? { ...at, paragraphIndex: paraIdx, charOffset } : at;
}

/**
 * Puts an equation in at the caret in the body, and answers the caret's place after it: what is typed next goes on behind it. (The
 * engine's way in for objects counts letters too, and puts one past those that stand there already.)
 */
export function insertEquationAt<Made extends { ok: boolean }>(
  wasm: WasmBridge, pos: DocumentPosition, insert: (letters: number) => Made,
): { made: Made; after: DocumentPosition } {
  if (pos.parentParaIndex !== undefined) return { made: insert(pos.charOffset), after: pos };
  const { sectionIndex: section, paragraphIndex: para } = pos;
  const letters = lettersBefore(wasm, pos);
  const made = insert(letters);
  const after = letters < wasm.getParagraphLength(section, para) ? atLetters(wasm, pos, letters + 1).charOffset - 1 : wasm.getLogicalLength(section, para);
  return { made, after: { ...pos, charOffset: after } };
}

/** What takes a place of the caret's: a letter, or an object by its kind and its number in the paragraph. */
type Standing = { type: string; control?: number };

/** Whether two names of a paragraph are the same one's: the engine goes on to the paragraph before where the one asked of has no more. */
const samePlace = (one: ControlPlace | undefined, other: ControlPlace): boolean =>
  one?.section === other.section && one.para === other.para && JSON.stringify(one.cellPath) === JSON.stringify(other.cellPath);

/** What stands right after the caret; null at the paragraph's end. */
function standingAt(wasm: WasmBridge, pos: DocumentPosition): Standing | null {
  const letters = lettersBefore(wasm, pos);
  if (lettersBefore(wasm, by(pos, 1)) > letters) return { type: 'letter' };
  if (!inCell(pos) && pos.charOffset >= wasm.getLogicalLength(pos.sectionIndex, pos.paragraphIndex)) return null;
  // The objects that stand together there, from the last: the engine finds the nearest before a place in letters, then the one before it.
  const place = controlPlaceOf(pos);
  const together: Standing[] = [];
  for (let from = -1; ;) {
    const { type, ci, charPos, place: own } = wasm.findNearestControlAt(place, letters + 1, from, false);
    if (type === 'none' || charPos !== letters || !samePlace(own, place)) break;
    if (inText(wasm, pos, type, ci)) together.unshift({ type, control: ci });
    from = ci;
  }
  const nth = pos.charOffset - atLetters(wasm, pos, letters).charOffset;
  const { sectionIndex: section, paragraphIndex: para, parentParaIndex: parent } = pos;
  // A note's mark, say, isn't among those it finds: which is which isn't told then.
  if (parent !== undefined) return together[nth] ?? (letters < wasm.getCellParagraphLengthByPath(section, parent, pathOf(pos)) ? { type: 'other' } : null);
  const end = letters < wasm.getParagraphLength(section, para) ? atLetters(wasm, pos, letters + 1).charOffset - 1 : wasm.getLogicalLength(section, para);
  return end - atLetters(wasm, pos, letters).charOffset === together.length ? together[nth] : { type: 'other' };
}

/** Whether an object found at a place is set as a letter of the text: a table too, which mostly isn't. */
function asLetter(wasm: WasmBridge, pos: DocumentPosition, type: string, ci: number): boolean {
  if (type === 'picture' || type === 'shape') return inText(wasm, pos, type, ci);
  if (type !== 'table') return true;
  try {
    return !inCell(pos) && wasm.getTableProperties(pos.sectionIndex, pos.paragraphIndex, ci).treatAsChar === true;
  } catch {
    return false;
  }
}

/** Whether an object found at a place stands in the text there, not over the page. */
function inText(wasm: WasmBridge, pos: DocumentPosition, type: string, ci: number): boolean {
  if (type !== 'picture' && type !== 'shape') return type === 'equation' || type === 'table';
  const cellPath = inCell(pos) ? cellPathForEdit(pos) : undefined;
  try {
    return getObjectProps(wasm, { sec: pos.sectionIndex, ppi: pos.parentParaIndex ?? pos.paragraphIndex, ci, type, cellPath }).treatAsChar === true;
  } catch {
    return false;
  }
}

/** Takes out the one object right after the caret. */
function takeOut(wasm: WasmBridge, pos: DocumentPosition, { type, control }: Standing): void {
  const { sectionIndex: section, paragraphIndex: para, parentParaIndex: parent, charOffset: caret } = pos;
  if (parent === undefined) {
    if (type === 'picture') wasm.deletePictureControl(section, para, control!);
    else if (type === 'equation') wasm.deleteEquationControl(section, para, control!);
    else engine(wasm).deleteRangeLogical(section, para, caret, para, caret + 1);
    return;
  }
  const path = cellPathForEdit(pos);
  if (type === 'picture') {
    wasm.deleteCellPictureControlByPath(section, parent, path, control!);
    return;
  }
  // The engine takes no other object out of a cell but with its whole paragraph: it is put in one of its own, and that goes.
  const own = path[path.length - 1];
  const next = [...path.slice(0, -1), { ...own, cellParaIndex: own.cellParaIndex + 1 }];
  wasm.splitParagraphInCellByPath(section, parent, JSON.stringify(path), caret);
  wasm.splitParagraphInCellByPath(section, parent, JSON.stringify(next), 1);
  join(wasm, pos, own.cellParaIndex + 2);
}

/**
 * Joins a later paragraph to the one the caret is at the end of, and those between them go. A range that starts after a paragraph's
 * last letter takes the pictures at its end along: a letter stands behind them meanwhile.
 */
function join(wasm: WasmBridge, end: DocumentPosition, last: number): void {
  const { sectionIndex: section, paragraphIndex: para, parentParaIndex: parent, charOffset: caret } = end;
  const letters = lettersBefore(wasm, end);
  if (parent === undefined) {
    wasm.insertTextLogical(section, para, caret, 'x');
    wasm.deleteRange(section, para, letters + 1, last, 0);
    wasm.deleteText(section, para, letters, 1);
  } else {
    wasm.insertTextInCellByPath(section, parent, pathOf(end), caret, 'x', true);
    wasm.deleteRangeInCellByPath(section, parent, pathOf(end), cellParaIndexOf(end), letters + 1, last, 0);
    wasm.deleteTextInCellByPath(section, parent, pathOf(end), caret, 1, true);
  }
}

/**
 * What Backspace or Delete does of what stands right after a place: takes out the letter, or the picture or equation; a table, a text
 * box or a note is left for the person to choose. Null where nothing stands there.
 */
export function deletionAt(wasm: WasmBridge, pos: DocumentPosition, direction: 'forward' | 'backward'): EditCommand | 'left' | null {
  const here = standingAt(wasm, pos);
  if (!here) return null;
  if (here.type === 'letter') return new DeleteTextCommand(pos, 1, direction);
  if (here.type !== 'picture' && here.type !== 'equation') return 'left';
  const before = direction === 'backward' ? by(pos, 1) : pos;
  const outer = pos.parentParaIndex ?? pos.paragraphIndex;
  const taking = new FragmentDeleteCommand(before, pos, { start: before, end: before, blockPhase: null }, pos.sectionIndex, outer, outer, (on) => {
    takeOut(on, pos, here);
    return { ...pos };
  });
  // Nothing was chosen before it, to be chosen again as it is undone.
  return Object.assign(taking, { selectionBefore: () => null }) as unknown as EditCommand;
}

/** The caret's last place in a paragraph: after its letters, and what else stands in its text. */
export function caretLength(wasm: WasmBridge, pos: DocumentPosition): number {
  if (!inCell(pos)) return wasm.getLogicalLength(pos.sectionIndex, pos.paragraphIndex);
  let past = atLetters(wasm, pos, wasm.getCellParagraphLengthByPath(pos.sectionIndex, pos.parentParaIndex!, pathOf(pos)));
  while (standingAt(wasm, past)) past = by(past, 1);
  return past.charOffset;
}

/** Copies what is chosen, with the objects among it; null where none stand before its ends, for the studio's own way. */
export function copyChosen(wasm: WasmBridge, start: DocumentPosition, end: DocumentPosition): string | null {
  if (!pastObject(wasm, start) && !pastObject(wasm, end)) return null;
  if (!inCell(start)) return engine(wasm).copySelectionLogical(start.sectionIndex, start.paragraphIndex, start.charOffset, end.paragraphIndex, end.charOffset);
  return engine(wasm).copySelectionInCellByPathLogical(start.sectionIndex, start.parentParaIndex!, pathOf(start),
    cellParaIndexOf(start), start.charOffset, cellParaIndexOf(end), end.charOffset);
}

/** Takes out what stands between two places of the caret's in one paragraph, from its end. */
function clear(wasm: WasmBridge, pos: DocumentPosition, places: number): void {
  if (places <= 0) return;
  const letters = lettersBefore(wasm, pos);
  const among = lettersBefore(wasm, by(pos, places)) - letters;
  if (among === places) {
    if (!inCell(pos)) wasm.deleteText(pos.sectionIndex, pos.paragraphIndex, letters, places);
    else wasm.deleteTextInCellByPath(pos.sectionIndex, pos.parentParaIndex!, pathOf(pos), pos.charOffset, places, true);
  } else if (places === 1) {
    const here = standingAt(wasm, pos);
    if (here) takeOut(wasm, pos, here);
  } else {
    const half = Math.floor(places / 2);
    clear(wasm, by(pos, half), places - half);
    clear(wasm, pos, half);
  }
}

/** Takes out what is chosen, from a place of the caret's to another of the body or of the same cell: the letters, and what stands among them. */
export function deleteChosen(wasm: WasmBridge, start: DocumentPosition, end: DocumentPosition): void {
  const cell = inCell(start);
  const [first, last] = cell ? [cellParaIndexOf(start), cellParaIndexOf(end)] : [start.paragraphIndex, end.paragraphIndex];
  const holds = (pos: DocumentPosition): boolean => {
    const place = controlPlaceOf(pos);
    const { type, place: own } = wasm.findNearestControlAt(place, 0x7fff_ffff, -1, false);
    return type !== 'none' && samePlace(own, place);
  };
  if (!holds(start) && !holds(end) && !pastObject(wasm, start) && !pastObject(wasm, end)) {
    if (cell) wasm.deleteRangeInCellByPath(start.sectionIndex, start.parentParaIndex!, pathOf(start), first, start.charOffset, last, end.charOffset);
    else wasm.deleteRange(start.sectionIndex, first, start.charOffset, last, end.charOffset);
    return;
  }
  wasm.runInBatch(() => {
    if (first === last) {
      clear(wasm, start, end.charOffset - start.charOffset);
      return;
    }
    clear(wasm, { ...end, charOffset: 0 }, end.charOffset);
    clear(wasm, start, caretLength(wasm, start) - start.charOffset);
    join(wasm, start, last);
  });
}

/** Where Find found words: a place in letters, as the engine tells it. */
function foundAt({ sec, para, charOffset, cellContext: cell, cellPath }: Found): DocumentPosition {
  if (!cell) return { sectionIndex: sec!, paragraphIndex: para!, charOffset: charOffset! };
  const own = { controlIndex: cell.ctrlIdx, cellIndex: cell.cellIdx, cellParaIndex: cell.cellPara };
  return { sectionIndex: sec!, paragraphIndex: cell.parentPara, charOffset: charOffset!, parentParaIndex: cell.parentPara, ...own, ...((cellPath?.length ?? 0) > 1 && { cellPath }) };
}
type Found = Pick<SearchResult, 'sec' | 'para' | 'charOffset' | 'cellContext' | 'cellPath'>;

/** The caret's place right before the letter of that number: after what else stands there. */
const beforeLetter = (wasm: WasmBridge, pos: DocumentPosition): DocumentPosition => by(atLetters(wasm, pos, pos.charOffset + 1), -1);

/** The first and the last place of the caret's at the words found. */
export function foundBetween(wasm: WasmBridge, found: Found, length: number): [DocumentPosition, DocumentPosition] {
  const pos = foundAt(found);
  return [beforeLetter(wasm, pos), atLetters(wasm, pos, pos.charOffset + length)];
}

/**
 * Puts words in the place of those found right after an object, which stays before them; false elsewhere, for the studio's own way
 * (which takes the found words out first, and puts the new ones before the object).
 */
export function replaceFound(wasm: WasmBridge, found: Found, length: number, text: string): boolean {
  const pos = foundAt(found);
  if (!length || !besideObject(wasm, beforeLetter(wasm, pos))) return false;
  const { sectionIndex: section, paragraphIndex: para, parentParaIndex: parent, charOffset: letters } = pos;
  const words = normalizeTextNewlines(text);
  wasm.runInBatch(() => {
    if (parent === undefined) {
      if (words) wasm.insertText(section, para, letters + length, words);
      wasm.deleteText(section, para, letters, length);
    } else {
      if (words) wasm.insertTextInCellByPath(section, parent, pathOf(pos), letters + length, words);
      wasm.deleteTextInCellByPath(section, parent, pathOf(pos), letters, length);
    }
  });
  return true;
}

/**
 * Replaces everywhere, by the engine's own way. That way puts the new words before an object the found ones stand right after, so a
 * letter no document has stands between the two meanwhile, and goes once it is done.
 */
export function replaceEverywhere(wasm: WasmBridge, query: string, text: string, caseSensitive: boolean): ReturnType<WasmBridge['replaceAll']> {
  const between = '\u{10FFFD}';
  const beside = wasm.searchAllText(query, caseSensitive, true).filter((hit) => hit.equationControl === undefined)
    .map((hit) => beforeLetter(wasm, foundAt(hit))).filter((pos) => besideObject(wasm, pos));
  if (!beside.length || wasm.searchAllText(between, true, true).length) return wasm.replaceAll(query, text, caseSensitive);
  for (const pos of beside.reverse()) insertBesideObject(wasm, pos, between);
  const done = wasm.replaceAll(query, text, caseSensitive);
  wasm.runInBatch(() => {
    for (const hit of wasm.searchAllText(between, true, true).reverse()) {
      const pos = foundAt(hit);
      if (!inCell(pos)) wasm.deleteText(pos.sectionIndex, pos.paragraphIndex, pos.charOffset, 1);
      else wasm.deleteTextInCellByPath(pos.sectionIndex, pos.parentParaIndex!, pathOf(pos), pos.charOffset, 1);
    }
  });
  return done;
}
