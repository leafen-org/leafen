// The grey words of an empty title, and of an empty canvas's first line.
import { Extension } from "@tiptap/core";
import { Plugin } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";

export const Placeholders = Extension.create<{ title: string; line: string }>({
  name: "placeholders",
  addOptions: () => ({ title: "", line: "" }),
  addProseMirrorPlugins() {
    const { title, line } = this.options;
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
            return DecorationSet.create(state.doc, marks);
          },
        },
      }),
    ];
  },
});
