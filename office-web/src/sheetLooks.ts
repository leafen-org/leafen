// What the Office Editor package's light view of a sheet doesn't draw of a
// workbook's cells (workbook.ts), put on it: a table's own look under a cell's,
// the formatting of part of a cell's words and words turned in their cell. The
// view draws each cell's own letters, fill, lines, place and row height itself
// (light-looks.js). It draws its cells as they come near, each naming its row
// and column, so each is dressed as it is drawn.
import { Book, type Edge, type Sheet } from "./workbook";

const asLine = (edge: Edge) => `${edge.width}px ${edge.style} ${edge.colour}`;

function dress(book: Book, sheet: Sheet, cell: HTMLTableCellElement, pixels: boolean) {
  const [row, column] = [Number(cell.dataset.r), Number(cell.dataset.c)];
  const look = book.look(sheet, row, column);
  const under = book.table(sheet, row, column);
  // A table's fill and lines stand under the cell's own, which the view has drawn, as do its letters under
  // those of a cell with a format of its own.
  const fill = look.fill ? undefined : under?.fill;
  const before = column > 0 ? book.look(sheet, row, column - 1).edges.right : undefined;
  if (fill) {
    cell.style.background = fill;
    if (!look.edges.left && !before) cell.style.borderInlineStartColor = fill;
  }
  // A line between two rows is drawn once, by the cell under it.
  const above = row > 0 ? book.look(sheet, row - 1, column).edges.bottom : undefined;
  const line = (row > 0 ? book.table(sheet, row - 1, column)?.edges.bottom : undefined) ?? under?.edges.top;
  if (!look.edges.top && !above && (line || fill)) {
    if (line) cell.style.borderBlockStart = asLine(line);
    else if (fill) cell.style.borderBlockStartColor = fill;
  }
  const plain = book.plain(look);
  for (const [key, value] of Object.entries(under?.css ?? {})) {
    if (plain || look.css[key as keyof CSSStyleDeclaration] === undefined) Object.assign(cell.style, { [key]: value });
  }
  const words = cell.firstElementChild as HTMLElement | null;
  if (!words) return;
  const runs = book.words(sheet, row, column);
  if (runs) {
    // One child, so the words stay one line of the cell's own row of things.
    const drawn = document.createElement(words.firstElementChild?.localName === "bdi" ? "bdi" : "span");
    drawn.append(...runs.map(({ text, css }) => {
      const part = Object.assign(document.createElement("span"), { textContent: text });
      Object.assign(part.style, css);
      // A drive's preview sets a point of the file's letters as a pixel, as the light view does its cells' (light-sheet-rows.js).
      if (pixels && part.style.fontSize.endsWith("pt")) part.style.fontSize = `${part.style.fontSize.slice(0, -2)}px`;
      return part;
    }));
    words.replaceChildren(drawn);
  }
  if (look.turned) {
    words.style.writingMode = "vertical-rl";
    if (look.turned === 255) words.style.textOrientation = "upright";
    else if (look.turned <= 90) words.style.rotate = "180deg";
  }
}

/** Dresses a workbook's sheets as the light view draws them into `root`, the one shown named by the tab chosen in `tabs`. */
export async function dressSheets(bytes: Uint8Array, root: HTMLElement, tabs: HTMLElement): Promise<void> {
  const book = await Book.of(bytes).catch(() => null);
  const grid = root.querySelector<HTMLElement>(".grid");
  if (!book || !grid) return;
  const dressAll = async (cells: HTMLTableCellElement[]) => {
    const name = tabs.querySelector('[role="tab"][aria-selected="true"]')?.textContent ?? "";
    const sheet = await book.sheet(name).catch(() => null);
    if (sheet) for (const cell of cells) if (cell.isConnected) dress(book, sheet, cell, root.dataset.extent === "used");
  };
  new MutationObserver((changes) => {
    const cells = changes.flatMap(({ addedNodes }) => Array.from(addedNodes)).filter((node): node is HTMLElement => node instanceof HTMLElement)
      .flatMap((node) => (node.matches("td[data-r]") ? [node as HTMLTableCellElement] : Array.from(node.querySelectorAll<HTMLTableCellElement>("td[data-r]"))));
    if (cells.length) void dressAll(cells);
  }).observe(grid, { childList: true, subtree: true });
  await dressAll(Array.from(grid.querySelectorAll<HTMLTableCellElement>("td[data-r]")));
}
