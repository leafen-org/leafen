import type { ContentGraph } from "@/contentGraph";
import { addressWords } from "./addressWords";
import { editorBlockById } from "./editorBlockIndex";

export const PASTED_URL_MENU_REQUEST = "leafen:pasted-url-menu-request";

export function pastedUrl(value: string) {
  return pastedAddress(value)?.href ?? null;
}

/** A web address pasted alone: where it leads, and the words it stands as. */
export function pastedAddress(value: string) {
  const trimmed = value.trim();
  if (!/^https?:\/\/\S+$/iu.test(trimmed)) return null;
  try {
    const href = new URL(trimmed).toString(), site = /^https?:\/\/[^/?#]+/iu;
    // A site's name in its own letters stays so, not its "xn--…".
    const named = site.exec(trimmed)?.[0] ?? "", words = addressWords(href);
    return { href, words: /[^\0-\x7f]/u.test(named) ? words.replace(site, () => named) : words };
  } catch {
    return null;
  }
}

/**
 * An address pasted as a link: the block of its line (or the row of its
 * table cell), where the link stands in the editor, and its words when they
 * are not the address (a Markdown link's).
 */
export type PastedUrlMenuRequest = { blockId: string; url: string; text?: string; from: number; to: number };

export function dispatchPastedUrlMenu(request: PastedUrlMenuRequest) {
  window.dispatchEvent(new CustomEvent(PASTED_URL_MENU_REQUEST, { detail: request }));
}

/**
 * Blocks copied from another page were pasted here: the page they went in,
 * the blocks they became, and where they came from (PastedBlocksMenu).
 */
export const PASTED_BLOCKS_MENU_REQUEST = "leafen:pasted-blocks-menu-request";
export type PastedBlocksMenuRequest = { blockIds: string[]; source: { pageId: string; blockIds: string[]; workspaceId?: string } };

export function dispatchPastedBlocksMenu(request: PastedBlocksMenuRequest) {
  window.dispatchEvent(new CustomEvent(PASTED_BLOCKS_MENU_REQUEST, { detail: request }));
}

/**
 * Whether the blocks pasted here are all in the page's graph, and whether
 * they are all synced blocks, each looked up by its ID.
 */
export function pastedBlocksIn(graph: Pick<ContentGraph, "blocks">, blockIds: readonly string[]) {
  const blocks = blockIds.map((id) => editorBlockById(graph, id));
  return { all: blocks.every((block) => block !== undefined), synced: blocks.every((block) => block?.type === "synced_block") };
}
