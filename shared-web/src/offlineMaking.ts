// What a new file of each kind is made with on this device without the server:
// its editor's engine, the fonts, and the editors' blank file. Tens of
// megabytes a kind, for files there may never be: they come only where the
// person turned offline on in the drive's settings, after every file that
// belongs here, one at a time while the page is at rest, behind whatever else
// is asked for; not where the browser saves data, nor where it hasn't the
// room. The settings and the New menus say which kinds are here (Making).
import { bytesAt, engines, jsonAt, keepSet, keysOf, type Part, type SetFile } from "./offlineKeeping";
import type { MadeKind, Making } from "./offlineKept";
import type { Room } from "./offlineRoom";
import type { OfficeReading } from "./officeReading";

/** A kind with everything it is made with, of the package as the server has it now. */
export type ToMake = { kind: MadeKind; files: SetFile[] };
type FilesOf = (pack: OfficeReading["pack"]) => Promise<(SetFile & { part: Part })[] | null>;

/** The kinds the person's menus make whose package the server has for them, the most made first; null while it can't say. */
export async function kindsToMake(filesOf: FilesOf): Promise<ToMake[] | null> {
  const settings = await jsonAt<{ hangulFiles?: boolean }>("/drive/v3/settings?fields=hangulFiles");
  const office = await filesOf("office");
  const hangul = settings?.hangulFiles ? await filesOf("hwp") : [];
  if (!settings || !office || !hangul) return null;
  const kinds = (["docx", "xlsx", "pptx"] as const).map((kind): ToMake => ({ kind, files: office.filter(({ part }) => part === "reading" || part === "fonts" || part === engines[kind]) }));
  return [...kinds, { kind: "hwp" as const, files: hangul }].filter(({ files }) => files.length > 0);
}

const saves = () => (navigator as { connection?: { saveData?: boolean } }).connection?.saveData === true;

const rest = () => new Promise<void>((done) => (window.requestIdleCallback ? window.requestIdleCallback(() => done()) : window.setTimeout(done, 200)));

/** Keeps what each kind is made with, telling how far that is as each is here or can't be. Stops, to go on the next time, once the page isn't at rest. */
export async function keepToMake(cache: Cache, kinds: ToMake[], atRest: () => boolean, room: Room, told: (making: Making) => Promise<void>): Promise<void> {
  const here = await keysOf(cache);
  const missing = ({ files }: ToMake) => files.filter(({ key }) => !here.has(key));
  const ready: MadeKind[] = [];
  let held: Making["held"];
  const tell = () => told({ kinds: ready, left: kinds.map(({ kind }) => kind).filter((kind) => !ready.includes(kind)), ...(held ? { held } : {}) });
  const blank = async (kind: MadeKind) => Boolean(await bytesAt(`/office/engine/template/blank.${kind === "hwp" ? "hwpx" : kind}`));
  // Those already here first, so that what is said of them doesn't wait for another.
  for (const one of kinds) if (!missing(one).length && (await blank(one.kind))) ready.push(one.kind);
  held = ready.length < kinds.length && saves() ? "saving" : undefined;
  await tell();
  for (const one of kinds) {
    if (ready.includes(one.kind) || held) continue;
    // Room for it, and for as much again.
    if (!(await room.fits(2 * missing(one).reduce((sum, { size = 0 }) => sum + size, 0)))) held = "room";
    for (const file of held ? [] : missing(one)) {
      await rest();
      if (!atRest()) return;
      // A disk that is full after all refuses it.
      const had = room.short();
      const came = await keepSet(cache, [file], atRest, room, true);
      if (!came && !had && room.short()) held = "room";
      if (!came) break;
      here.add(file.key);
    }
    if (!missing(one).length && (await blank(one.kind))) ready.push(one.kind);
    await tell();
  }
}
