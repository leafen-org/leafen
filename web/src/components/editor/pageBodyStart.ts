import { i18next } from "@/i18n";
import { EDITOR_PASTE_BOUNDS } from "./editorClipboardPolicy";
import { getEditable, placeCaret } from "./focus";
import { parseInternalPastedBlocks, parsePastedHtml, parsePastedMarkdown, type PastedBlock } from "./markdownPaste";
import { admitNativeTiptapClipboard } from "./nativeTiptapPasteBudget";
import { independentTiptapSelection } from "./nativeTiptapFocus";
import { notionCopy, pastesTextOverHtml } from "./pastedHtmlChoice";
import { pasteRefusal } from "./pasteSizeLimit";
import type { ToastAction } from "@/lib/toastStackView";

// What a page's title doesn't keep of a paste (titlePaste.ts) goes to the start
// of the body beside it, whose editor takes it as a paste of its own: its
// history, its saving, also while offline. A body still opening takes it once
// it can; past the wait the title says so, the text still on the clipboard.

const pasteEvent = "leafen:page-body-start-paste";
const WAIT_MS = 5_000;
const RETRY_MS = 100;

type PasteDetail = { pageId: string; blocks: readonly PastedBlock[]; from: Element; titleStep: TitleStep; handled: boolean };
/** What an Undo of the paste (`forward` its Redo) does in the title it came from. */
type TitleStep = (forward: boolean) => void;

/** The window a title or body stands in: a peek, or none (the page itself). */
const windowOf = (element: Element) => element.closest("[data-page-peek],[data-row-peek-panel]");

/**
 * A paste as the body reads one: Leafen's blocks, then HTML its text would
 * lose something of (pastedHtmlChoice.ts), then Markdown. A plain line right
 * after a paragraph or list item is that block's next line.
 */
function pastedBlocks(data: DataTransfer) {
  admitNativeTiptapClipboard(data);
  const internal = parseInternalPastedBlocks(data, EDITOR_PASTE_BOUNDS);
  if (internal.length) return internal;
  const text = data.getData("text/plain"), html = pastesTextOverHtml(data) ? "" : data.getData("text/html");
  const fromHtml = html ? parsePastedHtml(html, EDITOR_PASTE_BOUNDS, text, notionCopy(data)) : [];
  return fromHtml.length ? fromHtml : parsePastedMarkdown(text, EDITOR_PASTE_BOUNDS, { softLineBreaks: true });
}

/**
 * Hands a title's paste to the body of this page, in the window of the title
 * it came from. What goes wrong is said through notify. The clipboard is read
 * here: it can't be read once the paste's event is over. So is the title's
 * caret: the paste's Undo puts it back where it was, what is typed next going
 * on there, and its Redo takes it away again, the blocks chosen as they were.
 */
export function pasteAtBodyStart(pageId: string, data: DataTransfer, from: HTMLElement, notify: (message: string, action?: ToastAction) => void) {
  let blocks: PastedBlock[];
  try { blocks = pastedBlocks(data); }
  catch (error) {
    if (!(error instanceof RangeError)) throw error;
    const { message, action } = pasteRefusal(error);
    notify(message, action);
    return;
  }
  if (!blocks.length) return;
  const caret = independentTiptapSelection(from)?.end ?? "end";
  const titleStep: TitleStep = (forward) => {
    // Drawn again since, its page left and come back to, the title is found by its page.
    const title = from.isConnected ? from : getEditable(`title:${pageId}`), active = document.activeElement;
    if (!forward) { if (title) placeCaret(title, caret); }
    else if (active instanceof HTMLElement && title?.contains(active)) active.blur();
  };
  const started = Date.now();
  const ask = () => {
    const detail: PasteDetail = { pageId, blocks, from, titleStep, handled: false };
    document.dispatchEvent(new CustomEvent<PasteDetail>(pasteEvent, { detail }));
    if (detail.handled) return;
    if (Date.now() - started >= WAIT_MS) notify(i18next.t("syncStatusBadge:status.retryAfterBodySync"));
    else window.setTimeout(ask, RETRY_MS);
  };
  ask();
}

/** Takes the page's pastes while listening; paste answers whether it could, and has the title take its part in the paste's Undo and Redo. */
export function listenForBodyStartPaste(pageId: string, root: () => Element | null,
  paste: (blocks: readonly PastedBlock[], titleStep: TitleStep) => boolean) {
  const listener = (event: Event) => {
    const detail = (event as CustomEvent<PasteDetail>).detail;
    const element = root();
    if (detail.handled || detail.pageId !== pageId || !element || windowOf(element) !== windowOf(detail.from)) return;
    detail.handled = paste(detail.blocks, detail.titleStep);
  };
  document.addEventListener(pasteEvent, listener);
  return () => document.removeEventListener(pasteEvent, listener);
}

const splitEvent = "leafen:page-body-start-split";
/** A title split by Enter: what it was and what it keeps. */
export type TitleSplit = { before: string; after: string };
type SplitDetail = { pageId: string; text: string; title: TitleSplit; from: Element; handled: boolean };

/**
 * A title's Enter in its text: what follows the caret starts a new first line
 * of the body, the caret at its start, and one Undo puts it back in the
 * title. Answers whether a body took it; none open yet
 * leaves it to the title.
 */
export function splitIntoBodyStart(pageId: string, text: string, title: TitleSplit, from: Element) {
  const detail: SplitDetail = { pageId, text, title, from, handled: false };
  document.dispatchEvent(new CustomEvent<SplitDetail>(splitEvent, { detail }));
  return detail.handled;
}

/** Takes the page's title splits while listening; split answers whether it could. */
export function listenForBodyStartSplit(pageId: string, root: () => Element | null, split: (text: string, title: TitleSplit) => boolean) {
  const listener = (event: Event) => {
    const detail = (event as CustomEvent<SplitDetail>).detail;
    const element = root();
    if (detail.handled || detail.pageId !== pageId || !element || windowOf(element) !== windowOf(detail.from)) return;
    detail.handled = split(detail.text, detail.title);
  };
  document.addEventListener(splitEvent, listener);
  return () => document.removeEventListener(splitEvent, listener);
}
