// What the drive keeps beside a file, its app properties — a workbook's locale (sheetFileLocale.ts), a chart's link to
// its spreadsheet (chartLinks.ts) —, which a copy of the file takes along, as Google's files.copy takes a file's
// properties. The drive's own copies take them by themselves: Make a copy, a version's copy, the copy of its work an
// editor saves beside the file. A copy the office uploads instead — where the person may not add to the file's folder,
// or reaches the file no more — is given them here: as this page knows them, else as the drive has them now. One that
// names an item of the drive stays behind: the drive takes such a name only from someone who may read that item, and a
// copy kept for the person isn't to be refused over it.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { LOCALE_PROPERTY } from "@leafen/shared-web/workbookLocale";
import { answer } from "./api";
import type { FileChange, FileResource } from "./filesWire.generated";

type Properties = Record<string, string>;
type Kept = Partial<Pick<FileResource, "mimeType" | "appProperties">>;

/** What the drive keeps beside each file opened on this page, followed as the page changes it. */
const known = new Map<string, Properties>();
const at = (fileId: string, fields: string) => `/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=${fields}`;

/** A file opening, as the drive answered for it (firstLook.ts): what it keeps beside it, where it answered. */
export function knownBeside(fileId: string, facts: Kept): void {
  if (facts.mimeType) known.set(fileId, { ...facts.appProperties });
}

/** Keeps properties beside a file, or (null) lets them go; what this page knows of the file follows. */
export async function keepBeside(fileId: string, changes: Record<string, string | null>): Promise<void> {
  await answer(await fetchSignedIn(at(fileId, "id"), {
    method: "PATCH", headers: { "content-type": "application/json" }, body: JSON.stringify({ appProperties: changes } satisfies FileChange),
  }));
  const kept = known.get(fileId);
  if (kept) known.set(fileId, Object.fromEntries(Object.entries({ ...kept, ...changes }).filter((entry): entry is [string, string] => entry[1] !== null)));
}

/** Whether a property's value names an item of the drive, as the drive reads one: a word drive:<ID>. */
const namesItem = (value: string) => value.split(/\s+/u).some((word) => word.startsWith("drive:"));

/** What the drive answers it keeps beside a file now; nothing where it can't be asked. */
async function asked(fileId: string): Promise<Properties> {
  try {
    const read = await fetchSignedIn(at(fileId, "mimeType,appProperties"));
    return read.ok ? (((await read.json()) as Kept).appProperties ?? {}) : {};
  } catch {
    return {};
  }
}

/**
 * What a copy of a file the office uploads takes along of what the drive keeps beside the file: but a workbook's locale
 * as the content copied has it (wopi.ts `Content`), where that is known.
 */
export async function takenAlong(fileId: string, locale?: string): Promise<Properties> {
  const kept = known.get(fileId) ?? (await asked(fileId));
  const along = Object.entries(kept).filter(([name, value]) => !namesItem(value) && (locale === undefined || name !== LOCALE_PROPERTY));
  return { ...Object.fromEntries(along), ...(locale && locale !== "none" ? { [LOCALE_PROPERTY]: locale } : {}) };
}
