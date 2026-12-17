// The editor bound to a canvas's shared document (y-prosemirror): its words
// are the document's, undo takes back this screen's own changes alone, and
// what others change while it is open is marked until the reader says they
// have seen it, as Slack's "새로운 편집".
import { Extension } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";
import { redo, undo, ySyncPlugin, yUndoPlugin, yUndoPluginKey } from "y-prosemirror";
import type * as Y from "yjs";

import { isOthers } from "./schema";
import { talkWords } from "./talkWords";

// The shared document's part the editor binds to, as the server names it.
export const FRAGMENT = "canvas";

export const editsKey = new PluginKey<{ marks: DecorationSet; count: number }>("canvas-edits");

// The blocks a document's words stand in, and where.
function blocksOf(doc: Node): [Node, number][] {
  const blocks: [Node, number][] = [];
  doc.descendants((node, at) => {
    if (node.type.name === "title" || node.isInline) return false;
    if (!node.isTextblock && !node.isAtom) return true;
    blocks.push([node, at]);
    return false;
  });
  return blocks;
}

/** Marks each block another screen changed while it is open here. The
 * shared document comes in whole whatever changed of it, so a block is new
 * when none before it was the same. */
function edits(onEdits: (count: number) => void) {
  return new Plugin<{ marks: DecorationSet; count: number }>({
    key: editsKey,
    state: {
      init: () => ({ marks: DecorationSet.empty, count: 0 }),
      apply(transaction, now, before) {
        if (transaction.getMeta(editsKey) === "seen") return { marks: DecorationSet.empty, count: 0 };
        if (!transaction.docChanged) return now;
        if (!isOthers(transaction)) return { marks: now.marks.map(transaction.mapping, transaction.doc), count: now.count };
        const marked = new Set(now.marks.find().map((mark) => before.doc.nodeAt(mark.from)));
        const old = blocksOf(before.doc).map(([node]) => node);
        const same = new Set(old);
        let written: Map<string, Node> | null = null;
        const twin = (node: Node) => {
          if (same.has(node)) return node;
          written ??= new Map(old.map((one) => [JSON.stringify(one), one]));
          return written.get(JSON.stringify(node));
        };
        let fresh = 0;
        const marks: Decoration[] = [];
        for (const [node, at] of blocksOf(transaction.doc)) {
          const was = twin(node);
          if (was && !marked.has(was)) continue;
          if (!was) fresh++;
          marks.push(Decoration.node(at, at + node.nodeSize, { class: "m-canvas-edited" }));
        }
        return { marks: DecorationSet.create(transaction.doc, marks), count: now.count + (fresh > 0 ? 1 : 0) };
      },
    },
    props: { decorations: (state) => editsKey.getState(state)?.marks },
    view: () => ({
      update(view, before) {
        const count = editsKey.getState(view.state)?.count ?? 0;
        if (count !== (editsKey.getState(before)?.count ?? 0)) onEdits(count);
      },
    }),
  });
}

export function shared(doc: Y.Doc, onEdits: (count: number) => void) {
  return Extension.create({
    name: "shared",
    priority: 1000,
    addProseMirrorPlugins: () => [ySyncPlugin(doc.getXmlFragment(FRAGMENT)), yUndoPlugin(), edits(onEdits), talkWords()],
    addKeyboardShortcuts() {
      const back = () => (undo(this.editor.state), true);
      const on = () => (redo(this.editor.state), true);
      return { "Mod-z": back, "Mod-Shift-z": on, "Mod-y": on };
    },
    onDestroy() {
      (yUndoPluginKey.getState(this.editor.state) as { undoManager?: { destroy: () => void } } | undefined)?.undoManager?.destroy();
    },
  });
}
