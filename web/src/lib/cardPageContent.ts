import { createContext, useContext } from "react";
import { readDatabaseRowPage } from "@/databaseRowPageApi";
import type { DatabaseRowPageBodyBlock } from "@/databaseRowPageWire.generated";
import { feedPostBlockText } from "@/lib/feedPostService";
import { nativeWorkspaceFileLocator } from "@/lib/workspaceFileTransport";
import type { Session } from "@/types";

const CACHED_PAGES = 300;
const PARALLEL_READS = 4;

/** What a card's "페이지 콘텐츠" draws: nothing, a picture across it, one block's own line, or the page's first lines. */
export type CardPreviewLine =
  | { image: string }
  | { block: DatabaseRowPageBodyBlock }
  | { blocks: readonly DatabaseRowPageBodyBlock[] }
  | null;

/** The most lines a card's page_content draws, so a card stays a preview. */
const PAGE_PREVIEW_LINES = 6;

/**
 * The first blocks a card's "페이지 콘텐츠" draws: a line of words — text, a
 * heading, a list item, a to-do, a toggle, a quote, a callout — or a link to
 * a page, in a gallery's cards and a board's alike. A picture is drawn across the preview
 * (cardPreviewLine); anything else first — code, an equation, a table, a
 * bookmark, an embed, a file, a video, an audio, a PDF, a table of contents,
 * a breadcrumb, columns, a synced block, a database, a divider — draws
 * nothing, even with words in it or after it.
 */
const CARD_LINE_BLOCK_TYPES: ReadonlySet<string> = new Set([
  "paragraph",
  "heading_1", "heading_2", "heading_3", "heading_4",
  "toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4",
  "bulleted_list_item", "numbered_list_item", "to_do", "toggle", "quote", "callout",
  "child_page", "link_to_page",
]);

/**
 * A card's "페이지 콘텐츠" is its page's first block alone, as its setting
 * says, in gallery cards of every size and board cards: its own line without what is
 * inside it (a toggle's, a list item's, a quote's or a callout's lines left
 * out), a picture across the whole preview, and nothing for a first block of
 * another kind (CARD_LINE_BLOCK_TYPES), an empty line or a callout with no
 * words — the lines after it never. A callout's words are its first line
 * (one made on screen or imported keeps them there,
 * notionImportCalloutFirstLine), read with it.
 */
export function cardPreviewLine(blocks: readonly DatabaseRowPageBodyBlock[]): CardPreviewLine {
  const first = blocks.find((block) => !block.parentId);
  if (!first) return null;
  if (first.type === "image") {
    const image = pictureOf(first);
    return image ? { image } : null;
  }
  if (!CARD_LINE_BLOCK_TYPES.has(first.type)) return null;
  if (first.type === "callout" && !feedPostBlockText(first).trim()) {
    const line = blocks.find((block) => block.parentId === first.id);
    const words = line ? feedPostBlockText(line) : "";
    return line && words.trim() ? { block: { ...first, content: { ...first.content, rich: line.content.rich, text: words } } } : null;
  }
  if (first.type === "paragraph" && !feedPostBlockText(first).trim()) return null;
  return { block: first };
}

/** An image block's picture: its uploaded file, else its address. */
function pictureOf(block: DatabaseRowPageBodyBlock) {
  const fileId = typeof block.content.fileId === "string" ? block.content.fileId : "";
  const url = typeof block.content.url === "string" ? block.content.url : "";
  return fileId ? nativeWorkspaceFileLocator(fileId) : url;
}

/**
 * What a card's page_content (the official view API's, CARD_PREVIEW_PAGE_CONTENT_IMAGE)
 * draws from its page's first blocks and what stands inside them, as the
 * server reads them (loadDatabaseRowPagePreview — eight, none a shut
 * toggle keeps), in a gallery and a board alike: the first picture among them, one in a
 * column or a callout too, across the preview; else its first lines of words
 * (CARD_LINE_BLOCK_TYPES, the first block's rule for each), six at most, a
 * callout with what is inside it — code and other blocks left out.
 */
export function cardPreviewOfPage(blocks: readonly DatabaseRowPageBodyBlock[]): CardPreviewLine {
  const childrenOf = new Map<string, DatabaseRowPageBodyBlock[]>();
  for (const block of blocks) childrenOf.set(block.parentId ?? "", [...(childrenOf.get(block.parentId ?? "") ?? []), block]);
  const pictureIn = (list: readonly DatabaseRowPageBodyBlock[]): string => {
    for (const block of list) {
      const picture = block.type === "image" ? pictureOf(block) : pictureIn(childrenOf.get(block.id) ?? []);
      if (picture) return picture;
    }
    return "";
  };
  const top = childrenOf.get("") ?? [];
  const image = pictureIn(top);
  if (image) return { image };
  const lines = top.filter((block) => {
    const line = cardPreviewLine([block, ...(childrenOf.get(block.id) ?? [])]);
    return line !== null && "block" in line;
  }).slice(0, PAGE_PREVIEW_LINES);
  if (!lines.length) return null;
  const inCallouts = lines.filter((block) => block.type === "callout").flatMap((block) => childrenOf.get(block.id) ?? []);
  return { blocks: [...lines, ...inCallouts] };
}

/**
 * The cards' pages' first block and the first line inside it (a callout's
 * words, cardPreviewLine): each read once at the body revision its card's row
 * has, a few at a time — again as the row says its body changed, here or
 * elsewhere, so an open card follows it — and read again once its page was
 * open (where it may have changed) — its cards hear of it.
 */
export type CardPageContent = {
  /** The page's first block, or with `preview` its first blocks (cardPreviewOfPage). */
  read(rowId: string, revision: number | undefined, preview?: boolean): Promise<readonly DatabaseRowPageBodyBlock[]>;
  /** How many times the page was marked changed; a card reads again when it grows. */
  changes(rowId: string): number;
  changed(rowId: string): void;
  subscribe(listener: () => void): () => void;
};

/** A member's cards' pages, each read as the person's own. */
export function createCardPageContent(session: Session, readPage: typeof readDatabaseRowPage = readDatabaseRowPage): CardPageContent {
  return cardPageContentRead((rowId, preview) => (
    readPage(session, rowId, preview ? { preview: true } : { firstBlock: true }).then((snapshot) => snapshot.body)
  ), PARALLEL_READS);
}

/** The cards' pages as `readBody` reads one of them, at most `parallel` at a time. */
export function cardPageContentRead(
  readBody: (rowId: string, preview: boolean) => Promise<readonly DatabaseRowPageBodyBlock[]>,
  parallel: number,
): CardPageContent {
  const cache = new Map<string, Promise<readonly DatabaseRowPageBodyBlock[]>>();
  const changeCounts = new Map<string, number>();
  const listeners = new Set<() => void>();
  const waiting: (() => void)[] = [];
  let running = 0;
  async function inTurn<T>(run: () => Promise<T>) {
    while (running >= parallel) await new Promise<void>((resolve) => waiting.push(resolve));
    running += 1;
    try {
      return await run();
    } finally {
      running -= 1;
      waiting.shift()?.();
    }
  }
  return {
    read(rowId, revision, preview = false) {
      const key = `${rowId}:${revision ?? ""}:${changeCounts.get(rowId) ?? 0}:${preview ? "preview" : "first"}`;
      const cached = cache.get(key);
      if (cached) return cached;
      const reading = inTurn(() => readBody(rowId, preview));
      // A page the viewer can't read, or a failed read, shows no content and is asked again next time.
      reading.catch(() => cache.delete(key));
      cache.set(key, reading);
      if (cache.size > CACHED_PAGES) cache.delete(cache.keys().next().value as string);
      return reading;
    },
    changes: (rowId) => changeCounts.get(rowId) ?? 0,
    changed(rowId) {
      changeCounts.set(rowId, (changeCounts.get(rowId) ?? 0) + 1);
      for (const listener of listeners) listener();
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}

export const CardPageContentContext = createContext<CardPageContent | null>(null);

export function useCardPageContent() {
  return useContext(CardPageContentContext);
}
