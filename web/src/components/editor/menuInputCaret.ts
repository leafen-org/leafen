import { EditorState, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { imeComposing } from "@/lib/fieldKeyBoundary";

// Set while the editor takes in the words a text input is about to type over (takeTypedOver).
let typingOver = false;

/**
 * Runs `take`, the editor taking in the words chosen for a text input to type
 * over (nativeTiptapDomRead's beforeinput), with that choice marked as the
 * input's own for the menus that read the caret meanwhile (menuCaretState).
 */
export function takeTypedOver(take: () => void) {
  typingOver = true;
  try { take(); } finally { typingOver = false; }
}

/**
 * The editor's state as the "/", "@", "[[", "+" and ":" menus read the caret
 * (NativeTiptapMenus): words an input method chose itself, to put its own in
 * their place, are no choice of the person's, and the menu reads the caret at
 * their end, where its words go on. WebKit — Safari and the Mac app — chooses
 * them as it goes: macOS's Korean input method's syllable being composed
 * (marked text), chosen as each key puts it in, and, where the input method
 * types in place instead (insertText with a replacement range, the input's
 * "insertReplacementText"), the syllable it types over, chosen before its
 * beforeinput comes. Read as the person's, either closed the open menu at the
 * second jamo and nothing opened it again: "/데이" in the app's first line
 * showed no menu where "/database" did (recorded 2026-12-04 with the input
 * method's calls played on the app's WebKit in both ways; Chrome composes with
 * the caret at the syllable's end). Words a person chooses close a menu as before.
 */
export function menuCaretState(state: EditorState, view: EditorView): EditorState {
  const { selection } = state;
  if (selection.empty || !(selection instanceof TextSelection) || !(typingOver || imeComposing(view))) return state;
  return EditorState.create({ doc: state.doc, selection: TextSelection.create(state.doc, selection.to) });
}
