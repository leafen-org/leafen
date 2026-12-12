import { api } from "@/api";
import { valuesGivenSince, type FreshRowValues } from "@/components/database/freshRows";
import { freshPageBlank } from "@/components/page/freshPages";
import { readDatabaseRowPage } from "@/databaseRowPageApi";
import { createDatabaseRowPageService } from "@/lib/databaseRowPageService";
import { keptSentFor } from "@/lib/keptSentFor";
import { ROUTE_CHANGE_EVENT } from "@/lib/router";
import type { Session } from "@/types";

// A task "새 작업" just made, open beside the list or as its own page, while
// it may still be let go of. Closed back to the list with nothing in it — no
// words in its title or anywhere in its body, no icon, cover or template, no
// value anyone gave it and no comment — it goes to the trash: what a person
// put in a task is never let go of without a word. Left any other way, to
// another page or another task, it stays. Words in its title or body are read
// from its window as it closes, saved or not — or, its window gone already,
// as it showed after the last of them was written; anything else written in
// its window, a comment or a value typed, keeps it from the keystroke.

type FreshTask = { session: Session; sourcePageId: string; made: FreshRowValues; list: string; showsWords: boolean; stop(): void };

const fresh = new Map<string, FreshTask>();
// Who hears that a task let go of went to the trash: the lists showing it.
const trashedListeners = new Set<() => void>();

// How long the window of a task closing may stay on the screen while it slides out.
const WINDOW_GONE_MS = 1_600;
const WRITTEN_IN = "[data-row-page-title], [data-native-editor-content]";

/** Whether an address shows the task: as the peek over a page, or as its own page. */
function showsTask(url: URL, rowId: string) {
  return url.searchParams.get("p") === rowId || decodeURIComponent(url.pathname.split("/")[2] ?? "") === rowId;
}

/** The task's window on the screen: its peek or its page. */
function windowOf(rowId: string) {
  return document.querySelector(`[data-row-page-row="${CSS.escape(rowId)}"]`);
}

/**
 * Follows a task "새 작업" made, from the list at the address shown now, as
 * the next address opens it (its peek, or its page on a touch screen).
 */
export function markFreshMyTask(session: Session, rowId: string, sourcePageId: string, made: FreshRowValues) {
  fresh.get(rowId)?.stop();
  const list = window.location.pathname;
  const ownWindow = (target: EventTarget | null) => target instanceof Element
    ? target.closest(`[data-row-page-row="${CSS.escape(rowId)}"]`) : null;
  // Writing in its title or body is read once the frame shows it; a file dropped in it, a comment or a value written keeps it.
  const wrote = (event: Event) => {
    const own = ownWindow(event.target);
    if (!own || !fresh.has(rowId)) return;
    if (event.type === "drop" || !(event.target as Element).closest(WRITTEN_IN)) { keepFreshMyTask(rowId); return; }
    window.requestAnimationFrame(() => {
      const task = fresh.get(rowId);
      if (task && own.isConnected) task.showsWords = !freshPageBlank(own);
    });
  };
  // A template chosen for it fills it: it stays.
  const pressed = (event: Event) => {
    if (ownWindow(event.target) && (event.target as Element).closest("[data-row-page-template]")) keepFreshMyTask(rowId);
  };
  const moved = () => {
    const url = new URL(window.location.href);
    if (showsTask(url, rowId)) return;
    // Back at the list it was made from, its peek or page closed; anywhere else it was left as it is.
    if (url.pathname !== list || url.searchParams.get("p")) { keepFreshMyTask(rowId); return; }
    // Its window still shows as the address moves: words in it keep it.
    const shown = windowOf(rowId), task = fresh.get(rowId);
    if (task && (shown ? !freshPageBlank(shown) : task.showsWords)) keepFreshMyTask(rowId);
    else void letGo(rowId);
  };
  const edits = ["beforeinput", "input", "paste", "drop"];
  for (const type of edits) document.addEventListener(type, wrote, true);
  document.addEventListener("pointerdown", pressed, true);
  window.addEventListener(ROUTE_CHANGE_EVENT, moved);
  window.addEventListener("popstate", moved);
  const stop = () => {
    for (const type of edits) document.removeEventListener(type, wrote, true);
    document.removeEventListener("pointerdown", pressed, true);
    window.removeEventListener(ROUTE_CHANGE_EVENT, moved);
    window.removeEventListener("popstate", moved);
  };
  fresh.set(rowId, { session, sourcePageId, made, list, showsWords: false, stop });
}

/** It stays, as it is. */
function keepFreshMyTask(rowId: string) {
  fresh.get(rowId)?.stop();
  fresh.delete(rowId);
}

/** Calls `trashed` each time a task let go of as it closed went to the trash; answers the end of it. */
export function followFreshMyTasksTrashed(trashed: () => void) {
  trashedListeners.add(trashed);
  return () => { trashedListeners.delete(trashed); };
}

async function letGo(rowId: string) {
  const task = fresh.get(rowId);
  keepFreshMyTask(rowId);
  if (!task || !await judge(rowId, task).catch(() => false)) return;
  for (const trashed of trashedListeners) trashed();
}

/** Whether the task went to the trash, nothing in it as the server has it. */
async function judge(rowId: string, task: FreshTask) {
  // What this device wrote of it reaches the server first: its window gone, what it held goes with it — its values
  // to its database's page, its body to its own.
  await windowGone(rowId);
  await Promise.all([keptSentFor(task.session, task.sourcePageId), keptSentFor(task.session, rowId)]);
  const { row, body, properties, hasMore } = await readDatabaseRowPage(task.session, rowId);
  const title = properties.find((property) => property.type === "title");
  const named = title && String(row.values[title.id]?.value ?? "").trim();
  if (named || row.icon || row.cover || row.trashedAt || hasMore || body.some(blockHolds)) return false;
  // A value anyone gave it since it was made — this device's went first — or a comment on it keeps it.
  if (valuesGivenSince(properties, row.values, task.made)) return false;
  const comments = await api.listDatabaseRowComments(task.session, rowId, { limit: 1 });
  if (comments.items.length) return false;
  await createDatabaseRowPageService(task.session, () => {}).trash(rowId);
  return true;
}

// A block that shows something: any but a paragraph, or a paragraph with words or anything besides them.
function blockHolds(block: { type: string; content: Record<string, unknown> }) {
  if (block.type !== "paragraph") return true;
  return Object.entries(block.content).some(([key, value]) => key === "text" ? String(value ?? "").trim() !== ""
    : Array.isArray(value) ? value.length > 0 : false);
}

function windowGone(rowId: string) {
  if (!windowOf(rowId)) return Promise.resolve();
  return new Promise<void>((resolve) => {
    const started = Date.now();
    const check = () => {
      if (!windowOf(rowId) || Date.now() - started > WINDOW_GONE_MS) resolve();
      else window.setTimeout(check, 100);
    };
    check();
  });
}
