// The message box's lines, as Slack's: the caret's line made a heading,
// quote, code block or list item (or plain again), a divider under it,
// inline code around what is chosen, and the keys that change lines —
// Slack's formatting keys beyond the browser's own ⌘B ⌘I ⌘U, Tab and
// Shift+Tab in a list, and Shift+Enter's next line. The box itself
// (Composer.tsx) says what it holds after each.
import type { KeyboardEvent } from "react";

import { caretInto, ensureLines, escapeHTML, kindOf, lineAt, setIndent, type LineKind } from "./editing";
import { chosenWords } from "./simpleLink";

/** The caret's line made a kind, or back to a plain line when it is one already. */
export function setLineKind(box: HTMLElement, kind: LineKind) {
  box.focus();
  ensureLines(box);
  let line = lineAt(box);
  if (!line) {
    line = document.createElement("div");
    line.append(document.createElement("br"));
    box.append(line);
    caretInto(line);
  }
  line.dataset.kind = kindOf(line) === kind ? "p" : kind;
}

/** A divider under the caret's line, and a plain line after it to go on in. */
export function addDivider(box: HTMLElement) {
  box.focus();
  ensureLines(box);
  const at = lineAt(box);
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

/** Inline code around what is chosen, or an empty one to type into — the
 * HTML the box puts in, none where there is no caret. */
export function inlineCodeHTML(box: HTMLElement): string | null {
  const selection = window.getSelection();
  if (!selection || selection.rangeCount === 0) return null;
  box.focus();
  const chosen = chosenWords();
  return `<code>${chosen ? escapeHTML(chosen) : "​"}</code>​`;
}

/** What the box does with a key that changes its lines, after sending and
 * the suggestions had theirs. */
export function lineKeys(
  event: KeyboardEvent<HTMLDivElement>,
  box: HTMLElement | null,
  o: { format: (command: string) => void; setKind: (kind: LineKind) => void; inlineCode: () => void; kept: () => void },
) {
  // Slack's formatting keys beyond the browser's own ⌘B ⌘I ⌘U.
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
  // Tab puts a list's line a level deeper, Shift+Tab a level back, as
  // Slack's box (eight levels at most).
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
  // Shift+Enter starts the next line: a list's, quote's or code block's
  // next line goes on in its kind (an empty list item ends the list), a
  // heading's is plain, as Slack's box.
  if (event.key === "Enter" && !(event.metaKey || event.ctrlKey)) {
    event.preventDefault();
    ensureLines(box);
    const line = lineAt(box);
    const kind = kindOf(line);
    if (line && (kind === "bullet" || kind === "ordered") && !line.textContent?.replace(/​/g, "")) {
      // An empty item goes a level back; at the first level it ends the list.
      if (Number(line.dataset.indent ?? 0) > 0) setIndent(line, Number(line.dataset.indent) - 1);
      else line.dataset.kind = "p";
      return;
    }
    document.execCommand("insertParagraph");
    const next = lineAt(box);
    if (next && next !== line) {
      next.dataset.kind = kind === "bullet" || kind === "ordered" || kind === "quote" || kind === "pre" ? kind : "p";
      setIndent(next, kind === "bullet" || kind === "ordered" ? Number(line?.dataset.indent ?? 0) : 0);
    }
  }
}
