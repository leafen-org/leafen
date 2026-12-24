// The pictures, sounds, films and fonts of an app — an app platform app or a
// page plugin — that its screen read, and what a page plugin's read with a
// request of its own (an engine's WebAssembly, its data), kept in this
// browser for its next opening. The screen is a frame with no origin, and Chrome keeps nothing
// such a frame reads: all of an app's files came again at every opening. The
// page around the frame (appFilesHanded.ts) keeps them here, in the browser's
// caches — by the app and its package's digest, so a new version shares
// nothing with the one before —, and hands them to that app's own frame and
// to no other's.
//
// What is kept is the app's package, the same for everyone it is given to,
// and nothing of a person's. An app removed, or no longer the person's to
// open, has none of it kept: it goes as its page is refused
// (letGoOfApp) and as the start screen reads which apps there are
// (letGoOfAppsBut), and all of it goes as someone signs out here by hand. A
// page with no such caches — one not served over https, but the computer's
// own — keeps nothing, and the frame reads from the server as it would.
//
// What an app's screen leaves here itself is its person's (appDataKept.ts),
// and goes at the same two moments, by the same two calls.
import { letGoOfAppData } from "./appDataKept";
import { putWhole } from "./keptWhole";
import { FRAMES_KEPT } from "./wholeFiles";

const KEPT = "leafen-app-files";
/** When the app was opened last, in what is written of each of its pages. */
const OPENED = "X-Leafen-Opened";
/** The most of all apps' files kept here: past it the app opened longest ago goes. */
const MOST_BYTES = 256 << 20;

/** A font as a style sheet or a page describes it. */
export type Face = { family: string; style?: string; weight?: string; stretch?: string; unicodeRange?: string };
/** A font a style sheet of the app's names, and the package's file it is. */
export type KeptFace = Face & { file: string };

/** What one of an app's pages read: the files handed to it at its next opening, the style sheets, and the fonts those name. */
type PageRead = { files: string[]; faces: KeptFace[]; sheets: string[] };

/** What a page plugin's files are kept under, by its install: an app platform app's are under its slug, which holds no ":". */
export const pluginApp = (installId: string) => `${PLUGIN}${installId}`;
const PLUGIN = "plugin:";

const canKeep = () => typeof caches !== "undefined";
const folderOf = (app: string) => `${window.location.origin}/a/${encodeURIComponent(app)}/_/kept/`;
const packageOf = (app: string, digest: string) => `${folderOf(app)}${digest}/`;
const fileKey = (at: string, name: string) => `${at}files/${encodeURIComponent(name)}`;
const pageKey = (at: string, page: string) => `${at}pages/${encodeURIComponent(page)}`;

// What something is kept of, by each app: its package and which of its pages, in the page's storage. It is read
// at once, where the browser may take half a second to start what it keeps the files with: a page with nothing kept
// opens as if there were no keeping, and one with something waits for it.
const NOTED = "leafen:app-files-kept";
type Noted = Record<string, { digest: string; pages: string[] }>;
function noted(): Noted {
  try {
    return (JSON.parse(window.localStorage.getItem(NOTED) ?? "{}") ?? {}) as Noted;
  } catch {
    return {};
  }
}
function note(change: (kept: Noted) => void): void {
  try {
    const kept = noted();
    change(kept);
    if (Object.keys(kept).length) window.localStorage.setItem(NOTED, JSON.stringify(kept));
    else window.localStorage.removeItem(NOTED);
  } catch {
    // Read from the server next time.
  }
}

/** Whether something is kept for a page of an app's package. */
export function isKept(app: string, digest: string, page: string): boolean {
  const kept = canKeep() ? noted()[app] : undefined;
  return kept?.digest === digest && kept.pages.includes(page);
}

/** Has the browser start what it keeps the files with, as a page that is to hand some loads: the first look into it takes longest, up to a second where the computer is busy. */
export function warmKept(app: string): void {
  if (canKeep() && noted()[app]) void caches.open(KEPT).then((cache) => cache.match(folderOf(app))).catch(() => undefined);
}

async function pageRead(cache: Cache, at: string, page: string): Promise<PageRead> {
  const kept = (await (await cache.match(pageKey(at, page)))?.json().catch(() => null)) as Partial<PageRead> | null | undefined;
  return { files: kept?.files ?? [], faces: kept?.faces ?? [], sheets: kept?.sheets ?? [] };
}

/** What a page is handed of what it read before: files, and its style sheets as they were written, which name some of them. */
export type Handed = { files: [string, Blob][]; sheets: [string, string][] };

/** What is kept of the files one of an app's pages read, each whole by the size the server says; null for nothing. */
export async function keptForPage(app: string, digest: string, page: string, sizesOf: () => Promise<Record<string, number>>): Promise<Handed | null> {
  if (!isKept(app, digest, page)) return null;
  const at = packageOf(app, digest);
  const [cache, sizes] = await Promise.all([caches.open(KEPT), sizesOf()]);
  const read = await pageRead(cache, at, page);
  const found = await Promise.all(read.files.map(async (name): Promise<[string, Blob] | null> => {
    const file = await (await cache.match(fileKey(at, name)))?.blob().catch(() => undefined);
    return file && file.size === sizes[name] ? [name, file] : null;
  }));
  const sheets = await Promise.all(read.sheets.map(async (name): Promise<[string, string] | null> => {
    const text = await (await cache.match(fileKey(at, name)))?.text().catch(() => undefined);
    return text === undefined ? null : [name, text];
  }));
  return { files: found.filter((each) => each !== null), sheets: sheets.filter((each) => each !== null) };
}

/** The kinds of file a frame can be handed: pictures, sounds, films and fonts by their names, never a script or a page. */
const HANDED = /\.(png|jpe?g|webp|gif|avif|svg|bmp|ico|mp3|ogg|oga|opus|m4a|aac|wav|flac|weba|mp4|m4v|webm|mov|ogv|woff2?|ttf|otf)$/iu;
/** And of what its page read with a request of its own, any but a script, a page or a style, as their names say. */
const FETCHED = /\.(?!(?:[cm]?[jt]sx?|x?html?|css|map)$)[a-z0-9]{1,12}$/iu;
const PICTURE = /\.(png|jpe?g|webp|gif|avif|svg|bmp|ico)$/iu;

/** One at a time in this browser: the blocks of a page, and its tabs, each keep what their app read. */
async function alone(work: () => Promise<void>): Promise<void> {
  await (navigator.locks ? navigator.locks.request(KEPT, work) : work());
}

/**
 * Keeps what one of an app's pages read, for its next opening: the files `folder` answers this person, read again —
 * from the browser's own copy where it has the frame's, else from the server, one at a time and behind what the screen
 * asks for —, its style sheets, and what those name, which a page isn't told that it read: the pictures, and of the
 * fonts those it drew with (`faces`). One of another package than `digest`,
 * the app updated meanwhile, isn't kept — a plugin's address names its package itself —; the first of this one is, and
 * what there was of the package before goes.
 */
export async function keepPageRead({ app, digest, page, folder, sizes, names, fetched, faces }: {
  app: string; digest: string; page: string; folder: string; sizes: Record<string, number>; names: readonly string[]; fetched: readonly string[]; faces: readonly Face[];
}): Promise<void> {
  const ours = names.filter((name) => Object.hasOwn(sizes, name));
  const media = ours.filter((name) => HANDED.test(name) || fetched.includes(name) && FETCHED.test(name)), styles = ours.filter((name) => /\.css$/iu.test(name));
  if (!canKeep() || !media.length && !styles.length) return;
  const at = packageOf(app, digest), named = app.startsWith(PLUGIN);
  const same = (answer: Response | null) => {
    if (answer?.ok && (named || answer.headers.get("ETag")?.includes(digest))) return answer;
    void answer?.body?.cancel().catch(() => undefined);
    return null;
  };
  const read = async (name: string) => {
    const address = new URL(pathOf(name), folder).href;
    return (FRAMES_KEPT ? same(await fetch(address, { cache: "only-if-cached", mode: "same-origin" }).catch(() => null)) : null)
      ?? same(await fetch(address, { cache: "no-store", priority: "low" }).catch(() => null));
  };
  await alone(async () => {
    const cache = await caches.open(KEPT);
    const { files, faces: described, sheets } = await pageRead(cache, at, page);
    const unread = styles.filter((name) => !sheets.includes(name)), drawn: string[] = [];
    for (const sheet of unread) {
      const answer = await read(sheet);
      if (!answer) continue;
      const text = await answer.text();
      await cache.put(fileKey(at, sheet), new Response(text, { headers: { "Content-Type": "text/css; charset=utf-8", "Content-Length": `${text.length}` } }));
      described.push(...facesOf(text, sheet, sizes));
      drawn.push(...picturesOf(text, sheet, sizes));
      sheets.push(sheet);
    }
    drawn.push(...described.filter((face) => faces.some((each) => sameFace(each, face))).map(({ file }) => file));
    const now: PageRead = { files: [...new Set([...files, ...media, ...drawn])], faces: described, sheets };
    const write = () => cache.put(pageKey(at, page), new Response(JSON.stringify(now), { headers: { "Content-Type": "application/json", [OPENED]: String(Date.now()) } }));
    // The sheets read aren't again, whatever they name.
    if (unread.length) await write();
    let some = false, more = false;
    for (const name of now.files) {
      if (!await cache.match(fileKey(at, name))) {
        const answer = await read(name);
        if (!answer || !await putWhole(cache, fileKey(at, name), answer, { whole: sizes[name] })) continue;
        if (!more) await letGo(cache, (url) => url.startsWith(folderOf(app)) && !url.startsWith(at));
        more = true;
      }
      if (some) continue;
      // Said from the first on, at each opening: a page left before the last has what came, and the app was opened now.
      some = true;
      await write();
      note((kept) => {
        const pages = kept[app]?.digest === digest ? kept[app].pages : [];
        kept[app] = { digest, pages: [...new Set([...pages, page])] };
      });
    }
    if (more) await letGoPast(cache, at);
  }).catch(() => undefined);
}

const pathOf = (name: string) => name.split("/").map(encodeURIComponent).join("/");
const plain = (family: string) => family.replace(/^(["'])(.*)\1$/u, "$2");
/** Whether a page's font is the one a sheet describes. */
const sameFace = (one: Face, other: Face) => plain(one.family) === plain(other.family) &&
  (["style", "weight", "stretch", "unicodeRange"] as const).every((name) => !other[name] || one[name] === other[name]);

/** The package's own file an address in one of its style sheets names, "" for any other. */
function fileNamed(address: string, sheet: string, sizes: Record<string, number>): string {
  const from = new URL(pathOf(sheet), "https://package.invalid/"), file = URL.canParse(address, from) ? new URL(address, from) : null;
  const name = file?.origin === from.origin && !file.hash ? decodeURIComponent(file.pathname.slice(1)) : "";
  return Object.hasOwn(sizes, name) ? name : "";
}

/** The fonts a style sheet names that are the package's own files, in the sheet's words. */
function facesOf(text: string, sheet: string, sizes: Record<string, number>): KeptFace[] {
  const style = new CSSStyleSheet();
  style.replaceSync(text);
  return [...style.cssRules].flatMap((rule) => {
    if (!(rule instanceof CSSFontFaceRule)) return [];
    const said = (name: string) => rule.style.getPropertyValue(name).trim();
    const file = fileNamed(/^url\(\s*"?([^")]+)"?\s*\)/u.exec(said("src"))?.[1] ?? "", sheet, sizes);
    if (!file) return [];
    const described = { style: said("font-style"), weight: said("font-weight"), stretch: said("font-stretch"), unicodeRange: said("unicode-range") };
    return [{ family: plain(said("font-family")), file, ...Object.fromEntries(Object.entries(described).filter(([, value]) => value)) }];
  });
}

/** The pictures a style sheet names that are the package's own files. */
const picturesOf = (text: string, sheet: string, sizes: Record<string, number>) =>
  [...text.matchAll(/url\(\s*(["']?)([^"')]+)\1\s*\)/gu)].map(([, , address]) => fileNamed(address.trim(), sheet, sizes)).filter((name) => PICTURE.test(name));

/** The app an address of the kept files' is under. */
const appOf = (url: string) => decodeURIComponent(new URL(url).pathname.split("/")[2] ?? "");

async function letGo(cache: Cache, which: (url: string) => boolean): Promise<void> {
  for (const key of await cache.keys()) if (which(key.url)) await cache.delete(key);
}

/** Lets go of the apps opened longest ago while all that is kept is more than MOST_BYTES, never of the one at `current`. */
async function letGoPast(cache: Cache, current: string): Promise<void> {
  const apps = new Map<string, { bytes: number; opened: number }>();
  for (const key of await cache.keys()) {
    const at = /^.*?\/_\/kept\/[^/]+\//u.exec(key.url)?.[0] ?? key.url, headers = (await cache.match(key))?.headers;
    const app = apps.get(at) ?? { bytes: 0, opened: 0 };
    app.bytes += Number(headers?.get("Content-Length") ?? 0);
    app.opened = Math.max(app.opened, Number(headers?.get(OPENED) ?? 0));
    apps.set(at, app);
  }
  let all = [...apps.values()].reduce((sum, { bytes }) => sum + bytes, 0);
  for (const [at, { bytes }] of [...apps].sort(([, one], [, other]) => one.opened - other.opened)) {
    if (all <= MOST_BYTES) return;
    if (at === current) continue;
    const app = appOf(at), digest = at.split("/").at(-2);
    note((kept) => { if (kept[app]?.digest === digest) delete kept[app]; });
    await letGo(cache, (url) => url.startsWith(at));
    all -= bytes;
  }
}

/**
 * Lets go of all that is kept of an app: it is removed, stopped, or not `person`'s to open — of what its screen left here
 * then, only theirs.
 */
export async function letGoOfApp(slug: string, person?: string): Promise<void> {
  await Promise.all([letGoOfApps((app) => app === slug), letGoOfAppData((place) => place.slug === slug && (person === undefined || place.user === person))]);
}

/** Lets go of what is kept of every app but these: those there are for `person` to open. */
export async function letGoOfAppsBut(slugs: readonly string[], person: string): Promise<void> {
  await Promise.all([letGoOfApps((app) => !app.startsWith(PLUGIN) && !slugs.includes(app)), letGoOfAppData((place) => place.user === person && !slugs.includes(place.slug))]);
}

/** Lets go of what is kept of every page plugin but these installs: those the person may use. */
export const letGoOfPluginsBut = (installs: readonly string[]): Promise<void> =>
  letGoOfApps((app) => app.startsWith(PLUGIN) && !installs.includes(app.slice(PLUGIN.length)));

/** Lets go of the files kept of the apps named, of every one with no choice given. */
export async function letGoOfApps(which: (app: string) => boolean = () => true): Promise<void> {
  if (!canKeep() || !await caches.has(KEPT).catch(() => false)) return;
  note((kept) => Object.keys(kept).filter(which).forEach((app) => delete kept[app]));
  await alone(async () => {
    const cache = await caches.open(KEPT);
    await letGo(cache, (url) => which(appOf(url)));
    if (!(await cache.keys()).length) await caches.delete(KEPT);
  }).catch(() => undefined);
}
