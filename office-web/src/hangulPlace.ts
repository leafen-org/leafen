// Where the Hangul editor's studio puts a file's pages, as rhwp's lays them
// out (measured beside its rulers shown, which it opens with): under the
// ruler along the top and right of the one down the side, a gap under it and
// between the pages, at their own size — or, in an editor narrower than a
// small computer's, as wide as it but for a little room —, in as many
// columns as there is room for, in the middle. The pages drawn to read while
// the studio comes (read.ts readPages) stand there from the first
// (first-look.css), so the studio taking their place moves nothing.

/** The rulers' width, along the top and down the side. */
const RULER = 20;
/** Between the pages and over the first, at their own size, and the least it is. */
const GAP = 10;
const LEAST_GAP = 6;
/** An editor narrower than this fits the first page to its width, leaving this much beside it. */
const FITS_UNDER = 1024;
const ROOM = 20;

/** A page's own width: its drawing's, once it has one. */
const ownWidth = (page: HTMLElement) => page.querySelector<SVGSVGElement>("svg")?.viewBox.baseVal.width || null;

/** Has the pages drawn in `root` stand where the studio will, as they are drawn and as the window changes, till what it answers is called. */
export function standAsStudio(root: HTMLElement): () => void {
  root.dataset.fit = "down";
  let centred = false;
  const place = () => {
    const pages = [...root.querySelectorAll<HTMLElement>(":scope > .hwp-page")];
    const first = pages[0] && ownWidth(pages[0]);
    if (!first || root.hidden) return;
    const room = root.clientWidth - RULER;
    const zoom = root.offsetWidth < FITS_UNDER ? Math.max(0.1, Math.min(4, (room - ROOM) / first)) : 1;
    const gap = Math.max(LEAST_GAP, GAP * zoom);
    const widths = pages.map((page) => (ownWidth(page) ?? first) * zoom);
    const widest = Math.max(...widths);
    root.style.setProperty("--gap", `${gap}px`);
    root.style.setProperty("--widest", `${widest}px`);
    root.style.setProperty("--columns", String(Math.min(pages.length, Math.max(1, Math.floor((room + gap) / (widest + gap))))));
    pages.forEach((page, at) => page.style.setProperty("--wide", `${widths[at]}px`));
    // A page wider than the editor is shown from its middle, as the studio opens on it.
    if (!centred && widest > room) root.scrollLeft = (widest - room) / 2;
    centred = true;
  };
  // Once its page is drawn, before it is shown: both are told between the drawing and the picture.
  const drawn = new MutationObserver(place);
  drawn.observe(root, { childList: true, subtree: true });
  const resized = new ResizeObserver(place);
  resized.observe(root);
  return () => {
    drawn.disconnect();
    resized.disconnect();
    delete root.dataset.fit;
  };
}
