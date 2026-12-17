import type { PageStateMadeMsAgo } from "@/workspaceSearchWire.generated";
import type { Page } from "@/types";
import type { NativePageMetadataChange } from "./nativePageMetadata";

// A page's lock, its archive, its place and its going to the trash, and a
// database item's page's, are each set whole by a change: of two changes of
// one, the one made last stands (page_state_changes.go). One kept on this
// device until the server can have it says as it goes how long ago it was
// pressed, whatever either clock reads, and which of this tab's changes of
// the page went before it, which don't count as made since: sent on the page
// as it is then, one pressed two days ago undid what someone else had done
// to the same thing meanwhile, and no one was told.

/** When each part of a page's state a kept change sets was pressed, on this device's clock. */
export type PageStateMade = Partial<Record<keyof PageStateMadeMsAgo, number>>;

/** When a change of a database item's lock, archive, trash or place was pressed, and this tab's changes of the item before it. */
export type ChangeMade = { at: number; after?: string[] };

const PARTS = ["isLocked", "isArchived", "parentId", "inTrash"] as const;

// The last changes of each page's state made in this tab, which one made after them names.
const changesMade = new Map<string, string[]>();
const CHANGES_NAMED = 16;

/** A change of the state of pages pressed now, under its ID. */
export function changeMadeNow(pageIds: readonly string[], mutationId: string): ChangeMade {
  const after = new Set<string>();
  for (const pageId of pageIds) {
    const made = (changesMade.get(pageId) ?? []).filter((id) => id !== mutationId);
    for (const id of made) after.add(id);
    changesMade.set(pageId, [...made, mutationId].slice(-CHANGES_NAMED));
  }
  return { at: Date.now(), ...(after.size ? { after: [...after].slice(-64) } : {}) };
}

/** How long ago a moment on this device's clock was. */
export const msSince = (at: number) => Math.max(0, Math.round(Date.now() - at));

/** When a kept change was made, as its route takes it: none for one kept before changes said so. */
export function madeSince({ at, after }: Partial<ChangeMade>): { madeMsAgo?: number; after?: string[] } {
  return at === undefined ? {} : { madeMsAgo: msSince(at), ...(after?.length ? { after } : {}) };
}

/** A kept change's press, read back; a RangeError for one whose shape doesn't read, none where it was kept without. */
export function changeMadeOf(value: Record<string, unknown>): Partial<ChangeMade> {
  const { at, after = [] } = value;
  if (at === undefined) return {};
  if (typeof at !== "number" || !Number.isFinite(at) || !Array.isArray(after) || after.some((id) => typeof id !== "string")) {
    throw new RangeError("A kept change doesn't say when it was made.");
  }
  return { at, ...(after.length ? { after: after as string[] } : {}) };
}

/** The same of a page's settings change, each part's. */
export function pageStateMadeOf(value: unknown): PageStateMade | undefined {
  const kept = value && typeof value === "object" ? value as Record<string, unknown> : {};
  const made = Object.fromEntries(PARTS.flatMap((part) => (typeof kept[part] === "number" && Number.isFinite(kept[part]) ? [[part, kept[part]]] : [])));
  return Object.keys(made).length ? made : undefined;
}

/** How long ago each part was pressed, as the page's route takes it. */
export function pageStateMadeMsAgo(made: PageStateMade): PageStateMadeMsAgo {
  return Object.fromEntries(Object.entries(made).map(([part, at]) => [part, msSince(at)]));
}

/**
 * A page's settings change as it is pressed on `page`, the page as it
 * shows: when each part of the page's state it sets was, and this tab's
 * changes of the page before it. One that only gives the page another place
 * among the pages beside it names no parent: a page moved elsewhere
 * meanwhile stays there.
 */
export function pageChangePressed(page: Pick<Page, "id" | "parentId" | "teamspaceId">, change: NativePageMetadataChange, mutationId: string):
{ change: NativePageMetadataChange; made?: PageStateMade; after?: string[] } {
  const { parentId, teamspaceId, ...rest } = change, held = page.parentId ?? "", place = page.teamspaceId ?? "";
  // At the top of private pages, whose they are isn't known here: the server judges it.
  const order = change.position !== undefined && parentId === held && (teamspaceId ?? place) === place && Boolean(held || place);
  const pressed: NativePageMetadataChange = order ? rest : change;
  const parts = PARTS.filter((part) => pressed[part] !== undefined
    || (part === "parentId" && (pressed.teamspaceId !== undefined || pressed.position !== undefined)));
  if (!parts.length) return { change: pressed };
  const { at, after } = changeMadeNow([page.id], mutationId);
  return { change: pressed, made: Object.fromEntries(parts.map((part) => [part, at])), ...(after ? { after } : {}) };
}

const STATE = new Set<string>(["isLocked", "isArchived", "inTrash", "parentId", "teamspaceId", "position", "keepLastEdit"]);

/** Whether a change is of the page's state alone, each part said when it was pressed: it goes whatever else of the page changed meanwhile. */
export function isPageStateAlone(change: NativePageMetadataChange, made: PageStateMade | undefined): made is PageStateMade {
  return made !== undefined && Object.keys(change).every((key) => STATE.has(key))
    && PARTS.every((part) => change[part] === undefined || made[part] !== undefined);
}
