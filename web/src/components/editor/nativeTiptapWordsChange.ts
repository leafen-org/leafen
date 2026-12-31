import type { Node } from "@tiptap/pm/model";
import type { Selection } from "@tiptap/pm/state";
import type * as Y from "yjs";
import { BLOCK_TEXT_ROOT_PREFIX } from "@/lib/blockTextEditing";
import { typeIntoTextAhead } from "@/lib/blockTextAhead";
import { writeRichTextToYText } from "@/lib/collaborationCrdtCodec";
import { fragmentToNativeRichText } from "./nativeTiptapInline";
import type { createNativeCompositionText } from "./nativeTiptapCompositionText";

/** A block whose own words alone changed: its projection ID, the ID of its text, and its words before and after. */
export type NativeWordsChange = { id: string; nativeId: string; before: Node; after: Node };

/**
 * The blocks whose own words alone changed from one document to the next, or
 * null when anything else did — a block made, moved, taken away or turned, its
 * settings, a caption, a table's cells, a line's own settings. What a change
 * left as it was is the same node in both documents, so this goes down only
 * where something changed: a letter typed in a page of 30,000 lines reads the
 * one line it went in, where projecting both documents read every block and
 * compared them all (2026-12-06: about 39 ms a letter at CPU ×2, the page's
 * toggle closed).
 */
export function nativeWordsChange(before: Node, after: Node, nativeId: (id: string) => string): NativeWordsChange[] | null {
  const changed: NativeWordsChange[] = [];
  const same = (a: Node, b: Node): boolean => {
    if (a === b) return true;
    if (a.isTextblock || a.childCount !== b.childCount || !a.sameMarkup(b)) return false;
    const block = a.type.name === "nativeBlock" && typeof b.attrs.id === "string";
    for (let index = 0; index < a.childCount; index++) {
      const was = a.child(index), now = b.child(index);
      if (was === now) continue;
      // A block's own words are its first line (projectedBlocks' node), not a caption.
      if (block && index === 0 && was.isTextblock && was.type.name !== "nativeCaption") {
        if (!was.sameMarkup(now)) return false;
        if (!was.content.eq(now.content)) changed.push({ id: b.attrs.id, nativeId: b.attrs.sourceId || nativeId(b.attrs.id), before: was, after: now });
        continue;
      }
      if (!same(was, now)) return false;
    }
    return true;
  };
  return same(before, after) ? changed : null;
}

/** Where the caret is in a line's words as its text counts them, or undefined where it isn't in the line. */
function caretInWords({ $head, empty }: Selection, line: Node) {
  if (!empty || $head.parent !== line) return undefined;
  return fragmentToNativeRichText(line.content.cut(0, $head.parentOffset)).reduce((count, span) => count + (span.emptyPiece ? 1 : span.text.length), 0);
}

/**
 * Writes a line's words to its text: the composing line's through its
 * composition, and a line a move's ⌘Z is bringing back takes what is typed as
 * the words it shows till its own are back. The caret of the `selection` the
 * change left says where it was made.
 */
export function writeNativeWords(
  document: Y.Doc, composition: { id: string; text: Pick<ReturnType<typeof createNativeCompositionText>, "write"> } | null,
  id: string, nativeId: string, before: Node | undefined, after: Node, selection: Selection,
) {
  const caret = caretInWords(selection, after);
  if (composition?.id === id && before) {
    composition.text.write(fragmentToNativeRichText(before.content), fragmentToNativeRichText(after.content), caret);
    return;
  }
  const rich = fragmentToNativeRichText(after.content);
  if (!typeIntoTextAhead(document, nativeId, rich)) writeRichTextToYText(document.getText(BLOCK_TEXT_ROOT_PREFIX + nativeId), rich, caret);
}

/**
 * Words written from a change of words alone show already where they were
 * typed: their texts are read again for their other places (a synced copy
 * beside its original) only when the page holds some text twice. Whether it
 * does is known by document and carried over a change of words alone, so
 * typing doesn't read every block again to know it.
 */
export function wordsShownTracker(blocksOf: (doc: Node) => readonly { nativeId: string; node: Node }[]) {
  const heldTwice = new WeakMap<Node, boolean>();
  let written: { doc: Node; ids: ReadonlySet<string> } | null = null;
  const twice = (doc: Node) => {
    let known = heldTwice.get(doc);
    if (known === undefined) {
      const seen = new Set<string>();
      known = false;
      for (const block of blocksOf(doc)) {
        if (!block.node.isTextblock) continue;
        if (seen.has(block.nativeId)) { known = true; break; }
        seen.add(block.nativeId);
      }
      heldTwice.set(doc, known);
    }
    return known;
  };
  return {
    wrote(before: Node, after: Node, words: readonly NativeWordsChange[]) {
      const known = heldTwice.get(before);
      if (known !== undefined) heldTwice.set(after, known);
      written = { doc: after, ids: new Set(words.map(word => word.nativeId)) };
    },
    /** Whether the texts named, changed in the document shown, need no drawing again. */
    shown(doc: Node, ids: ReadonlySet<string>) {
      const last = written;
      return last?.doc === doc && [...ids].every(id => last.ids.has(id)) && !twice(doc);
    },
  };
}
