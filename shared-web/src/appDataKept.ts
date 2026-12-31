// What an app platform app's screen leaves in this browser for its next
// opening: small texts by names of its own (the SDK's remember, recall and
// forget), to draw from at once while an action of the app's reads how
// things stand now. The screen is a frame with no origin and no storage: the
// page around it (platform-web keptData.ts) keeps them here, as it keeps the
// files the screen read (appFilesKept.ts), and hands them to that app's own
// frame and to no other's. The app's data is what the server has; these may
// be gone at any opening.
//
// They are a person's, unlike the files, so each place they are kept at is
// one person's, one app's and one workspace's — the workspace whose page the
// app is drawn in, "" for the app's own page —, and holds what the app kept
// as it stands (`of`: its package, and what the person lets it do). Another
// package, or something allowed or taken back since, and the place is emptied
// before anything of it is handed. A place is made only as the app is opened,
// the server having just answered that this person may: once let go of, a
// screen still open keeps nothing more in it.
//
// What the app marks as not sent yet (`unsent`) is what its person did that no
// server has, as what the services write is (writtenHere.ts). So it outlasts
// what empties the rest: another version of the same app has it, told which one
// left it, as long as the person took nothing back that the app still asks for;
// and once the server ended the sign-in it stays for the same person to open the
// app again, handed to no one meanwhile. It is counted and asked about as they
// sign out by hand, and goes with that. And as the server's address changes it
// comes along to the new one (appsUnsentMoved.js), where it waits beside the
// app's place till its person opens the app.
//
// They go as the files do (appFilesKept.ts letGoOfApp, letGoOfAppsBut), and
// with their person's sign-in, however it ends (keptByServices.ts).
//
// In IndexedDB, which a server at a plain http address has too, where the
// browser's caches are not; and in a database of its own, so that what an app
// writes keeps no one's typing or sign-in waiting (writtenHere.ts).
import { changesWent, letGoFirst } from "./changesLetGo";
import { APPS_CAME } from "./sendsFirstHere";
import { freesStores } from "./storesFreed";

/** Whose, which app's and which workspace's. */
export type AppPlace = { user: string; slug: string; workspace: string };

/** Where it is kept; `beside` is after the workspace of a place where what came from the server's earlier address waits, and `came` where that is noted (internal/app/address_handoff_apps.go has these names too). */
export const APP_DATA = { database: "leafen-app-data", places: "places", values: "values", beside: "\nbrought", came: APPS_CAME } as const;

/** The most one place holds, in characters of names and texts together, and how many of them; and the longest name. */
export const MOST_KEPT = { characters: 5_000_000, values: 1_000, name: 200 };
/** The most of all the places here: past it what the one opened longest ago holds goes, but for what wasn't sent. */
const MOST_CHARACTERS = 50_000_000;

/** What an app is as its screen is opened: `of` for all of it in one, its ID, its version, and what its person lets it do, not said while they are to be asked again. */
export type AppAsOpened = { of: string; app: string; version: string; lets?: Record<string, string> };
/** A value that wasn't sent: the version that left it, how much it is, and when it was left, which it is told from the same left again by (appsUnsentMoved.js). */
type Unsent = { version: string; characters: number; since?: number };
/** What is written of a place: what the app was as it kept there, when it was opened last, how much it holds, and what of it wasn't sent, by its name. */
type Held = Partial<AppAsOpened> & { of: string; opened: number; characters: number; values: number; unsent?: Map<string, Unsent> };
/** What stands for the app at a place whose person's sign-in the server ended: nothing, till they open it again. */
const NO_ONES = "";

const keyOf = ({ user, slug, workspace }: AppPlace) => [user, slug, workspace];
/** Where what came for a place from the server's earlier address waits. */
const besideOf = (place: AppPlace) => keyOf({ ...place, workspace: place.workspace + APP_DATA.beside });
/** Every value of a place: a key that goes on past the place's own, an array after every name. */
const valuesOf = (place: IDBValidKey[]) => IDBKeyRange.bound(place, [...place, []]);

/** How long what is asked of the disk is waited for, which may keep a page waiting for good: past it, as where nothing is kept. */
const WAITS_MS = 5_000;

let database: Promise<IDBDatabase | null | undefined> | null = null;

/** The database, opened once a page; null where this browser keeps nothing, undefined where, unless `make`, there is none yet. */
async function open(make: boolean): Promise<IDBDatabase | null | undefined> {
  if (database) {
    const made = await database;
    if (made || !make) return made;
  }
  const opening = asked(make);
  database = opening;
  // None there, or not to be opened: looked for again when next needed.
  void opening.then((opened) => {
    if (!opened && database === opening) database = null;
  });
  return opening;
}

const asked = (make: boolean) => new Promise<IDBDatabase | null | undefined>((opened) => {
  const request = indexedDB.open(APP_DATA.database, 1);
  let none = false;
  request.onupgradeneeded = () => {
    none = !make;
    if (none) return request.transaction?.abort();
    request.result.createObjectStore(APP_DATA.places);
    request.result.createObjectStore(APP_DATA.values);
  };
  request.onsuccess = () => {
    const made = freesStores(request.result);
    // Another tab's newer version, or the browser closing it: opened again when next needed.
    const closed = () => {
      database = null;
    };
    made.onversionchange = () => (made.close(), closed());
    made.onclose = closed;
    // What people signing out let go of while the disk didn't answer goes before any of it is read.
    letGoFirst("apps", (gone) => takeOff(made, gone.user, gone.upTo)).then(() => opened(made), () => {
      made.close();
      opened(null);
    });
  };
  request.onerror = () => opened(none ? undefined : null);
});

/** Takes off an account's places opened up to a moment. */
async function takeOff(from: IDBDatabase, user: string, upTo: number): Promise<void> {
  const transaction = from.transaction([APP_DATA.places, APP_DATA.values], "readwrite");
  const over = ended(transaction), places = transaction.objectStore(APP_DATA.places), theirs = IDBKeyRange.bound([user], [user, []]);
  const [keys, all] = await Promise.all([answered(places.getAllKeys(theirs)), answered<Held[]>(places.getAll(theirs))]);
  keys.forEach((key, at) => {
    if (!(all[at]!.opened <= upTo)) return;
    places.delete(key);
    transaction.objectStore(APP_DATA.values).delete(valuesOf(key as IDBValidKey[]));
  });
  await over;
}

const ended = (transaction: IDBTransaction) => new Promise<void>((done, failed) => {
  transaction.oncomplete = () => done();
  transaction.onabort = () => failed(transaction.error);
});

const answered = <T>(request: IDBRequest<T>) => new Promise<T>((done, failed) => {
  request.onsuccess = () => done(request.result);
  request.onerror = () => failed(request.error);
});

/**
 * Does something in one transaction, all of it or nothing; `otherwise` where it isn't done, isn't yet within the wait, or
 * nothing is kept here, and `none` where there is surely nothing.
 */
function within<T>(mode: IDBTransactionMode, make: boolean, otherwise: T, work: (places: IDBObjectStore, values: IDBObjectStore) => Promise<T>, none = otherwise): Promise<T> {
  const doing = async (): Promise<T> => {
    if (typeof indexedDB === "undefined") return none;
    const kept = await open(make);
    if (!kept) return kept === undefined ? none : otherwise;
    const transaction = kept.transaction([APP_DATA.places, APP_DATA.values], mode);
    const over = ended(transaction);
    const [came] = await Promise.all([work(transaction.objectStore(APP_DATA.places), transaction.objectStore(APP_DATA.values)), over]);
    return came;
  };
  let timer = 0;
  const past = new Promise<T>((done) => {
    timer = window.setTimeout(done, WAITS_MS, otherwise);
  });
  return Promise.race([doing().catch(() => otherwise), past]).finally(() => window.clearTimeout(timer));
}

const charactersOf = (unsent: Map<string, Unsent>) => [...unsent.values()].reduce((sum, { characters }) => sum + characters, 0);

/** Lets go of all a place holds but what wasn't sent; what is written of it then. */
async function onlyUnsent(values: IDBObjectStore, key: IDBValidKey[], held: Held): Promise<Held> {
  const unsent = held.unsent ?? new Map<string, Unsent>();
  if (!unsent.size) values.delete(valuesOf(key));
  else for (const at of await answered(values.getAllKeys(valuesOf(key))) as IDBValidKey[][]) if (!unsent.has(at.at(-1) as string)) values.delete(at);
  return { ...held, unsent, characters: charactersOf(unsent), values: unsent.size };
}

/**
 * Takes in what waits beside a place, as the place's own of another version is: one whose name waits in it already, or
 * past what it holds, goes on waiting.
 */
async function takesBrought(places: IDBObjectStore, values: IDBObjectStore, place: AppPlace, now: AppAsOpened, tookBack: (before: Record<string, string>) => boolean): Promise<void> {
  const key = keyOf(place), beside = besideOf(place), brought = await answered<Held | undefined>(places.get(beside));
  if (!brought) return;
  const its = brought.app === now.app && !tookBack(brought.lets ?? {}), waits = new Map(its ? brought.unsent : []);
  const held = await answered<Held>(places.get(key)), marked = new Map(held.unsent);
  let { characters, values: many } = held;
  for (const [name, left] of [...waits]) {
    const before = await answered<string | undefined>(values.get([...key, name]));
    const more = left.characters - (before === undefined ? 0 : name.length + before.length), one = before === undefined ? 1 : 0;
    if (marked.has(name) || characters + more > MOST_KEPT.characters || many + one > MOST_KEPT.values) continue;
    values.put(await answered<string>(values.get([...beside, name])), [...key, name]);
    marked.set(name, left);
    waits.delete(name);
    characters += more;
    many += one;
  }
  places.put({ ...held, unsent: marked, characters, values: many }, key);
  const left = await onlyUnsent(values, beside, { ...brought, unsent: waits });
  if (left.values) places.put(left, beside);
  else places.delete(beside);
}

/**
 * Has the place stand for the app as it is now, emptied of what it kept as anything else, but for what wasn't sent where
 * it is the same app's and its person took nothing back since (`tookBack`, told what they let it do before); whether it does.
 */
export function openAppPlace(place: AppPlace, now: AppAsOpened, tookBack: (before: Record<string, string>) => boolean): Promise<boolean> {
  return within("readwrite", true, false, async (places, values) => {
    const key = keyOf(place), held = await answered<Held | undefined>(places.get(key)), lets = held?.lets ?? {};
    const as = { ...now, lets: now.lets ?? lets, opened: Date.now() };
    if (held?.of === now.of) places.put({ ...held, ...as } satisfies Held, key);
    else places.put(await onlyUnsent(values, key, { ...as, characters: 0, values: 0, unsent: held?.app === now.app && !tookBack(lets) ? held.unsent : undefined }), key);
    await takesBrought(places, values, place, now, tookBack);
    return true;
  });
}

/** What was left under a name: the text, and the version of the app that left it. */
export type Left = { text: string; version?: string };

/** What the app left at the place under a name, as it stands (`of`); undefined for nothing. */
export function appDataAt(place: AppPlace, of: string, name: string): Promise<Left | undefined> {
  return within<Left | undefined>("readonly", false, undefined, async (places, values) => {
    const key = keyOf(place);
    const [held, text] = await Promise.all([answered<Held | undefined>(places.get(key)), answered<string | undefined>(values.get([...key, name]))]);
    return held?.of === of && text !== undefined ? { text, version: held.unsent?.get(name)?.version ?? held.version } : undefined;
  });
}

/** All the app left at the place that wasn't sent, by its names; undefined where that isn't known. */
export function unsentAt(place: AppPlace, of: string): Promise<({ key: string } & Left)[] | undefined> {
  return within<({ key: string } & Left)[] | undefined>("readonly", false, undefined, async (places, values) => {
    const key = keyOf(place), held = await answered<Held | undefined>(places.get(key));
    if (held?.of !== of) return undefined;
    return Promise.all([...held.unsent ?? []].map(async ([name, { version }]) => ({ key: name, text: await answered<string>(values.get([...key, name])), version })));
  });
}

/**
 * Keeps a text at the place under a name, or with null lets go of it: whether it is so now. `unsent` says that no server
 * has it yet; the same name kept without it is as any other again. More than a place holds isn't kept.
 */
export function keepAppData(place: AppPlace, of: string, name: string, text: string | null, unsent = false): Promise<boolean> {
  return within("readwrite", false, false, async (places, values) => {
    const key = keyOf(place), at = [...key, name];
    const [held, before] = await Promise.all([answered<Held | undefined>(places.get(key)), answered<string | undefined>(values.get(at))]);
    if (held?.of !== of) return false;
    const sizeOf = (kept: string | null | undefined) => (typeof kept === "string" ? name.length + kept.length : 0);
    const marked = new Map(held.unsent);
    if (unsent && text !== null) marked.set(name, { version: held.version ?? "", characters: sizeOf(text), since: Date.now() });
    else marked.delete(name);
    const next: Held = { ...held, unsent: marked, characters: held.characters - sizeOf(before) + sizeOf(text),
      values: held.values - (before === undefined ? 0 : 1) + (text === null ? 0 : 1) };
    if (text !== null && (next.characters > MOST_KEPT.characters || next.values > MOST_KEPT.values)) return false;
    if (text === null) values.delete(at);
    else values.put(text, at);
    places.put(next, key);
    if (next.characters > held.characters && !await makesRoom(places, values, key, unsent)) {
      // All of it or nothing: what went for its room stays too.
      places.transaction.abort();
      return false;
    }
    return true;
  });
}

/** Has the app let go of all it left at the place, what wasn't sent too. */
export function emptyAppPlace(place: AppPlace, of: string): Promise<boolean> {
  return within("readwrite", false, false, async (places, values) => {
    const key = keyOf(place), held = await answered<Held | undefined>(places.get(key));
    if (held?.of !== of) return false;
    places.put(await onlyUnsent(values, key, { ...held, unsent: undefined }), key);
    return true;
  });
}

/**
 * Lets go of what the places opened longest ago hold while all of them hold more than MOST_CHARACTERS, never of the one
 * at `current`: whether there is room then. What wasn't sent goes for nothing but the same of someone here (`unsent`),
 * and then only what lies for people the server signed out here.
 */
async function makesRoom(places: IDBObjectStore, values: IDBObjectStore, current: IDBValidKey[], unsent: boolean): Promise<boolean> {
  const [keys, all] = await Promise.all([answered(places.getAllKeys()), answered<Held[]>(places.getAll())]);
  let characters = all.reduce((sum, held) => sum + held.characters, 0);
  const others = all.map((held, at) => ({ key: keys[at] as IDBValidKey[], held })).filter(({ key }) => indexedDB.cmp(key, current) !== 0)
    .sort((one, other) => one.held.opened - other.held.opened);
  for (const other of others) {
    if (characters <= MOST_CHARACTERS) return true;
    const left = await onlyUnsent(values, other.key, other.held);
    characters -= other.held.characters - left.characters;
    if (left.values) places.put(other.held = left, other.key);
    else places.delete(other.key);
  }
  for (const { key, held } of unsent ? others : []) {
    if (characters <= MOST_CHARACTERS) return true;
    if (held.of !== NO_ONES) continue;
    places.delete(key);
    values.delete(valuesOf(key));
    characters -= held.characters;
  }
  return characters <= MOST_CHARACTERS;
}

/**
 * Lets go of all that is kept at the places named, and of the places: nothing more is kept there till the app is opened
 * anew. `butUnsent` has what wasn't sent stay there, for the app to be opened again by the same person. Whether it went.
 */
export function letGoOfAppData(which: (place: AppPlace) => boolean, { butUnsent = false } = {}): Promise<boolean> {
  return within("readwrite", false, false, async (places, values) => {
    const keys = await answered(places.getAllKeys()) as [string, string, string][];
    for (const key of keys.filter(([user, slug, workspace]) => which({ user, slug, workspace: workspace.split(APP_DATA.beside)[0]! }))) {
      const held = butUnsent ? await answered<Held>(places.get(key)) : undefined;
      if (held?.unsent?.size) {
        if (held.of !== NO_ONES) places.put({ ...await onlyUnsent(values, key, held), of: NO_ONES }, key);
        continue;
      }
      places.delete(key);
      values.delete(valuesOf(key));
    }
    return true;
  }, true);
}

/** Lets go of all an account's apps left here, as it signs out by hand or is deleted: whether it went. */
export async function forgetAppData(userId: string): Promise<boolean> {
  const gone = await letGoOfAppData(({ user }) => user === userId);
  if (gone) changesWent("apps", userId);
  return gone;
}

/** How many things an account's apps left here that weren't sent; it rejects where that couldn't be read in time: unknown then, never none. */
export async function unsentInApps(userId: string): Promise<number> {
  const waiting = await within<number | null>("readonly", false, null, async (places) => {
    const theirs = await answered<Held[]>(places.getAll(IDBKeyRange.bound([userId], [userId, []])));
    return theirs.reduce((sum, { unsent }) => sum + (unsent?.size ?? 0), 0);
  }, 0);
  if (waiting === null) throw new Error("What the apps left on this device to be sent couldn't be read in time.");
  return waiting;
}
