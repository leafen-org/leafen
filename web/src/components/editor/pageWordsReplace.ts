import { useEffect, useRef } from "react";
import type { Mark, Node } from "@tiptap/pm/model";
import type { EditorView } from "@tiptap/pm/view";
import { projectedBlocks } from "./nativeTiptapBinding";
import type { createNativeTiptapController } from "./nativeTiptapController";
import { readNativeInlineMetadata } from "./nativeTiptapInline";
import { nativeTiptapFieldAt } from "./nativeTiptapTextFields";

/**
 * Page find's replacing. What it found is ranges of the page as drawn; the
 * page's own editor puts the new words there in its text, in the marks the
 * words had, all of them one step of the page's ⌘Z. Asked through an event,
 * as the page's undo is (pageUndo.ts), as the find bar stands outside the
 * editor. What isn't the page's text stays as it is — its title, a
 * database's values, a synced block of another page's — and so does what
 * holds more than words, as a mention.
 */
type PageWordsReplace = {
  pageId: string;
  ranges: readonly AbstractRange[];
  /** The words put there; null only asks how many of the ranges would take them. */
  words: string | null;
  count: number;
};

const REPLACE_WORDS = "leafen:page-words-replace";

function ask(pageId: string, ranges: readonly AbstractRange[], words: string | null) {
  const detail: PageWordsReplace = { pageId, ranges, words, count: 0 };
  if (ranges.length) document.dispatchEvent(new CustomEvent<PageWordsReplace>(REPLACE_WORDS, { detail }));
  return detail.count;
}

/** Puts `words` in place of each range; how many took them. */
export const replacePageWords = (pageId: string, ranges: readonly AbstractRange[], words: string) => ask(pageId, ranges, words);

/** How many of the ranges replacePageWords would change: none where the page takes no writing. */
export const pageWordsReplaceable = (pageId: string, ranges: readonly AbstractRange[]) => ask(pageId, ranges, null);

/** The ranges' places in an editor's text, in order; a line a synced copy draws again counts once. */
function wordPlaces(view: EditorView, ranges: readonly AbstractRange[]) {
  const { doc } = view.state, blocks = projectedBlocks(doc), taken = new Set<string>();
  return ranges.flatMap((range) => {
    if (!view.dom.contains(range.startContainer) || !view.dom.contains(range.endContainer)) return [];
    const from = view.posAtDOM(range.startContainer, range.startOffset), to = view.posAtDOM(range.endContainer, range.endOffset);
    const field = to > from ? nativeTiptapFieldAt(blocks, from) : undefined;
    if (!field || to > field.contentFrom + field.node.content.size) return [];
    let words = true;
    doc.nodesBetween(from, to, (node) => { if (node.isInline && !node.isText) words = false; });
    const key = `${field.block.nativeId} ${field.field} ${from - field.contentFrom}`;
    if (!words || taken.has(key)) return [];
    taken.add(key);
    return [{ from, to }];
  });
}

const annotationIn = (marks: readonly Mark[]) => readNativeInlineMetadata(marks.find(({ type }) => type.name === "nativeAnnotation")?.attrs.stringValue);

/**
 * The marks new words take from the old ones, from `from` to `to`: the look
 * of their first letter, its link as well, which typing at a link's end
 * leaves behind; every discussion on some of them, which would have no words
 * left else; and a suggestion where they are put in one (`within`) — not one
 * that holds a part of the old words alone, whose refusal would take the new
 * ones away.
 */
function marksTaken(doc: Node, from: number, to: number, within: readonly Mark[]) {
  const look = doc.nodeAt(from)!.marks, threads = new Set<string>(), { commentId: _comments, ...held } = annotationIn(within);
  doc.nodesBetween(from, to, ({ marks }) => { for (const id of annotationIn(marks).commentId?.split(" ") ?? []) threads.add(id); });
  const annotation = { ...held, ...(threads.size ? { commentId: [...threads].join(" ") } : {}) };
  const kept = look.filter(({ type }) => type.name !== "nativeAnnotation");
  return Object.keys(annotation).length ? doc.type.schema.marks.nativeAnnotation.create({ stringValue: JSON.stringify(annotation) }).addToSet(kept) : kept;
}

/**
 * Puts the words in place of each: within the old ones, which then go from
 * around them, so that what is anchored to those — a comment on them —
 * holds the new ones; written straight over them, it was left with none. An
 * old one of a single letter has no within, and is written over.
 */
function replacePlaces(view: EditorView, places: readonly { from: number; to: number }[], words: string) {
  const { doc, schema } = view.state, put = view.state.tr, around: { from: number; at: number; to: number }[] = [];
  for (const { from, to } of places) {
    const start = put.mapping.map(from), end = put.mapping.map(to), letter = doc.textBetween(from, to).codePointAt(0)! > 0xffff ? 2 : 1;
    if (!words) { put.delete(start, end); continue; }
    if (to - from <= letter) { put.replaceWith(start, end, schema.text(words, marksTaken(doc, from, to, doc.nodeAt(from)!.marks))); continue; }
    put.insert(start + letter, schema.text(words, marksTaken(doc, from, to, doc.resolve(from + letter).marks())));
    around.push({ from, at: from + letter, to });
  }
  view.dispatch(put);
  if (!around.length) return;
  const { tr } = view.state, now = (position: number, side: 1 | -1) => tr.mapping.map(put.mapping.map(position, side), side);
  for (const { from, at, to } of around) {
    tr.delete(now(at, 1), now(to, -1));
    tr.delete(now(from, 1), now(at, -1));
  }
  view.dispatch(tr);
}

/** The page's own editor hears page find's replacing while the page takes writing. */
export function usePageWordsReplaced(pageId: string, controller: ReturnType<typeof createNativeTiptapController> | null, writable: boolean) {
  const takes = useRef(writable);
  takes.current = writable;
  useEffect(() => {
    if (!controller) return undefined;
    const listener = (event: Event) => {
      const detail = (event as CustomEvent<PageWordsReplace>).detail, { view } = controller.editor;
      if (detail.pageId !== pageId || !takes.current || controller.editor.isDestroyed) return;
      const places = wordPlaces(view, detail.ranges), { words } = detail;
      detail.count += places.length;
      if (words === null || !places.length) return;
      controller.run(() => replacePlaces(view, places, words));
    };
    document.addEventListener(REPLACE_WORDS, listener);
    return () => document.removeEventListener(REPLACE_WORDS, listener);
  }, [controller, pageId]);
}
