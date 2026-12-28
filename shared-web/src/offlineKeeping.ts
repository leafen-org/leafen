// Keeping the drive on this device while offline is on: the Office and
// Hangul files the person was last at, up to a hundred and a gigabyte, those
// they asked for by name first; the two apps' screens; and of the editors
// what the files need. One tab does it at a time (turnToKeep), a file after
// another while the page is at rest, and again as files change: the drive's
// page all of it (leafen-drive/drive-web/src/offline/offline.ts), a page of the office's
// the files asked for by name, as no page of the drive's may be open
// (leafen-office/office-web/src/keepingAsked.ts). What weighs least and is needed first
// comes first, so that a browser short of room has what it can
// (offlineRoom.ts): the screens in the person's language, each file with what
// draws it, megabytes in all, and then what those they may change are edited
// with, tens of megabytes a kind; till that is here such a file opens to read
// (KeptFile.reads). A file the person no longer gets to, or may no longer
// download, goes from here the next time the server says so.
// Last, once every file is here and only by the drive's page, the screens'
// other languages and what a new file of each kind is made with here
// (offlineMaking.ts).
import { apiAnswered } from "./apiAnswered";
import { FILE_FIELDS } from "./driveFileFields";
import type { EngineFileList, EngineInfo } from "./engineWire.generated";
import { leaveToWorker } from "./engineFiles";
import { readShowingFileNames } from "./fileNames";
import { OFFICE_READ_TYPES, officeReadingOf, type OfficeReading } from "./officeReading";
import { changedHere, changeList, EDITORS, fileKey, FILES, letGoOf, readList, SCREENS, type KeptFacts, type KeptFile, type KeptList, type Making } from "./offlineKept";
import { keepToMake, kindsToMake } from "./offlineMaking";
import type { Progress } from "./offlineMarks";
import { roomHere, type Room } from "./offlineRoom";
import { serviceIconUrl } from "./serviceIcons";
import { fetchSignedIn } from "./signedInRequests";

const FILES_MOST = 100;
const BYTES_MOST = 1 << 30;
/** How many of the screens' and the editors' files are fetched at once, leaving the page's own requests room. */
const AT_ONCE = 4;

/** The turn to keep, which one tab has at a time. */
export const turnToKeep = "leafen-drive-offline";

/** What the drive says of a file, as far as keeping it reads it. */
export type KeepFacts = KeptFacts & {
  size?: string; trashed?: boolean; headRevisionId?: string; modifiedTime?: string;
  capabilities?: { canDownload?: boolean; canEdit?: boolean; canReadRevisions?: boolean };
};
type List = KeptList<KeepFacts>;

/** The drive's own reasons for not giving a file the person no longer gets to: a network's refusal in its place takes nothing from here. */
const SHUT = ["notFound", "insufficientFilePermissions"];

const mayKeep = (file: KeepFacts) => officeReadingOf("", file.mimeType) !== null && !file.trashed && file.capabilities?.canDownload !== false && Number(file.size ?? 0) > 0;

export async function bytesAt(path: string, init?: RequestInit): Promise<Response | null> {
  const response = await fetchSignedIn(path, init).catch(() => null);
  // What the worker had kept is here already: only the server's own is news.
  return response?.ok && !response.headers.has("X-Leafen-Kept") ? response : null;
}

export const jsonAt = async <T>(path: string): Promise<T | null> => ((await (await bytesAt(path))?.json().catch(() => null)) ?? null) as T | null;

/** The drive's facts as its screens read them: each file by the name shown of it (fileNames.ts). */
const factsOf = <T>(text: string): T => readShowingFileNames(text, (one) => typeof one.mimeType === "string", ["name", "title", "originalFilename"]) as T;

const fields = (more: Record<string, string>) => new URLSearchParams({ supportsAllDrives: "true", ...more }).toString();

/** The files the person was last at; null while the server can't say. */
async function lastUsed(): Promise<KeepFacts[] | null> {
  const types = OFFICE_READ_TYPES.map((type) => `mimeType = '${type}'`).join(" or ");
  const listed = await bytesAt(`/drive/v3/files?${fields({
    q: `(${types}) and trashed = false and removedByMe = false`, orderBy: "usedByMeTime desc,modifiedTime desc", pageSize: String(FILES_MOST),
    fields: `files(${FILE_FIELDS})`, includeItemsFromAllDrives: "true",
  })}`);
  const text = await listed?.text().catch(() => "");
  try {
    return text ? factsOf<{ files?: KeepFacts[] }>(text).files ?? null : null;
  } catch {
    return null;
  }
}

/** What the drive says of a file; "shut" of one the person no longer gets to, null while the server can't say. */
async function factsAt(id: string): Promise<KeepFacts | "shut" | null> {
  const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}?${fields({ fields: FILE_FIELDS })}`).catch(() => null);
  if (!response || response.headers.has("X-Leafen-Kept") || !(await apiAnswered(response))) return null;
  if (!response.ok) {
    const refusal = (await response.json().catch(() => null)) as { error?: { errors?: { reason?: string }[] } } | null;
    return SHUT.includes(refusal?.error?.errors?.[0]?.reason ?? "") ? "shut" : null;
  }
  try {
    const facts = factsOf<KeepFacts>(await response.text());
    return facts.id ? facts : null;
  } catch {
    return null;
  }
}

/** The files that belong here now: those asked for, then, with `recent`, the last ones used; and of those asked for, the ones the person no longer gets to. Null while the server can't say. */
async function wanted(list: List, recent: boolean): Promise<{ files: KeepFacts[]; lost: string[] } | null> {
  const last = recent ? await lastUsed() : [];
  if (!last) return null;
  const asked: KeepFacts[] = [];
  for (const id of list.asked) {
    const file = await factsAt(id);
    if (file === "shut") continue;
    if (!file) return null;
    asked.push(file);
  }
  const files: KeepFacts[] = [];
  let bytes = 0;
  for (const file of [...asked, ...last.filter(({ id }) => !list.turnedOff?.includes(id))]) {
    if (!mayKeep(file) || files.some((each) => each.id === file.id) || bytes + Number(file.size) > BYTES_MOST || files.length >= Math.max(FILES_MOST, asked.length)) continue;
    bytes += Number(file.size);
    files.push(file);
  }
  return { files, lost: list.asked.filter((id) => !asked.some((file) => file.id === id)) };
}

/** A file of a set: where it is kept, the address it comes from, and its size where the server says it. */
export type SetFile = { key: string; from: string; size?: number };

/**
 * A file's answer and its bytes, whole: a copy the browser itself had kept cut short, as one that ended while writing
 * it does, is asked for again past it, and nothing is kept while what comes is still short.
 */
async function wholeAt({ from, size = 0 }: SetFile, last: boolean): Promise<Response | null> {
  for (const init of [{}, { cache: "reload" }] as const) {
    const response = await bytesAt(from, { ...init, ...(last ? { priority: "low" } : {}) });
    const bytes = await response?.blob().catch(() => null);
    // Kept as it is, not as the answer of another address it was sent on from, which no page may be opened with.
    if (response && bytes && bytes.size >= size) return new Response(bytes, { headers: response.headers });
    if (!response) return null;
  }
  return null;
}

export const keysOf = async (cache: Cache) => new Set((await cache.keys()).map((request) => new URL(request.url).pathname));

/**
 * Keeps a set of files that never change at their address, `last` one after another behind whatever else is asked for.
 * Answers whether all of it is here: a set there is no room for isn't, and none of what came of it stays.
 */
export async function keepSet(cache: Cache, files: SetFile[], live: () => boolean, room: Room, last = false): Promise<boolean> {
  const held = await keysOf(cache);
  const coming = files.filter(({ key }) => !held.has(key));
  const bytes = coming.reduce((sum, { size = 0 }) => sum + size, 0);
  if (coming.length && !(await room.fits(bytes))) return false;
  const left = [...coming];
  let missing = left.length;
  let full = false;
  const next = async () => {
    for (let file = left.shift(); file && live() && !full; file = left.shift()) {
      const whole = await wholeAt(file, last);
      if (!whole || full) continue;
      // The worker keeps most of them as they pass (leafen-drive/drive-web/public/sw.js): written again, one would take its room twice.
      if (!(await cache.match(file.key, { ignoreVary: true })) && !(await room.put(cache, file.key, whole, bytes))) return void (full = true);
      missing -= 1;
    }
  };
  await Promise.all(Array.from({ length: last ? 1 : AT_ONCE }, next));
  if (full) await Promise.all(coming.map(({ key }) => cache.delete(key, { ignoreVary: true })));
  return !missing && live();
}

/** Drops what is no longer in a set, once the whole of it is here: what an older set opens with stays until then. */
async function dropOthers(cache: Cache, files: SetFile[], within: (key: string) => boolean): Promise<void> {
  const keys = new Set(files.map((file) => file.key));
  await Promise.all([...(await keysOf(cache))].filter((key) => within(key) && !keys.has(key)).map((key) => cache.delete(key)));
}

/** The drive's mark, at the sizes both apps' screens draw it. */
const marks = [16, 32, 48, 96].map((px) => serviceIconUrl("drive", px));

/** The screens of both apps, as this build of the server has them: `own`, what they open with in the language of this one, and then the `others`, to change to. */
async function screensHere(live: () => boolean, room: Room) {
  const cache = await caches.open(SCREENS);
  const spoken = document.documentElement.lang.toLowerCase();
  const speaks = (language: string) => [spoken, spoken.split("-")[0]].includes(language.toLowerCase());
  const others: SetFile[][] = [];
  return {
    async own(): Promise<void> {
      for (const app of ["/drive/", "/office/"]) {
        const response = await fetch(`${app}offline-files.json`, { cache: "no-store" }).catch(() => null);
        if (!response?.ok) continue;
        const { files, languages = {} } = (await response.json().catch(() => ({ files: [] }))) as { files: string[]; languages?: Record<string, string[]> };
        if (!files.length) continue;
        const listed = await fetch(`${app}app-files.json`, { cache: "no-store" }).catch(() => null);
        const { sizes = {} } = ((listed?.ok && (await listed.json().catch(() => null))) || {}) as { sizes?: Record<string, number> };
        const assets = files.filter((name) => name.startsWith("assets/")).map((name) => app + name).map((path) => ({ key: path, from: path, size: sizes[path] }));
        const later = new Set(Object.entries(languages).filter(([language]) => !speaks(language)).flatMap(([, names]) => names.map((name) => app + name)));
        // The page names this build's files: it is kept once those it opens with are.
        if (!(await keepSet(cache, assets.filter(({ key }) => !later.has(key)), live, room))) continue;
        await dropOthers(cache, assets, (key) => key.startsWith(`${app}assets/`));
        const pages = ["", ...files.filter((name) => !name.startsWith("assets/"))].map((name) => app + name);
        for (const path of app === "/drive/" ? [...pages, ...marks] : pages) {
          const page = live() ? await fetch(path, { cache: "no-cache" }).catch(() => null) : null;
          const bytes = page?.ok ? await page.blob() : null;
          if (page && bytes) await room.put(cache, path, new Response(bytes, { headers: page.headers }), bytes.size);
        }
        others.push(assets.filter(({ key }) => later.has(key)));
      }
    },
    async others(): Promise<void> {
      for (const files of others) if (live()) await keepSet(cache, files, live, room);
    },
  };
}

/** What of a package a file opens with: what it is read with, and to edit it the fonts and its kind's engine too. */
export type Part = "reading" | "fonts" | "wordcraft" | "gridcraft" | "deckcraft";
export const engines = { docx: "wordcraft", xlsx: "gridcraft", pptx: "deckcraft" } as const;
const partOf = (name: string): Part => Object.values(engines).find((engine) => name.startsWith(`vendor/${engine}`))
  ?? (/^vendor\/(?:noto-|carlito|caladea|liberation)/u.test(name) ? "fonts" : "reading");

/** The editors' packages as the kept files need them, each part of one kept once however many files do. */
async function editorsHere(live: () => boolean, room: Room) {
  const cache = await caches.open(EDITORS);
  const packs = new Map<OfficeReading["pack"], Promise<(SetFile & { part: Part })[] | null>>();
  const parts = new Map<string, Promise<boolean>>();
  const kept: SetFile[] = [];
  /** A package's files; none of one taken off the server, or from this person, and null while the server can't say. */
  const filesOf = (pack: OfficeReading["pack"]) => {
    const had = packs.get(pack);
    if (had) return had;
    const asking = (async () => {
      const info = await jsonAt<Partial<EngineInfo>>(`/office/engine/info?for=${pack}`);
      if (info?.available === false) return [];
      const all = await jsonAt<EngineFileList>(`/office/engine/files?for=${pack}`);
      if (!info?.base || !all) return null;
      // Not the package's own page as an installed app, which no editor opens and the server doesn't give here.
      return all.files.filter(({ name }) => name !== "index.html")
        .map(({ name, size }) => ({ part: pack === "hwp" ? "reading" as const : partOf(name), key: `/office/engine/${all.hash}/${name}`, from: info.base + name, size }));
    })();
    packs.set(pack, asking);
    return asking;
  };
  const keepPart = (pack: OfficeReading["pack"], part: Part) => {
    const had = parts.get(`${pack}/${part}`);
    if (had) return had;
    const keeping = filesOf(pack).then(async (files) => {
      const ours = files?.filter((file) => file.part === part);
      kept.push(...ours ?? []);
      if (!ours) return false;
      if (await keepSet(cache, ours, live, room)) return true;
      // Files of a package the server has no more take room the ones it has now could have: no screen asks for them again.
      const now = room.short() && live() ? await Promise.all([filesOf("office"), filesOf("hwp")]) : [null];
      if (!now.every((files) => files !== null)) return false;
      const held = (await keysOf(cache)).size;
      await dropOthers(cache, now.flat() as SetFile[], () => true);
      return (await keysOf(cache)).size < held && keepSet(cache, ours, live, room);
    });
    parts.set(`${pack}/${part}`, keeping);
    return keeping;
  };
  return {
    /** Keeps what a file is read with: whether all of it is here. A Hangul one's is one with its editor. */
    reads: (file: KeepFacts): Promise<boolean> => keepPart(officeReadingOf("", file.mimeType)!.pack, "reading"),
    /** Keeps what a file is edited with, beside: whether all of it is here, or the person only reads it. */
    async edits(file: KeepFacts): Promise<boolean> {
      const { pack, kind } = officeReadingOf("", file.mimeType)!;
      if (kind === "hwp" || file.capabilities?.canEdit === false) return true;
      return (await keepPart(pack, "fonts")) && (await keepPart(pack, engines[kind]));
    },
    /**
     * Keeps the fonts what is only read is read in, drops what neither the files need nor a new one is made with — an
     * older package's, or a kind's no longer made —, and then, at rest, keeps what new files are made with.
     */
    async finish(files: KeepFacts[], atRest: () => boolean, told: (making: Making) => Promise<void>): Promise<void> {
      if (files.some((file) => officeReadingOf("", file.mimeType)!.pack === "office")) await keepPart("office", "fonts");
      const kinds = await kindsToMake(filesOf);
      if (!kinds || !live()) return;
      if ((await Promise.all(parts.values())).every(Boolean) && live()) await dropOthers(cache, [...kept, ...kinds.flatMap((kind) => kind.files)], () => true);
      if (live()) await keepToMake(cache, kinds, atRest, room, told);
      await leaveToWorker(await keysOf(cache)).catch(() => undefined);
    },
  };
}

/** What the office asks as it starts, asked once here so that the worker has the answers. */
const startWith = ["/drive/v3/about?fields=*", "/drive/v3/settings?fields=hangulFiles", "/office/engine/info", "/office/engine/info?for=office", "/office/engine/info?for=hwp"];

/**
 * Brings what is here to what belongs here, for one person, telling of the list as it is after each file. With
 * `recent`, all of it; without, only the files asked for by name, everything else left as it is. Answers whether there
 * was room for the files and what opens them.
 */
export async function keepAll(owner: string, live: () => boolean, told: (progress: Progress, list: List) => void, { recent, atRest = live }: {
  recent: boolean;
  /** Whether nothing else waits for this turn: what new files are made with comes only then. */
  atRest?: () => boolean;
}): Promise<boolean> {
  const room = roomHere();
  const list = await readList<KeepFacts>();
  if (list?.owner !== owner) return true;
  const now = await wanted(list, recent);
  if (!now || !live()) return true;
  const cache = await caches.open(FILES);
  const changed = new Set(await changedHere(owner));
  /**
   * Writes what is here in the list, where the files asked for are whatever was asked meanwhile, in this tab or another,
   * and one turned off meanwhile is no longer; false once offline is off.
   */
  const save = async () => {
    const written = await changeList<KeepFacts>((held) => (live() && held.owner === owner ? {
      ...held, files: list.files.filter(({ id }) => changed.has(id) || !held.turnedOff?.includes(id)), asked: held.asked.filter((id) => !now.lost.includes(id)),
    } : null));
    if (written) list.files = written.files;
    return written !== null;
  };
  const belongs = (id: string) => changed.has(id) || now.files.some((file) => file.id === id) || !(recent || list.asked.includes(id));
  const gone = list.files.filter(({ id }) => !belongs(id)).map(({ id }) => id);
  list.files = list.files.filter(({ id }) => belongs(id));
  if (!(await save())) return true;
  await letGoOf(gone);
  // Bytes in no list, as a page that ended between the two left them.
  const listed = new Set(list.files.map(({ id }) => fileKey(id)));
  await Promise.all([...(await keysOf(cache))].filter((key) => key.startsWith(fileKey("")) && !listed.has(key)).map((key) => cache.delete(key, { ignoreVary: true })));
  const of = now.files.length;
  const heldOf = (id: string) => list.files.find((each) => each.id === id);
  /** Those that open as they are to. */
  const here = () => now.files.filter(({ id }) => heldOf(id) && !heldOf(id)!.reads).length;
  const say = () => told({ done: here(), of }, list);
  if (here() < of) say();
  // What opens the files first: without it they are of no use here.
  const screens = await screensHere(live, room);
  await screens.own();
  if (here() < of) for (const path of startWith) if (live()) await bytesAt(path);
  const editors = await editorsHere(live, room);
  const edited = (file: KeepFacts) => file.capabilities?.canEdit !== false && officeReadingOf("", file.mimeType)!.kind !== "hwp";
  for (const file of now.files) {
    const drawn = await editors.reads(file);
    if (!live()) return !room.short();
    const held = heldOf(file.id);
    const revision = file.headRevisionId ?? file.modifiedTime ?? "";
    if (held?.revision === revision) {
      held.facts = file;
      continue;
    }
    // What draws it isn't all here: it comes the next time, and a copy of it that is stays.
    if (!drawn || !(await room.fits(Number(file.size)))) continue;
    // That version's own bytes where the person reads versions: one saved meanwhile comes the next time.
    const version = file.headRevisionId && file.capabilities?.canReadRevisions ? `/revisions/${encodeURIComponent(file.headRevisionId)}` : "";
    const response = await bytesAt(`/drive/v3/files/${encodeURIComponent(file.id)}${version}?alt=media&supportsAllDrives=true`);
    if (!response) continue;
    const bytes = await response.blob();
    // All of that version and nothing else: not a network's page in its place, over the copy there is.
    if (bytes.size !== Number(file.size)) continue;
    const answer = new Response(bytes, { headers: { "Content-Type": file.mimeType, "X-Leafen-Over": revision } });
    if (!(await room.put(cache, fileKey(file.id), answer, bytes.size))) continue;
    const reads = held ? held.reads : edited(file) || undefined;
    const kept: KeptFile<KeepFacts> = { id: file.id, revision, size: bytes.size, facts: file, ...(reads ? { reads } : {}) };
    list.files = [...list.files.filter((each) => each.id !== file.id), kept];
    const saved = await save();
    if (!heldOf(file.id) || !saved) await letGoOf([file.id]);
    if (!saved) return true;
    say();
  }
  // Then what those the person may change are edited with.
  for (const file of now.files) {
    const held = heldOf(file.id);
    if (!held) continue;
    const ready = await editors.edits(file);
    if (!live()) return !room.short();
    if (ready === !held.reads) continue;
    if (ready) delete held.reads;
    else held.reads = true;
    if (!(await save())) return true;
    say();
  }
  if (!(await save())) return true;
  const enough = !room.short();
  if (!recent) return enough;
  told({ done: of, of }, list);
  await screens.others();
  for (const path of startWith) if (live()) await bytesAt(path);
  await editors.finish(now.files, atRest, async (making) => {
    const written = await changeList<KeepFacts>((held) => (live() && held.owner === owner ? { ...held, making } : null));
    if (!written) return;
    list.making = making;
    told({ done: of, of }, list);
  });
  return enough;
}
