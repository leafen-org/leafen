import type { TextSpan } from "@/lib/types";
import { EDITOR_PASTE_BOUNDS } from "../editor/editorClipboardPolicy";
import { parseInternalPastedBlocks } from "../editor/internalBlockPaste";
import { pageLinkMention } from "../editor/nativeTiptapClipboard";
import { pastedFieldSpans } from "../editor/pastedLine";
import { pastedAddress } from "../editor/textBlockClipboardModel";
import { titleOnOneLine } from "./titlePaste";

/**
 * What a link pasted alone does in a page's title: `href` links the words
 * chosen there, as a link pasted over a line's words does, and `named` is what
 * goes in at a caret where the copy names a page — its name with the link, no
 * menu. Null for anything else pasted. A title is the page's name in the
 * sidebar, search and mentions, where an address in place of its words showed.
 */
export function titleLinkPaste(data: DataTransfer): { href: string; named: TextSpan[] | null } | null {
  const text = data.getData("text/plain"), address = pastedAddress(text);
  if (address) {
    const page = pageLinkMention(parseInternalPastedBlocks(data, EDITOR_PASTE_BOUNDS));
    const name = titleOnOneLine(page?.[0]?.text ?? "").trim();
    return { href: address.href, named: name ? [{ text: name, link: address.href }] : null };
  }
  // A Markdown link alone, "[words](address)", outside HTML beside it read as its own.
  if (data.getData("text/html")) return null;
  const spans = text ? pastedFieldSpans(text, EDITOR_PASTE_BOUNDS) : null;
  return spans?.length === 1 && spans[0]!.link && spans[0]!.text ? { href: spans[0]!.link, named: null } : null;
}
