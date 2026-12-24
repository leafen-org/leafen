// Words written into a file of the reader's: the one way the messenger hands
// over what it wrote itself (a manifest, a workflow, a table as CSV).
//
// The link is followed after click() returns: Chromium holds the address at
// the click, but WebKit (the desktop app's window, WebKitGTK) and older
// Firefox read it a moment later, and the desktop app's save panel comes
// between. An address taken back at once saves nothing there, so it is kept
// a while before its memory is let go.
import { asName } from "@leafen/shared-web/countedWords";

const KEPT_MS = 40_000;

/** Saves words as a file named so, of the type given. */
export function saveAsFile(name: string, words: string, type: string) {
  const address = URL.createObjectURL(new Blob([words], { type }));
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(address), KEPT_MS);
}

/** A cell as a spreadsheet reads it: quoted, and never taken for a formula. */
const cell = (word: string) => `"${word.replace(/"/g, '""').replace(/^([=+\-@])/, "'$1")}"`;

/** Saves rows as a CSV file a spreadsheet opens with its letters intact. */
export function saveAsCsv(name: string, rows: string[][]) {
  saveAsFile(name, `\uFEFF${rows.map((row) => row.map((words) => cell(asName(words))).join(",")).join("\r\n")}`, "text/csv");
}
