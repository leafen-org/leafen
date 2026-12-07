import { holdsFullAccess, type PageActionAccessReader } from "@/lib/pageActionAccess";

/**
 * How a sidebar drag judges the pages it asks about — the page it carries,
 * the page that one is in, and where it would land — before their access is
 * read: a row asks for its page's access only once the pointer comes to it,
 * and a press that comes at once (the pointer pressed and dragged the moment
 * it reached the row) used to lift nothing and drop nowhere, without a word.
 * A page not read yet counts as one the person may edit, so the row lifts
 * and the places it passes over light; its drop waits for those reads
 * (settleDragReads) and then judges by what they said, a page not theirs
 * staying where it was and saying so. A page read and not theirs to edit
 * lifts and lights nothing, as before.
 */
export function editsOrUnread(access: PageActionAccessReader, pageId: string): boolean {
  return access.canEdit(pageId) || !access.knows(pageId);
}

/**
 * editsOrUnread for the pages a drag of `dragged` asks about, but for the
 * page it is in, which its own access read already answers once read (its
 * aboveClosed: one the person can't open stays unread forever) — so a page
 * that can't leave lights no place to go, as before.
 */
export function editsInHope(access: PageActionAccessReader, dragged: { id: string; parentId?: string | null } | undefined) {
  return (pageId: string) => dragged?.parentId === pageId && access.knows(dragged.id) ? !access.aboveClosed(dragged.id) : editsOrUnread(access, pageId);
}

/**
 * Whether the person may take the page out of the page or place it is in —
 * under another page, to another teamspace or to the top of their private
 * pages — by the rule of its menus' "옮기기" (usePageMoveRow): its full
 * access, and a page above they may leave (its aboveClosed, which a guest's
 * page at the top of what is shared with them is too), as the server's move
 * asks both. A member given only edit reorders it among the pages beside it
 * and moves it nowhere else, so its drag lights only those places. Its full
 * access not answered — the server out of reach — is its edit, as the menus'
 * (holdsFullAccess): offline, a page of one's own still moves, and goes when
 * the server is back.
 */
export function movesPage(access: PageActionAccessReader, pageId: string): boolean {
  return holdsFullAccess(access, pageId, access.canEdit(pageId)) && !access.aboveClosed(pageId);
}

/** movesPage, or a page not read yet, taken in hope as editsOrUnread does; its drop judges once read. */
export function movesOrUnread(access: PageActionAccessReader, pageId: string): boolean {
  return movesPage(access, pageId) || !access.knows(pageId);
}

/** Waits for the access of the pages a drop asks about that is not read yet; a read refused leaves that page not editable. */
export async function settleDragReads(access: PageActionAccessReader, pageIds: readonly (string | null | undefined)[]): Promise<void> {
  const unread = pageIds.filter((pageId): pageId is string => Boolean(pageId) && !access.knows(pageId as string));
  if (unread.length) await Promise.allSettled(unread.map((pageId) => access.read(pageId)));
}
