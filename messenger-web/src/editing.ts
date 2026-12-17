// The message box's editing: its lines (one <div> a line, its kind in
// data-kind) and the caret among them. Composer.tsx uses these.
import { prefNow } from "./myPrefs";

// Selects the `length` characters before the caret in its text node, for
// the next command to replace; false when the caret isn't in one.
export function selectBefore(box: HTMLElement, length: number): boolean {
  const selection = window.getSelection();
  const node = selection?.anchorNode;
  if (!selection || !node || node.nodeType !== Node.TEXT_NODE || !box.contains(node) || selection.anchorOffset < length) return false;
  const range = document.createRange();
  range.setStart(node, selection.anchorOffset - length);
  range.setEnd(node, selection.anchorOffset);
  selection.removeAllRanges();
  selection.addRange(range);
  return true;
}

// The box holds one <div> a line, its kind in data-kind: p (plain), h1–h3,
// quote, pre (code block), bullet, ordered, divider. A line's kind is what
// the paragraph menu and the quote, code block and list tools set; lines of
// one kind side by side become one block when sent (richtext.ts).
export type LineKind = "p" | "h1" | "h2" | "h3" | "quote" | "pre" | "bullet" | "ordered" | "divider";

// Every top-level run of words in the box put in a line of its own, the
// caret kept where it was; an empty box gets one empty plain line.
export function ensureLines(box: HTMLElement) {
  if (!box.textContent && !box.querySelector("div")) {
    box.innerHTML = '<div data-kind="p"><br></div>';
    caretInto(box.firstChild as HTMLElement);
    return;
  }
  const selection = window.getSelection();
  const anchor = selection?.anchorNode;
  const offset = selection?.anchorOffset ?? 0;
  let moved = false;
  let run: Node[] = [];
  const wrap = (before: Node | null) => {
    if (run.length === 0) return;
    const line = document.createElement("div");
    line.dataset.kind = "p";
    box.insertBefore(line, before);
    line.append(...run);
    run = [];
    moved = true;
  };
  for (const child of [...box.childNodes]) {
    if (child instanceof HTMLElement && child.tagName === "DIV") wrap(child);
    else run.push(child);
  }
  wrap(null);
  if (moved && anchor && anchor !== box && box.contains(anchor)) {
    const range = document.createRange();
    range.setStart(anchor, Math.min(offset, anchor.nodeType === Node.TEXT_NODE ? (anchor.textContent ?? "").length : anchor.childNodes.length));
    range.collapse(true);
    selection?.removeAllRanges();
    selection?.addRange(range);
  }
}

// A list line's level (0 to 8): data-indent for the rich text, --indent
// for its place in the box.
export function setIndent(line: HTMLElement, level: number) {
  const indent = Math.max(0, Math.min(8, level));
  if (indent) {
    line.dataset.indent = String(indent);
    line.style.setProperty("--indent", String(indent));
  } else {
    delete line.dataset.indent;
    line.style.removeProperty("--indent");
  }
}

// The line the caret is in.
export function lineAt(box: HTMLElement): HTMLElement | null {
  let node: Node | null | undefined = window.getSelection()?.anchorNode;
  if (node === box) node = box.childNodes[Math.min(window.getSelection()?.anchorOffset ?? 0, box.childNodes.length - 1)];
  while (node && node.parentNode !== box) node = node.parentNode;
  return node instanceof HTMLElement ? node : null;
}

export function kindOf(line: HTMLElement | null): LineKind {
  return (line?.dataset.kind as LineKind | undefined) ?? "p";
}

export function caretInto(line: HTMLElement, atEnd = true) {
  const range = document.createRange();
  range.selectNodeContents(line);
  range.collapse(!atEnd);
  // Before a line's closing <br>, never after it: a Korean, Chinese or
  // Japanese word begun after it is ended half made as the browser takes
  // the <br> away (안녕 coming out as ㅇ안녕).
  if (atEnd && line.lastChild instanceof HTMLBRElement) {
    range.setStartBefore(line.lastChild);
    range.collapse(true);
  }
  window.getSelection()?.removeAllRanges();
  window.getSelection()?.addRange(range);
}

// The kind of the line the caret is in ("p" when the box is empty).
export function blockAt(box: HTMLElement): LineKind {
  return kindOf(lineAt(box));
}

export function escapeHTML(text: string): string {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

export const MARKS: Record<string, string> = { "*": "b", _: "i", "~": "s", "`": "code" };

/** The picture of an emoji of the workspace's own, in the box. */
export function emojiPicture(name: string, address: string): HTMLImageElement {
  const picture = document.createElement("img");
  picture.className = "m-own-emoji";
  picture.src = address;
  picture.alt = `:${name}:`;
  return picture;
}

/** An emoji put where the caret is, the caret after it. */
export function insertEmoji(char: string, name: string, picture?: string) {
  const emoji = document.createElement("span");
  emoji.dataset.emoji = name;
  emoji.contentEditable = "false";
  if (picture) emoji.append(emojiPicture(name, picture));
  else emoji.textContent = char;
  insertWhole(emoji);
}

/** A thing that is moved and gone as one (an emoji, a value's chip), or its
 * HTML, put where the caret is (in place of what is chosen), the caret after
 * it on the same line — where the browser's own insertHTML begins another. */
export function insertWhole(thing: HTMLElement | string) {
  const selection = window.getSelection();
  if (!selection || selection.rangeCount === 0) return;
  const range = selection.getRangeAt(0);
  range.deleteContents();
  const after = document.createTextNode("\u200b");
  range.insertNode(after);
  range.insertNode(typeof thing === "string" ? range.createContextualFragment(thing) : thing);
  const caret = document.createRange();
  caret.setStart(after, 1);
  caret.collapse(true);
  selection.removeAllRanges();
  selection.addRange(caret);
}

/** The text before the caret in an editable box. */
export function textBeforeCaret(box: HTMLElement): string {
  const selection = window.getSelection();
  if (!selection || selection.rangeCount === 0 || !box.contains(selection.anchorNode)) return box.innerText;
  const range = selection.getRangeAt(0).cloneRange();
  range.setStart(box, 0);
  return range.toString();
}

// As the closing mark of *bold*, _italic_, ~struck~ or `code` is typed,
// the words between take that style and the marks go, as in Slack.
export function markdown(box: HTMLElement) {
  const selection = window.getSelection();
  const node = selection?.anchorNode;
  if (!selection || !node || node.nodeType !== Node.TEXT_NODE || blockAt(box) === "pre") return;
  ensureLines(box);
  if (node.parentElement?.closest("code")) return;
  const before = (node.textContent ?? "").slice(0, selection.anchorOffset);
  const match = /(^|[\s\u200b])([*_~`])([^*_~`\s](?:[^*_~`]*[^*_~`\s])?)\2$/.exec(before);
  if (!match) return;
  if (!selectBefore(box, match[2].length * 2 + match[3].length)) return;
  const tag = MARKS[match[2]];
  document.execCommand("insertHTML", false, `<${tag}>${escapeHTML(match[3])}</${tag}>\u200b`);
}

/** What ↑ in a message field does, as the reader chose (환경설정 › 접근성):
 * from an empty field, to the message list (false) or to editing their last
 * message (true); "list", from the field's start too; ⌘↑ always edits. null
 * where it is the field's own. */
export function upFromField(event: { key: string; shiftKey: boolean; altKey: boolean; metaKey: boolean; ctrlKey: boolean }, filled: boolean, box: HTMLElement | null): boolean | null {
  if (event.key !== "ArrowUp" || event.shiftKey || event.altKey) return null;
  const command = event.metaKey || event.ctrlKey;
  const chosen = prefNow("empty_up");
  if (!filled) return command || chosen === "edit";
  if (chosen !== "list" || command || !box) return null;
  // At the field's very start, nothing before the caret.
  const selection = window.getSelection();
  const range = selection && selection.rangeCount > 0 ? selection.getRangeAt(0) : null;
  if (!range || !range.collapsed || !box.contains(range.startContainer)) return null;
  const before = document.createRange();
  before.selectNodeContents(box);
  before.setEnd(range.startContainer, range.startOffset);
  return before.toString().replace(/\u200b/g, "") === "" ? false : null;
}
