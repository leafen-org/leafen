// A Hangul file's pages drawn to read (read.ts), printed: wherever they are read — the office, a version of a file, the
// drive's preview —, all of them, each whole on a sheet of its own.
const hangulPrint = `@media print {
  .hwp-pages { background: none !important; }
  .hwp-page { box-sizing: border-box; width: 100% !important; max-width: 100%; min-height: 0 !important; margin: 0 !important; border: 0; box-shadow: none !important; overflow: hidden; }
  .hwp-page + .hwp-page { break-before: page; }
}
`;

/** The sizes a Hangul file's pages were drawn in so far, each with its rule for print. */
const papers = new Set<string>();
/**
 * Has a page print on a sheet of its own size, whatever paper is chosen, as its editor prints it: a browser fits that
 * sheet to the paper whole, where a page as wide as the paper lost its foot on one of another shape. Where a browser
 * doesn't take a sheet's size, what is past the paper goes on on the next. The page keeps its drawing's proportion, so
 * that its words stay over it. A little under the sheet: one as tall, rounded up, would leave a blank sheet after it;
 * and what of the screen is before the first page, which prints nothing, is on its sheet, or that had one of its own.
 */
export function onItsPaper(page: HTMLElement, drawing: SVGSVGElement): void {
  const { width, height } = drawing.viewBox.baseVal;
  if (!width || !height) return;
  const paper = `hwp-${Math.round(width)}-${Math.round(height)}`;
  page.dataset.paper = paper;
  if (papers.has(paper)) return;
  papers.add(paper);
  const id = "leafen-hwp-papers";
  const style = document.getElementById(id) ?? document.head.appendChild(Object.assign(document.createElement("style"), { id, textContent: hangulPrint }));
  style.append(`@page ${paper} { size: ${width}px ${height}px; margin: 0; }
@media print {
  .hwp-page[data-paper="${paper}"] { page: ${paper}; width: ${width}px !important; aspect-ratio: ${width} / ${height - 1}; }
  html:has(.hwp-page[data-paper="${paper}"][data-page="0"]) { page: ${paper}; }
}
`);
}

/** Has all the pages drawn in `root` as they are printed, those that never came near too, for as long as they are there. */
export function printsWhole(root: HTMLElement, pages: HTMLElement[], drawAll: () => void): void {
  const gone = new AbortController();
  window.addEventListener("beforeprint", () => {
    if (!pages[0]?.isConnected) gone.abort();
    else if (!root.hidden) drawAll();
  }, { signal: gone.signal });
}
