import { readCSVRecords } from "./csvImportModel";
import { escapeImportMarkdown } from "./importMarkdownText";
import { isRelativeImportHref, resolveArchivePath, type ImportLeftOut, type ImportReference } from "./importReferences";
import { namedWithExportId } from "./pageMarkdownImportModel";
import { appendEach } from "./longLists";

/**
 * An export's CSV writes a files property's value as each file's place in the
 * export, from its top (an upload in its row page's folder), or a linked
 * file's address, ", " between, as Notion's export writes it. Brought
 * back, a column whose every value is such files, at least one a file the ZIP
 * holds, is a files property again: each file uploaded once and named as
 * [name](leafen-file:<file ID>), which the importer reads as the row's files
 * (workspace_import_csv_files.go).
 */

/** A linked file's address, as an export writes one (workspaceExportSafeLink), its spaces kept. */
const LINKED_FILE = /^(?:https?:\/\/|mailto:|tel:)./i;

/** An export's page or database, named with its ID: not a file a property holds. */
export const exportedPageFile = (path: string) => /\.(md|html?|csv)$/i.test(path) && namedWithExportId(path.replace(/_all(\.csv)$/i, "$1"));

/**
 * The ZIP's file a CSV's value names, from the export's top, which is above
 * the CSV's own folder, as a page it mentions is found (archiveImportPlan.ts).
 */
export function exportedFileAt(csvPath: string, href: string, has: (path: string) => boolean): string | undefined {
  if (!isRelativeImportHref(href)) return undefined;
  for (let directory = csvPath.slice(0, Math.max(0, csvPath.lastIndexOf("/")));; directory = directory.slice(0, Math.max(0, directory.lastIndexOf("/")))) {
    const path = resolveArchivePath(directory, href);
    if (path && has(path) && !exportedPageFile(path)) return path;
    if (!directory) return undefined;
  }
}

/**
 * A ZIP's file by the name it was attached with: where two files of one name
 * share a folder, Leafen's export names the second with its record's ID before
 * the name (workspace_export_file_placer.go).
 */
export function exportedFileName(path: string, has: (path: string) => boolean) {
  const name = path.split("/").pop() ?? path;
  const named = /^[a-z0-9]{15}-(.+)$/.exec(name);
  return named && has(`${path.slice(0, path.length - name.length)}${named[1]}`) ? named[1] : name;
}

/** The columns of an export's CSV that are files properties, by index, and the ZIP's files they name. */
export function csvFileColumns(records: readonly string[][], fileAt: (href: string) => string | undefined) {
  const [header = [], ...rows] = records;
  const columns: number[] = [];
  const files: string[] = [];
  for (let column = 0; column < header.length; column += 1) {
    const named: string[] = [];
    const isFiles = rows.every((row) => {
      const cell = (row[column] ?? "").trim();
      return !cell || cell.split(", ").every((item) => {
        if (LINKED_FILE.test(item)) return true;
        const path = fileAt(item);
        if (path) named.push(path);
        return Boolean(path);
      });
    });
    if (isFiles && named.length) {
      columns.push(column);
      appendEach(files, named);
    }
  }
  return { columns, files };
}

function quoted(value: string) {
  return `"${value.replace(/"/g, "\"\"")}"`;
}

/**
 * An export's CSV whose files columns name the files uploaded for them; one
 * with none as it is. A file that couldn't be uploaded is left out of its
 * value and named in `leftOut` by the upload.
 */
export async function withCsvExportFiles(
  csv: string,
  files: {
    at(href: string): string | undefined;
    upload(path: string, leftOut?: ImportLeftOut): Promise<{ reference: ImportReference | null; name: string }>;
  },
  leftOut?: ImportLeftOut,
) {
  const records = readCSVRecords(csv);
  const { columns } = csvFileColumns(records, (href) => files.at(href));
  if (!columns.length) return csv;
  for (const record of records.slice(1)) {
    for (const column of columns) {
      const cell = (record[column] ?? "").trim();
      if (!cell) continue;
      const items: string[] = [];
      for (const item of cell.split(", ")) {
        if (LINKED_FILE.test(item)) {
          items.push(item);
          continue;
        }
        const { reference, name } = await files.upload(files.at(item)!, leftOut);
        if (reference && reference.kind !== "page") items.push(`[${escapeImportMarkdown(name)}](leafen-file:${reference.fileId})`);
      }
      record[column] = items.join(", ");
    }
  }
  return records.map((record) => record.map(quoted).join(",")).join("\r\n");
}
