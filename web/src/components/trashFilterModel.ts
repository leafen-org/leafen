import type { Page } from "@/types";

export type TrashPerson = { userId: string; label: string };
export type TrashFilterState = { editors: TrashPerson[]; inPages: string[]; teamspaces: string[] };

/** The trash's filters start with the reader: the pages they edited last, and their own private ones whoever threw them away. */
export function initialTrashFilters(reader: TrashPerson): TrashFilterState {
  return { editors: [reader], inPages: [], teamspaces: [] };
}

/**
 * What the filters ask of a line of the trash, whatever it is: who edited it
 * last — whoever threw it away — whose private page it is or was on, its
 * teamspace, and the page it sits in.
 */
export type TrashFilterLine = { editor?: string; owner?: string; teamspaceId?: string; parentId?: string | null };

/** Who made a page outside the teamspaces: a private page of theirs, which another given edit may throw away. */
export function privatePageOwner(page: Pick<Page, "createdBy" | "teamspaceId"> | undefined) {
  return page && !page.teamspaceId ? page.createdBy : undefined;
}

/** A trashed page's, a database's row among them, as the filters ask it. */
export function trashedPageLine(page: Page): TrashFilterLine {
  return { editor: page.lastEditedBy || page.createdBy, owner: privatePageOwner(page), teamspaceId: page.teamspaceId, parentId: page.parentId };
}

/** Whether a line passes the trash's filters, all of them; `above` is the page a page sits in. */
export function trashFilterMatches(line: TrashFilterLine, filters: TrashFilterState, above: (pageId: string) => string | null | undefined) {
  if (filters.editors.length && !filters.editors.some(({ userId }) => userId === line.editor || userId === line.owner)) return false;
  if (filters.teamspaces.length && !filters.teamspaces.includes(line.teamspaceId ?? "")) return false;
  if (filters.inPages.length) {
    const seen = new Set<string>();
    let parentId = line.parentId;
    while (parentId && !seen.has(parentId) && !filters.inPages.includes(parentId)) {
      seen.add(parentId);
      parentId = above(parentId);
    }
    if (!parentId || !filters.inPages.includes(parentId)) return false;
  }
  return true;
}

/**
 * The trash's search: the words typed are
 * looked for apart, and a line shows with any of them — `trashSearchHits`
 * counts how many it holds, 0 leaving it out (1 for every line while nothing
 * is typed).
 */
export function trashSearchHits(query: string, text: string) {
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return 1;
  const haystack = text.toLowerCase();
  return words.filter((word) => haystack.includes(word)).length;
}

/** The lines a search keeps, more of its words first — all of them on top — the trash's own order among equals. */
export function searchTrash<T>(items: readonly T[], query: string, text: (item: T) => string): T[] {
  return items
    .map((item, index) => ({ item, index, hits: trashSearchHits(query, text(item)) }))
    .filter((entry) => entry.hits > 0)
    .sort((a, b) => b.hits - a.hits || a.index - b.index)
    .map((entry) => entry.item);
}

/**
 * Where a line stands in the trash, in the milliseconds the server counts:
 * a time to the nearest millisecond, as the server rounds a page's (the
 * time its database stands at, trashedPageTreeCTE) — read to the millisecond
 * below, a line came after its page's half the time — written
 * with a "T" or, as a page's last edit is, a space.
 */
export function trashLineMoment(at: string | number | null | undefined): number {
  if (typeof at === "number") return at;
  const text = (at ?? "").replace(/^(\d{4}-\d\d-\d\d) /, "$1T");
  const parts = /^(.*\d\d:\d\d:\d\d)\.(\d+)(.*)$/.exec(text);
  if (!parts) return Date.parse(text) || 0;
  const whole = Date.parse(parts[1] + parts[3]);
  return Number.isNaN(whole) ? 0 : whole + Math.round(Number(`0.${parts[2]}`) * 1000);
}
