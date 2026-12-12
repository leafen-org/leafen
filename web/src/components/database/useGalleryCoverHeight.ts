import { useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { SIDE_PEEK_OPEN_MS } from "@/lib/sidePeekMotion";

// A side peek's slide over the page and a few late frames after it.
const PEEK_OPENING_MS = SIDE_PEEK_OPEN_MS + 300;

type Watch = { root: HTMLElement; take: () => void; stop: () => void };

/**
 * How tall a gallery's previews are: 16:9 of its first card's width,
 * followed whenever that width changes — the gallery drawn, its card size
 * changed, the window resized, the view itself widened or narrowed (338-wide
 * cards 190.125, 305 171.5625, 228.5 128.53, inline and on a full page, by
 * page load and tab alike). Before it has a card, 16:9 of its size's
 * narrowest card (the stylesheet's 101.25, 146.25 or 180). A side peek
 * opening over the page leaves it as it was (305 cards narrowed to 296 keep
 * 171.56), and a later change follows again — the peek closing first of all.
 */
export function useGalleryCoverHeight(size: string) {
  const ref = useRef<HTMLDivElement>(null);
  const [height, setHeight] = useState<number | null>(null);
  const watch = useRef<Watch | null>(null);
  // The gallery's root changes as it is grouped or windowed (GalleryView).
  useLayoutEffect(() => {
    const root = ref.current;
    if (watch.current?.root === root) return;
    watch.current?.stop();
    watch.current = root ? watchCards(root, setHeight) : null;
  });
  // A size changed takes its cards' width before it is drawn.
  const drawnSize = useRef(size);
  useLayoutEffect(() => {
    if (drawnSize.current === size) return;
    drawnSize.current = size;
    watch.current?.take();
  }, [size]);
  useLayoutEffect(() => () => {
    watch.current?.stop();
    watch.current = null;
  }, []);
  const style = height === null ? undefined : { "--gallery-cover-height": `${height}px` } as CSSProperties;
  return { ref, style };
}

function watchCards(root: HTMLElement, setHeight: (height: number) => void): Watch {
  // Its width follows its root's: a card comes or goes, or the view's width changes.
  const page = document.documentElement;
  let peekOpen = page.dataset.sideRowPeekRoom === "true", peekSince = Number.NEGATIVE_INFINITY;
  // Whether the height was last taken with no side peek over the page.
  let clear = true;
  const take = () => {
    const behind = peekOpen && root.closest("[data-app-main]") !== null;
    if (behind && clear && performance.now() - peekSince < PEEK_OPENING_MS) return;
    clear = !behind;
    const card = root.querySelector<HTMLElement>("[data-row-card]");
    const width = card ? Number.parseFloat(getComputedStyle(card).width) : Number.NaN;
    if (width > 0) setHeight(width * 9 / 16);
  };
  // The peek's room given back, its cards stand where they will stay.
  const peek = new MutationObserver(() => {
    const open = page.dataset.sideRowPeekRoom === "true", was = peekOpen;
    if (open && !was) peekSince = performance.now();
    peekOpen = open;
    if (was && !open) take();
  });
  peek.observe(page, { attributes: true, attributeFilter: ["data-side-row-peek-room"] });
  const resized = new ResizeObserver(take);
  resized.observe(root);
  take();
  return { root, take, stop: () => { peek.disconnect(); resized.disconnect(); } };
}
