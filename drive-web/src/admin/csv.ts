// A list of the console taken out as a file a spreadsheet opens.
import { asName } from "@leafen/shared-web/countedWords";

/** Gives the person a CSV file of rows, the first their headings. */
export function downloadCsv(name: string, rows: string[][]) {
  // A cell a spreadsheet would run as a formula is kept as its text.
  const cell = (text: string) => `"${(/^[=+\-@\t\r]/.test(text) ? `'${text}` : text).replaceAll('"', '""')}"`;
  const file = new Blob(["﻿", rows.map((row) => row.map((words) => cell(asName(words))).join(",")).join("\r\n")], { type: "text/csv;charset=utf-8" });
  const link = document.createElement("a");
  link.href = URL.createObjectURL(file);
  link.download = `${name}-${new Date().toISOString().slice(0, 10)}.csv`;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
}
