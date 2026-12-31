import { useEffect, useMemo, useSyncExternalStore } from "react";
import type { Page } from "@/types";
import type { PageActionAccessReader } from "./pageActionAccess";
import { holdsFullAccess } from "./pageActionAccess";
import { usePageActionAccessReader } from "./pageActionAccessContext";
import { movesFromPage } from "./pageReaderChrome";
import { pageTrashKept, type PageTrashKept } from "./pageTrashKept";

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

/**
 * One of several chosen to go together: a page, with whether its own lock,
 * or that of the page it is in, stops the reader here; or a database a
 * page's body holds, opened alone, whose page (`holder`) it leaves.
 */
export type ChosenPage = Pick<Page, "id" | "parentId"> & { holder?: string; locked?: boolean; lockedAbove?: boolean };

/** What keeps one of several from moving: a lock, for which a page's own menus have no "옮기기", or what keeps the page (pageMoveKept). */
export type ChosenMoveKept = PageMoveKept | "locked" | "lockedAbove";

/**
 * What keeps those of several chosen that don't go, by their id: from moving
 * elsewhere, and from the trash, where the reader's edit is asked first.
 */
export type PagesKept = { move: ReadonlyMap<string, ChosenMoveKept>; trash: ReadonlyMap<string, PageTrashKept | "access"> };

/**
 * What keeps each of several chosen together where it is, by the rules of a
 * page's own menus (pageMoveKept, pageTrashKept), as their access was read
 * (readPagesKept), drawn again as it changes.
 */
export function usePagesKept(chosen: readonly ChosenPage[], guest: boolean): PagesKept {
  const access = usePageActionAccessReader(), pages = readFor(chosen, guest).join(" ");
  const snapshot = useSyncExternalStore(access.subscribe, access.snapshot, () => 0);
  useEffect(() => {
    for (const id of pages.split(" ")) if (id) void access.read(id).catch(() => undefined);
  }, [pages, access, snapshot]);
  const kept = useSyncExternalStore(access.subscribe, () => keptLine(access, chosen, guest), () => "");
  return useMemo(() => keptOfLine(kept), [kept]);
}

/** The same for a key pressed right after choosing, once what the rules read has been read. */
export async function readPagesKept(access: PageActionAccessReader, chosen: readonly ChosenPage[], guest: boolean): Promise<PagesKept> {
  await Promise.all(readFor(chosen, guest).map((id) => access.read(id).catch(() => false)));
  return keptOfLine(keptLine(access, chosen, guest));
}

/** The pages whose access the rules read: their own, and a guest's those above them (useGuestEditsPageAbove). */
function readFor(chosen: readonly ChosenPage[], guest: boolean) {
  return [...new Set(chosen.flatMap(({ id, holder, parentId }) => [holder ?? id, ...(guest && parentId ? [parentId] : [])]))];
}

/** What keeps each one, from moving and from the trash: "id/why/why" a page. */
function keptLine(access: PageActionAccessReader, chosen: readonly ChosenPage[], guest: boolean) {
  return chosen.map(({ id, parentId, holder, locked = false, lockedAbove = false }) => {
    const from = holder ?? id, editsAbove = !guest || Boolean(parentId && access.canEdit(parentId));
    // A database opened alone leaves its page for the trash as its block does.
    const leavesAbove = editsAbove && (holder !== undefined || !(access.knows(from) && access.aboveClosed(from)));
    const edits = access.canEdit(from);
    const move = !edits ? "access" : locked ? "locked" : lockedAbove ? "lockedAbove"
      : pageMoveKept({ parentId }, guest, holdsFullAccess(access, from, true), leavesAbove);
    const trash = !edits ? "access" : pageTrashKept({ parentId }, guest, locked, holder !== undefined || leavesAbove);
    return `${id}/${move ?? ""}/${trash ?? ""}`;
  }).join(" ");
}

function keptOfLine(line: string): PagesKept {
  const parts = line ? line.split(" ").map((part) => part.split("/")) : [];
  return {
    move: new Map(parts.flatMap(([id, why]) => (why ? [[id, why as ChosenMoveKept] as const] : []))),
    trash: new Map(parts.flatMap(([id, , why]) => (why ? [[id, why as PageTrashKept | "access"] as const] : []))),
  };
}
