import type { DatabaseRowPageBodyBlock } from "@/databaseRowPageWire.generated";
import { publicContentBounds, type PublicContentCardsRequest, type PublicContentCardsResult } from "@/publicContentWire.generated";
import { cardPageContentRead, type CardPageContent } from "./cardPageContent";

/** Reads several cards' pages of what a link or a site shows; those it doesn't show are left out. */
export type PublicCardsRead = (
  pageIds: string[],
  body: PublicContentCardsRequest["body"],
) => Promise<PublicContentCardsResult>;

type Asked = {
  resolve: (blocks: readonly DatabaseRowPageBodyBlock[]) => void;
  reject: (error: unknown) => void;
};

/**
 * The cards' pages for a published page's visitor, who has no pages of their
 * own to read them by: read through the link or site they are at, the cards
 * that come near the screen together in one read. A page it doesn't show
 * reads as one a member can't: nothing is drawn, and it is asked for again
 * next time.
 */
export function createPublicCardPageContent(readCards: PublicCardsRead): CardPageContent {
  const waiting = { first: new Map<string, Asked[]>(), preview: new Map<string, Asked[]>() };
  let timer = 0;
  function send() {
    timer = 0;
    for (const body of ["first", "preview"] as const) {
      const asked = [...waiting[body]];
      waiting[body].clear();
      for (let at = 0; at < asked.length; at += publicContentBounds.cards) {
        const together = asked.slice(at, at + publicContentBounds.cards);
        readCards(together.map(([id]) => id), body).then(({ cards }) => {
          const read = new Map(cards.map((card) => [card.pageId, card.blocks]));
          for (const [id, places] of together) {
            const blocks = read.get(id);
            for (const place of places) {
              if (blocks) place.resolve(blocks);
              else place.reject(new Error("The published page doesn't show this card's page."));
            }
          }
        }, (error: unknown) => {
          for (const [, places] of together) for (const place of places) place.reject(error);
        });
      }
    }
  }
  return cardPageContentRead((rowId, preview) => new Promise((resolve, reject) => {
    const pages = waiting[preview ? "preview" : "first"];
    pages.set(rowId, [...(pages.get(rowId) ?? []), { resolve, reject }]);
    timer ||= window.setTimeout(send);
  }), Number.POSITIVE_INFINITY);
}
