// The message box's lines: the caret's line made a heading, quote, code block
// or list item (or plain again), a divider under it, and the keys that change
// lines — the formatting keys beyond the browser's own ⌘B ⌘I ⌘U, Tab and
// Shift+Tab in a list, and Shift+Enter's next line. The box itself
// (Composer.tsx) says what it holds after each.
import { keyboardAnew } from "@leafen/shared-web/keyboardAnew";
import type { KeyboardEvent } from "react";

import { caretInto, ensureLines, kindOf, lineAt, removeWholeBefore, setIndent, setKindOf, type LineKind } from "./editing";
import { ownLine } from "./lineBreaks";
import { plainAtStart } from "./lineMarks";

/** The caret's line made a kind, or back to a plain line when it is one already. */
export function setLineKind(box: HTMLElement, kind: LineKind) {
  box.focus();
  ensureLines(box);
  let line = ownLine(box);
  if (!line) {
    line = document.createElement("div");
    line.append(document.createElement("br"));
    box.append(line);
    caretInto(line);
  }
  setKindOf(line, kindOf(line) === kind ? "p" : kind);
}

/** A divider under the caret's line, and a plain line after it to go on in. */
export function addDivider(box: HTMLElement) {
  box.focus();
  ensureLines(box);
  const at = ownLine(box);
  const rule = document.createElement("div");
  rule.dataset.kind = "divider";
  rule.contentEditable = "false";
  const next = document.createElement("div");
  next.dataset.kind = "p";
  next.append(document.createElement("br"));
  if (at) at.after(rule, next);
  else box.append(rule, next);
  caretInto(next);
}

type LineTools = { format: (command: string) => void; setKind: (kind: LineKind) => void; inlineCode: () => void; kept: () => void };

/** What the box does with a key that changes its lines, after sending and
 * the suggestions had theirs. A key the box answers itself (a phone's return
 * as a new line, a list's next item, a whole name taken away) changes the
 * words before the caret where the phone's keyboard doesn't hear of it: it is
 * told, or its next key goes on from the syllable before and takes the new
 * line away (하나, return, 둘 came out as 하나나둘). */
export function lineKeys(event: KeyboardEvent<HTMLDivElement>, box: HTMLElement | null, o: LineTools) {
  answerKey(event, box, o);
  if (event.nativeEvent.defaultPrevented) keyboardAnew(box);
}

function answerKey(event: KeyboardEvent<HTMLDivElement>, box: HTMLElement | null, o: LineTools) {
  // The formatting keys beyond the browser's own ⌘B ⌘I ⌘U.
  if ((event.metaKey || event.ctrlKey) && event.shiftKey) {
    const keyed: Record<string, () => void> = event.altKey
      ? { KeyC: () => o.setKind("pre") }
      : { KeyX: () => o.format("strikeThrough"), KeyC: o.inlineCode, Digit8: () => o.setKind("bullet"), Digit7: () => o.setKind("ordered"), Digit9: () => o.setKind("quote") };
    const run = keyed[event.code];
    if (run) {
      event.preventDefault();
      run();
      return;
    }
  }
  if (!box) return;
  if (event.key === "Backspace" && !(event.metaKey || event.ctrlKey || event.altKey) && (removeWholeBefore(box) || plainAtStart(box))) {
    event.preventDefault();
    o.kept();
    return;
  }
  // Tab puts a list's line a level deeper, Shift+Tab a level back (eight levels
  // at most).
  if (event.key === "Tab") {
    const line = lineAt(box);
    const kind = kindOf(line);
    if (line && (kind === "bullet" || kind === "ordered")) {
      event.preventDefault();
      setIndent(line, Number(line.dataset.indent ?? 0) + (event.shiftKey ? -1 : 1));
      o.kept();
      return;
    }
  }
  // Shift+Enter (⌥Enter too) starts the next line: a list's, quote's or code block's
  // next line goes on in its kind (an empty list item ends the list), a
  // heading's is plain. In a plain, quote or code line, that is the browser's
  // own line break, and the box is left as it is under the key (lineBreaks.ts).
  if (event.key === "Enter" && !(event.metaKey || event.ctrlKey)) {
    // ⌥Enter is Shift+Enter's, the browser's own line break put in as its is.
    const at = event.shiftKey || event.altKey ? lineAt(box) : null;
    if (at && ["p", "quote", "pre"].includes(kindOf(at))) return void (!event.shiftKey && (event.preventDefault(), document.execCommand("insertLineBreak")));
    event.preventDefault();
    ensureLines(box);
    const line = lineAt(box);
    const kind = kindOf(line);
    if (line && (kind === "bullet" || kind === "ordered") && !line.textContent?.replace(/​/g, "")) {
      // An empty item goes a level back; at the first level it ends the list.
      if (Number(line.dataset.indent ?? 0) > 0) setIndent(line, Number(line.dataset.indent) - 1);
      else setKindOf(line, "p");
      return;
    }
    document.execCommand("insertParagraph");
    const next = lineAt(box);
    if (next && next !== line) {
      const goesOn = kind === "bullet" || kind === "ordered" || kind === "quote" || kind === "pre" ? kind : "p";
      setKindOf(next, goesOn, Boolean(line?.dataset.quoted) && goesOn === kind);
      setIndent(next, kind === "bullet" || kind === "ordered" ? Number(line?.dataset.indent ?? 0) : 0);
    }
  }
}
