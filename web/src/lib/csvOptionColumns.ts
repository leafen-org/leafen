/**
 * A CSV column of a few names over and over, read as a select, as Notion's
 * "CSV 열 설정" reads one when no other type takes it (seen 2026-12-05, twice,
 * in fresh tabs): the rows the file's first 20 KiB hold decide, at most the
 * first hundred — the last of them as far as those bytes reach, cut off there
 * mid-row or mid-name, as Notion's window reads only so much of a file (seen
 * 2026-12-06 in its new-database and merge windows, two tabs: rows of about
 * 1.1 KB gave 19 rows, of 1.2 KB 17, rows of 1,000 Korean letters 7 — the
 * bytes, not the letters, count — and a 19 KB file all its hundred). Few
 * differ when they number fewer than the square root of those written — 2 in
 * 5, 3 in 10, 4 in 20, 7 in 50, 9 in 100, never 10 in 100 or 3 in 9 — the
 * same in another letter case once. A column where a cell lists more than one
 * name is a multi-select when the names its cells' commas part are few
 * ("Red, Blue" two, the spaces around a comma aside); else, or with no cell
 * listing more, it is a select when its filled cells, each whole, are few:
 * one cell of twelve new names among a hundred of two, or a hundred cells of
 * three lists of fifteen names, is a select of whole cells (seen 2026-12-06 in
 * its new-database window, two tabs; a hundred cells of twelve such lists,
 * or each with its own second name, stay text). Notion's import of such a
 * select then fails whole ("이미 존재하는 옵션입니다"); Leafen's keeps each
 * cell as one option. Spaces at a cell's ends count as written: " Open" and
 * "Open " are names of their own. A name's length doesn't count for a new
 * database, whose option keeps its name whole however long, as Notion's
 * import keeps one; a merge's new property takes no option longer than a
 * merge's new option may be (CSV_MERGE_OPTION_NAME_MAX), so a column holding
 * one, in any row, stays text there, its words kept whole. The server reads a
 * column the same way (workspace_import_csv_options.go).
 */

/** The rows a column's names are read from, after the header. */
export const CSV_OPTION_SAMPLE_ROWS = 100;

/** The bytes at a file's start those rows are read from. */
export const CSV_OPTION_SAMPLE_BYTES = 20 * 1024;

/**
 * The longest name a merge's new option takes: Notion's merge fails whole
 * past it (the server's workspaceCSVMergeNewOptionNameRunes).
 */
export const CSV_MERGE_OPTION_NAME_MAX = 100;

const NAME_SEPARATOR = /\s*,\s*/u;

function cellNames(cell: string) {
  return cell.split(NAME_SEPARATOR).filter((name) => name.trim() !== "");
}

/**
 * The text of a file's first CSV_OPTION_SAMPLE_BYTES, its UTF-8 bytes
 * counted: no more than that many letters hold them.
 */
export function csvOptionSampleText(text: string) {
  const bytes = new TextEncoder().encode(text.slice(0, CSV_OPTION_SAMPLE_BYTES));
  return new TextDecoder().decode(bytes.subarray(0, CSV_OPTION_SAMPLE_BYTES));
}

/**
 * The type a column of few names takes, from its cells in the CSV's order,
 * its names and cells counted in the sample's rows (csvOptionSampleRecords);
 * none when it isn't one, or when an option it would make from any cell is
 * longer than longestName.
 */
export function csvOptionColumnType(
  cells: readonly string[], longestName = Infinity, sample: readonly string[] = cells,
): "select" | "multi_select" | null {
  const names = new Set<string>();
  const wholes = new Set<string>();
  let written = 0;
  let filled = 0;
  let listed = false;
  for (const cell of sample.slice(0, CSV_OPTION_SAMPLE_ROWS)) {
    const parts = cellNames(cell);
    if (parts.length === 0) continue;
    listed ||= parts.length > 1;
    written += parts.length;
    filled += 1;
    wholes.add(cell.toLowerCase());
    for (const name of parts) names.add(name.toLowerCase());
  }
  const longer = (options: (cell: string) => string[]) =>
    cells.some((cell) => options(cell).some((option) => [...option.trim()].length > longestName));
  if (listed && names.size * names.size < written) return longer(cellNames) ? null : "multi_select";
  if (filled === 0 || wholes.size * wholes.size >= filled) return null;
  return longer((cell) => (cellNames(cell).length ? [cell] : [])) ? null : "select";
}
