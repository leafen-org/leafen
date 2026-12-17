import { api } from "@/api";
import type { Session } from "@/types";
import { keptChangeRoutes } from "./keptChangeRoutes";
import type { NativeRowMove } from "./nativePageLaneEntries";
import type { NativePageMetadataChange, PageMetadataBaseline } from "./nativePageMetadata";
import type { ChangeMade } from "./pageStateMade";

/**
 * Where a kept change of a wiki's page takes it out of its wiki, as its
 * database page's move names the place, or null where it stays in the wiki or
 * doesn't move. A page under the wiki's own page or another of its pages
 * stays in it; one put under any other page, or at the top of a place,
 * leaves it as a page, with the wiki's pages under it, dragged in the
 * sidebar onto a page outside the wiki as "옮기기" takes it out
 * (useDatabasePageMove). A parent
 * that can't be read leaves the change to the wiki's route, which says why.
 */
export async function wikiPageLeaving(session: Session, pageId: string, baseline: PageMetadataBaseline,
  change: NativePageMetadataChange, signal?: AbortSignal): Promise<NativeRowMove["target"] | null> {
  const parentId = change.parentId ?? baseline.parentId ?? "";
  if (parentId === baseline.parentId && change.teamspaceId === undefined) return null;
  if (!parentId) {
    return { targetTopLevel: true, leaveDatabase: true, ...(change.teamspaceId === undefined ? {} : { targetTeamspaceId: change.teamspaceId }) };
  }
  if (parentId === pageId) return null;
  const parent = await api.readPage(session, parentId, signal).catch(() => null);
  return !parent || parent.wikiDataSourceId === baseline.wikiDataSourceId ? null : { targetPageId: parentId, leaveDatabase: true };
}

/**
 * Takes a wiki's page out of its wiki to `target` by its database page's
 * move, the kept change's ID naming the move and `pressed` when it was made, and answers what of the change
 * is left to go on the page it then is: its place among the pages there, or
 * anything else it held besides the move.
 */
export async function leaveWiki(session: Session, pageId: string, target: NativeRowMove["target"], change: NativePageMetadataChange,
  mutationId: string, pressed: Partial<ChangeMade>, signal?: AbortSignal): Promise<NativePageMetadataChange> {
  const move = keptChangeRoutes.rowMove;
  if (!move) throw new Error("The row move route isn't loaded.");
  await move(session, { mutationId, rowMove: { rowId: pageId, target, ...pressed } }, signal);
  const rest: NativePageMetadataChange = { ...change };
  delete rest.parentId;
  delete rest.teamspaceId;
  return rest;
}
