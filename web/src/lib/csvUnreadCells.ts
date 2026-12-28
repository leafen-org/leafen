/**
 * The cells a CSV's import leaves empty because their column's type reads
 * nothing from them ("2019/02" in a date column, "about 30" in a number's),
 * counted for the window to say before the import, by the readers its preview
 * shows the cells with — the server's, which counts the same cells in the
 * import's answer (workspace_import_csv_dates.go workspaceImportCSVUnread).
 * Every row the import takes is counted, not only those the preview shows.
 */
import { readCSVCheckbox, readCSVImportDate, readCSVImportNumber, type CSVPreviewColumn } from "./csvImportModel";

export type CSVUnreadCells = { column: CSVPreviewColumn; type: "number" | "date" | "checkbox"; count: number };

export function csvUnreadCells(columns: readonly CSVPreviewColumn[], rows: readonly (readonly string[])[], decimalComma: boolean): CSVUnreadCells[] {
  return columns.flatMap((column) => {
    const { type, source } = column;
    if (source < 0 || (type !== "number" && type !== "date" && type !== "checkbox")) return [];
    const reads = (text: string) => type === "number" ? readCSVImportNumber(text, decimalComma) : type === "date" ? readCSVImportDate(text, column.dayOrder) : readCSVCheckbox(text);
    let count = 0;
    for (const row of rows) if (row[source]?.trim() && reads(row[source]) === null) count += 1;
    return count ? [{ column, type, count }] : [];
  });
}
