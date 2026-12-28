// What one who only reads a workbook does with it in the light view (light-sheet.js), as the original's viewer
// lets them, the file itself left as it is: the sheet sorted by a column on their screen alone, the workbook's
// named ranges listed and gone to, and its cells read for a column's statistics.

// Where a cell's value stands in a sort: numbers, then words, then true and false, the empty ones last whichever
// way it goes, as the original sorts a sheet.
const kindOrder = { n: 0, d: 0, s: 1, e: 1, b: 2 };
const words = (cell) => String(cell.w ?? cell.v ?? "");
const emptyCell = (cell) => !cell || cell.t === "z" || (cell.v == null && !cell.w);

function compare(one, other) {
  const [a, b] = [kindOrder[one.t] ?? 1, kindOrder[other.t] ?? 1];
  if (a !== b) return a - b;
  if (one.t === "n" || one.t === "d" || one.t === "b") return Number(one.v) - Number(other.v);
  return words(one).localeCompare(words(other), undefined, { sensitivity: "base", numeric: false });
}

// sortedSheet is a sheet with its rows in the order of column c's values, up or down, for the screen: each row whole,
// with its height and the cells merged along it. A cell merged down rows holds them together, which a sort would
// part: none is made then (null), as the original refuses it.
export function sortedSheet(XLSX, ws, c, descending) {
  if (!ws?.["!ref"]) return ws;
  const merges = ws["!merges"] ?? [];
  if (merges.some((merge) => merge.e.r > merge.s.r)) return null;
  const last = XLSX.utils.decode_range(ws["!ref"]).e.r;
  const data = ws["!data"] ?? [];
  const order = Array.from({ length: last + 1 }, (_, r) => r);
  order.sort((r, s) => {
    const [one, other] = [data[r]?.[c], data[s]?.[c]];
    if (emptyCell(one) || emptyCell(other)) return Number(emptyCell(one)) - Number(emptyCell(other));
    return descending ? compare(other, one) : compare(one, other);
  });
  const placeOf = new Map(order.map((from, to) => [from, to]));
  return {
    ...ws,
    // Which of the file's rows each is, by which its notes are (light-sheet-more.js).
    "!order": order,
    "!data": order.map((r) => data[r]),
    "!rows": ws["!rows"] ? order.map((r) => ws["!rows"][r]) : undefined,
    "!merges": merges.map((merge) => ({ s: { ...merge.s, r: placeOf.get(merge.s.r) }, e: { ...merge.e, r: placeOf.get(merge.e.r) } })),
  };
}

// namesOf lists a workbook's named ranges as its own list of names has them, what Excel keeps for itself
// (_xlnm.Print_Area and its kind) and hidden names left out: each name, what it refers to and the sheet it is the
// name in, by its name, for one kept to a sheet.
export function namesOf(book) {
  const sheets = book?.SheetNames ?? [];
  return (book?.Workbook?.Names ?? []).filter((name) => !/^_xlnm\./u.test(name.Name) && !name.Hidden)
    .map((name) => ({ name: name.Name, ref: String(name.Ref ?? ""), sheet: name.Sheet == null ? null : sheets[name.Sheet] ?? null }));
}

// rangeOf reads where a name refers to — 'Sheet one'!$A$1:$B$4 — as its sheet's name and the range's first and
// last cells; null for what is no range of cells (a formula, a constant, a reference to another file).
export function rangeOf(XLSX, ref) {
  const found = /^(?:'((?:[^']|'')+)'|([^!'[\]]+))!(\$?[A-Z]{1,3}\$?\d+(?::\$?[A-Z]{1,3}\$?\d+)?)$/u.exec(ref.trim());
  if (!found) return null;
  const sheet = (found[1] ?? found[2]).replace(/''/gu, "'");
  const range = XLSX.utils.decode_range(found[3].replace(/\$/gu, ""));
  return { sheet, from: range.s, to: range.e, shown: found[3].replace(/\$/gu, "") };
}

// rowsOf is the sheet's cells from A1 to its last used one, a row after another, as a sheet's values are read: a
// number as a number, true or false as such, other words as they are shown, an empty cell null.
export function rowsOf(XLSX, ws) {
  if (!ws?.["!ref"]) return [];
  const { e } = XLSX.utils.decode_range(ws["!ref"]);
  const data = ws["!data"] ?? [];
  return Array.from({ length: e.r + 1 }, (_, r) => Array.from({ length: e.c + 1 }, (_, c) => {
    const cell = data[r]?.[c];
    if (emptyCell(cell)) return null;
    return cell.t === "n" || cell.t === "b" ? cell.v : words(cell);
  }));
}

// wordsIn is the cells whose words hold the ones looked for, whatever their letters' case, a row after another: where
// each is and what it says. A hidden row's or column's aren't among them, nor one under a merged cell (`covered`).
export function wordsIn(ws, covered, wanted) {
  const words = wanted.toLowerCase();
  const found = [];
  if (words) (ws["!data"] ?? []).forEach((row, r) => {
    if (!row || ws["!rows"]?.[r]?.hidden) return;
    row.forEach((value, c) => {
      if (!value || value.t === "z" || covered.has(`${r},${c}`) || ws["!cols"]?.[c]?.hidden) return;
      const text = value.w ?? (value.v == null ? "" : String(value.v));
      if (text.toLowerCase().includes(words)) found.push({ r, c, text });
    });
  });
  return found;
}
