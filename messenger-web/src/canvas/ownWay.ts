// Which way each line of a canvas reads under a screen read from the right:
// its own, as its first letter does, a list's marks and a quote's bar at the
// side its words begin on. Only drawn so (dir="auto" on the line as it
// shows): the canvas everyone writes holds nothing of it. An empty line reads
// as the screen does, and code from the left. Under a screen read from the
// left every line reads as the screen does.
import { readsFromRight, wayOf } from "@leafen/shared-web/readingSides";
import { Extension } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";
import { Plugin, PluginKey, type Transaction } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";

const HOLDS_LINES = new Set(["bulletList", "orderedList", "taskList", "blockquote"]);

/** The lines from one place to another, and what holds them, each reading its own way. */
function ownWays(doc: Node, from: number, to: number): Decoration[] {
  const ways: Decoration[] = [];
  doc.nodesBetween(from, to, (node, at) => {
    const words = node.isTextblock || HOLDS_LINES.has(node.type.name) ? node.textContent.trim() : "";
    // What holds lines reads as its first words do: the browser passes over lines that find their own way.
    if (words) ways.push(Decoration.node(at, at + node.nodeSize, { dir: node.isTextblock ? "auto" : wayOf(words) }));
  });
  return ways;
}

/** After an edit, the blocks it touched looked at anew, the rest as they were: a long canvas is written in as a short one. */
function after(change: Transaction, was: DecorationSet): DecorationSet {
  const { doc, mapping } = change;
  let from = doc.content.size;
  let to = 0;
  mapping.maps.forEach((map, at) => {
    const rest = mapping.slice(at + 1);
    map.forEach((_from, _to, start, end) => {
      from = Math.min(from, rest.map(start, -1));
      to = Math.max(to, rest.map(end, 1));
    });
  });
  const kept = was.map(mapping, doc);
  if (from > to) return kept;
  const first = doc.resolve(from), last = doc.resolve(to);
  const start = first.depth ? first.before(1) : from, end = last.depth ? last.after(1) : to;
  return kept.remove(kept.find(start, end).filter((one) => one.from >= start && one.to <= end)).add(doc, ownWays(doc, start, end));
}

const key = new PluginKey<DecorationSet>("ownWay");

export const OwnWay = Extension.create({
  name: "ownWay",
  addProseMirrorPlugins: () =>
    !readsFromRight() ? [] : [
      new Plugin({
        key,
        state: {
          init: (_, { doc }) => DecorationSet.create(doc, ownWays(doc, 0, doc.content.size)),
          apply: (change, was) => (change.docChanged ? after(change, was) : was),
        },
        props: { decorations: (state) => key.getState(state) },
      }),
    ],
});
