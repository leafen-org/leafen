import { TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { primaryModifier } from "@/lib/keyboardShortcuts";
import { chosenPlace } from "./blockOccurrences";
import { projectedBlocks } from "./nativeTiptapBinding";
import { nativeTiptapTextFields } from "./nativeTiptapTextFields";

/** Whether a press is ⌘⇧ and a press (Ctrl+Shift off a Mac): one block taken into or out of the chosen ones. */
export function togglesBlockChoice(event: { button: number; shiftKey: boolean; altKey: boolean; metaKey: boolean; ctrlKey: boolean }) {
  return event.button === 0 && event.shiftKey && !event.altKey && primaryModifier(event);
}

/**
 * ⌘⇧ and a press on a block's text takes that one block into the chosen
 * blocks, or out of them when it is already one, so blocks apart from each
 * other can be chosen and then moved, duplicated or deleted together. With
 * the caret or words in another block and nothing chosen, it chooses that
 * block and the pressed one alone, not the blocks between; in the caret's own
 * block it extends the words, as Shift does. The caret goes with the press.
 */
export function blockChoiceTogglePress(view: EditorView, event: MouseEvent, choice: {
  chosen?(): ReadonlySet<string>;
  choose?(ids: readonly string[], places?: ReadonlyMap<string, string>): void;
}) {
  if (!togglesBlockChoice(event) || !choice.choose || !(event.target instanceof Element) || !event.target.closest("[data-rt-editable]")) return false;
  const { doc, selection } = view.state;
  const fields = nativeTiptapTextFields(projectedBlocks(doc));
  const at = (position: number) => fields.find(field => position >= field.contentFrom && position <= field.contentFrom + field.node.content.size);
  const hit = view.posAtCoords({ left: event.clientX, top: event.clientY });
  const pressed = hit ? at(hit.pos) : undefined;
  if (!pressed) return false;
  const chosen = choice.chosen?.() ?? new Set<string>();
  const id = pressed.block.nativeId;
  const places = new Map<string, string>();
  if (chosen.size) {
    for (const other of chosen) if (other !== id) places.set(other, chosenPlace(chosen, other));
    if (!chosen.has(id)) places.set(id, pressed.block.id);
  } else {
    const from = selection instanceof TextSelection ? at(selection.head) : undefined;
    if (!from || from.block.id === pressed.block.id) return false;
    places.set(from.block.nativeId, from.block.id).set(id, pressed.block.id);
  }
  event.preventDefault();
  if (!chosen.size) view.dispatch(view.state.tr.setSelection(TextSelection.create(doc, selection.head)));
  view.dom.blur();
  choice.choose([...places.keys()], places);
  return true;
}

/**
 * ⌘ and a press (Ctrl off a Mac), without ⇧ or ⌥, on a line's words is a
 * plain press there: the caret at the press, chosen blocks let go
 * (Editor.tsx), the next letter typed going in at that point. The editor's
 * own reading of that press chose the whole line as one piece instead, and
 * the next letter took the line's words away. A press on an atom in the line
 * (a mention, an equation) is left to it, a link's ⌘ press opening it apart.
 */
export function modifiedPressPlacesCaret(view: EditorView, pos: number, event: MouseEvent) {
  if (event.button !== 0 || event.shiftKey || event.altKey || !primaryModifier(event)) return false;
  if (!(event.target instanceof Element) || !event.target.closest("[data-rt-editable]")
    || event.target.closest('[contenteditable="false"]')) return false;
  const { doc } = view.state;
  if (pos < 0 || pos > doc.content.size || !doc.resolve(pos).parent.inlineContent) return false;
  view.dispatch(view.state.tr.setSelection(TextSelection.create(doc, pos)).setMeta("pointer", true));
  return true;
}
