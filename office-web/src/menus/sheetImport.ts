// A spreadsheet's File › Import, as the original's: a file of the drive
// picked, then where its data goes. A CSV or a tab-separated file's rows go in
// a new sheet, over the sheet shown, after its rows or from the cell chosen,
// split as asked and its text read as numbers, dates and formulas or kept as
// written. A workbook makes a new spreadsheet of itself, its sheets kept whole
// as they are; the engine can't copy a sheet in from another workbook with
// its formatting, so its sheets aren't put in this one.
import { t } from "../i18n";
import type { Choice, DriveFile, Doing, Line } from "./types";
import type { FileResource } from "../filesWire.generated";

const xlsx = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet";
const texts = ["text/csv", "text/tab-separated-values", "text/plain"];
const textual = (file: DriveFile) => texts.includes(file.mimeType) || /\.(csv|tsv|txt)$/iu.test(file.name);

/** The rows of a CSV, as RFC 4180 writes them: quoted fields may hold the separator, quotes doubled and line ends. */
export function rowsOf(text: string, separator: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = "";
  let quoted = false;
  for (let at = 0; at < text.length; at += 1) {
    const letter = text[at];
    if (quoted) {
      if (letter === '"' && text[at + 1] === '"') (field += '"'), (at += 1);
      else if (letter === '"') quoted = false;
      else field += letter;
    } else if (letter === '"' && !field) quoted = true;
    else if (letter === separator) row.push(field), (field = "");
    else if (letter === "\n" || letter === "\r") {
      if (letter === "\r" && text[at + 1] === "\n") at += 1;
      row.push(field), rows.push(row), (row = []), (field = "");
    } else field += letter;
  }
  if (field || row.length) row.push(field), rows.push(row);
  return rows;
}

/** The separator the original finds by itself: a tab where the first line has one, else a semicolon where it has more of them than commas. */
const detected = (text: string) => {
  const first = text.split(/\r?\n/u, 1)[0] ?? "";
  if (first.includes("\t")) return "\t";
  return (first.match(/;/gu)?.length ?? 0) > (first.match(/,/gu)?.length ?? 0) ? ";" : ",";
};
const cellOf = (row: number, column: number) => {
  let letters = "";
  for (let n = column; n > 0; n = Math.floor((n - 1) / 26)) letters = String.fromCharCode(65 + ((n - 1) % 26)) + letters;
  return `${letters}${row}`;
};

type Inspected = { activeSheet?: number; activeCell?: string; sheets?: { name: string; usedRange?: string }[] };

/** Puts the rows where the person chose, as the original's Import location says. */
async function putRows(doing: Doing, rows: string[][], where: string, name: string, parse: boolean) {
  const wide = Math.max(0, ...rows.map((row) => row.length));
  const values = rows.map((row) => [...row, ...Array<string>(wide - row.length).fill("")]);
  if (!values.length || !wide) return;
  const at = ((await doing.run("document.inspect")) ?? {}) as Inspected;
  const used = at.sheets?.[at.activeSheet ?? 0]?.usedRange ?? "A1";
  let start = "A1";
  if (where === "newSheet") {
    const taken = new Set(at.sheets?.map((sheet) => sheet.name));
    let named = name;
    for (let n = 2; taken.has(named); n += 1) named = `${name} (${n})`;
    await doing.run("home.insertSheet", { name: named, before: at.sheets?.length ?? 0 });
  } else if (where === "replaceSheet") await doing.run("edit.clearContents", { range: used });
  else if (where === "append") start = cellOf(Number(/\d+$/u.exec(used)?.[0] ?? 0) + 1, 1);
  else if (where === "atCell") start = at.activeCell ?? "A1";
  await doing.run("range.setValues", { range: start, values, parse });
}

/** A new spreadsheet of the workbook picked, in the folder new files go to, opened beside. */
async function newSpreadsheet(file: DriveFile) {
  // Fetched as it is pressed: the menus are read where no drive is signed in to (scripts/command-coverage.mjs).
  const [{ fetchSignedIn }, { answer, folderForNew }] = await Promise.all([import("@leafen/shared-web/signedInRequests"), import("../api")]);
  const made = (await answer(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(file.id)}/copy?supportsAllDrives=true&fields=id`, {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ name: file.name, parents: [await folderForNew()] }),
  }))) as Pick<FileResource, "id">;
  window.open(`/office/spreadsheets/d/${encodeURIComponent(made.id)}/edit`, "_blank", "noopener");
}

const choices = (pairs: [string, Parameters<typeof t>[0]][]): Choice[] => pairs.map(([value, label]) => ({ value, label: t(label) }));

function asked(doing: Doing, file: DriveFile, bytes: Uint8Array) {
  const told: [Parameters<typeof t>[0], string][] = [["import.file", file.name]];
  if (!textual(file)) {
    return doing.ask({
      title: "import.title", told, press: "import.do",
      fields: [{ name: "where", label: "import.where", kind: "choice", value: "newSpreadsheet", choices: choices([["newSpreadsheet", "import.newSpreadsheet"]]) }],
      then: () => newSpreadsheet(file),
    });
  }
  const text = new TextDecoder().decode(bytes).replace(/^﻿/u, "");
  doing.ask({
    title: "import.title", told, press: "import.do",
    fields: [
      { name: "where", label: "import.where", kind: "choice", value: "newSheet",
        choices: choices([["newSheet", "import.newSheet"], ["replaceSheet", "import.replaceSheet"], ["append", "import.append"], ["atCell", "import.atCell"]]) },
      { name: "separator", label: "import.separator", kind: "choice", value: "auto",
        choices: choices([["auto", "import.auto"], ["\t", "import.tab"], [",", "import.comma"], ["custom", "import.custom"]]) },
      { name: "custom", label: "import.customSeparator", optional: true, longest: 1 },
      { name: "parse", label: "import.parse", kind: "check", value: "true" },
    ],
    then: ({ where, separator, custom, parse }) => {
      const split = separator === "auto" ? detected(text) : separator === "custom" ? custom || "," : separator;
      return putRows(doing, rowsOf(text, split), where, file.name.replace(/\.[^.]+$/u, ""), parse === "true");
    },
  });
}

/** File › Import. */
export const importLine: Line = {
  label: "import.line",
  do: (doing) => doing.driveFile?.([xlsx, ...texts], "import.title", (file, bytes) => asked(doing, file, bytes)),
};
