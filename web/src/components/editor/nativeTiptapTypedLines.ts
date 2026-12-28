import { Extension } from "@tiptap/core";
import { Plugin } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { clipboardEvent } from "../../../../shared-web/src/clipboardEvent";
import { imeComposing } from "@/lib/fieldKeyBoundary";

/** What a text input puts in when it holds more than one line, its line ends as "\n"; null otherwise. */
function typedLines(view: EditorView, event: Event) {
  const input = event as InputEvent;
  if (input.inputType !== "insertText" && input.inputType !== "insertReplacementText") return null;
  const text = input.data ?? input.dataTransfer?.getData("text/plain") ?? "";
  return /[\r\n]/u.test(text) && !imeComposing(view) ? text.replace(/\r\n?/gu, "\n") : null;
}

/** Puts text in as a paste of it as plain text does, through the field's own paste. */
function pasteTypedLines(view: EditorView, text: string) {
  let paste: ClipboardEvent | null = null;
  try {
    const data = new DataTransfer();
    data.setData("text/plain", text);
    paste = clipboardEvent("paste", data);
  } catch { paste = null; }
  // A browser that can't make the paste's data has the engine's own paste of the text.
  if (paste?.clipboardData?.getData("text/plain") === text) view.dom.dispatchEvent(paste);
  else view.pasteText(text);
}

/**
 * Text of more than one line that comes as input rather than as keys — a
 * phone keyboard's clipboard suggestion, dictation, a text expander, an
 * extension's or a browser driver's text — goes in as that text pasted as
 * plain text does, wherever it is typed, by the paste of the field it is
 * typed in: a page's line, its code, a title, a cell. In code its lines stay
 * the code's lines; over what is chosen, in its place; one ⌘Z taking it
 * back. Left to the browser, Chrome put in only the first line, beside what
 * was chosen rather than over it, where the engine did not read it: the page
 * showed words it never kept, and a Mermaid block emptied first was saved
 * empty though its new code showed (2026-12-02: a diagram's 698 characters
 * typed over it whole); a title took nothing.
 */
export const NativeTiptapTypedLines = Extension.create({
  name: "nativeTypedLines",
  addProseMirrorPlugins: () => [new Plugin({ props: { handleDOMEvents: {
    beforeinput: (view, event) => {
      const lines = view.editable ? typedLines(view, event) : null;
      if (lines === null) return false;
      event.preventDefault();
      pasteTypedLines(view, lines);
      return true;
    },
  } } })],
});
