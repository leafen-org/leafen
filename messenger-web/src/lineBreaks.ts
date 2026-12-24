// What a browser does to the box's lines on its own. Its line breaks: Shift+Enter in
// a plain, quote or code line is left to the browser, which breaks the line
// where it is (a <br>, or a "\n" in the words where they keep their spaces)
// rather than beginning another: changing the box's lines under a key leaves
// an input method a step behind, and the first letter typed next is lost.
// What the box sends takes such a break as a new line of the same kind, as it
// does two lines of one kind side by side (richtext.ts); what is done to "the
// caret's line" first makes each part of it a line of its own. And a line it
// takes away under an input method's word, put back in its kind.
import { caretInto, choose, kindOf, lineAt, setIndent, setKindOf } from "./editing";

/** A break the browser put in a line: a <br> that does not just hold the
 * line's end open (the line's last), or a "\n" in its words. */
function isBreak(node: Node, line: Node): boolean {
  if (node instanceof HTMLBRElement) return Boolean(node.nextSibling) || node.parentNode !== line;
  return node.nodeType === Node.TEXT_NODE && (node.textContent ?? "").includes("\n");
}

function nodesIn(root: Node): Node[] {
  const out: Node[] = [];
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) out.push(node);
  return out;
}

const empty = (line: HTMLElement) => !line.textContent && !line.querySelector("br, img, [contenteditable='false']");

/** The caret's line on its own: a line with breaks in it made a line of the
 * same kind for each part, the caret in the one it was in. */
export function ownLine(box: HTMLElement): HTMLElement | null {
  const line = lineAt(box);
  if (!line || !nodesIn(line).some((node) => isBreak(node, line))) return line;
  // Each "\n" a text of its own; the caret, a live range, stays with its words.
  for (const node of nodesIn(line)) {
    if (!(node instanceof Text)) continue;
    let rest = node;
    for (let at = rest.data.indexOf("\n"); at >= 0 && rest.data.length > 1; at = rest.data.indexOf("\n")) {
      rest = rest.splitText(at > 0 ? at : 1);
    }
  }
  const breaks = nodesIn(line).filter((node) => isBreak(node, line));
  // Where the caret is: in words, just before or after a break, before a node, or at the line's end.
  const selection = window.getSelection();
  const anchor = selection?.anchorNode ?? null;
  const offset = selection?.anchorOffset ?? 0;
  const before = anchor && anchor.nodeType !== Node.TEXT_NODE ? (anchor.childNodes[offset] ?? null) : null;
  const atBreak = anchor ? breaks.indexOf(before ?? anchor) : -1;
  const afterBreak = atBreak >= 0 && !before && offset > 0;
  const lines = [line];
  for (const brk of [...breaks].reverse()) {
    const rest = document.createRange();
    rest.setStartAfter(brk);
    rest.setEnd(line, line.childNodes.length);
    const next = line.cloneNode(false) as HTMLElement;
    next.append(rest.extractContents());
    brk.parentNode?.removeChild(brk);
    if (empty(next)) next.replaceChildren(document.createElement("br"));
    line.after(next);
    lines.splice(1, 0, next);
  }
  if (empty(line)) line.replaceChildren(document.createElement("br"));
  const range = document.createRange();
  if (atBreak >= 0) caretInto(lines[afterBreak ? atBreak + 1 : atBreak]!, !afterBreak);
  else if (before && box.contains(before)) {
    range.setStartBefore(before);
    choose(range);
  } else if (anchor === line || !anchor || !box.contains(anchor)) caretInto(lines[lines.length - 1]!);
  else {
    range.setStart(anchor, Math.min(offset, anchor.nodeType === Node.TEXT_NODE ? (anchor.textContent ?? "").length : anchor.childNodes.length));
    choose(range);
  }
  return lineAt(box);
}

/** The box's lines as a word is begun in it, the caret's first. */
export function linesAtWord(box: HTMLElement | null): HTMLElement[] {
  const line = box && lineAt(box);
  return line ? [line, ...([...box.children] as HTMLElement[])] : [];
}

/** WebKit takes away a line that held nothing but a word as the word is
 * done, its letters left beside the lines for the box to put in a plain line
 * of their own (ensureLines): that new line made a line of the kind the word
 * was begun in — a list item stays one. */
export function lineAfterWord(box: HTMLElement, lines: HTMLElement[]) {
  const [began, ...before] = lines;
  if (!began || began.isConnected || kindOf(began) === "p") return;
  const line = lineAt(box);
  if (!line || before.includes(line) || kindOf(line) !== "p") return;
  setKindOf(line, kindOf(began), Boolean(began.dataset.quoted));
  setIndent(line, Number(began.dataset.indent ?? 0));
}
