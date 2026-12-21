import type { PageHistoryChange } from "@/pageHistoryWire.generated";
import { shortTimeFields } from "@/lib/i18n";

// An entry's changes as "버전의 모든 변경 사항 보기" lists them: newest first,
// a run of edits one maker made to one thing as its latest, which the server
// keeps within each page it reads. Beside the words' changes, a page's
// making and the page or block whose blocks were added or deleted are listed
// themselves (`itself`).

/**
 * The changes, newest first, with each run one maker made to one thing kept
 * as its latest: edits to a block until another change to it, as a move or a
 * type change. A maker is a person by hand or through one connection: an
 * integration's edits to a block a person then edits stay apart, so who did
 * what stays clear. Type changes and deletions stay each.
 */
function coalescePageHistoryChanges(changes: readonly PageHistoryChange[]) {
  const maker = (change: PageHistoryChange) => `${change.actorId}\u0000${change.connectionKind ?? ""}\u0000${change.connectionName ?? ""}`;
  // A maker who renamed the page lists no change of its blocks besides, as
  // the server keeps them.
  const renamed = new Set(changes.filter((change) => change.kind === "renamed").map(maker));
  const kept: PageHistoryChange[] = [];
  // The runs still open, by block and then by kind and maker, each at its change kept.
  const open = new Map<string, Map<string, number>>();
  for (const change of changes) {
    if (change.kind === "pageEdited" && change.itself === "list" && renamed.has(maker(change))) continue;
    const run = `${change.kind}\u0000${maker(change)}`;
    const merges = change.kind !== "typeChanged" && !change.deleted;
    // The thing changed: a block, or a database's property or view.
    const thing = `${change.blockId}\u0000${change.itemId ?? ""}`;
    const at = merges ? open.get(thing)?.get(run) : undefined;
    if (at !== undefined) {
      const itself = mergedItself(kept[at].itself, change.itself);
      if (itself !== kept[at].itself) kept[at] = { ...kept[at], itself };
      continue;
    }
    // Another change to a block ends its other runs.
    if (thing !== "\u0000" || !merges || !open.has(thing)) open.set(thing, new Map());
    if (merges) open.get(thing)?.set(run, kept.length);
    kept.push(change);
  }
  return kept;
}

/** A merged change's `itself`: words changed in either read as the words', and a making stays the making. */
function mergedItself(kept: PageHistoryChange["itself"], merged: PageHistoryChange["itself"]) {
  if (!kept || !merged) return undefined;
  return kept === "made" || merged === "made" ? "made" as const : kept;
}

/** The changes read so far with the next page of them, a run across the pages kept once. */
export function appendPageHistoryChanges(current: readonly PageHistoryChange[], next: readonly PageHistoryChange[]) {
  return coalescePageHistoryChanges([...current, ...next]);
}

/** A change's key in the list: its version, kind and block, or its database property or view. */
export function pageHistoryChangeKey(change: PageHistoryChange) {
  return `${change.versionId}\u0000${change.kind}\u0000${change.blockId}\u0000${change.itemId ?? ""}\u0000${change.deleted ? "deleted" : ""}`;
}

/**
 * The block a change is of, where the preview shows it by its block; null
 * for one shown at the page's name or in a database's row, and for one the
 * preview can't show.
 */
export function pageHistoryChangeBlock(change: PageHistoryChange): string | null {
  if (change.itself || ["renamed", "pageEdited", "databaseEdited", "propertyChanged", "viewCreated", "rowAdded", "rowEdited", "rowRemoved"]
    .includes(change.kind)) return null;
  return change.blockId || null;
}

/**
 * Where the preview shows a change: the page's name, a block it holds, a
 * deleted block where the preview keeps it, or a row of its databases. The
 * page's other fields and its databases' other changes can't be shown in it.
 */
export function pageHistoryChangeTarget(change: PageHistoryChange, blockIds: ReadonlySet<string>) {
  if (change.kind === "renamed") return { kind: "title" } as const;
  // A page's making shows at its title; a page's or block's list of blocks
  // can't be shown, and it says so.
  if (change.itself) return change.itself === "made" ? { kind: "title" } as const : null;
  // A database taken off the page edits it with nothing left to mark: the
  // version shows as it is.
  if (change.kind === "pageEdited" && change.deleted) return { kind: "page" } as const;
  if (change.kind === "rowAdded" || change.kind === "rowEdited" || change.kind === "rowRemoved") {
    return change.itemId ? { kind: "row", rowId: change.itemId } as const : null;
  }
  const blockId = pageHistoryChangeBlock(change);
  return blockId && blockIds.has(blockId) ? { kind: "block", blockId } as const : null;
}

/**
 * A stored date or date-time ("2026-10-05", "2026-10-05T09:00…") in the
 * reader's words, as the change lines show it ("2026년 10월 5일").
 */
export function pageHistoryDateText(text: string, language: string) {
  const day = /^(\d{4})-(\d{2})-(\d{2})$/u.exec(text);
  const date = day ? new Date(Number(day[1]), Number(day[2]) - 1, Number(day[3])) : new Date(text);
  if (Number.isNaN(date.getTime())) return text;
  return new Intl.DateTimeFormat(language, day
    ? { year: "numeric", month: "long", day: "numeric" }
    : { year: "numeric", month: "long", day: "numeric", ...shortTimeFields(language) }).format(date);
}
