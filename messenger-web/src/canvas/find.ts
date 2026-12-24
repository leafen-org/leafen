// Finding words in a canvas: every place they stand is marked, the one gone to
// more, and each may be put another way. Letters are found in either case, and
// the marks follow the words as they are written.
import type { Editor } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";

export type Found = { words: string; places: { from: number; to: number }[]; at: number };

const findKey = new PluginKey<Found>("canvasFind");
const NONE: Found = { words: "", places: [], at: 0 };

// A line's words by their places in it: what stands in it whole (an emoji, a person) is one letter of none.
function placesOf(doc: Node, words: string): Found["places"] {
  if (!words) return [];
  const wanted = new RegExp(words.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "giu");
  const places: Found["places"] = [];
  doc.descendants((node, pos) => {
    if (!node.isTextblock) return;
    for (const match of node.textBetween(0, node.content.size, undefined, "\ufffc").matchAll(wanted)) places.push({ from: pos + 1 + match.index, to: pos + 1 + match.index + match[0].length });
    return false;
  });
  return places;
}

/** The plugin that marks what is found; given to the editor while its find box is open. */
export const findPlugin = () =>
  new Plugin<Found>({
    key: findKey,
    state: {
      init: () => NONE,
      apply(change, now, _before, state) {
        const asked = change.getMeta(findKey) as Partial<Found> | undefined;
        if (!asked && !change.docChanged) return now;
        const words = asked?.words ?? now.words;
        const places = asked?.words !== undefined || change.docChanged ? placesOf(state.doc, words) : now.places;
        const at = asked?.at ?? now.at;
        return { words, places, at: places.length ? ((at % places.length) + places.length) % places.length : 0 };
      },
    },
    props: {
      decorations(state) {
        const found = findKey.getState(state);
        if (!found?.places.length) return null;
        return DecorationSet.create(state.doc, found.places.map(({ from, to }, index) => Decoration.inline(from, to, { class: index === found.at ? "m-canvas-found m-canvas-found-at" : "m-canvas-found" })));
      },
    },
  });

export const foundIn = (editor: Editor): Found => findKey.getState(editor.state) ?? NONE;

/** Looks for words, beginning at the first after the caret. */
export function findWords(editor: Editor, words: string) {
  const { from } = editor.state.selection;
  const first = placesOf(editor.state.doc, words).findIndex((one) => one.from >= from);
  editor.view.dispatch(editor.state.tr.setMeta(findKey, { words, at: Math.max(first, 0) }));
  show(editor);
}

/** Goes to the next place, or the one before. */
export function goFound(editor: Editor, by: number) {
  editor.view.dispatch(editor.state.tr.setMeta(findKey, { at: foundIn(editor).at + by }));
  show(editor);
}

const show = (editor: Editor) => editor.view.dom.querySelector(".m-canvas-found-at")?.scrollIntoView({ block: "center" });

/** Puts the place gone to another way and goes to the next, or every one of them at once. */
export function replaceFound(editor: Editor, words: string, all: boolean) {
  const { places, at } = foundIn(editor);
  const change = editor.state.tr;
  // From the last, so the places before stay where they are.
  for (const { from, to } of all ? [...places].reverse() : places.slice(at, at + 1)) words ? change.insertText(words, from, to) : change.delete(from, to);
  if (!change.docChanged) return;
  // Past the words put in, which may hold what is looked for.
  const next = placesOf(change.doc, foundIn(editor).words).findIndex((one) => one.from >= (places[at]?.from ?? 0) + words.length);
  editor.view.dispatch(change.setMeta(findKey, { at: Math.max(next, 0) }));
  show(editor);
}

/** Closes the find: the marks gone, the place gone to chosen where the caret goes back. */
export function endFind(editor: Editor) {
  const place = foundIn(editor).places[foundIn(editor).at];
  editor.unregisterPlugin(findKey);
  if (place) editor.chain().setTextSelection(place).focus().run();
  else editor.commands.focus();
}
