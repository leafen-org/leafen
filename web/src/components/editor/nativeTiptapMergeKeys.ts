import { Extension, extensions, type Editor } from "@tiptap/core";
import { Fragment, type Node as ProseMirrorNode } from "@tiptap/pm/model";
import { Plugin, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { projectedBlocks } from "./nativeTiptapBinding";
import { blockSpec, isBlockType } from "@/lib/blockSemantics";
import { inlineDatabaseTitleJoin, pageTitleJoin } from "@/lib/inlineDatabaseRequests";
import { detectKeyboardShortcutPlatform } from "@/lib/keyboardShortcuts";
import { quietTableCaret } from "./simpleTableQuietCaret";
import { takeDomSelection } from "@/lib/tiptapDomSelection";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import {
  COLUMNS, endsColumns, heldBy, hidden, holdsItsHolder, joinTarget, mergeOptions, PASSED_OVER, STRUCTURE, takeOut, within, wordJoins,
  type MergeOptions, type Spot,
} from "./nativeTiptapJoinTargets";
import type { NativeProjectedBlock } from "./nativeTiptapBinding";
import { joinCaption, joinLineToTitle } from "./nativeTiptapTitleJoins";

// A line's start and end join it with the text before and after it:
// Backspace at a
// line's start puts the line at the end of the last text that shows before
// it, and Delete at its end pulls the next text that shows into it (an empty
// line just goes); the other keys that do so on a Mac are in macKeys. Delete
// at a code block's end pulls it into the code the same way (a line, a
// heading, a line past a divider, another code block;
// an empty line just goes, a joined line's own lines take its place), and
// so does ⌃D on a Mac; ⌃K and the others keep still there.
// Pictures, files, media, dividers, page links, bookmarks and embeds are
// passed over, Backspace stopping at the caption of one that has it; a closed toggle's title, a synced block's or column's first
// line take part, Backspace after a table its last cell, and an inline
// database its title (inlineDatabaseTitleJoin); Delete before a table, or
// anything else, stops it.
// The lines under a joined line take its place.
// Tiptap's own joins (2026-10-29 migration) put the next block inside this
// one, and a closed toggle's hidden line took what was typed.

/** Joins `later`'s text — or `words`, its caption's — onto the end of `earlier`, `later` going. */
function join(editor: Editor, earlier: NativeProjectedBlock | Spot, later: NativeProjectedBlock, words: ProseMirrorNode = later.node) {
  const { state, view } = editor;
  const tr = state.tr;
  const at = earlier.contentFrom + earlier.node.content.size;
  const text = earlier.node.type.name === "nativeCode"
    ? Fragment.from(words.textContent ? state.schema.text(words.textContent) : [])
    : words.type.name === "nativeCode" && words.textContent ? Fragment.from(state.schema.text(words.textContent)) : words.content;
  // The last line of a synced block leaves it empty with its hint; of a column,
  // the column goes, and the last column's blocks take the columns' place: the
  // graph's rule. The caret stays where the
  // texts met, but goes to the joined line's start when the join ends two
  // columns (two columns of one line each, ⌦ at the first's end and ⌫ at
  // the second's start); with three, one going, where the texts met.
  const options = mergeOptions(editor);
  if (options && holdsItsHolder(state.doc, later)) {
    const caret = endsColumns(state.doc, earlier, later) ? earlier.contentFrom : at;
    options.removeWith(later.nativeId, () => {
      tr.insert(at, text);
      view.dispatch(tr.setSelection(TextSelection.create(tr.doc, caret)).scrollIntoView());
    });
    return true;
  }
  takeOut(tr, later);
  tr.insert(at, text);
  // The caret where the texts meet (⌫ at a line's start, then a letter goes
  // in between the joined words).
  tr.setSelection(TextSelection.create(tr.doc, at));
  view.dispatch(tr.scrollIntoView());
  // Joined into a table's cell, the cell isn't outlined until the caret moves.
  if (earlier.node.type.name === "nativeTableCell") quietTableCaret();
  return true;
}


/** The line the caret is in; a code block's only with `code`, its other keys staying the engine's. */
function current(editor: Editor, code = false) {
  const { state, view } = editor;
  if (!editor.isEditable || imeComposing(view) || !(state.selection instanceof TextSelection) || !state.selection.empty) return null;
  const blocks = projectedBlocks(state.doc), { $from } = state.selection;
  const block = blocks.find((candidate) => (candidate.node.type.name === "nativeText" || code && candidate.node.type.name === "nativeCode")
    && candidate.contentFrom <= $from.pos && $from.pos <= candidate.contentFrom + candidate.node.content.size);
  return block ? { blocks, block, offset: $from.pos - block.contentFrom } : null;
}

/**
 * Backspace at a line's start; the structure keys first take a list item to
 * text or a nested line out. `byWord` is ⌃⌥⌫'s join (wordJoins).
 */
export function joinBackward(editor: Editor, byWord = false) {
  const caption = joinCaption(editor, byWord);
  if (caption !== null) return caption;
  const here = current(editor);
  if (!here || here.offset !== 0) return false;
  const target = joinTarget(here.blocks, here.block, -1);
  if (byWord && target && !wordJoins(target)) return true;
  const options = mergeOptions(editor);
  // The page's first line joins its title, as does
  // the first column's first line of columns that open the page, the column
  // going when it held only that line (a letter typed next goes in where the
  // texts met);
  // nothing else to join with stops the key, rather than Tiptap's putting the
  // line inside a block.
  if (!target) {
    const before = here.blocks.slice(0, here.blocks.indexOf(here.block)), byId = new Map(here.blocks.map((block) => [block.id, block]));
    const first = before.length === 1 && heldBy(before[0], here.block)
      || before.every((block) => COLUMNS.has(String(block.container.attrs.kind)) && within(byId, here.block, block.id));
    if (!first || !options) return true;
    const pageId = options.pageId();
    return joinLineToTitle(editor, here.block, () => pageTitleJoin(pageId), options);
  }
  if (!("database" in target)) return join(editor, target, here.block);
  const id = target.database.nativeId;
  return joinLineToTitle(editor, here.block, () => inlineDatabaseTitleJoin(id), options);
}

/** Delete at a line's end; `byWord` is ⌥⌦'s join (wordJoins). */
function joinForward(editor: Editor, byWord = false) {
  const here = current(editor, !byWord);
  if (!here || here.offset !== here.block.node.content.size) return false;
  const target = joinTarget(here.blocks, here.block, 1);
  if (byWord && target && !wordJoins(target)) return true;
  if (target && "database" in target) {
    // Its title comes into the line and the database goes, without asking, the
    // caret where the line ended (⌦ at the end of the line before a named
    // inline database, then a letter goes in between the line's words and the
    // title's).
    const title = inlineDatabaseTitleJoin(target.database.nativeId);
    if (!title) return true;
    const { state, view } = editor;
    const at = here.block.contentFrom + here.block.node.content.size;
    const tr = state.tr;
    takeOut(tr, target.database);
    if (title.title) tr.insert(at, state.schema.text(title.title));
    view.dispatch(tr.setSelection(TextSelection.create(tr.doc, at)).scrollIntoView());
    return true;
  }
  // An empty line just goes, the next keeping its kind with the caret at its
  // start (before a heading and, past a page link, a toggle: a letter goes in
  // at the heading's start; before a captioned picture, the caret at its
  // caption's start and the picture kept); one with lines under it, or all a synced block or column holds, joins.
  if (target && ("container" in target || "block" in target) && !here.block.node.content.size && here.block.node.type.name === "nativeText"
    && here.block.container.lastChild?.type.name !== "nativeChildren" && !holdsItsHolder(editor.state.doc, here.block)) {
    const tr = editor.state.tr;
    takeOut(tr, here.block);
    editor.view.dispatch(tr.setSelection(TextSelection.create(tr.doc, tr.mapping.map(target.contentFrom))).scrollIntoView());
    return true;
  }
  // A caption looking on is pulled in, its picture or diagram going (joinTarget).
  if (target && "block" in target) return join(editor, here.block, target.block, target.node);
  // Looking forward it is otherwise a line's block (a table stops it).
  return target && "container" in target ? join(editor, here.block, target) : true;
}

/**
 * ⌃H at a line's start takes the caret to the end of the text before it,
 * joining nothing (after a line, a list item, a toggle's last line, past a
 * table, a picture or a bookmark; into a synced block's or the last column's
 * line). Code, an inline database and a divider before it stop it, as does
 * the page's start. The caret it leaves is always a line's, so typing goes
 * on there.
 */
function caretBack(editor: Editor) {
  const here = current(editor);
  if (!here || here.offset !== 0) return false;
  const { blocks, block } = here, byId = new Map(blocks.map((candidate) => [candidate.id, candidate]));
  for (let index = blocks.indexOf(block) - 1; index >= 0; index -= 1) {
    const candidate = blocks[index], kind = String(candidate.container.attrs.kind);
    if (hidden(byId, candidate)) continue;
    if (candidate.node.type.name === "nativeText") {
      const { state, view } = editor;
      view.dispatch(state.tr.setSelection(TextSelection.create(state.doc, candidate.contentFrom + candidate.node.content.size)).scrollIntoView());
      return true;
    }
    if (candidate.node.type.name === "nativeCode" || kind === "divider" || kind === "inline_database") return true;
    if (candidate.node.type.name === "nativeTableCells" || kind === "table" || PASSED_OVER.has(kind) || STRUCTURE.has(kind) || kind === "callout") continue;
    return true;
  }
  return true;
}

type Edge = { place: "text" | "code" | "caption" | "cell"; start: boolean; end: boolean };
const PLACES: Record<string, Edge["place"]> = { nativeText: "text", nativeCode: "code", nativeCaption: "caption", nativeTableCell: "cell" };

/** Where an empty caret stands: in what text, at its start or its end. */
function edge(editor: Editor): Edge | null {
  const { state, view } = editor, { selection } = state;
  if (!editor.isEditable || imeComposing(view) || !(selection instanceof TextSelection) || !selection.empty) return null;
  const { $from } = selection, place = PLACES[$from.parent.type.name];
  return place ? { place, start: $from.parentOffset === 0, end: $from.parentOffset === $from.parent.content.size } : null;
}

const mac = detectKeyboardShortcutPlatform() === "mac";

/**
 * The keys that delete at a line's start as ⌫ does, a list item or a quote
 * first turning to text (nativeTiptapStructureKeys). On a Mac they are the
 * keys macOS deletes a letter or a word back with but ⌃H and ⌃⌥⌫; elsewhere,
 * as they were.
 */
export const BACKSPACE_KEYS = mac ? ["Backspace", "Shift-Backspace", "Alt-Backspace", "Ctrl-Backspace"]
  : ["Backspace", "Shift-Backspace", "Alt-Backspace", "Ctrl-h"];

/**
 * The Mac's keys at a line's ends, in a line of text, a list item, a
 * heading, a toggle and code (the desktop app's WebKit names the keys as
 * Chrome does):
 * - At a line's start ⇧⌫, ⌥⌫ and ⌃⌫ do what ⌫ does; ⌘⌫ joins at once, with
 *   no list item turning to text first; ⌃⌥⌫ joins as ⌘⌫ but only a line's
 *   text (wordJoins); ⌃H takes the caret back, joining nothing (caretBack).
 *   In code and a table's cell they all keep still, as ⌫ does there; ⌃H in
 *   a caption too.
 * - At its end ⌃D and ⌃K join as ⌦; ⌥⌦ joins only a line's text; ⌘⌦, ⇧⌦,
 *   ⌃⌦ and ⌃⌥⌦ do nothing (⌘⌦ nowhere does anything, words chosen too). At
 *   code's end ⌃D joins as ⌦ does there and the others keep still; in a
 *   caption and a table's cell they all keep still, as ⌦ does there.
 * ⌃⌥⌫ and ⌥⌦ move the other line's text, as ⌘⌫ and ⌦ do, leaving no second
 * copy of it. Away from the ends
 * the keys are the browser's own: ⌃⌥⌫ deletes the word before the caret as
 * ⌥⌫ does (NativeTiptapEngineKeymap).
 */
function macKeys(editor: Editor) {
  const back = (byWord = false) => () => {
    const at = edge(editor);
    if (!at?.start) return false;
    return at.place === "text" || at.place === "caption" ? joinBackward(editor, byWord) : true;
  };
  const forward = (byWord = false, inCode = false) => () => {
    const at = edge(editor);
    if (!at?.end) return false;
    return at.place === "text" || at.place === "code" && inCode ? joinForward(editor, byWord) : true;
  };
  const still = (end: boolean) => () => { const at = edge(editor); return Boolean(at && (end ? at.end : at.start)); };
  return {
    "Shift-Backspace": back(), "Alt-Backspace": back(), "Ctrl-Backspace": back(), "Mod-Backspace": back(),
    "Ctrl-Alt-Backspace": back(true),
    "Ctrl-h": () => { const at = edge(editor); return at?.start ? at.place !== "text" || caretBack(editor) : false; },
    "Ctrl-d": forward(false, true), "Ctrl-k": forward(), "Alt-Delete": forward(true), "Shift-Delete": still(true),
    "Mod-Delete": () => editor.isEditable && editor.state.selection instanceof TextSelection,
  };
}

/**
 * A delete that comes as input rather than as a key — a phone's keyboard,
 * dictation, a script's execCommand — at a line's edge, over more than one
 * line or over chosen blocks does what Backspace or Delete does there. Left
 * to the browser it edits the page's elements itself, and the engine reads
 * what it took out as taken out of the page: an inline database's element
 * gone with the empty line after it took the database away. Within a line's
 * text the browser's own delete stays.
 */
function deleteInputAsKey(view: EditorView, event: Event) {
  const type = (event as InputEvent).inputType ?? "";
  const backward = type.endsWith("Backward") || type === "deleteContent";
  if (!type.startsWith("delete") || !(backward || type.endsWith("Forward")) || imeComposing(view)) return false;
  // Where the browser shows the caret now: a delete just after a click or a script's selection comes before the editor hears of it.
  takeDomSelection(view);
  const { selection } = view.state, { $from, $to } = selection;
  if (selection instanceof TextSelection && $from.parent.inlineContent && (selection.empty
    ? backward ? $from.parentOffset > 0 : $from.parentOffset < $from.parent.content.size
    : $from.sameParent($to))) return false;
  event.preventDefault();
  const key = backward ? "Backspace" : "Delete";
  const press = Object.assign(new Event("keydown", { bubbles: true, cancelable: true }), { key, code: key, keyCode: backward ? 8 : 46 });
  if (!view.someProp("handleKeyDown", handle => handle(view, press as KeyboardEvent)) && !selection.empty) {
    view.dispatch(view.state.tr.deleteSelection().scrollIntoView());
  }
  return true;
}

export const NativeTiptapMergeKeys = Extension.create<MergeOptions>({
  name: "nativeMergeKeys", priority: 1000,
  addOptions: () => ({ withNextUndo: () => {}, pageId: () => "", undo: () => {}, removeWith: () => {} }),
  addProseMirrorPlugins: () => [new Plugin({ props: { handleDOMEvents: { beforeinput: deleteInputAsKey } } })],
  addKeyboardShortcuts() {
    const back = () => joinBackward(this.editor), forward = () => joinForward(this.editor);
    return {
      ...(mac ? macKeys(this.editor) : {
        "Mod-Backspace": back, "Shift-Backspace": back, "Alt-Backspace": back, "Ctrl-h": back,
        "Mod-Delete": forward, "Alt-Delete": forward, "Ctrl-d": forward,
      }),
      Delete: forward,
      // ⌘Enter makes no line break in a line; a to-do's and a
      // toggle's are the product keys' (nativeTiptapProductKeys).
      "Mod-Enter": () => {
        const { $from } = this.editor.state.selection;
        const kind = $from.depth > 0 ? String($from.node($from.depth - 1).attrs.kind ?? "") : "";
        return $from.parent.type.name === "nativeText" && kind !== "to_do" && !(isBlockType(kind) && blockSpec(kind).toggle);
      },
    };
  },
});

/**
 * Tiptap's own keys as macOS reads them, in place of Tiptap's core keymap
 * (nativeTiptapController): ⌃⌥⌫ deletes the word before the caret as ⌥⌫
 * does, where Tiptap took it for Delete and joined the next line at a line's
 * end; ⌥D types its letter, where Tiptap took it for Delete too.
 */
export const NativeTiptapEngineKeymap = extensions.Keymap.extend({
  addKeyboardShortcuts() {
    const keys = { ...this.parent?.() };
    if (keys["Ctrl-Alt-Backspace"] && keys["Alt-Backspace"]) keys["Ctrl-Alt-Backspace"] = keys["Alt-Backspace"];
    delete keys["Alt-d"];
    return keys;
  },
});
