import { Extension } from "@tiptap/core";
import { AllSelection, Plugin, PluginKey, TextSelection } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";

const chosenAtomsKey = new PluginKey<boolean>("nativeTiptapChosenAtoms");

/**
 * Marks the atoms a text selection passes over (mentions, inline equations)
 * with `data-in-selection`, so they show the selection's highlight, which the
 * browser paints in no part that isn't written in (Shift+← over a person or
 * page mention paints it whole).
 * Only while the editor has focus, as the browser paints the words around
 * them: an editor left keeps its selection, and a mention in it stayed
 * painted chosen once another place was written in (2026-12-02: a row page's
 * text property after a comment on words around its page mention, then a
 * click in the page body). Focus follows Tiptap's own focus and blur
 * transactions (its focusEvents extension), so this adds none. ⌘A's
 * selection of a field's whole text is one too: a row page's text property,
 * a title or a cell takes it as all of its one line (2026-12-02: a page
 * mention in a property field went unpainted after ⌘A, the field focused).
 */
export const NativeTiptapChosenAtoms = Extension.create({
  name: "nativeTiptapChosenAtoms",
  addProseMirrorPlugins() {
    const { editor } = this;
    return [new Plugin<boolean>({
      key: chosenAtomsKey,
      state: {
        init: () => editor.isFocused,
        apply: (tr, focused) => (tr.getMeta("focus") ? true : tr.getMeta("blur") ? false : focused),
      },
      props: {
        decorations: (state) => {
          const { selection } = state;
          if (!chosenAtomsKey.getState(state) || !(selection instanceof TextSelection || selection instanceof AllSelection) || selection.empty) return null;
          const chosen: Decoration[] = [];
          state.doc.nodesBetween(selection.from, selection.to, (node, pos) => {
            if (node.type.name === "nativeAtom" && pos >= selection.from && pos + node.nodeSize <= selection.to) {
              chosen.push(Decoration.node(pos, pos + node.nodeSize, { "data-in-selection": "true" }));
            }
          });
          return chosen.length ? DecorationSet.create(state.doc, chosen) : null;
        },
      },
    })];
  },
});
