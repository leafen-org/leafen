import { Extension, type Editor } from "@tiptap/core";
import { Slice } from "@tiptap/pm/model";
import { Plugin, Selection, TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { detectKeyboardShortcutPlatform } from "@/lib/keyboardShortcuts";
import { fieldEnter, imeComposing, imeContinuing, imeStarting } from "@/lib/fieldKeyBoundary";
import { pageTitleJoin } from "@/lib/inlineDatabaseRequests";
import { takeDomSelection } from "@/lib/tiptapDomSelection";
import { getEditable } from "./focus";
import { independentTiptapEditor, nativeTiptapEditorAround, pageBodyEditorBeside } from "./nativeTiptapFocus";
import { mergeOptions } from "./nativeTiptapJoinTargets";
import { revealPlace } from "./nativeTiptapLineKeys";
import {
  bodyPartHolds, bodyStart, caretInTitle, chooseDownIntoBody, chooseInTitleOnly, chooseUpIntoTitle, clearTitleBodyChoice, moveTitleEnd,
  removeTitleBodyChoice, titleBodyChosen, titleEnd,
} from "./titleBodyChoice";

// The keys and drags that choose words across a page's title and its body
// (titleBodyChoice.ts), as one text does: Shift+↑ on the body's first line
// and, on a Mac, Shift+Home in the body take the selection on into the
// title, and Shift+↓ on the title's last line and, on a Mac, Shift+End in
// the title on into the body; so does a drag from one into the other. Over
// the words chosen, Shift with an arrow moves the end that moved last,
// ← and ↑ leave the caret at their start in the title and → and ↓ at their
// end in the body, and Backspace, Delete, Enter, a letter, a paste or a cut
// take them out as one selection.

const mac = () => detectKeyboardShortcutPlatform() === "mac";

/**
 * The title over a page's body, when its words can be chosen and changed with
 * the body's: an editable page's own (not a synced copy's inside the body).
 */
function titleAbove(body: Editor): Editor | null {
  const pageId = nativeTiptapEditorAround(body.view) ? undefined : mergeOptions(body)?.pageId();
  const element = pageId && body.isEditable && pageTitleJoin(pageId) ? getEditable(`title:${pageId}`) : undefined;
  const title = element ? independentTiptapEditor(element) : null;
  return title && !title.isDestroyed && title.isEditable ? title : null;
}

/** The place in a view's text nearest a point, the point kept inside the view. */
function placeAt(view: EditorView, x: number, y: number) {
  const box = view.dom.getBoundingClientRect();
  return view.posAtCoords({ left: Math.min(Math.max(x, box.left + 1), box.right - 1), top: Math.min(Math.max(y, box.top + 1), box.bottom - 1) })?.pos ?? null;
}

const lineMiddle = (view: EditorView, pos: number) => { const box = view.coordsAtPos(pos); return (box.top + box.bottom) / 2; };

/** The place in the title a line up or down from `at`, under `x`; null on its first or last line. */
function titleLine(title: Editor, at: number, x: number, dir: -1 | 1) {
  const { view } = title, here = view.coordsAtPos(at), edge = view.coordsAtPos(dir < 0 ? 1 : titleEnd(title));
  if (dir < 0 ? here.top <= edge.top + 1 : here.bottom >= edge.bottom - 1) return null;
  return placeAt(view, x, dir < 0 ? here.top - (here.bottom - here.top) / 2 : here.bottom + (here.bottom - here.top) / 2);
}

/** A letter on from `at` in the title, a pair of UTF-16 halves stepped over whole. */
function titleLetter(title: Editor, at: number, dir: -1 | 1) {
  const text = title.state.doc.textBetween(1, titleEnd(title), "\0", "\0"), next = at + dir, code = text.charCodeAt(next - 1);
  return code >= 0xdc00 && code <= 0xdfff ? next + dir : next;
}

/** The start or end of the title's line `at` stands on (Shift+Home and Shift+End off a Mac). */
function titleLineEdge(title: Editor, at: number, edge: "start" | "end") {
  const { view } = title, box = view.dom.getBoundingClientRect();
  return placeAt(view, edge === "start" ? box.left : box.right, lineMiddle(view, at)) ?? at;
}

/** The body's last place for a caret in text (Shift+End on a Mac). */
const bodyLast = (doc: Editor["state"]["doc"]) => Selection.findFrom(doc.resolve(doc.content.size), -1, true)?.from ?? null;

/** Shift with an arrow, Home or End in the body, starting no words in the title yet: true when it took the selection there. */
function chooseUp(body: Editor, event: KeyboardEvent) {
  const { state, view } = body, { selection } = state, start = bodyStart(state.doc);
  if (start === null || !(selection instanceof TextSelection)) return false;
  const home = event.key === "Home" && mac();
  if (!home && !(event.key === "ArrowUp" && selection.$head.start() === start && view.endOfTextblock("up"))) return false;
  const title = titleAbove(body);
  if (!title) return false;
  const x = view.coordsAtPos(selection.head).left, end = titleEnd(title);
  if (!chooseUpIntoTitle(body, title, home ? 1 : placeAt(title.view, x, lineMiddle(title.view, end)) ?? end, x)) return false;
  if (home) revealPlace(title.view, 1);
  return true;
}

/** Shift with a key over words chosen across the title and the body: true when it moved them. */
function shiftKey(body: Editor, event: KeyboardEvent) {
  const current = titleBodyChosen(body)!, { title } = current, { state, view } = body, { selection } = state;
  const start = bodyStart(state.doc)!;
  if (current.anchorInTitle) {
    // Begun in the title, the body's end moves as the body's keys move it,
    // until it goes back up into the title.
    if (event.key === "ArrowUp" && selection.$head.start() === start && view.endOfTextblock("up")) {
      const end = titleEnd(title);
      chooseInTitleOnly(placeAt(title.view, view.coordsAtPos(selection.head).left, lineMiddle(title.view, end)) ?? end);
    } else if (event.key === "ArrowLeft" && selection.head === start) chooseInTitleOnly(titleEnd(title));
    else if (event.key === "Home" && mac()) chooseInTitleOnly(1);
    else return false;
    return true;
  }
  // Begun in the body, the title's end moves; off the title's last line or
  // its end, the selection's end comes back into the body.
  const back = (head: number) => {
    clearTitleBodyChoice();
    view.dispatch(state.tr.setSelection(TextSelection.create(state.doc, selection.anchor, head)).scrollIntoView());
  };
  switch (event.key) {
    case "ArrowUp": moveTitleEnd(titleLine(title, current.at, current.x, -1) ?? 1); return true;
    case "ArrowDown": {
      const below = titleLine(title, current.at, current.x, 1);
      if (below !== null) moveTitleEnd(below); else back(placeAt(view, current.x, lineMiddle(view, start)) ?? start);
      return true;
    }
    case "ArrowLeft": moveTitleEnd(titleLetter(title, current.at, -1)); return true;
    case "ArrowRight": if (current.at < titleEnd(title)) moveTitleEnd(titleLetter(title, current.at, 1)); else back(start); return true;
    case "Home": moveTitleEnd(mac() ? 1 : titleLineEdge(title, current.at, "start")); return true;
    case "End": if (mac()) back(bodyLast(state.doc) ?? start); else moveTitleEnd(titleLineEdge(title, current.at, "end")); return true;
    default: return false;
  }
}

/** A key over words chosen across the title and the body: true when it acted on them, the browser's own then kept from it. */
function chosenKey(body: Editor, event: KeyboardEvent) {
  const current = titleBodyChosen(body)!, { state, view } = body, { selection } = state;
  const plain = !event.altKey && !event.ctrlKey && !event.metaKey;
  if (plain && event.shiftKey && /^(Arrow|Home$|End$|Page)/u.test(event.key)) return shiftKey(body, event);
  if (plain && !event.shiftKey) {
    const bodyEnd = current.anchorInTitle ? selection.head : selection.anchor;
    const caretInBody = (at: number) => {
      clearTitleBodyChoice();
      view.dispatch(state.tr.setSelection(TextSelection.create(state.doc, at)).scrollIntoView());
    };
    // ← and → leave the caret at the words' start in the title and their end
    // in the body; ↑ and ↓ a line up or down from the end that moved last,
    // as the browser's own; Escape, at the title's start when that end is
    // in the title, as Escape in the title does.
    if (event.key === "ArrowLeft") caretInTitle(current.at);
    else if (event.key === "ArrowRight") caretInBody(bodyEnd);
    else if (current.anchorInTitle && (event.key === "ArrowUp" || event.key === "ArrowDown")) {
      caretInBody(selection.head);
      return false;
    } else if (event.key === "ArrowUp") caretInTitle(titleLine(current.title, current.at, current.x, -1) ?? 1);
    else if (event.key === "ArrowDown") {
      const below = titleLine(current.title, current.at, current.x, 1);
      if (below !== null) caretInTitle(below);
      else caretInBody(placeAt(view, current.x, lineMiddle(view, bodyStart(state.doc)!)) ?? bodyEnd);
    } else if (event.key === "Escape" && !current.anchorInTitle) caretInTitle(1);
    // Enter over them is Enter in the title where they were: the rest of the last line chosen starts the body.
    else if (fieldEnter(event)) removeTitleBodyChoice("", true);
    else if (event.key !== "Escape") return chosenEdit(event);
    else { clearTitleBodyChoice(); return false; }
    return true;
  }
  return chosenEdit(event);
}

/** A key that writes over words chosen across the title and the body: true when it took them out. */
function chosenEdit(event: KeyboardEvent) {
  if (event.key === "Backspace" || event.key === "Delete" || mac() && event.ctrlKey && !event.metaKey && /^[hd]$/iu.test(event.key)) {
    removeTitleBodyChoice();
    return true;
  }
  if (!event.ctrlKey && !event.metaKey && [...event.key].length === 1) {
    removeTitleBodyChoice(event.key);
    return true;
  }
  // Any other key — Tab, ⌘A, ⌘Z — leaves the title's part, the body's own keys acting on the body's.
  if (!["Shift", "Meta", "Control", "Alt", "CapsLock"].includes(event.key) && !(event.metaKey && /^[cxv]$/iu.test(event.key))) clearTitleBodyChoice();
  return false;
}

// A drag begun in a page's title or its body, which takes the selection on
// into the other as the pointer crosses between them.
let press: { from: "title" | "body"; title: Editor; body: Editor } | null = null;

function pointerDown(event: PointerEvent) {
  press = null;
  if (event.shiftKey) return;
  clearTitleBodyChoice();
  const field = event.button === 0 && event.pointerType === "mouse" && event.target instanceof Element
    ? event.target.closest("[data-page-title-editor]") : null;
  const title = field ? independentTiptapEditor(field) : null, body = field ? pageBodyEditorBeside(field) : null;
  if (title && body && titleAbove(body) === title) press = { from: "title", title, body };
}

function pointerMove(event: PointerEvent) {
  // A finger moving scrolls the page; only a mouse's drag chooses on.
  if (!press || !(event.buttons & 1) || event.pointerType !== "mouse") return;
  const { title, body } = press, start = title.isDestroyed || body.isDestroyed ? null : bodyStart(body.state.doc);
  if (start === null) { press = null; return; }
  const titleBox = title.view.dom.getBoundingClientRect(), y = event.clientY, x = event.clientX;
  if (press.from === "body") {
    // Above the body's first line the selection goes on into the title, its words from the pointer to their end.
    if (y >= body.view.coordsAtPos(start).top) { if (titleBodyChosen(body)) clearTitleBodyChoice(); return; }
    const at = y < titleBox.top ? 1 : y > titleBox.bottom ? titleEnd(title) : placeAt(title.view, x, y) ?? titleEnd(title);
    if (titleBodyChosen(body)) moveTitleEnd(at);
    else {
      // The body's part runs from where the drag began, the browser's selection holding it until the editor reads it.
      takeDomSelection(body.view);
      chooseUpIntoTitle(body, title, at, x);
    }
    return;
  }
  // Below the title the selection goes on into the body, to the pointer.
  if (y <= titleBox.bottom) {
    if (titleBodyChosen(body)) chooseInTitleOnly(placeAt(title.view, x, y) ?? titleEnd(title));
    return;
  }
  if (titleBodyChosen(body)) return;
  takeDomSelection(title.view);
  chooseDownIntoBody(title, body, y < body.view.coordsAtPos(start).top ? start : placeAt(body.view, x, y) ?? start, x);
}

const pointerUp = () => { press = null; };

/** Shift+↓ on the title's last line, or Shift+End on a Mac, takes the selection on into the body. */
function titleKeyDown(event: KeyboardEvent) {
  if (event.defaultPrevented || !event.shiftKey || event.altKey || event.ctrlKey || event.metaKey) return;
  const end = event.key === "End" && mac();
  if (event.key !== "ArrowDown" && !end || !(event.target instanceof Element)) return;
  const field = event.target.closest("[data-page-title-editor]");
  const title = field ? independentTiptapEditor(field) : null, body = field ? pageBodyEditorBeside(field) : null;
  if (!title || !body || titleAbove(body) !== title || imeComposing(title.view) || imeComposing(event)) return;
  takeDomSelection(title.view);
  if (!end && !title.view.endOfTextblock("down")) return;
  const start = bodyStart(body.state.doc);
  if (start === null) return;
  const x = title.view.coordsAtPos(title.state.selection.head).left;
  const head = end ? bodyLast(body.state.doc) ?? start : placeAt(body.view, x, lineMiddle(body.view, start)) ?? start;
  event.preventDefault();
  event.stopPropagation();
  chooseDownIntoBody(title, body, head, x);
}

let listening = 0;
function listen(on: boolean) {
  listening += on ? 1 : -1;
  if (on ? listening !== 1 : listening !== 0) return;
  if (on) {
    document.addEventListener("keydown", titleKeyDown, true);
    document.addEventListener("pointerdown", pointerDown, true);
    document.addEventListener("pointermove", pointerMove, true);
    document.addEventListener("pointerup", pointerUp, true);
  } else {
    document.removeEventListener("keydown", titleKeyDown, true);
    document.removeEventListener("pointerdown", pointerDown, true);
    document.removeEventListener("pointermove", pointerMove, true);
    document.removeEventListener("pointerup", pointerUp, true);
  }
}

export const TitleBodyChoiceKeys = Extension.create({
  name: "titleBodyChoice",
  // Before the body's other keys: Shift+Home on a Mac otherwise chooses to the body's start alone (nativeTiptapLineKeys).
  priority: 1000,
  addProseMirrorPlugins() {
    const editor = this.editor;
    return [new Plugin({
      view: () => {
        listen(true);
        return {
          update: (view) => { if (titleBodyChosen(editor) && !bodyPartHolds(view.state)) clearTitleBodyChoice(); },
          destroy: () => { if (titleBodyChosen(editor)) clearTitleBodyChoice(); listen(false); },
        };
      },
      props: { handleDOMEvents: {
        keydown: (view, event) => {
          if (event.defaultPrevented || imeComposing(view) || imeContinuing(event)) return false;
          // An input method's first letter over them goes into the title where they were.
          if (imeStarting(event)) {
            if (titleBodyChosen(editor)) removeTitleBodyChoice();
            return false;
          }
          const handled = titleBodyChosen(editor) ? chosenKey(editor, event)
            : event.shiftKey && !event.altKey && !event.ctrlKey && !event.metaKey && chooseUp(editor, event);
          if (handled) event.preventDefault();
          return handled;
        },
        // A paste over them goes into the title where they were, as the title takes a paste.
        paste: (_view, event) => {
          const current = titleBodyChosen(editor);
          if (!current || !removeTitleBodyChoice()) return false;
          event.preventDefault();
          current.title.view.someProp("handlePaste", (paste) => paste(current.title.view, event, Slice.empty));
          return true;
        },
        mousedown: (_view, event) => {
          const title = event.button === 0 && !event.shiftKey ? titleAbove(editor) : null;
          if (title) press = { from: "body", title, body: editor };
          return false;
        },
        // The focus gone elsewhere on the page takes the title's part away; another window coming to the front doesn't.
        blur: (view) => {
          if (titleBodyChosen(editor) && view.dom.ownerDocument.hasFocus()) clearTitleBodyChoice();
          return false;
        },
      } },
    })];
  },
});
