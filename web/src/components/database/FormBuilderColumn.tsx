import { type ReactNode, type RefObject, useLayoutEffect, useRef } from "react";
import { scrollFootIntoView } from "@/lib/openerScroll";
import { watchPageSize } from "../page/pageSizeWatch";
import { holdStyleWrite } from "./heldStyleWrites";
import styles from "./FormView.module.css";

/** A page's frame: its blocks keep this far from each edge of what it shows (pageColumn.module.css). */
const PAGE_EDGE = 96;

/**
 * The builder's column — the form's head, its questions and "+" — at most
 * 600 wide and 40 in from each side of the room it is centred in
 * (FormView.module.css .builderColumn). In a page's text that room is its
 * database block's text column, a "40px [content] 40px" grid (at 768 a 561
 * grid from 96, cards 481 from 136, 211 from 406 beside the sidebar; at 1440
 * a 708 grid from 487.5 in a 720 block, cards 600 from 541.5), not the
 * view's box inside it, 8 narrower on either side, whose cards came 16
 * narrower below 680. On its database's own page it is the page itself, 96
 * in from each edge of what the page shows inside its scrollbar (dark,
 * sidebar open: question cards at 555 and 547.5 at 1440 without and with a
 * scrollbar, at 406 — 482 and 467 wide — at 1024; at 768, 496 from 136,
 * sidebar open 226 from 406), not the view's box, which there starts 104 in
 * and ends where the page's column lets it (PageView .doc).
 */
export function FormBuilderColumn({ label, hasCover, footTick = 0, children }: {
  label: string;
  hasCover: boolean;
  /** Grows as the "+" is pressed or a question is put under the rest. */
  footTick?: number;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useFormPageRoom(ref);
  // Then the builder's foot — the "+", or the place it gave way to, and the
  // room under it — comes up to the foot of what its scroller shows, so the
  // "+" stands where it stood for the next question. Done before the frame
  // is drawn, the menu beside it following (popoverPlacement keeps to its
  // opener as the page scrolls).
  useLayoutEffect(() => { if (footTick > 0) scrollFootIntoView(ref.current?.parentElement ?? null); }, [footTick]);
  return (
    <div ref={ref} className={styles.builderColumn} aria-label={label} role="region" data-has-cover={hasCover ? "true" : undefined}>
      {children}
    </div>
  );
}

/** Tells the column where its room — its database's own page, or its database's block in a page's text — starts from its box's start, and how wide it is (--form-page-start, --form-page-width). */
function useFormPageRoom(ref: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    const column = ref.current;
    const box = column?.parentElement;
    const page = column?.closest<HTMLElement>('[data-page-scroll][data-database-canvas="true"]');
    const block = page ? null : column?.closest<HTMLElement>('[data-block-type="inline_database"]');
    const room = page ?? block;
    if (!column || !box || !room || column.closest('[data-row-page="true"], [data-database-view-embedded]')) return undefined;
    const roomBox: HTMLElement = room;
    function measure(write: (change: () => void) => void = holdStyleWrite) {
      if (!column || !box) return;
      const own = box.getBoundingClientRect();
      const rtl = getComputedStyle(box).direction === "rtl";
      let left: number, right: number;
      if (page) {
        // The page inside its scrollbar, 96 in from each edge.
        const shown = page.getBoundingClientRect().left + page.clientLeft;
        left = shown + PAGE_EDGE;
        right = shown + page.clientWidth - PAGE_EDGE;
      } else {
        // The block from its start, which holds the database's text in from
        // there, and as far past the view's other edge: the view's box is
        // the same in from either side of the grid, its block's text
        // column (a block wider than that past its end, as at 900 and up,
        // doesn't widen it).
        const held = roomBox.getBoundingClientRect();
        const inset = rtl ? held.right - own.right : own.left - held.left;
        left = rtl ? own.left - inset : held.left;
        right = rtl ? held.right : own.right + inset;
      }
      const start = rtl ? own.right - right : left - own.left;
      const width = Math.max(0, right - left);
      write(() => {
        column.style.setProperty("--form-page-start", `${Math.round(start * 10) / 10}px`);
        column.style.setProperty("--form-page-width", `${Math.round(width * 10) / 10}px`);
      });
    }
    measure((change) => change());
    // Again as the room or the box changes size: a scrollbar coming or going, the page's column settling as it opens.
    const stops = [watchPageSize(room, measure), watchPageSize(box, measure)];
    return () => {
      for (const stop of stops) stop();
      column.style.removeProperty("--form-page-start");
      column.style.removeProperty("--form-page-width");
    };
  }, [ref]);
}
