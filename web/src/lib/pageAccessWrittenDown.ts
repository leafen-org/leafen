import { localEncryptionMode } from "./localLock";
import { serverScopedName } from "./serverOrigin";

/*
 * Whether the reader may change a page, as the page's own read here said,
 * written down at once until the page's copy is kept: the copy's store takes
 * a moment (some 0.1 s, longer on a busy device), and a page left before
 * that — reloaded or closed as it showed — kept no copy, so offline its menus
 * offered nothing to change though it was opened here (pageActionAccess.ts).
 * Its body's read writes it down (useLocalFirstContentGraph.ts), and so does
 * a database page's own read, which a wiki's pages are (keptRowPage.ts); each
 * takes it off once its copy is kept, which says it from then on. Under the
 * passphrase lock nothing is written down as it is, as a page's text isn't
 * (pageTextLeaving.ts). It goes with the account's page copies (signed out).
 */

// The most pages written down at once; the oldest go first.
const WRITTEN_DOWN_MOST = 200;

const storageName = (userId: string) => serverScopedName(`leafen:page-access-written-down:${userId}`);

function writtenDown(userId: string): Record<string, boolean> {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(storageName(userId)) ?? "{}");
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed as Record<string, boolean> : {};
  } catch {
    return {};
  }
}

/** Writes down whether the reader may change the page, as its read said; null takes it off, its copy kept. */
export function writeDownPageAccess(userId: string, pageId: string, editable: boolean | null): void {
  if (typeof localStorage === "undefined" || editable !== null && localEncryptionMode(userId) === "passphrase") return;
  try {
    const pages = writtenDown(userId);
    if (editable === null && !(pageId in pages)) return;
    delete pages[pageId];
    const next = editable === null ? pages : Object.fromEntries([...Object.entries(pages).slice(1 - WRITTEN_DOWN_MOST), [pageId, editable]]);
    if (Object.keys(next).length) localStorage.setItem(storageName(userId), JSON.stringify(next));
    else localStorage.removeItem(storageName(userId));
  } catch {
    // Nothing is written down then: the copy says it once kept.
  }
}

/** Whether the reader may change the page, as written down; undefined when nothing is. */
export function pageAccessWrittenDown(userId: string, pageId: string): boolean | undefined {
  return typeof localStorage === "undefined" ? undefined : writtenDown(userId)[pageId];
}

/*
 * The pages the person only read as last opened here, the latest last: one
 * opened again is drawn so from the start, ahead of its copy, which takes a
 * moment to be read — its title stood 28px lower until then
 * (usePageOnlyRead.ts).
 */
const onlyReadName = (userId: string) => serverScopedName(`leafen:pages-only-read:${userId}`);

function onlyReadPages(userId: string): string[] {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(onlyReadName(userId)) ?? "[]");
    return Array.isArray(parsed) ? parsed.filter((pageId): pageId is string => typeof pageId === "string") : [];
  } catch {
    return [];
  }
}

/** Whether the person only read the page as last opened here. */
export function pageOnlyReadLast(userId: string, pageId: string): boolean {
  return typeof localStorage !== "undefined" && onlyReadPages(userId).includes(pageId);
}

/** Notes whether the person only reads the page, as it says now. */
export function notePageOnlyRead(userId: string, pageId: string, onlyRead: boolean): void {
  if (typeof localStorage === "undefined" || onlyRead && localEncryptionMode(userId) === "passphrase") return;
  try {
    const pages = onlyReadPages(userId);
    if (pages.includes(pageId) === onlyRead) return;
    const next = onlyRead ? [...pages.slice(1 - WRITTEN_DOWN_MOST), pageId] : pages.filter((noted) => noted !== pageId);
    if (next.length) localStorage.setItem(onlyReadName(userId), JSON.stringify(next));
    else localStorage.removeItem(onlyReadName(userId));
  } catch {
    // Nothing is noted then: the page says so once read.
  }
}

/** Forgets what was written down for an account, as its page copies are forgotten (signed out). */
export function forgetPageAccessWrittenDown(userId: string): void {
  try {
    localStorage.removeItem(storageName(userId));
    localStorage.removeItem(onlyReadName(userId));
  } catch {
    // Nothing was written down then.
  }
}
