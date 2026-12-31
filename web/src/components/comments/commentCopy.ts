import { withoutCommentWords } from "@/lib/peopleDirectory";
import type { ClipboardEvent } from "react";
import { copiedLinkWords } from "@/components/editor/addressWords";

/**
 * A comment's words copied: every mention is its words — "@이름", "@오늘", a workspace
 * emoji's name — and a page's or a link's a link to where it leads, their
 * marks kept, so in a page or another comment they paste as words and a
 * link, not as the mentions a page's own text copies (its editor's copy).
 * Its plain text is its words as written, but for a space in an address's
 * (copiedLinkWords), and its HTML keeps their spaces and lines.
 */
export function copyCommentText(event: ClipboardEvent<HTMLElement>) {
  const selection = window.getSelection();
  if (event.defaultPrevented || !selection || selection.isCollapsed || selection.rangeCount !== 1) return;
  const range = selection.getRangeAt(0);
  // A copy running past this comment's words is the browser's.
  if (!event.currentTarget.contains(range.commonAncestorContainer)) return;
  const copied = document.createElement("span");
  copied.style.whiteSpace = "pre-wrap";
  // Words within one link are copied without it: it goes along, as in the browser's own copy.
  const holder = range.commonAncestorContainer, within = (holder instanceof Element ? holder : holder.parentElement)?.closest("a[href]:not([data-mention])");
  const words = within && event.currentTarget.contains(within) ? copied.appendChild(within.cloneNode(false)) : copied;
  words.appendChild(range.cloneContents());
  const mentions = copied.querySelectorAll<HTMLElement>("[data-mention], img[data-inline-custom-emoji]");
  // Links by their address with a space among its words (copiedLinkWords).
  const spaced = [...copied.querySelectorAll("a[href]")].filter((link) => copiedLinkWords(link.textContent ?? "", link.getAttribute("href")) !== link.textContent);
  if (!mentions.length && !spaced.length) return;
  for (const mention of mentions) {
    // One inside a mention already made a link went with it.
    if (copied.contains(mention)) mention.replaceWith(copiedWords(mention));
  }
  event.clipboardData.setData("text/html", copied.outerHTML);
  for (const link of spaced) link.textContent = copiedLinkWords(link.textContent ?? "", link.getAttribute("href"));
  event.clipboardData.setData("text/plain", copied.textContent ?? "");
  event.preventDefault();
}

/** A mention as copied: a link by its title to where it leads, else its words with their marks. */
function copiedWords(mention: HTMLElement): Node {
  if (mention instanceof HTMLImageElement) return document.createTextNode(mention.alt);
  if (mention instanceof HTMLAnchorElement && mention.href) {
    const link = document.createElement("a");
    link.href = mention.href;
    // A link's mention is its page's title, not the site's name drawn before it.
    const text = (mention.querySelector('[data-mention-label="external"]') ?? mention).textContent ?? "";
    link.textContent = withoutCommentWords({ pageId: mention.dataset.pageId, blockId: mention.dataset.mentionBlockId, text }).text;
    return link;
  }
  if (!mention.textContent) return document.createTextNode(mention.querySelector("img[alt]")?.getAttribute("alt") ?? "");
  const words = document.createDocumentFragment();
  words.append(...mention.childNodes);
  return words;
}
