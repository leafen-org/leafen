// The rows of a sheet drawn with only some of them, the rest folded (light-sheet.js), as a version of a workbook is
// read by what changed in it: the rows between two kept are one line saying how many they are. Read only once a page
// asks for it.

// How many rows a sheet is told to have at least, as Google Sheets' has: the empty ones under its last are folded too.
const LEAST_ROWS = 1000;

// foldedRows are the lines of a sheet with cells in its first `used` rows that keeps the rows `kept` and folds the
// others, each run of them said by `say`. A row hidden in the sheet is no line and in no count. A merged cell is drawn
// over those of its rows kept that stand together (`merges`), so that what is beside it keeps its column.
export function foldedRows(used, kept, ws, say) {
  const rows = Math.max(used, LEAST_ROWS);
  const hidden = (r) => Boolean(ws["!rows"]?.[r]?.hidden);
  const wanted = [...new Set(kept)].filter((r) => !hidden(r)).sort((one, other) => one - other);
  const lines = [];
  const at = new Map();
  let next = 0;
  const fold = (until) => {
    let folded = until - next;
    for (let r = next; r < Math.min(until, ws["!rows"]?.length ?? 0); r += 1) if (hidden(r)) folded -= 1;
    if (folded > 0) lines.push({ words: say(folded) });
  };
  for (const r of wanted) {
    fold(r);
    at.set(r, lines.length);
    lines.push({ r });
    next = r + 1;
  }
  fold(rows);
  const merges = (ws["!merges"] ?? []).flatMap((merge) => {
    const { s, e } = merge;
    if (s.r === e.r) return at.has(s.r) ? [merge] : [];
    const runs = [];
    for (const r of wanted) {
      if (r < s.r || r > e.r) continue;
      if (runs.at(-1)?.e.r === r - 1) runs.at(-1).e.r = r;
      else runs.push({ s: { r, c: s.c }, e: { r, c: e.c } });
    }
    return runs;
  });
  return {
    count: lines.length,
    merges,
    rowAt: (line) => lines[line]?.r ?? -1,
    lineOf: (r) => at.get(r) ?? -1,
    wordsAt: (line) => lines[line]?.words ?? null,
    // The row kept `by` rows on from one, past what is folded; the nearest there is where it is far.
    step(r, by) {
      for (let line = (at.get(r) ?? 0) + by; line >= 0 && line < lines.length; line += Math.sign(by)) if (lines[line].r !== undefined) return lines[line].r;
      return r;
    },
  };
}
