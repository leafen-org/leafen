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
// They go as the files do (appFilesKept.ts letGoOfApp, letGoOfAppsBut), and
// with their person's sign-in, however it ends (keptByServices.ts).
//
// In IndexedDB, which a server at a plain http address has too, where the
// browser's caches are not; and in a database of its own, so that what an app
// writes keeps no one's typing or sign-in waiting (writtenHere.ts).
import { freesStores } from "./storesFreed";

/** Whose, which app's and which workspace's. */
export type AppPlace = { user: string; slug: string; workspace: string };

export const APP_DATA = { database: "leafen-app-data", places: "places", values: "values" } as const;

/** The most one place holds, in characters of names and texts together, and how many of them; and the longest name. */
export const MOST_KEPT = { characters: 5_000_000, values: 1_000, name: 200 };
/** The most of all the places here: past it the one opened longest ago goes. */
const MOST_CHARACTERS = 50_000_000;

/** What is written of a place: what the app was as it kept there, when it was opened last, and how much it holds. */
type Held = { of: string; opened: number; characters: number; values: number };

const keyOf = ({ user, slug, workspace }: AppPlace) => [user, slug, workspace];
/** Every value of a place: a key that goes on past the place's own, an array after every name. */
const valuesOf = (place: IDBValidKey[]) => IDBKeyRange.bound(place, [...place, []]);

/** How long what is asked of the disk is waited for, which may keep a page waiting for good: past it, as where nothing is kept. */
const WAITS_MS = 5_000;

let database: Promise<IDBDatabase | null> | null = null;

/** The database, opened once a page; null where this browser keeps nothing, or, unless `make`, where there is none yet. */
async function open(make: boolean): Promise<IDBDatabase | null> {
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

const asked = (make: boolean) => new Promise<IDBDatabase | null>((opened) => {
  const request = indexedDB.open(APP_DATA.database, 1);
  request.onupgradeneeded = () => {
    if (!make) return request.transaction?.abort();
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
    opened(made);
  };
  request.onerror = () => opened(null);
});

const answered = <T>(request: IDBRequest<T>) => new Promise<T>((done, failed) => {
  request.onsuccess = () => done(request.result);
  request.onerror = () => failed(request.error);
});

/** Does something in one transaction, all of it or nothing; `otherwise` where it isn't done, isn't yet within the wait, or nothing is kept here. */
function within<T>(mode: IDBTransactionMode, make: boolean, otherwise: T, work: (places: IDBObjectStore, values: IDBObjectStore) => Promise<T>): Promise<T> {
  const doing = async (): Promise<T> => {
    const kept = await open(make);
    if (!kept) return otherwise;
    const transaction = kept.transaction([APP_DATA.places, APP_DATA.values], mode);
    const over = new Promise<void>((done, failed) => {
      transaction.oncomplete = () => done();
      transaction.onabort = () => failed(transaction.error);
    });
    const [came] = await Promise.all([work(transaction.objectStore(APP_DATA.places), transaction.objectStore(APP_DATA.values)), over]);
    return came;
  };
  let timer = 0;
  const past = new Promise<T>((done) => {
    timer = window.setTimeout(done, WAITS_MS, otherwise);
  });
  return Promise.race([doing().catch(() => otherwise), past]).finally(() => window.clearTimeout(timer));
}

/** Has the place stand for the app as it is now (`of`), emptied of what it kept as anything else; whether it does. */
export function openAppPlace(place: AppPlace, of: string): Promise<boolean> {
  return within("readwrite", true, false, async (places, values) => {
    const key = keyOf(place), held = await answered<Held | undefined>(places.get(key));
    if (held?.of !== of) values.delete(valuesOf(key));
    places.put(held?.of === of ? { ...held, opened: Date.now() } : { of, opened: Date.now(), characters: 0, values: 0 } satisfies Held, key);
    return true;
  });
}

/** What the app left at the place under a name, as it stands (`of`); undefined for nothing. */
export function appDataAt(place: AppPlace, of: string, name: string): Promise<string | undefined> {
  return within<string | undefined>("readonly", false, undefined, async (places, values) => {
    const key = keyOf(place);
    const [held, text] = await Promise.all([answered<Held | undefined>(places.get(key)), answered<string | undefined>(values.get([...key, name]))]);
    return held?.of === of ? text : undefined;
  });
}

/** Keeps a text at the place under a name, or with null lets go of it: whether it is so now. More than a place holds isn't kept. */
export function keepAppData(place: AppPlace, of: string, name: string, text: string | null): Promise<boolean> {
  return within("readwrite", false, false, async (places, values) => {
    const key = keyOf(place), at = [...key, name];
    const [held, before] = await Promise.all([answered<Held | undefined>(places.get(key)), answered<string | undefined>(values.get(at))]);
    if (held?.of !== of) return false;
    const sizeOf = (kept: string | null | undefined) => (typeof kept === "string" ? name.length + kept.length : 0);
    const next = { ...held, characters: held.characters - sizeOf(before) + sizeOf(text),
      values: held.values - (before === undefined ? 0 : 1) + (text === null ? 0 : 1) };
    if (text !== null && (next.characters > MOST_KEPT.characters || next.values > MOST_KEPT.values)) return false;
    if (text === null) values.delete(at);
    else values.put(text, at);
    places.put(next, key);
    if (next.characters > held.characters) await letGoPast(places, values, key);
    return true;
  });
}

/** Has the app let go of all it left at the place. */
export function emptyAppPlace(place: AppPlace, of: string): Promise<boolean> {
  return within("readwrite", false, false, async (places, values) => {
    const key = keyOf(place), held = await answered<Held | undefined>(places.get(key));
    if (held?.of !== of) return false;
    values.delete(valuesOf(key));
    places.put({ ...held, characters: 0, values: 0 }, key);
    return true;
  });
}

/** Lets go of the places opened longest ago while all of them hold more than MOST_CHARACTERS, never of the one at `current`. */
async function letGoPast(places: IDBObjectStore, values: IDBObjectStore, current: IDBValidKey[]): Promise<void> {
  const [keys, all] = await Promise.all([answered(places.getAllKeys()), answered<Held[]>(places.getAll())]);
  let characters = all.reduce((sum, held) => sum + held.characters, 0);
  for (const { key, held } of all.map((held, at) => ({ key: keys[at] as IDBValidKey[], held })).sort((one, other) => one.held.opened - other.held.opened)) {
    if (characters <= MOST_CHARACTERS) return;
    if (indexedDB.cmp(key, current) === 0) continue;
    places.delete(key);
    values.delete(valuesOf(key));
    characters -= held.characters;
  }
}

/** Lets go of all that is kept at the places named, and of the places: nothing more is kept there till the app is opened anew. */
export function letGoOfAppData(which: (place: AppPlace) => boolean): Promise<void> {
  return within<void>("readwrite", false, undefined, async (places, values) => {
    for (const key of await answered(places.getAllKeys()) as [string, string, string][]) {
      const [user, slug, workspace] = key;
      if (!which({ user, slug, workspace })) continue;
      places.delete(key);
      values.delete(valuesOf(key));
    }
  });
}
