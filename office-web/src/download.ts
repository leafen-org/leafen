// How the editors hand a file to the person, and what they name it: a file goes
// in another format under its whole name with the format's ending after it
// ("budget.xlsx.ods", "plan.docx.pdf"), a sheet's values with the sheet's name
// between ("budget.xlsx - Sheet1.csv"), and in its own format as it is named;
// the values end with their last row, no line break after it.
import { wordsRead } from "./menus/wordsRead";

/** Downloads what an editor handed over as a file of the person's. */
export function download(made: Uint8Array | Blob, name: string): void {
  const address = URL.createObjectURL(made instanceof Blob ? made : new Blob([made as BlobPart]));
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(address), 60_000);
}

/** The name a file downloads under in a format, the sheet named for a sheet's values. */
export function downloadedAs(name: string, ending: string, sheet = ""): string {
  if (!sheet && name.toLowerCase().endsWith(`.${ending.toLowerCase()}`)) return name;
  return `${name}${sheet ? ` - ${sheet}` : ""}.${ending}`;
}

/** Whether a format is a sheet's values, which name the sheet and end with its last row. */
export const isValues = (ending: string): boolean => ending === "csv" || ending === "tsv";

/** A sheet's values without the line break the engine writes after the last row. */
export function lastRowEnded(values: Uint8Array): Uint8Array {
  const end = values.length;
  if (end >= 2 && values[end - 2] === 0x0d && values[end - 1] === 0x0a) return values.subarray(0, end - 2);
  return end >= 1 && values[end - 1] === 0x0a ? values.subarray(0, end - 1) : values;
}

type Execute = (command: string, params?: object) => Promise<unknown>;

/** The sheet an engine shows, whose values it writes; "" where it says none. */
async function sheetShown(execute: Execute): Promise<string> {
  const seen = (await execute("document.inspect").catch(() => null)) as { activeSheet?: number; sheets?: { name?: string }[] } | null;
  return seen?.sheets?.[seen.activeSheet ?? 0]?.name ?? "";
}

/**
 * A file an engine's command makes, named as a download of it is: a sheet's values under the sheet's name too,
 * ended with their last row, and written as File › Import reads them here (wordsRead.ts). Null where the engine made
 * nothing.
 */
export async function madeToDownload(execute: Execute, name: string, command: string, params: object, ending: string): Promise<[string, Uint8Array] | null> {
  const written = isValues(ending) ? { ...params, ...(await wordsRead({ execute })) } : params;
  const made = (await execute(command, written)) as { base64?: string; data?: string; png?: string } | undefined;
  const coded = made?.base64 ?? made?.data ?? made?.png;
  if (!coded) return null;
  const bytes = Uint8Array.from(atob(coded), (letter) => letter.charCodeAt(0));
  if (!isValues(ending)) return [downloadedAs(name, ending), bytes];
  return [downloadedAs(name, ending, await sheetShown(execute)), lastRowEnded(bytes)];
}

/** A file a program named after this one ("plan.doc" of "plan.hwp") as the downloads here are named; another name as it is. */
export function renamedAfter(name: string, given: string): string {
  const dot = given.lastIndexOf(".");
  return dot > 0 && given.slice(0, dot) === name.replace(/\.[^.]+$/u, "") ? downloadedAs(name, given.slice(dot + 1)) : given;
}
