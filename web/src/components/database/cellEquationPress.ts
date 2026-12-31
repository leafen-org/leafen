import { TextSelection } from "@tiptap/pm/state";
import { useEffect, useRef, useState } from "react";
import { popoverAnchorOf } from "@/lib/popoverAnchor";
import type { PopoverRect } from "@/lib/popoverPlacement";
import { readNativeInlineMetadata } from "../editor/nativeTiptapInline";
import type { RichTextCellEngine } from "./richTextCellEngine";

/** An equation of a field's words pressed: where it stands among them, its TeX and where it is drawn, for its window. */
export type PressedEquation = { start: number; end: number; tex: string; anchor: PopoverRect };
type EquationField = Pick<RichTextCellEngine, "editor" | "selection">;

/** The equation drawn at `piece`, chosen among the field's words; null for one with no TeX to give. */
function chosenEquation(field: EquationField, piece: Element): PressedEquation | null {
  const { view } = field.editor, atom = piece.closest("[data-native-atom]");
  const at = atom && view.dom.contains(atom) ? view.posAtDOM(atom, 0) : -1, node = at < 0 ? null : view.state.doc.nodeAt(at);
  const tex = node?.type.name === "nativeAtom" ? readNativeInlineMetadata(node.attrs.payload).equation : undefined;
  if (!tex) return null;
  view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, at, at + 1)));
  return { ...field.selection(), tex, anchor: popoverAnchorOf(piece) };
}

/**
 * The equation pressed last in a field that is written in — a comment box, a
 * cell, a row page's value, a title —, for the window of its TeX to open
 * (RichTextCellToolbar, a phone's CellPhoneStrip): one press does, as in a
 * page's text (NativeTiptapAtomView), while `takes` says so. The browser's
 * own click, which the editor's isn't given within a double-click's time of
 * another — of the press that closed the window.
 */
export function usePressedEquation(field: EquationField | null, takes: () => boolean): PressedEquation | null {
  const [pressed, setPressed] = useState<PressedEquation | null>(null);
  const latest = useRef(takes); latest.current = takes;
  useEffect(() => {
    if (!field || field.editor.isDestroyed) return undefined;
    const { dom } = field.editor.view;
    const press = (event: MouseEvent) => {
      const piece = event.target instanceof Element ? event.target.closest("[data-equation]") : null;
      const equation = piece && !field.editor.isDestroyed && latest.current() ? chosenEquation(field, piece) : null;
      if (equation) { event.preventDefault(); setPressed(equation); }
    };
    dom.addEventListener("click", press);
    return () => dom.removeEventListener("click", press);
  }, [field]);
  return pressed;
}
