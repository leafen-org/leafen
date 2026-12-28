import { copyTextWithBlocks } from "@/lib/clipboard";
import { clipboardServer } from "@/lib/clipboardServer";
import { copyText } from "@/lib/copyText";
import { packagedComputer } from "@/lib/desktopMenuCommands";
import { newId } from "@/lib/ids";
import { blocksClipboardHtml } from "./blockMarkdown";
import { EDITOR_CLIPBOARD_BOUNDS, EDITOR_MARKDOWN_BOUNDS } from "./editorClipboardPolicy";
import { escapeHtml } from "./richtextHtmlEscaping";

/**
 * Copies a page's link, for "링크 복사": its address as plain text, and the
 * page's name linked to it for other apps' rich text — in the desktop app
 * the address alone. Pasted in a page here it is the address it is, with the
 * choice of what it becomes (PastedLinkMenu), as an address from elsewhere.
 * Returns whether it copied.
 */
export async function copyPageLink(url: string, pageId: string, title: string): Promise<boolean> {
  return copyPage(url, pageId, title, linkShown(url, title));
}

/**
 * Copies a page's link for its keys (⌥⌘L): as "링크 복사" does for other
 * apps, and for a page of this server the page's mention, which goes in where
 * the caret is without asking how; a database opened alone (`kind`) is
 * mentioned as "@" mentions it. Returns whether it copied.
 */
export async function copyPageLinkAsMention(url: string, id: string, title: string, kind: "page" | "database"): Promise<boolean> {
  return copyPage(url, id, title, linkShown(url, title), kind);
}

const linkShown = (url: string, title: string) => packagedComputer() ? null : title.trim() || url;

/**
 * Copies a page's name as a link, for "현재 페이지의 이름 복사" (⌥⌘L): the
 * name linked to the page's address for
 * other apps' rich text, the address as plain text, and the page's mention
 * for a page here. Returns whether it copied.
 */
export async function copyPageName(url: string, pageId: string, title: string): Promise<boolean> {
  return copyPage(url, pageId, title, title);
}

/** Copies a page as a link whose text is `shown`, or as its address alone
 * when `shown` is null, for other apps, and with its mention, which a page
 * here takes in the address's place when `mention` says what it is of (internalBlockPaste.ts). */
async function copyPage(url: string, id: string, title: string, shown: string | null, mention?: "page" | "database"): Promise<boolean> {
  try {
    const copyId = newId();
    const html = shown === null ? undefined
      : blocksClipboardHtml(`<p><a href="${escapeHtml(url)}">${escapeHtml(shown)}</a></p>`, EDITOR_MARKDOWN_BOUNDS, copyId);
    const blocks = [{
      type: "paragraph",
      content: { rich: [mention === "database" ? { text: title, mention, databaseId: id } : { text: title, mention: "page", pageId: id }] },
      plainText: title,
      children: [],
    }];
    // Without HTML the mention rides beside the text alone (internalBlockPaste.ts); on
    // another server the address pastes as one from another app's.
    const data = JSON.stringify({ version: 2, copyId, text: url, blocks, ...(html ? {} : { textOnly: true }), pageLink: true, ...(mention ? { mention: true } : {}), server: clipboardServer() });
    if (await copyTextWithBlocks(url, data, html, EDITOR_CLIPBOARD_BOUNDS)) return true;
  } catch {
    // The address alone, below.
  }
  return copyText(url);
}
