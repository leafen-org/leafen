import { useEffect, useMemo, useSyncExternalStore } from "react";
import type { Page } from "@/types";
import type { PageActionAccessReader } from "./pageActionAccess";
import { holdsFullAccess } from "./pageActionAccess";
import { usePageActionAccessReader } from "./pageActionAccessContext";
import { movesFromPage } from "./pageReaderChrome";

/**
 * What keeps a page where it is for one who would move it: their access to
 * it, short of full; the page above it, not theirs to edit; or the teamspace
 * it tops, whose pages aren't.
 */
export type PageMoveKept = "access" | "above" | "teamspace";

/**
 * The rule of every "옮기기" (usePageMoveRow, dimmedRowTips.ts), the full
 * access asked first: undefined while the page moves. `leavesAbove` is
 * whether it may leave the page it is in, or the teamspace it tops.
 */
export function pageMoveKept(page: Pick<Page, "parentId">, guest: boolean, fullAccess: boolean, leavesAbove: boolean): PageMoveKept | undefined {
  if (!movesFromPage(fullAccess)) return "access";
  if (leavesAbove) return undefined;
  return guest || page.parentId ? "above" : "teamspace";
}

/** One of several to move together: a page, or a database a page's body holds, opened alone, whose page (`holder`) it leaves. */
export type MovedTogether = Pick<Page, "id" | "parentId"> & { holder?: string };

/**
 * What keeps each of several chosen together where it is, by the rule of a
 * page's own menus (pageMoveKept), as their access was read: by what is
 * chosen, those that move left out. The reader of the choice reads the pages'
 * own access; a guest's pages above are read here (useGuestEditsPageAbove).
 */
export function usePagesMoveKept(chosen: readonly MovedTogether[], guest: boolean): ReadonlyMap<string, PageMoveKept> {
  const access = usePageActionAccessReader();
  const above = guest ? [...new Set(chosen.flatMap(({ parentId }) => (parentId ? [parentId] : [])))].join(" ") : "";
  const snapshot = useSyncExternalStore(access.subscribe, access.snapshot, () => 0);
  useEffect(() => {
    for (const id of above.split(" ")) if (id) void access.read(id).catch(() => undefined);
  }, [above, access, snapshot]);
  const kept = useSyncExternalStore(access.subscribe, () => chosen.map((page) => keptNow(access, page, guest) ?? "").join(" "), () => "");
  const ids = chosen.map(({ id }) => id).join(" ");
  return useMemo(() => {
    const whys = kept.split(" ");
    return new Map(ids.split(" ").flatMap((id, index) => (whys[index] ? [[id, whys[index] as PageMoveKept] as const] : [])));
  }, [ids, kept]);
}

function keptNow(access: PageActionAccessReader, { id, parentId, holder }: MovedTogether, guest: boolean) {
  const from = holder ?? id, editsAbove = !guest || Boolean(parentId && access.canEdit(parentId));
  return pageMoveKept({ parentId }, guest, holdsFullAccess(access, from, true),
    editsAbove && (holder !== undefined || !(access.knows(from) && access.aboveClosed(from))));
}
