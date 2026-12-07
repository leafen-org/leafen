// How long a move waits to be drawn before the card is looked for no more.
const MOVE_DRAWN_MS = 1_000;

/**
 * A card moved up or down in the layout builder's canvas comes into view: its
 * column scrolls smoothly only as far as keeps it 100px inside the column's
 * view, and not at all where it already is, as Notion's builder (seen
 * 2026-12-06 at 1054 and 1440 dpr 2 in two tabs, a card moved down past the
 * column's end and one moved up past its top: each stopped 100px in from the
 * edge it crossed, about 0.3 s after the press). The card's 100px
 * is its scroll margin (DatabasePageLayoutModules.module.css). Asked as the
 * move is made, it scrolls once the cards are drawn in their new order — not
 * before, where the card still stands in its old place.
 */
export function revealMovedCard(moduleId: string) {
  const card = () => document.querySelector<HTMLElement>(`:is([data-layout-page-column], [data-layout-panel]) [data-layout-module-id="${CSS.escape(moduleId)}"]`);
  const cards = card()?.parentElement;
  if (!cards) return;
  const watch = new MutationObserver(() => {
    stop();
    card()?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  });
  const timer = window.setTimeout(stop, MOVE_DRAWN_MS);
  function stop() {
    watch.disconnect();
    window.clearTimeout(timer);
  }
  watch.observe(cards, { childList: true });
}
