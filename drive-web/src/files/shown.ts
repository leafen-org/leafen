// What the drive's lists show beside what the server last said: each list
// kept by its key, so one gone back to shows at once; what is done to items
// shown in every list before the server answers, and laid on what is read
// until it has; and how each list orders and what it holds, so an item
// changed goes where it now belongs (shared-web/src/listKept.ts).
import { keptLists, listEdits, type ListEdit } from "@leafen/shared-web/listPages";
import { FOLDER, type DriveFile } from "../api";
import { language } from "../i18n";
import { likeFolder } from "./shortcuts";

export const keptFiles = keptLists<DriveFile>();
export const fileEdits = listEdits<DriveFile>(keptFiles);

/** What a list holds — true, false, or undefined where only the server says — and in what order. */
export type ListRule = { belongs?: (file: DriveFile) => boolean | undefined; compare?: (one: DriveFile, other: DriveFile) => number };
const rules = new Map<string, ListRule>();

/** Says what the list of a key holds and in what order; its screen says it as it shows it. */
export function ruleFor(key: string, rule: ListRule): void {
  rules.set(key, rule);
}

/** Items an action of the screens is changing, which the server's word on them waits for (doing.ts). */
const pending = new Map<string, number>();
export const isPending = (id: string): boolean => pending.has(id);
export function holdPending(ids: string[]): () => void {
  for (const id of ids) pending.set(id, (pending.get(id) ?? 0) + 1);
  return () => {
    for (const id of ids) {
      const left = (pending.get(id) ?? 1) - 1;
      if (left > 0) pending.set(id, left);
      else pending.delete(id);
    }
  };
}

/** An item as an edit gives it: some of its facts, or all of them. */
export type Facts = Partial<DriveFile> & { id: string };
const whole = (facts: Facts): facts is DriveFile => typeof facts.name === "string" && typeof facts.mimeType === "string";

/** Puts an item where an order puts it among items in it. */
function placed(items: DriveFile[], item: DriveFile, compare: ListRule["compare"]): DriveFile[] {
  const at = compare ? items.findIndex((one) => compare(item, one) < 0) : 0;
  return at < 0 ? [...items, item] : [...items.slice(0, at), item, ...items.slice(at)];
}

/**
 * Items as they now are, in every list: changed where they are, out of a list
 * they no longer belong in, put in one they now do — where its order puts
 * them, unless that is past the pages read —, and moved where their order
 * changed.
 */
export function changed(facts: Facts[]): ListEdit<DriveFile> {
  const byId = new Map(facts.map((one) => [one.id, one]));
  return (items, key, more) => {
    const { belongs, compare } = rules.get(key) ?? {};
    let touched = false;
    let out: DriveFile[] = [];
    const moved: DriveFile[] = [];
    for (const [index, item] of items.entries()) {
      const now = byId.get(item.id);
      if (!now) {
        out.push(item);
        continue;
      }
      touched = true;
      const merged = { ...item, ...now };
      if (belongs?.(merged) === false) continue;
      const before = items[index - 1], after = items[index + 1];
      if (compare && ((before && compare(before, merged) > 0) || (after && compare(merged, after) > 0))) moved.push(merged);
      else out.push(merged);
    }
    for (const item of moved) out = placed(out, item, compare);
    for (const one of facts) {
      if (items.some((item) => item.id === one.id) || !whole(one) || belongs?.(one) !== true) continue;
      const last = out[out.length - 1];
      if (more && (!compare || (last && compare(one, last) > 0))) continue;
      out = placed(out, one, compare);
      touched = true;
    }
    return touched ? out : undefined;
  };
}

/** Items no longer in any list. */
export function gone(ids: string[]): ListEdit<DriveFile> {
  const away = new Set(ids);
  return (items) => (items.some((item) => away.has(item.id)) ? items.filter((item) => !away.has(item.id)) : undefined);
}

/**
 * Items back where they stand now, once an action that takes them out of the lists is undone: an edit made before it.
 * A list that can say what it holds has them back by `changed`; in the others — a search, Recent — each comes after
 * the one it follows, or as far down as it was where that is gone.
 */
export function backAsTheyAre(items: DriveFile[]): ListEdit<DriveFile> {
  const going = new Set(items.map((item) => item.id));
  const places = new Map<string, { item: DriveFile; at: number; after?: string }[]>();
  keptFiles.each((key, { items: listed }) => {
    const here = listed.flatMap((item, at) => (going.has(item.id) ? [{ item, at, after: listed[at - 1]?.id }] : []));
    if (here.length) places.set(key, here);
  });
  return (listed, key) => {
    const away = (places.get(key) ?? []).filter(({ item }) => rules.get(key)?.belongs?.(item) !== false && !listed.some((one) => one.id === item.id));
    if (!away.length) return undefined;
    const out = [...listed];
    for (const { item, at, after } of away) {
      const before = out.findIndex((one) => one.id === after);
      out.splice(before < 0 ? at : before + 1, 0, item);
    }
    return out;
  };
}

/** The items of these IDs as a list last showed them, those no list shows left out. */
export function listedItems(ids: string[]): Map<string, DriveFile> {
  const wanted = new Set(ids);
  const found = new Map<string, DriveFile>();
  keptFiles.each((_key, { items }) => items.forEach((item) => wanted.has(item.id) && found.set(item.id, item)));
  return found;
}

/** The names of what the lists show in a folder. */
export function namesListedIn(folder: string): Set<string> {
  const names = new Set<string>();
  keptFiles.each((_key, { items }) => items.forEach((item) => item.parents?.[0] === folder && !item.trashed && names.add(item.name)));
  return names;
}

/** Folders the screens know of, by their IDs: a folder's path draws from them before the server says it. */
export const knownFolders = new Map<string, DriveFile>();

/** Keeps the folders among items. */
export function knowFolders(items: DriveFile[]): void {
  for (const item of items) if (item.mimeType === FOLDER) knownFolders.set(item.id, item);
}

fileEdits.listen((edit) => {
  const before = [...knownFolders.values()];
  const folders = edit(before, "", false);
  if (!folders) return;
  // One gone from every list is known no more: its name never draws a path again.
  const left = new Set(folders.map((folder) => folder.id));
  for (const folder of before) if (!left.has(folder.id)) knownFolders.delete(folder.id);
  for (const folder of folders) knownFolders.set(folder.id, folder);
});

/** The facts of an item as an edit leaves them, for what shows one item (the details, a preview). */
export function edited(file: DriveFile, edit: ListEdit<DriveFile>): DriveFile {
  return edit([file], "", false)?.[0] ?? file;
}

// Names compare as the server sorts them: signs, then numbers by their value, then letters — case aside —, the
// reader's own script first where their language reads Latin after it (internal/drive/store/names.go).
let collator: Intl.Collator | null = null;
export const names = () => (collator?.resolvedOptions().locale.startsWith(language()) ? collator : (collator = new Intl.Collator(language(), { numeric: true, sensitivity: "accent" })));

const folderFirst = (file: DriveFile) => (likeFolder(file) ? 0 : 1);
type Key = (file: DriveFile) => string | undefined;
const times: Record<string, Key> = {
  modifiedTime: (file) => file.modifiedTime, modifiedByMeTime: (file) => file.modifiedByMeTime, viewedByMeTime: (file) => file.viewedByMeTime,
  sharedWithMeTime: (file) => file.sharedWithMeTime, trashedTime: (file) => file.trashedTime, createdTime: (file) => file.createdTime,
};

/**
 * The order a list's orderBy asks for, as the server gives it: undefined for
 * one the screens can't tell (a search's, by how well each matches). Items
 * alike in it go by their IDs, the way its first key goes.
 */
export function orderOf(orderBy: string): ListRule["compare"] {
  if (!orderBy) return undefined;
  const terms = orderBy.split(",").map((part) => part.trim().split(/\s+/u));
  const steps: ((one: DriveFile, other: DriveFile) => number)[] = [];
  let down: boolean | undefined;
  for (const [key, way] of terms) {
    const descending = way === "desc";
    if (key === "folder") {
      steps.push((one, other) => folderFirst(one) - folderFirst(other));
      continue;
    }
    down ??= descending;
    const sign = descending ? -1 : 1;
    if (key === "name") {
      steps.push((one, other) => sign * names().compare(one.name, other.name));
      continue;
    }
    if (key === "quotaBytesUsed") {
      steps.push((one, other) => sign * (Number(one.quotaBytesUsed ?? 0) - Number(other.quotaBytesUsed ?? 0)));
      continue;
    }
    const time = times[key];
    if (!time) return undefined;
    // An item with no value comes before every other, the way the order goes up.
    steps.push((one, other) => {
      const [a, b] = [time(one), time(other)];
      return sign * (a === b ? 0 : a === undefined ? -1 : b === undefined ? 1 : a < b ? -1 : 1);
    });
  }
  return (one, other) => {
    for (const step of steps) {
      const by = step(one, other);
      if (by) return by;
    }
    return (down ? -1 : 1) * (one.id < other.id ? -1 : one.id > other.id ? 1 : 0);
  };
}
