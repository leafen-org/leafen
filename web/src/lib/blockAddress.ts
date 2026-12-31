import { pageAddressId } from "@/lib/inlineDatabaseAddress";

/**
 * Block addresses — a page's address at one of its blocks (`#block-<id>`) —
 * in one rule: an address names a block only when the block is on the page
 * it opens and is not that page itself. A full-page database's own block is
 * its page (its ID is the page's, or the address's the page goes by after
 * turning inline and back, pageAddressId), so an address at it opens the
 * page with nothing chosen, as a link to a full-page database opens it, and
 * its own address with its ID after `#`, unchosen (a link block, a mention,
 * and /p/<db>#<db> pressed or loaded alike).
 */

const plainId = (id: string) => id.replaceAll("-", "").toLowerCase();

/** Whether two IDs name the same page or block, written with dashes (`#block-`) or without (Notion's `#<32 hex>`). */
export function sameAddressId(left: string, right: string) {
  return Boolean(left) && plainId(left) === plainId(right);
}

// A block of a duplicated item may have an ID of its item's and its own
// joined by ":", which the anchor writes as %3A (blockAnchor).
const BLOCK_ANCHOR = /^#block-((?:[A-Za-z0-9_:-]|%3A)+)$/iu;
// Notion's form, the block's ID without its dashes, as page Markdown writes a
// block it can't hold (`/p/<page>#<block>`, 2026-11-10).
const NOTION_BLOCK_ANCHOR = /^#([0-9a-f]{32})$/iu;

/** The block an address's block link (`#block-<id>`, or Notion's `#<32 hex>`) names. */
export function blockLinkTarget(hash: string): string | null {
  const own = BLOCK_ANCHOR.exec(hash)?.[1];
  if (own) return decodeURIComponent(own);
  const hex = NOTION_BLOCK_ANCHOR.exec(hash)?.[1]?.toLowerCase();
  return hex ? `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}` : null;
}

/** Whether what a page hangs on is a line, by its block's ID, not a page's title ("title") or a database page's cell ("cell:" and its property). */
export function hangsOnLine(anchor: string) {
  return anchor !== "title" && !anchor.startsWith("cell:") && /^[A-Za-z0-9_:-]+$/u.test(anchor);
}

/** Whether a block ID names the page itself (its own ID, or the address its full-page database goes by). */
export function blockIsPageItself(pageId: string, blockId: string) {
  return sameAddressId(blockId, pageId) || sameAddressId(blockId, pageAddressId(pageId));
}

// A page mention of a comment names it where one of a block names the block, by
// its address on the page: "comment-" and the comment's ID (comment_page_links.go).
const COMMENT_ADDRESS = "comment-";

/** A comment as a page's mention of it names it (TextSpan.blockId). */
export function commentAddress(commentId: string) {
  return COMMENT_ADDRESS + commentId;
}

/** The comment a page's mention names, if it is one of a comment. */
export function mentionedCommentId(blockId: string | null | undefined) {
  return blockId?.startsWith(COMMENT_ADDRESS) ? blockId.slice(COMMENT_ADDRESS.length) || undefined : undefined;
}

/** The comment a page's address names (`#comment-<id>`), as "링크 복사" on it gives. */
export function commentLinkId(hash: string) {
  if (!hash.startsWith(`#${COMMENT_ADDRESS}`)) return undefined;
  try {
    return mentionedCommentId(decodeURIComponent(hash.slice(1)));
  } catch {
    return undefined;
  }
}

/**
 * The anchor a page's address takes for a block on it: `#block-<id>`, none for
 * no block or the page itself; for a comment a mention names, `#comment-<id>`.
 */
export function blockAnchor(pageId: string, blockId: string | null | undefined) {
  if (blockId && mentionedCommentId(blockId)) return `#${encodeURIComponent(blockId)}`;
  return blockId && !blockIsPageItself(pageId, blockId) ? `#block-${encodeURIComponent(blockId)}` : "";
}
