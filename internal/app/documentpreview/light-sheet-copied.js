// The cells chosen in a sheet drawn to read, copied as the editor copies them: as they show, tabs between them and a line
// for each row, and as a table for what takes one. The browser copies only words picked, and in the office's sheets the
// mouse chooses cells.
import { wordsOf } from "./light-sheet-cell.js";

const quoted = (words) => (/[\t\n\r"]/u.test(words) ? `"${words.replace(/"/gu, '""')}"` : words);
const shown = (words) => words.replace(/&/gu, "&amp;").replace(/</gu, "&lt;").replace(/>/gu, "&gt;").replace(/\r?\n/gu, "<br>");

/** The words and the table of the cells of a sheet (`data`, its merged cells `merges`) from one row and column to another (`to`), but for the rows a filter hides. */
export function cellsCopied({ data, merges, filtered }, { r: top, c: left, to }) {
  const [lines, table] = [[], []];
  for (let r = top; r <= to.r; r += 1) {
    if (filtered(r)) continue;
    const [line, row] = [[], []];
    for (let c = left; c <= to.c; c += 1) {
      const merge = merges.find(({ s, e }) => s.r <= r && r <= e.r && s.c <= c && c <= e.c), first = !merge || (merge.s.r === r && merge.s.c === c);
      const words = first ? wordsOf(data[r]?.[c]) : "";
      line.push(quoted(words));
      const spans = merge && first ? ` rowspan="${merge.e.r - r + 1}" colspan="${merge.e.c - c + 1}"` : "";
      if (first) row.push(`<td${spans}>${shown(words)}</td>`);
    }
    lines.push(line.join("\t"));
    table.push(`<tr>${row.join("")}</tr>`);
  }
  return { text: lines.join("\n"), html: `<table>${table.join("")}</table>` };
}

/**
 * Has the browser's copy, by the keys or its menu, take the cells chosen in the sheet drawn in `root` (`copied` says which),
 * where no words are picked and the keys are the sheet's: in it, nowhere, or where they are kept for its editor to come.
 */
export function copiesCells(root, copied) {
  root.copiesCells?.();
  const stop = new AbortController();
  // Safari asks first, and tells of no copy where no words are picked and nothing says there is something.
  for (const kind of ["beforecopy", "copy"]) document.addEventListener(kind, (event) => {
    if (!root.isConnected) return stop.abort();
    const on = document.activeElement, ours = !on || on === document.body || on.matches(".typed-ahead") || (root.contains(on) && !on.matches("input"));
    const cells = event.defaultPrevented || !ours || !root.checkVisibility({ visibilityProperty: true }) || getSelection()?.isCollapsed === false ? null : copied();
    if (!cells) return;
    event.preventDefault();
    if (kind === "beforecopy") return;
    event.clipboardData.setData("text/plain", cells.text);
    event.clipboardData.setData("text/html", cells.html);
  }, { signal: stop.signal });
  root.copiesCells = () => stop.abort();
}
