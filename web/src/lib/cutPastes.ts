import i18next from "i18next";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { readDatabaseRowPage, restoreDatabaseRowPage } from "@/databaseRowPageApi";
import type { Session } from "@/types";
import { restoreDeletedDatabase } from "./deletedDatabases";
import { newId } from "./ids";
import { commitNativePageMetadata } from "./nativePageMetadata";
import { appToastStack } from "./productToast";
import { serverScopedName } from "./serverOrigin";
import { requestUnanswered, sentUntilAnswered } from "./unansweredRequests";

// A cut database or page is in the trash until its paste brings it out, one
// request after another. Whatever ends the paste between them — a refusal,
// the page left, the tab closed or loaded anew, the server out of reach —
// would leave it in the trash alone, gone from both pages. So it goes back
// where it was cut from: by the paste itself while its tab lives, by a
// request that outlives the page as the tab goes, and by the next Leafen
// opened in the browser from the list kept here, once no tab holds the paste.

/**
 * A cut thing a paste brings: a database by its block, in the workspace whose
 * trash holds it, and the page it was cut from; or a sub-page or a database's
 * item. `cut` names the cut, which one paste brings, the next ones copying.
 */
export type CutThing = { id: string; cut?: string } & ({ kind: "database"; workspaceId: string; pageId: string } | { kind: "page" });
type Kept = CutThing & { paste: string; at: number };

/** Where cut things a paste didn't bring are: back where they were cut from, or in the trash still. */
export type CutLeft = "back" | "in the trash";

const nameOf = (userId: string) => serverScopedName(`leafen-cut-pastes:${userId}`);

function kept(userId: string): Kept[] {
  try {
    const read: unknown = JSON.parse(localStorage.getItem(nameOf(userId)) ?? "[]");
    return Array.isArray(read) ? read.filter((one): one is Kept => typeof one?.id === "string" && typeof one.paste === "string" && typeof one.at === "number"
      && (one.kind === "page" || one.kind === "database" && typeof one.workspaceId === "string" && typeof one.pageId === "string")) : [];
  } catch {
    return [];
  }
}

function keep(userId: string, things: readonly Kept[]) {
  try {
    if (things.length) localStorage.setItem(nameOf(userId), JSON.stringify(things));
    else localStorage.removeItem(nameOf(userId));
  } catch {
    // A browser that keeps nothing still has the paste itself put them back.
  }
}

const forget = (userId: string, id: string) => keep(userId, kept(userId).filter((one) => one.id !== id));

// The last cuts pastes brought, which any tab here knows.
const BROUGHT_KEPT = 100;
const broughtName = (userId: string) => serverScopedName(`leafen-cuts-brought:${userId}`);
function brought(userId: string): string[] {
  try {
    const read: unknown = JSON.parse(localStorage.getItem(broughtName(userId)) ?? "[]");
    return Array.isArray(read) ? read.filter((one): one is string => typeof one === "string") : [];
  } catch {
    return [];
  }
}

/** Whether a paste brought the cut already: pasted again, a copy of what it brought comes. */
export const cutBrought = (userId: string, cut: string | undefined) => !!cut && brought(userId).includes(cut);

function noteBrought(userId: string, cut: string | undefined) {
  if (!cut || cutBrought(userId, cut)) return;
  try { localStorage.setItem(broughtName(userId), JSON.stringify([...brought(userId), cut].slice(-BROUGHT_KEPT))); }
  catch { /* Not kept, a paste again on the page it was cut from moves it there. */ }
}

const locksHere = () => typeof navigator === "undefined" ? undefined : navigator.locks;
const turns = new Map<string, Promise<unknown>>();

/** Runs a task on a cut or copied thing after those before it on the same thing, in any tab of this browser: ⌘V pressed twice at once brings one cut once, and one copied twice. */
export async function inCutsTurn<T>(id: string, task: () => Promise<T>): Promise<T> {
  const locks = locksHere();
  if (locks) return await locks.request(`leafen:cut:${id}`, task) as T;
  const turn = (turns.get(id) ?? Promise.resolve()).catch(() => undefined).then(task);
  turns.set(id, turn);
  try { return await turn; } finally { if (turns.get(id) === turn) turns.delete(id); }
}

/** Takes a cut thing out of the trash, back where it was cut from; null when it is elsewhere since, or gone for good. */
async function putBack(session: Session, thing: CutThing): Promise<CutLeft | null> {
  try {
    if (thing.kind === "database") {
      // One out of the trash already is answered with where it is, and stays there.
      return (await restoreDeletedDatabase(session, thing.workspaceId, thing.id)).pageId === thing.pageId ? "back" : null;
    }
    const page = await api.readPage(session, thing.id);
    if (!page.inTrash) return null;
    if (page.databaseRow) {
      const { row } = await readDatabaseRowPage(session, thing.id, { limit: 1 });
      await restoreDatabaseRowPage(session, thing.id, { requestId: newId(), expectedAuthorityRevision: row.authorityRevision });
    } else await commitNativePageMetadata(session, page, { inTrash: false });
    return "back";
  } catch (error) {
    if (requestUnanswered(error)) throw error;
    return error instanceof LeafenApiError && error.status === 404 ? null : "in the trash";
  }
}

async function putAllBack(session: Session, things: readonly CutThing[]): Promise<CutLeft | null> {
  let left: CutLeft | null = null;
  for (const thing of things) {
    const now = await sentUntilAnswered(() => putBack(session, thing));
    forget(session.user.id, thing.id);
    if (now && left !== "in the trash") left = now;
  }
  return left;
}

const pasteLock = (paste: string) => `leafen:cut-paste:${paste}`;
// Where a browser tells no tab's locks, a paste under way says so this often, and is over once it hasn't for this long.
const STILL_MS = 30_000, OVER_MS = 120_000;

/** Holds what a paste brings out of the trash until each came, was put back, or the paste was taken back. */
export function holdCutPaste(session: Session | null | undefined, things: readonly CutThing[]) {
  const waiting = new Map(things.map((thing) => [thing.id, thing])), userId = session?.user.id ?? "";
  if (!session || !waiting.size) return { came: () => undefined, letGo: () => undefined, putBack: async () => null };
  const paste = newId(), locks = locksHere();
  let over: () => void = () => undefined;
  const going = new Promise<void>((resolve) => { over = resolve; });
  const write = () => keep(userId, [...kept(userId).filter((one) => !waiting.has(one.id)), ...[...waiting.values()].map((thing) => ({ ...thing, paste, at: Date.now() }))]);
  // Written down once other tabs can tell it is under way.
  if (locks) void locks.request(pasteLock(paste), () => { if (waiting.size) write(); return going; }).catch(() => undefined);
  else write();
  const still = locks ? undefined : window.setInterval(() => { if (waiting.size) write(); }, STILL_MS);
  // The tab goes: a database goes back in one request, sent now; a page, read first, by the next Leafen opened here.
  const leaving = () => {
    for (const thing of waiting.values()) if (thing.kind === "database") void restoreDeletedDatabase(session, thing.workspaceId, thing.id).catch(() => undefined);
  };
  window.addEventListener("pagehide", leaving);
  const end = () => { window.removeEventListener("pagehide", leaving); window.clearInterval(still); over(); };
  return {
    /** It came out of the trash, or never will: what the paste made of it stands. */
    came(id: string) { noteBrought(userId, waiting.get(id)?.cut); waiting.delete(id); forget(userId, id); if (!waiting.size) end(); },
    /** The paste was taken back: what didn't come stays cut. */
    letGo() { for (const id of waiting.keys()) forget(userId, id); waiting.clear(); end(); },
    /** Puts back what didn't come, once the server answers. */
    async putBack() { try { return await putAllBack(session, [...waiting.values()]); } finally { waiting.clear(); end(); } },
  };
}

/** What a paste that couldn't bring every cut thing says of them. */
export const cutLeftWords = (left: CutLeft) => i18next.t(left === "back" ? "blockItem:database.cutPutBack" : "blockItem:database.cutInTrash");

/** Puts back what pastes of tabs gone since had not brought out of the trash, and says so. */
export function putBackCutPastesLeft(session: Session) {
  const userId = session.user.id, locks = locksHere();
  const of = (paste: string) => kept(userId).filter((one) => one.paste === paste);
  const putBackOf = async (paste: string) => {
    const now = await putAllBack(session, of(paste));
    if (now) appToastStack()?.notify(cutLeftWords(now), now === "back" ? undefined : "error");
  };
  for (const paste of new Set(kept(userId).map((one) => one.paste))) {
    // A paste under way in another tab is waited out: over, it leaves nothing here; its tab gone, what it left goes back, once.
    if (locks) { void locks.request(pasteLock(paste), () => putBackOf(paste)).catch(() => undefined); continue; }
    const look = () => {
      const [first] = of(paste);
      if (first && Date.now() - first.at > OVER_MS) void putBackOf(paste).catch(() => undefined);
      else if (first) window.setTimeout(look, STILL_MS);
    };
    look();
  }
}
