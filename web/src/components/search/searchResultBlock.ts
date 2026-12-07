import { blockAnchor } from "@/lib/blockAddress";
import { SEARCH_PAIRED } from "@/lib/textMatch";
import { readSearchKeywords, searchKeywordsHeld, type SearchHit, type SearchKeywords } from "./searchModel";

/**
 * Whether a title holds some of the keywords whole: a phrase, or a word as a
 * word of it — the last typed too, its start alone not — and a word of a
 * script written without spaces anywhere in a run of it, as search reads one.
 */
function titleHoldsSomeWhole(keywords: SearchKeywords, title: string) {
  return keywords.phrases.some((phrase) => searchKeywordsHeld({ phrases: [phrase], words: [] }, title))
    || keywords.words.some((word) => searchKeywordsHeld({ phrases: [], words: [word], whole: !SEARCH_PAIRED.test(word) }, title));
}

/**
 * A result found by a line of its page's body, whose title holds none of the
 * keywords whole, opens at that line's block, chosen, which the server names
 * (workspace_search_block.go), as Notion's opens such a match at "#<block>"
 * with the block chosen (seen 2026-11-11) — a database item's and a
 * template's too, full as its page: Notion's opens an item found by its body
 * at its own address and that block, chosen, whether searched from another
 * page or from its database's table or board with an item open in a side or
 * a center peek (seen 2026-11-22, four times). One whose title holds a
 * keyword opens at its top, nothing chosen, its line holding them all or not;
 * the last word typed held only as the start of a title's word doesn't count,
 * as Notion's (seen 2026-12-05 in Chrome at 1440, pages and database items,
 * from another page by ⌘K and Return or a press, in four tabs at three
 * times: "quorblen mivtarq" and "snarvik gelptho" opened the pages so titled
 * at their tops and "mivtarq" and "gelptho" at their lines; "plomvary
 * truxelk" the item "… plomvary" at its top and "truxelk" at its line;
 * "gelptho snarv" and "truxelk plomv" at their lines, in two tabs). A
 * person's page in People opens as their profile, and a line found in a file
 * block's document opens at that file (hit.file).
 */
export function opensAtBlock(hit: SearchHit, query: string) {
  return !hit.database && !hit.row?.person && !hit.file?.blockId && hit.match === "body" && Boolean(hit.preview)
    && !titleHoldsSomeWhole(readSearchKeywords(query), hit.page.title);
}

/** A result's block as asked: known once found, "" for none (its top). */
export type SearchBlockRead = { found?: string; reading: Promise<string> };

/** A result that opens at its page's top. */
export const SEARCH_PAGE_TOP: SearchBlockRead = { found: "", reading: Promise.resolve("") };

/** The address's part that opens a page at a block, none for its top or the page itself (blockAddress.ts). */
export function searchBlockAnchor(pageId: string, blockId: string) {
  return blockAnchor(pageId, blockId);
}

/**
 * Opens a result at its line's block: now when it is known, else once it is
 * — unless the reader went elsewhere meanwhile (a new tab opens it anyway).
 */
export function openAtSearchBlock(block: SearchBlockRead, newTab: boolean, open: (blockId: string) => void) {
  if (block.found !== undefined) {
    open(block.found);
    return;
  }
  const from = window.location.href;
  void block.reading.then((blockId) => {
    if (newTab || window.location.href === from) open(blockId);
  });
}
