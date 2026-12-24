// The marks a line is begun with, turned into what they say as they are
// typed: "> " a quote (from its ">" on), "- " and "* " a list, "1. " and
// "1) " a numbered one, "# " to "### " a heading, "--- " a divider, and the
// third "`" a block of code — under the line where words come before it, and
// in a block of code its end, a plain line under it. They count at a line's
// start, before the words it has too; in a quote a list's alone, inside the
// quote, and in a list or code none is more than what was typed. The step
// back (⌘Z) right after gives back the letters typed.
import type { KeyboardEvent } from "react";

import { addDivider } from "./composerLines";
import { caretInto, ensureLines, kindOf, lineAt, selectBefore, setIndent, setKindOf, wordsWithBreaks, type LineKind } from "./editing";
import { ownLine } from "./lineBreaks";

const MARKED: [RegExp, LineKind][] = [
  [/^>$/, "quote"],
  [/^[-*] $/, "bullet"],
  [/^1[.)] $/, "ordered"],
  [/^# $/, "h1"],
  [/^## $/, "h2"],
  [/^### $/, "h3"],
  // Two dashes may be one long dash by now (composeTyping.ts).
  [/^(?:---|—-) $/, "divider"],
  [/^```$/, "pre"],
];

// The mark just made, until something else is typed: what takes the lines
// back to how they were, before the letters are.
let made: { box: HTMLElement; back: () => void; steps: number } | null = null;
// While a mark is being made, what the browser tells of its steps isn't typing.
let making = false;

/** The words before the caret in its own line, as it shows. */
function before(box: HTMLElement): string {
  const selection = window.getSelection();
  const line = lineAt(box);
  if (!line || !selection?.isCollapsed || !selection.anchorNode || !line.contains(selection.anchorNode)) return "";
  const range = document.createRange();
  range.setStart(line, 0);
  range.setEnd(selection.anchorNode, selection.anchorOffset);
  return (wordsWithBreaks(range.cloneContents()).split("\n").pop() ?? "").replace(/\u200b/g, "");
}

/** What is typed before the caret taken away; whether it was. */
function takeAway(box: HTMLElement, length: number): boolean {
  const selection = window.getSelection();
  if (!selection) return false;
  if (!selectBefore(box, length)) for (let at = 0; at < length; at++) selection.modify("extend", "backward", "character");
  return document.execCommand("delete");
}

/** What was typed looked at for a mark that ends with it; whether one was made. */
export function lineMark(box: HTMLElement, input: InputEvent | undefined): boolean {
  if (making) return false;
  made = null;
  if (input && !/^insert(?:Text|CompositionText)$/.test(input.inputType)) return false;
  if (window.getSelection()?.anchorNode?.parentElement?.closest("code")) return false;
  const typed = before(box);
  const from = kindOf(lineAt(box));
  const under = typed.endsWith("```") && (from === "pre" || (from === "p" && typed !== "```"));
  const kind = under ? "pre" : MARKED.find(([mark]) => mark.test(typed))?.[1];
  if (!kind || from === "bullet" || from === "ordered" || from === "divider" || (from === "pre" && !under)) return false;
  if (from === "quote" && kind !== "bullet" && kind !== "ordered") return false;
  making = true;
  try {
    ensureLines(box);
    const line = ownLine(box);
    if (!line || !takeAway(box, under ? 3 : typed.length)) return false;
    if (under) endInCode(box, line, from);
    else if (kind === "divider") divide(box, line);
    else {
      setKindOf(line, kind, from === "quote");
      made = { box, steps: 1, back: () => setKindOf(line, from) };
    }
    return true;
  } finally {
    making = false;
  }
}

// "```" after words: a block of code under them; in a block of code its end, a plain line under it.
function endInCode(box: HTMLElement, line: HTMLElement, from: LineKind) {
  document.execCommand("insertParagraph");
  const next = lineAt(box);
  if (!next || next === line) return;
  line.dataset.kind = from;
  next.dataset.kind = from === "pre" ? "p" : "pre";
  made = { box, steps: 2, back: () => (next.dataset.kind = from) };
}

// A divider in the line's place, or over the words the line has.
function divide(box: HTMLElement, line: HTMLElement) {
  if (line.textContent?.replace(/\u200b/g, "")) {
    const rule = document.createElement("div");
    rule.dataset.kind = "divider";
    rule.contentEditable = "false";
    line.before(rule);
    made = { box, steps: 1, back: () => rule.remove() };
    return;
  }
  addDivider(box);
  const rule = line.nextElementSibling;
  const next = rule?.nextElementSibling;
  line.remove();
  made = {
    box, steps: 1, back: () => {
      rule?.before(line);
      rule?.remove();
      next?.remove();
      caretInto(line);
    },
  };
}

/** ⌘Z right after a mark was made: the letters typed are back; whether they are. */
export function undoneMark(event: KeyboardEvent, box: HTMLElement | null): boolean {
  if (!made || made.box !== box || !(event.metaKey || event.ctrlKey) || event.shiftKey || event.altKey || (event.code !== "KeyZ" && event.key !== "z")) return false;
  const { back, steps } = made;
  event.preventDefault();
  making = true;
  back();
  for (let step = 0; step < steps; step++) document.execCommand("undo");
  // The letters back are chosen, as they were to be taken away: the caret goes after them.
  window.getSelection()?.collapseToEnd();
  making = false;
  made = null;
  return true;
}

/** Backspace at the start of a quote's or a list's line, or of a heading or
 * code that holds nothing: a plain line, its words kept; whether it was one. */
export function plainAtStart(box: HTMLElement): boolean {
  const line = lineAt(box);
  const kind = kindOf(line);
  const selection = window.getSelection();
  if (!line || kind === "p" || kind === "divider" || !selection?.isCollapsed || !selection.anchorNode || !line.contains(selection.anchorNode)) return false;
  if (line.textContent?.replace(/\u200b/g, "") && kind !== "quote" && kind !== "bullet" && kind !== "ordered") return false;
  const range = document.createRange();
  range.setStart(line, 0);
  range.setEnd(selection.anchorNode, selection.anchorOffset);
  if (wordsWithBreaks(range.cloneContents()).replace(/\u200b/g, "")) return false;
  setKindOf(line, "p");
  setIndent(line, 0);
  return true;
}
