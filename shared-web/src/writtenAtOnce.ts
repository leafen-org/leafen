// What is written kept on this device as the page is left, the browser running nothing of the page's after: a change
// (writtenHere.ts) reads what is there first, and is made as that is answered, which a page about to go never hears. One
// entry of the writing kept an entry a key is put on the disk as it is, in one go that waits for no answer, beside the
// writing (writtenAsLeft.ts) so that it waits for nothing there either; the browser has it on the disk whether the page
// is there by then or not.
import { endUnderWay } from "./storesFreed";
import { AMONG, marked, openLeft, putAsLeft, putBeside, putQuickly, quickOff, sayPut, untilLanded, type Left } from "./writtenAsLeft";
import { entryKey, open, STORE, type WrittenName } from "./writtenHere";

export { landsLate } from "./writtenAsLeft";

let database: IDBDatabase | null = null;
/** The one the writing itself is kept in. */
let writing: IDBDatabase | null = null;

/** Has the database open for what may be kept so later. */
export function readyAtOnce(): void {
  void openLeft().then((opened) => (database = opened), () => undefined);
  void open().then((opened) => (writing = opened), () => undefined);
}

/**
 * An entry of a service's writing, to be put in place of the one there is, or with no value taken away; `without` what it
 * is to be where the others put with it don't get to the disk, something large being cut off as a tab goes at once.
 */
export type EntryAtOnce = { name: WrittenName; entry: string; value: unknown; without?: unknown };

/**
 * Puts entries of an account's, all of them or none; whether the browser took them. `meanwhile` where more is to come yet:
 * they go beside the database alone then, as Safari's engine does the first a page being closed asks of that and no more.
 */
export function writeAtOnce(userId: string, entries: EntryAtOnce[], meanwhile = false): boolean {
  const left = marked(entries.map(({ name, entry, value, without }) => ({ key: entryKey(name, userId, entry), value, without })));
  try {
    if (putAsLeft(meanwhile ? null : database, left)) return true;
  } catch {
    // Closed meanwhile, or no room: opened again for the next.
    readyAtOnce();
    if (putAsLeft(null, left)) return true;
  }
  return !meanwhile && putAmongWriting(left);
}

/**
 * What is too large to go beside a database that isn't there — one that opens late or not at all (writtenAsLeft.ts) — is
 * put in its place among the writing itself. What the page had begun there is ended first, and done again after it where
 * the page stays.
 */
function putAmongWriting(left: Left[]): boolean {
  if (!writing) return false;
  try {
    endUnderWay(writing);
    const putting = writing.transaction(STORE, "readwrite", { durability: "strict" }), store = putting.objectStore(STORE);
    for (const one of left) {
      if (one.value === undefined) store.delete(one.key);
      else store.put(one.value, one.key);
      if ("without" in one) store.put(one.mark, AMONG + one.key);
    }
    putting.commit();
    untilLanded(putting, left, ({ key }) => quickOff(key));
  } catch {
    // Closed meanwhile: opened again for the next.
    writing = null;
    readyAtOnce();
    return false;
  }
  // What was put beside of the same before would be taken in after it.
  for (const one of left) if (!("without" in one && putQuickly(one))) quickOff(one.key);
  sayPut(left);
  return true;
}
/** Safari's engine: a tab being closed has the first of what it asked of its databases done, and no more. */
const doesTheFirst = typeof navigator !== "undefined" && /Apple Computer/u.test(navigator.vendor);
/**
 * Puts something small as it is written, a key at a time, so that a page that hears of nothing more — its engine at
 * something else, closed or killed meanwhile — has put it all the same: asked for whole, nothing of it waits for the page.
 * A page or a browser that is killed leaves it there; a computer that loses its power may lose the last of it, as nothing
 * waits for the disk. In Safari's engine it goes in the quick place alone: what is put as the page goes is then the first
 * its database is asked. `news` where there was none before, or is none now: whoever looks for it has to look anew.
 * `beside` it, what changes with it: all of them are put, or none.
 */
export function writeAsWritten(userId: string, written: EntryAtOnce, news: boolean, beside: EntryAtOnce[] = []): boolean {
  const left = marked([written, ...beside].map(({ name, entry, value }) => ({ key: entryKey(name, userId, entry), value })));
  news ||= beside.length > 0;
  if (doesTheFirst || !database) {
    if (!news && putQuickly(left[0])) return true;
    return putAsLeft(null, left);
  }
  try {
    putBeside(database, left, news ? "strict" : "relaxed");
  } catch {
    readyAtOnce();
    return putAsLeft(null, left);
  }
  if (news) sayPut(left);
  return true;
}
/** Takes an entry put so `meanwhile` off again: nothing is to be kept of it after all. */
export const takeBackAtOnce = (userId: string, name: WrittenName, entry: string) => quickOff(entryKey(name, userId, entry));
