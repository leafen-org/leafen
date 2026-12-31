import type { Page } from "@/types";

/**
 * What keeps a page out of the trash for one who edits it: its lock; the
 * page above it, not theirs to edit; or the teamspace it tops, whose pages
 * aren't.
 */
export type PageTrashKept = "locked" | "above" | "teamspace";

/**
 * The rule of every "휴지통으로 이동" — a page's "⋯", its sidebar row's, a
 * phone's sheets of both (usePageTrashRow, dimmedRowTips.ts) and the
 * library's chosen pages (usePagesKept, pageMoveKept.ts): undefined while the
 * page goes there. Whoever edits a page throws it away, someone's private
 * page shared with a member to edit too, and brings it back
 * (page_trash_restore_access.go); nobody does from under a page they may not
 * edit, a guest not the page topping what is shared with them either, nor a
 * page topping a teamspace they may not edit in, whose menus have no such
 * row at all. The server's page_move_access.go and page_metadata_guest.go
 * refuse the same; a lock is the screens' alone. `leavesAbove` is whether it
 * may leave the page it is in, or the teamspace it tops.
 */
export function pageTrashKept(page: Pick<Page, "parentId">, guest: boolean, locked: boolean, leavesAbove: boolean): PageTrashKept | undefined {
  if (!leavesAbove && !guest && !page.parentId) return "teamspace";
  if (locked) return "locked";
  return leavesAbove ? undefined : "above";
}
