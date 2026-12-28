import type { ContentGraph } from "@/contentGraph";
import { primaryModifier } from "@/lib/keyboardShortcuts";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { occurrenceBlockId, placeChoice } from "./blockOccurrences";
import { editorBlockById } from "./editorBlockIndex";

/**
 * What of a block opens it with the whole of it: a file's row, a bookmark's or
 * a link's card, a page's line, the veil over a document that isn't used yet.
 */
const CARD = "[data-file-open], [data-bookmark-card], [data-link-preview] > a, [data-page-card], [data-page-link-no-access], [data-embed-interact]";
/** The blocks that are such a card: a row's name in an inline database is a page's card too, and its view has the keys. */
const CARD_BLOCKS: ReadonlySet<string> = new Set(["file", "pdf", "bookmark", "link_preview", "embed", "child_page", "child_database", "link_to_page"]);
/** A page open over the page: Escape on its chosen blocks closes it, and so on a card that has the focus. */
const PEEK = '[data-row-page-mode="side"], [data-row-page-mode="center"], [data-page-peek]';

type Press = { target: EventTarget; button: number; shiftKey: boolean; metaKey: boolean; ctrlKey: boolean; altKey: boolean };

/** Whether a press is a plain one on the card a block of this type is, which it opens. */
export function pressesCard(event: Press, type: string) {
  return CARD_BLOCKS.has(type) && event.button === 0 && !(event.shiftKey || event.metaKey || event.ctrlKey || event.altKey)
    && event.target instanceof Element && event.target.closest(CARD) !== null;
}

/**
 * The block, as it would be chosen, whose card has the focus as ↑, ↓ or Escape
 * is pressed, in the page `root` draws. A press opens a file in a view, a new
 * tab or a download and leaves the focus on its card, where the arrows and
 * Escape did nothing: the page's keys were nobody's until the mouse pressed
 * something else. They go as from the block chosen — to the block before or
 * after it, more of them with Shift, the page's first or last with ⌘ —, and
 * Escape chooses it. Enter, Space and Tab stay the card's own.
 */
export function focusedCardChoice(event: KeyboardEvent, graph: ContentGraph, root: Element | null): ReadonlySet<string> | null {
  const arrow = event.key === "ArrowUp" || event.key === "ArrowDown";
  if ((!arrow && event.key !== "Escape") || event.altKey || imeComposing(event)) return null;
  const command = primaryModifier(event);
  if (command ? !arrow || event.shiftKey : event.metaKey || event.ctrlKey || (!arrow && event.shiftKey)) return null;
  const card = document.activeElement;
  if (!root?.contains(card) || !card?.matches(CARD) || (!arrow && root.closest(PEEK))) return null;
  const at = card.closest<HTMLElement>("[data-native-occurrence]")?.dataset.nativeOccurrence;
  const block = at ? editorBlockById(graph, occurrenceBlockId(at)) : undefined;
  return block && CARD_BLOCKS.has(block.type) ? placeChoice(new Set([block.id]), [[block.id, at!]]) : null;
}
