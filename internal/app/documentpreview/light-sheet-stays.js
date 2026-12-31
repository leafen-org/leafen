// The rows and columns a file has stay in view as its sheet is scrolled (its view's frozen pane), in the light view as
// the office draws it (light-sheet-grid.js google): a reader is shown them as whoever froze them is. Their cells stand
// still under the letters and beside the numbers, over what scrolls (light.css .stays), with a line where they end.
// Where they would leave a small screen no room to read the rest in, what is wide or tall scrolls as if it weren't
// frozen: a cell no one can bring into view is worse than one that goes.

/** The most of the view's width, or height, that what stays may take of it. */
const MOST = 0.7;

/** How many rows and columns the sheet whose part starts with `xml` freezes, from its first; none for a pane that is only split. */
export function staysOf(xml) {
  const pane = xml.match(/<(?:\w+:)?pane\b[^>]*>/)?.[0] ?? "";
  if (!/\sstate="frozen(?:Split)?"/.test(pane)) return { rows: 0, columns: 0 };
  const count = (key) => Math.max(0, Math.floor(Number(pane.match(new RegExp(`\\s${key}="([^"]*)"`))?.[1] ?? 0)) || 0);
  return { rows: count("ySplit"), columns: count("xSplit") };
}

/**
 * What stays of the sheet drawn into `table` in `grid`: `lines` of its lines and `columns` of its columns, beside
 * numbers `numbersPx` wide and under letters `lettersPx` high. `row(line)` is a line's row, `width(c)` a column's.
 */
export function sheetStays({ grid, table, lines, columns, numbersPx, lettersPx, row, width, zoomOf }) {
  const none = !lines && !columns;
  // What is drawn of a cell merged over where they end, by its first one's place; and what those stand in.
  const parts = new Map();
  const layers = new Map();
  const left = [0];
  for (let c = 0; c < columns; c += 1) left.push(left[c] + width(c));
  // Written only where it changed: a sheet scrolled asks each time.
  const tops = [];
  let padded = "";
  const place = () => {
    if (none) return;
    let tall = 0;
    for (let line = 0; line < lines && row(line); line += 1) {
      const top = row(line).offsetTop;
      if (tops[line] !== top) row(line).style.setProperty("--stay-top", `${(tops[line] = top)}px`);
      tall = top + row(line).offsetHeight - lettersPx;
    }
    const zoom = zoomOf();
    const [wideHere, tallHere] = [(numbersPx + left[columns]) * zoom, (lettersPx + tall) * zoom];
    const [across, down] = [columns > 0 && wideHere <= grid.clientWidth * MOST, lines > 0 && tallHere <= grid.clientHeight * MOST];
    table.classList.toggle("stays-across", across);
    table.classList.toggle("stays-down", down);
    // A cell gone to comes beside what stays, not under it.
    const beside = `${down ? tallHere : lettersPx * zoom}px ${across ? wideHere : numbersPx * zoom}px`;
    if (beside !== padded) [grid.style.scrollPaddingBlockStart, grid.style.scrollPaddingInlineStart] = (padded = beside).split(" ");
    if (parts.size) placeParts(across && grid.scrollLeft !== 0, down && grid.scrollTop > 0);
  };
  // A cell merged over where they end scrolls, and what comes under the lines and columns that stay was seen in its
  // place: another row's words beside this one's number. The side of it that stays is drawn there too, cut where that
  // ends, once the sheet is scrolled that way.
  const placeParts = (away, below) => {
    const shown = [...parts.values()].flat().filter((part) => {
      const shows = (part.across && part.overColumns && away) || (part.down && part.overLines && below);
      if (part.box.hidden === shows) part.box.hidden = !shows;
      return shows;
    });
    const bounds = shown.map(({ of, first, from, to }) => {
      const [top, end] = [row(from).offsetTop, row(to) ?? row(to - 1)];
      return [top - lettersPx, (end ? end.offsetTop + (row(to) ? 0 : end.offsetHeight) : top + of.offsetHeight) - top, row(first).offsetTop - top, of.offsetHeight];
    });
    shown.forEach((part, at) => {
      // As the cell is now: chosen, or found.
      const looks = [...part.of.classList].filter((name) => !name.startsWith("stay-")).join(" ");
      if (part.cell.className !== looks) part.cell.className = looks;
      const [top, tall, before, whole] = bounds[at];
      if (part.placed === String(bounds[at])) return;
      part.placed = String(bounds[at]);
      Object.assign(part.box.style, { insetBlockStart: `${top}px`, height: `${tall}px` });
      Object.assign(part.whole.style, { insetBlockStart: `${before}px`, height: `${whole}px` });
    });
  };
  const layerOf = (across, down) => {
    const kind = `stay-parts${across ? " stays-c" : ""}${down ? " stays-r" : ""}`;
    if (!layers.has(kind)) {
      layers.set(kind, Object.assign(document.createElement("div"), { className: kind, ariaHidden: "true" }));
      grid.prepend(layers.get(kind));
    }
    return layers.get(kind);
  };
  const wideOf = (from, to) => {
    let wide = 0;
    for (let c = from; c < to; c += 1) wide += width(c);
    return wide;
  };
  return {
    lines: none ? 0 : lines,
    place,
    /**
     * Marks the cell, or the letter, of a column that stays, and a row's cells and number, as they are drawn. One merged
     * over the line's other side goes with what is there: held, it would lie over what scrolls to it.
     */
    column(cell, c, spans = 1) {
      if (c + spans > columns) return;
      cell.classList.add("stay-c");
      cell.style.setProperty("--stay-left", `${numbersPx + left[c]}px`);
      if (c + spans === columns) cell.classList.add("stay-c-end");
    },
    line(cell, line, spans = 1) {
      if (line + spans > lines) return;
      cell.classList.add("stay-r");
      if (line + spans === lines) cell.classList.add("stay-r-end");
    },
    /** Draws the sides that stay of a cell merged over where that ends, given its own marks as above; none of one that isn't. */
    merged(cell, line, c) {
      if (none) return;
      const place = `${line},${c}`;
      for (const { box } of parts.get(place) ?? []) box.remove();
      parts.delete(place);
      const [past, end] = [line + cell.rowSpan, c + cell.colSpan];
      const [overLines, overColumns] = [line < lines && past > lines, c < columns && end > columns];
      if (!overLines && !overColumns) return;
      const drawn = [[true, true], [true, false], [false, true]].filter(([across, down]) => {
        const reached = (across ? c < columns : end > columns) && (down ? line < lines : past > lines);
        // The cell itself is on one of them.
        return reached && !(across === end <= columns && down === past <= lines);
      });
      parts.set(place, drawn.map(([across, down]) => {
        const [first, last] = across ? [c, Math.min(end, columns)] : [Math.max(c, columns), end];
        const [box, whole, copy] = [document.createElement("div"), document.createElement("div"), cell.cloneNode(true)];
        copy.removeAttribute("rowspan");
        copy.removeAttribute("colspan");
        box.className = `stay-part${across && end >= columns ? " stay-c-end" : ""}${down && past >= lines ? " stay-r-end" : ""}`;
        box.hidden = true;
        whole.style.cssText = table.style.cssText;
        Object.assign(box.style, { insetInlineStart: `${wideOf(0, first)}px`, width: `${wideOf(first, last)}px` });
        Object.assign(whole.style, { insetInlineStart: `${-wideOf(c, first)}px`, width: `${wideOf(c, end)}px` });
        whole.append(copy);
        box.append(whole);
        layerOf(across, down).append(box);
        return { box, whole, cell: copy, of: cell, across, down, overLines, overColumns, first: line, from: down ? line : Math.max(line, lines), to: down ? Math.min(past, lines) : past, placed: "" };
      }));
    },
    /** Words that run on over the cells beside theirs end with what stays, as those beside scroll away under them. */
    words(cell, c) {
      const words = c < columns && cell.classList.contains("spill") ? cell.querySelector("span") : null;
      if (words) words.style.setProperty("--stay-words", `min(${words.style.maxWidth}, ${left[columns] - left[c] - 3}px)`);
    },
    stop() {
      for (const layer of layers.values()) layer.remove();
      grid.style.removeProperty("scroll-padding-inline-start");
      grid.style.removeProperty("scroll-padding-block-start");
    },
  };
}
