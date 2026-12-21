// Keeping the drive on this device while offline is on: the Office and
// Hangul files the person was last at, up to a hundred and a gigabyte, those
// they asked for by name first; the two apps' screens; and the editors the
// files need. One tab does it at a time, a file after another while the page
// is at rest, and again as files change. A file the person no longer gets to,
// or may no longer download, goes from here the next time the server says so.
import { changedHere, changeList, EDITORS, fileKey, FILES, readList, SCREENS, type KeptFile, type KeptList } from "@leafen/shared-web/offlineKept";
import type { Progress } from "@leafen/shared-web/offlineMarks";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answer, api, ApiError, FILE_FIELDS, query, quoted, type DriveFile } from "../api";
import type { EngineFileList, EngineInfo } from "../engineWire.generated";
import { editorKind, editorTypes, packOf, type Pack } from "../files/editors";

const FILES_MOST = 100;
const BYTES_MOST = 1 << 30;
/** How many of the screens' and the editors' files are fetched at once, leaving the page's own requests room. */
const AT_ONCE = 4;

/** The drive's own reasons for not giving a file the person no longer gets to: a network's refusal in its place takes nothing from here. */
const SHUT = ["notFound", "insufficientFilePermissions"];

const mayKeep = (file: DriveFile) => editorKind(file.mimeType) !== null && !file.trashed && file.capabilities?.canDownload !== false && Number(file.size ?? 0) > 0;

async function bytesAt(path: string, init?: RequestInit): Promise<Response | null> {
  const response = await fetchSignedIn(path, init).catch(() => null);
  // What the worker had kept is here already: only the server's own is news.
  return response?.ok && !response.headers.has("X-Leafen-Kept") ? response : null;
}

/** The files that belong here now: those asked for, then the last ones used; and of those asked for, the ones the person no longer gets to. Null while the server can't say. */
async function wanted(list: KeptList<DriveFile>): Promise<{ files: DriveFile[]; lost: string[] } | null> {
  const types = editorTypes().map((type) => `mimeType = ${quoted(type)}`).join(" or ");
  const listed = await bytesAt(`/drive/v3/files${query({
    q: `(${types}) and trashed = false and removedByMe = false`, orderBy: "usedByMeTime desc,modifiedTime desc", pageSize: FILES_MOST,
    fields: `files(${FILE_FIELDS})`, includeItemsFromAllDrives: true, supportsAllDrives: true,
  })}`);
  const recent = ((await listed?.json().catch(() => null)) as { files: DriveFile[] } | null)?.files;
  if (!recent) return null;
  const asked: DriveFile[] = [];
  for (const id of list.asked) {
    const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}${query({ fields: FILE_FIELDS, supportsAllDrives: true })}`).catch(() => null);
    if (!response || response.headers.has("X-Leafen-Kept")) return null;
    const file = await answer<DriveFile | undefined>(response).catch((error: unknown) => (error instanceof ApiError && SHUT.includes(error.reason) ? "shut" : undefined));
    if (file === "shut") continue;
    if (!file?.id) return null;
    asked.push(file);
  }
  const files: DriveFile[] = [];
  let bytes = 0;
  for (const file of [...asked, ...recent]) {
    if (!mayKeep(file) || files.some((each) => each.id === file.id) || bytes + Number(file.size) > BYTES_MOST || files.length >= Math.max(FILES_MOST, asked.length)) continue;
    bytes += Number(file.size);
    files.push(file);
  }
  return { files, lost: list.asked.filter((id) => !asked.some((file) => file.id === id)) };
}

/** A file of a set: where it is kept, the address it comes from, and its size where the server says it. */
type SetFile = { key: string; from: string; size?: number };

/**
 * A file's answer and its bytes, whole: a copy the browser itself had kept cut short, as one that ended while writing
 * it does, is asked for again past it, and nothing is kept while what comes is still short.
 */
async function wholeAt({ from, size = 0 }: SetFile): Promise<Response | null> {
  for (const init of [undefined, { cache: "reload" }] as const) {
    const response = await bytesAt(from, init);
    const bytes = await response?.blob().catch(() => null);
    // Kept as it is, not as the answer of another address it was sent on from, which no page may be opened with.
    if (response && bytes && bytes.size >= size) return new Response(bytes, { headers: response.headers });
    if (!response) return null;
  }
  return null;
}

/**
 * Keeps a set of files that never change at their address, then drops those no longer in it: what an older set opens
 * with stays until the new one is here. Answers whether all of it is.
 */
async function keepSet(cache: Cache, files: SetFile[], live: () => boolean, within: (key: string) => boolean): Promise<boolean> {
  const held = new Set((await cache.keys()).map((request) => new URL(request.url).pathname));
  const left = files.filter(({ key }) => !held.has(key));
  let missing = left.length;
  const next = async () => {
    for (let file = left.shift(); file && live(); file = left.shift()) {
      const whole = await wholeAt(file);
      if (!whole) continue;
      await cache.put(file.key, whole);
      missing -= 1;
    }
  };
  await Promise.all(Array.from({ length: AT_ONCE }, next));
  if (missing || !live()) return false;
  const keys = new Set(files.map((file) => file.key));
  await Promise.all([...held].filter((key) => within(key) && !keys.has(key)).map((key) => cache.delete(key)));
  return true;
}

/** The screens of both apps, as this build of the server has them. */
async function keepScreens(live: () => boolean): Promise<void> {
  const cache = await caches.open(SCREENS);
  for (const app of ["/drive/", "/office/"]) {
    const response = await fetch(`${app}offline-files.json`, { cache: "no-store" }).catch(() => null);
    if (!response?.ok) continue;
    const { files } = (await response.json().catch(() => ({ files: [] }))) as { files: string[] };
    if (!files.length) continue;
    const listed = await fetch(`${app}app-files.json`, { cache: "no-store" }).catch(() => null);
    const { sizes = {} } = ((listed?.ok && (await listed.json().catch(() => null))) || {}) as { sizes?: Record<string, number> };
    const assets = files.filter((name) => name.startsWith("assets/")).map((name) => app + name);
    // The page names this build's files: it is kept once they are.
    if (!(await keepSet(cache, assets.map((path) => ({ key: path, from: path, size: sizes[path] })), live, (key) => key.startsWith(`${app}assets/`)))) continue;
    for (const name of ["", ...files.filter((name) => !name.startsWith("assets/"))]) {
      const page = live() ? await fetch(app + name, { cache: "no-cache" }).catch(() => null) : null;
      if (page?.ok) await cache.put(app + name, new Response(await page.blob(), { headers: page.headers }));
    }
  }
}

/** The editors' packages the kept files open in, only the engines of the kinds there are. */
async function keepEditors(files: DriveFile[], live: () => boolean): Promise<void> {
  const cache = await caches.open(EDITORS);
  const kept: SetFile[] = [];
  for (const pack of ["office", "hwp"] as Pack[]) {
    const kinds = new Set(files.map((file) => editorKind(file.mimeType)).filter((kind) => kind && packOf(kind) === pack));
    if (!kinds.size) continue;
    const info = (await (await bytesAt(`/office/engine/info?for=${pack}`))?.json().catch(() => null)) as Partial<EngineInfo> | null;
    // A package taken off the server, or from this person, isn't kept, nor what is here of it; the other goes on.
    if (info?.available === false) continue;
    const all = (await (await bytesAt(`/office/engine/files?for=${pack}`))?.json().catch(() => null)) as EngineFileList | null;
    if (!info?.base || !all) return;
    const engines: Record<string, string> = { document: "wordcraft", spreadsheets: "gridcraft", presentation: "deckcraft" };
    const apart = Object.entries(engines).filter(([kind]) => !kinds.has(kind as never)).map(([, engine]) => `vendor/${engine}`);
    for (const { name, size } of all.files) {
      // The package's own page as an installed app, which no editor opens and the server doesn't give here.
      if (name === "index.html") continue;
      if (!apart.some((engine) => name.startsWith(engine))) kept.push({ key: `/office/engine/${all.hash}/${name}`, from: info.base + name, size });
    }
    // The blank files a new one is made of.
    for (const ext of pack === "hwp" ? ["hwpx"] : ["docx", "xlsx", "pptx"]) await bytesAt(`/office/engine/template/blank.${ext}`);
  }
  await keepSet(cache, kept, live, () => true);
}

/** What the office asks as it starts, asked once here so that the worker has the answers. */
const startWith = ["/drive/v3/about?fields=*", "/drive/v3/settings?fields=hangulFiles", "/office/engine/info", "/office/engine/info?for=office", "/office/engine/info?for=hwp"];

/** Brings what is here to what belongs here, for one person; answers the list as it is then. */
export async function keepAll(owner: string, live: () => boolean, told: (progress: Progress, list: KeptList<DriveFile>) => void): Promise<void> {
  const list = await readList<DriveFile>();
  if (list?.owner !== owner) return;
  const now = await wanted(list);
  if (!now || !live()) return;
  /** Writes what is here in the list, where the files asked for are whatever was asked meanwhile, in this tab or another; false once offline is off. */
  const save = async () => {
    const written = await changeList<DriveFile>((held) => (live() && held.owner === owner ? { ...held, files: list.files, asked: held.asked.filter((id) => !now.lost.includes(id)) } : null));
    return written !== null;
  };
  const cache = await caches.open(FILES);
  const changed = new Set(await changedHere(owner));
  const gone = list.files.filter((file) => !now.files.some((each) => each.id === file.id) && !changed.has(file.id));
  list.files = list.files.filter((file) => !gone.includes(file));
  if (!(await save())) return;
  await Promise.all(gone.map((file) => cache.delete(fileKey(file.id))));
  if (list.files.length < now.files.length) told({ done: list.files.length, of: now.files.length }, list);
  // What opens the files first: without it they are of no use here.
  await keepScreens(live);
  await keepEditors(now.files, live);
  for (const [done, file] of now.files.entries()) {
    if (!live()) return;
    const held = list.files.find((each) => each.id === file.id);
    const revision = file.headRevisionId ?? file.modifiedTime ?? "";
    if (!held || held.revision !== revision) {
      told({ done, of: now.files.length }, list);
      // That version's own bytes where the person reads versions: one saved meanwhile comes the next time.
      const version = file.headRevisionId && file.capabilities?.canReadRevisions ? `/revisions/${encodeURIComponent(file.headRevisionId)}` : "";
      const response = await bytesAt(`/drive/v3/files/${encodeURIComponent(file.id)}${version}?alt=media&supportsAllDrives=true`);
      if (response) {
        const bytes = await response.blob();
        // All of that version and nothing else: not a network's page in its place, over the copy there is.
        if (bytes.size !== Number(file.size)) continue;
        await cache.put(fileKey(file.id), new Response(bytes, { headers: { "Content-Type": file.mimeType, "X-Leafen-Over": revision } }));
        const kept: KeptFile<DriveFile> = { id: file.id, revision, size: bytes.size, facts: file };
        list.files = [...list.files.filter((each) => each.id !== file.id), kept];
        if (!(await save())) return void (await cache.delete(fileKey(file.id)));
      }
    } else held.facts = file;
  }
  if (!(await save())) return;
  told({ done: now.files.length, of: now.files.length }, list);
  for (const path of startWith) if (live()) await bytesAt(path);
  // And what the drive asks, in its own words: the page that turned offline on had asked it before there was a worker.
  if (live()) await Promise.allSettled([api.about(), api.settings()]);
}
