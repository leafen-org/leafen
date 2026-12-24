// The grey words of an empty title, of an empty canvas's first line, and of
// the empty line the caret is on: what "/" does there.
import { Extension } from "@tiptap/core";
import { Plugin } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";

import { isNamedCode } from "./codeNames";

export const Placeholders = Extension.create<{ title: string; line: string; here: string }>({
  name: "placeholders",
  addOptions: () => ({ title: "", line: "", here: "" }),
  addProseMirrorPlugins() {
    const { title, line, here } = this.options;
    return [
      new Plugin({
        props: {
          decorations: (state) => {
            const marks: Decoration[] = [];
            const first = state.doc.firstChild;
            if (first && first.content.size === 0) marks.push(Decoration.node(0, first.nodeSize, { class: "m-blank", "data-placeholder": title }));
            const second = state.doc.childCount === 2 ? state.doc.child(1) : null;
            if (first && second?.type.name === "paragraph" && second.content.size === 0)
              marks.push(Decoration.node(first.nodeSize, first.nodeSize + second.nodeSize, { class: "m-blank", "data-placeholder": line }));
            const { $from, empty } = state.selection;
            if (!second && empty && $from.depth === 1 && $from.parent.type.name === "paragraph" && $from.parent.content.size === 0 && !isNamedCode($from.parent))
              marks.push(Decoration.node($from.before(), $from.after(), { class: "m-blank", "data-placeholder": here }));
            return DecorationSet.create(state.doc, marks);
          },
        },
      }),
    ];
  },
});
