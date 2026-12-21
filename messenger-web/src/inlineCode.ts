// Inline code in the message box, put on and taken off as any other of its
// formats is, as Slack's: what is chosen stays chosen, and with nothing
// chosen what is typed next is code, or code no more. The browser has no
// command of its own for it; its others are used, so ⌘Z takes each back.
import { choose, escapeHTML, lineAt } from "./editing";
import { chosenWords } from "./simpleLink";

// Where the caret stands beside code, and outside it.
const REST = "\u200b";
const KEPT = ["bold", "italic", "underline", "strikeThrough"];

const codeAt = (node: Node | null): HTMLElement | null => (node instanceof Element ? node : (node?.parentElement ?? null))?.closest<HTMLElement>("code") ?? null;

// The thing a text node is in that is moved and gone as one, if any.
const wholeOf = (node: Text) => node.parentElement?.closest<HTMLElement>('[contenteditable="false"]') ?? null;

// The words of the box a range has in it, each text node by itself.
function wordsIn(box: HTMLElement, range: Range): Text[] {
  const walk = document.createTreeWalker(box, NodeFilter.SHOW_TEXT), found: Text[] = [];
  for (let node = walk.nextNode() as Text | null; node; node = walk.nextNode() as Text | null) {
    if (!range.intersectsNode(node)) continue;
    const from = node === range.startContainer ? range.startOffset : 0, to = node === range.endContainer ? range.endOffset : node.length;
    if (node.data.slice(from, to).replaceAll(REST, "")) found.push(node);
  }
  return found;
}

const rangeOf = (from: Node, at: number, to: Node, end: number) => {
  const range = document.createRange();
  range.setStart(from, at);
  range.setEnd(to, end);
  return range;
};

// What else the words are (bold…), which putting code on or off takes from them, put on them again.
const formats = () => KEPT.filter((command) => document.queryCommandState(command));
const keep = (on: string[]) => on.forEach((command) => document.queryCommandState(command) || document.execCommand(command));

// Puts code around what is chosen in one line; the code put in. A link or an emoji in it is its words.
function wrap(box: HTMLElement, range: Range): HTMLElement | null {
  choose(range);
  const on = formats(), words = document.createElement("div");
  words.append(range.cloneContents());
  for (const code of words.querySelectorAll("code")) code.replaceWith(...code.childNodes);
  const inside = words.querySelector("a, img, [contenteditable]") ? escapeHTML(chosenWords()) : words.innerHTML;
  document.execCommand("insertHTML", false, `<code data-now="1">${inside}</code>${REST}`);
  const code = box.querySelector<HTMLElement>("code[data-now]");
  code?.removeAttribute("data-now");
  if (code && on.length > 0) {
    choose(rangeOf(code, 0, code, code.childNodes.length));
    keep(on);
  }
  return code;
}

/** Puts inline code on in the box, or takes it off. */
export function toggleCode(box: HTMLElement): void {
  box.focus();
  const selection = window.getSelection();
  if (!selection?.rangeCount || !box.contains(selection.anchorNode)) return;
  const range = selection.getRangeAt(0);
  if (range.collapsed) return caretCode(range);
  const words = wordsIn(box, range);
  if (words.length === 0) return;
  if (words.every((node) => codeAt(node))) {
    // Taken off alone: what else the words are stays on them.
    const on = formats();
    document.execCommand("removeFormat");
    return keep(on);
  }
  // Each line's words by themselves, the last first: the places before them stay as they are.
  const lines = new Map<Element, Text[]>();
  for (const node of words) {
    let line: Node = node;
    while (line.parentNode !== box) line = line.parentNode!;
    if (line instanceof Element) lines.set(line, [...(lines.get(line) ?? []), node]);
  }
  const { startContainer: from, startOffset: at, endContainer: to, endOffset: end } = range;
  const codes = [...lines.values()].reverse().map((nodes) => {
    const first = nodes[0]!, last = nodes.at(-1)!;
    const line = rangeOf(first, first === from ? at : 0, last, last === to ? end : last.length);
    // A link's chip or an emoji is in it whole.
    const [before, after] = [wholeOf(first), wholeOf(last)];
    if (before) line.setStartBefore(before);
    if (after) line.setEndAfter(after);
    return wrap(box, line);
  });
  const [last, first] = [codes[0], codes.at(-1)];
  if (first && last) choose(rangeOf(first, 0, last, last.childNodes.length));
}

// With nothing chosen: what is typed next is code, or, in code, is code no more.
function caretCode(range: Range): void {
  const code = codeAt(range.startContainer);
  const rest = document.createTextNode(REST);
  if (!code) {
    const made = document.createElement("code");
    made.append(rest);
    range.insertNode(made);
    made.after(document.createTextNode(REST));
  } else {
    // Code goes on after the caret where there was more of it.
    const after = rangeOf(range.startContainer, range.startOffset, code, code.childNodes.length).extractContents();
    code.after(rest);
    if (after.textContent?.replaceAll(REST, "")) {
      const more = code.cloneNode(false) as HTMLElement;
      more.append(after);
      rest.after(more);
    }
    if (!code.textContent?.replaceAll(REST, "")) code.remove();
  }
  choose(rangeOf(rest, 1, rest, 1));
}

/** The box just emptied by a deletion: the browser would go on typing in the looks of the code that is gone, its colour
 * and letters as a font of their own. It forgets them once the caret has been elsewhere, if only for the moment. */
export function plainOnceEmpty(box: HTMLElement): void {
  if (box.textContent?.replaceAll(REST, "") || document.queryCommandValue("foreColor") === getComputedStyle(box).color) return;
  const line = lineAt(box);
  if (!line) return;
  line.replaceChildren(document.createElement("br"));
  choose(rangeOf(box, 0, box, 0));
  choose(rangeOf(line, 0, line, 0));
}
