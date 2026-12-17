import { commentPlacesDrawn } from "@/lib/pagePlacesDrawn";
import { caretBesideLine } from "./caretBesideLine";

// The caret crosses between a page's title and its body by line, keeping
// where it stands across: ↓ on the title's
// last line goes to the body's first line under the caret, a title that
// wraps going down its own lines first, and ↑ on the body's first line goes
// to the title's last line above it — at the end of a shorter line, the
// line's end.

type Box = { left: number; top: number; bottom: number };

/** The box of a collapsed range, or of what it stands beside when it has none (an empty line). */
function rangeBox(range: Range): Box | null {
  const rects = range.getClientRects();
  const rect = rects.length ? rects[rects.length - 1] : range.getBoundingClientRect();
  if (rect.height) return rect;
  const host = range.startContainer instanceof Element ? range.startContainer : range.startContainer.parentElement;
  const box = host?.getBoundingClientRect();
  return box?.height ? { left: rect.left || box.left, top: box.top, bottom: box.bottom } : null;
}

/** Where the caret stands in `field`, when it is in it and holds no selection. */
function caretIn(field: HTMLElement): Box | null {
  const selection = field.ownerDocument.getSelection();
  if (!selection?.rangeCount || !selection.isCollapsed || !field.contains(selection.anchorNode)) return null;
  return rangeBox(selection.getRangeAt(0));
}

/**
 * A field's first or last line, from where its text starts or ends: a range
 * at the field's own edge has no box of its own, and the field's whole box
 * stood for that line (a title wrapped onto three lines went to the body
 * from its first).
 */
function lineOf(field: HTMLElement, edge: "first" | "last"): Box | null {
  const walker = field.ownerDocument.createTreeWalker(field, NodeFilter.SHOW_TEXT);
  let text: Text | null = null;
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (!(node as Text).length) continue;
    text = node as Text;
    if (edge === "first") break;
  }
  const range = field.ownerDocument.createRange();
  if (text) range.setStart(text, edge === "first" ? 0 : text.length);
  else range.selectNodeContents(field);
  range.collapse(true);
  return rangeBox(range);
}

/**
 * The body's first line that takes text, of the page whose title this is:
 * the line, `undefined` for a body holding blocks of which none takes text
 * (pictures, videos, files alone), null for a body with no block yet.
 */
function bodyFirstField(title: HTMLElement, pageId: string): HTMLElement | null | undefined {
  const selector = `[data-editor-page="${CSS.escape(pageId)}"]`;
  const takes = (candidate: HTMLElement) => candidate.isContentEditable && candidate.getClientRects().length > 0;
  for (let around = title.parentElement; around; around = around.parentElement) {
    const body = around.querySelector(selector);
    if (!body) continue;
    // Its first line takes text as a rule: the lines of a page of 30,000 were
    // all gathered only for the first to be taken, some 25 ms at CPU ×2.
    const first = body.querySelector<HTMLElement>("[data-rt-editable]");
    const field = first && takes(first) ? first : [...body.querySelectorAll<HTMLElement>("[data-rt-editable]")].find(takes);
    return field ?? (body.querySelector("[data-block-id]") ? undefined : null);
  }
  return null;
}

/**
 * The field for a new comment between the page's title and its body — a
 * database page's "댓글 추가", always open — when the page shows one: the
 * one nearest the title, in a place drawn for the page's discussion
 * (pagePlacesDrawn.ts).
 */
function titleCommentField(title: HTMLElement, pageId: string): HTMLElement | null {
  const host = `page-comments-inline-${pageId}`;
  const fields = commentPlacesDrawn().filter((place) => place.id === host || place.id.startsWith(`${host}-`))
    .map((place) => place.querySelector<HTMLElement>('[data-comments-composer] [contenteditable="true"]'))
    .filter((field): field is HTMLElement => field !== null);
  for (let around = title.parentElement; around; around = around.parentElement) {
    const within = around;
    const field = fields.filter((candidate) => within.contains(candidate))
      .reduce<HTMLElement | null>((first, candidate) => (!first || candidate.compareDocumentPosition(first) & Node.DOCUMENT_POSITION_FOLLOWING ? candidate : first), null);
    if (field) return field.getClientRects().length > 0 ? field : null;
  }
  return null;
}

/** The caret at the end of what a comment field holds. */
function caretToCommentField(field: HTMLElement): true {
  field.focus({ preventScroll: true });
  const selection = field.ownerDocument.getSelection();
  const range = field.ownerDocument.createRange();
  range.selectNodeContents(field);
  range.collapse(false);
  selection?.removeAllRanges();
  selection?.addRange(range);
  field.scrollIntoView({ block: "nearest" });
  return true;
}

/**
 * ↑ on the body's first line, its page showing a comment field under its
 * title: the caret goes to that field, as on a database page, and true;
 * false when there is none.
 */
export function caretUpToTitleComment(title: HTMLElement, pageId: string): boolean {
  const field = titleCommentField(title, pageId);
  return field ? caretToCommentField(field) : false;
}

/**
 * ↓ in a page's title: on its last line the caret goes to the body's first
 * line under it — or first to the comment field between them, a database
 * page's "댓글 추가" — and true; elsewhere the
 * title's own lines take it (false), and so do they over a body whose blocks
 * take no text, as a picture or a video alone, no line made before them.
 * `null` when it is on the last line and the body has no block yet.
 */
export function caretDownFromTitle(title: HTMLElement, pageId: string): boolean | null {
  const caret = caretIn(title), last = lineOf(title, "last");
  if (!caret || !last) return false;
  if ((caret.top + caret.bottom) / 2 < last.top) return false;
  const comment = titleCommentField(title, pageId);
  if (comment) return caretToCommentField(comment);
  const field = bodyFirstField(title, pageId);
  if (field === undefined) return false;
  const first = field && lineOf(field, "first");
  if (!field || !first) return null;
  return caretBesideLine(field, { x: caret.left, y: (first.top + first.bottom) / 2 }) || null;
}

/** Whether the caret stands on the title's last line, where ↓ leaves the title. */
export function caretOnTitleLastLine(title: HTMLElement): boolean {
  const caret = caretIn(title), last = lineOf(title, "last");
  return Boolean(caret && last && (caret.top + caret.bottom) / 2 >= last.top);
}

/** ↑ on the body's first line: the caret goes to the title's last line, above where it stood. */
export function caretUpToTitle(title: HTMLElement, x: number): boolean {
  const last = lineOf(title, "last");
  return last ? caretBesideLine(title, { x, y: (last.top + last.bottom) / 2 }) : false;
}
