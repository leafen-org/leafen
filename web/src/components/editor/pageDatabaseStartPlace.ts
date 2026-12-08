import { useMemo } from "react";
import { i18next } from "@/i18n";
import type { ProductPages } from "@/components/product/productPagesContext";
import type { AddPagePlace } from "@/components/sidebar/addPageWindowStore";
import { useSidebarLayout } from "@/components/sidebar/useSidebarLayout";
import { useSidebarTeamspaces } from "@/components/sidebar/useSidebarTeamspaces";
import { canAddTeamspacePage, orderTeamspaces } from "@/components/teamspace/teamspaceDialogModel";
import { positionBetween } from "@/lib/ids";
import { moveRefusalWords } from "@/lib/moveRefusalWords";
import { keepAndSendPageMetadata, optimisticPageMetadata } from "@/lib/nativePageMetadata";
import { showPageAhead } from "@/lib/pagesShownAhead";
import { makesPrivatePages } from "@/lib/privatePlaces";
import type { Page, Session, Workspace } from "@/types";

/**
 * Where an empty page's database start window says its database goes: the
 * top the page itself stands at — its teamspace's, or the reader's private
 * pages' — as Notion's window shows "추가 대상" with that place for a page at
 * a top and none for a page under another (seen 2026-12-08 in Chrome, dark,
 * in three tabs at three times: a private page made by the sidebar's
 * "새 페이지" and a teamspace's page made by its "+ 새로 추가" showed it,
 * reloaded too; a page made by "/페이지" under another did not). Null for
 * a page under another, a guest's, or one shared by its owner.
 */
export function pageStartPlace(pages: ProductPages | null, pageId: string): AddPagePlace | null {
  const page = pages?.pages.find(({ id }) => id === pageId);
  const workspace = pages?.workspaces?.find(({ id }) => id === pages.workspaceId);
  if (!pages?.session || !page || page.parentId || !workspace || workspace.guest) return null;
  if (page.teamspaceId) return { kind: "teamspace", teamspaceId: page.teamspaceId };
  return pages.sharedPageIds?.includes(pageId) ? null : { kind: "private" };
}

export function samePlace(one: AddPagePlace, other: AddPagePlace) {
  return one.kind === "private" ? other.kind === "private" : other.kind === "teamspace" && other.teamspaceId === one.teamspaceId;
}

/** The teamspaces a start window's place names and offers, in the sidebar's order, and whether it offers the private pages. */
export function useStartPlaces(session: Session, workspace: Workspace) {
  const joined = useSidebarTeamspaces({ session, workspace }).joinedTeamspaces;
  const order = useSidebarLayout(session, workspace.id).layout.teamspaceOrder;
  return useMemo(() => {
    const teamspaces = orderTeamspaces(joined, order);
    return { teamspaces, places: teamspaces.filter(canAddTeamspacePage), canAddPrivate: makesPrivatePages(workspace) };
  }, [joined, order, workspace]);
}

/**
 * Where the database goes at the place chosen, as Notion's did (seen
 * 2026-12-08 in Chrome, two tabs at two times, a blank one and an existing
 * source's): at the top of the private pages, last in a teamspace.
 */
function startPlacePosition(pages: readonly Page[], page: Page, place: AddPagePlace) {
  const teamspaceId = place.kind === "teamspace" ? place.teamspaceId : "";
  const tops = pages.filter((other) => other.id !== page.id && other.workspaceId === page.workspaceId && !other.parentId
    && !other.inTrash && (other.teamspaceId ?? "") === teamspaceId).map(({ position }) => position);
  if (!tops.length) return positionBetween(undefined, undefined);
  return place.kind === "private" ? positionBetween(undefined, Math.min(...tops)) : positionBetween(Math.max(...tops), undefined);
}

/**
 * The page the window just started as a database goes to the place chosen
 * there, at the press as its database did: shown there at once, the move
 * kept with the page's other changes and sent after its start, the lists
 * read meanwhile showing it there. Refused, it shows where it was and says why.
 */
export function moveStartedPage(pages: ProductPages, pageId: string, place: AddPagePlace) {
  const page = pages.pages.find(({ id }) => id === pageId);
  if (!page || !pages.session) return;
  const session = pages.session;
  const change = { parentId: "", teamspaceId: place.kind === "teamspace" ? place.teamspaceId : "", position: startPlacePosition(pages.pages, page, place) };
  const before = { parentId: page.parentId, teamspaceId: page.teamspaceId, position: page.position };
  const listed = (shown: (item: Page) => Page) =>
    pages.setData((current) => ({ ...current, pages: current.pages.map((item) => (item.id === pageId ? shown(item) : item)) }));
  listed((item) => optimisticPageMetadata(item, change, session.user.id));
  const sending = keepAndSendPageMetadata(session, pages.mutationOutbox, page, change);
  showPageAhead(pageId, change, sending);
  sending.then(() => pages.refreshPages?.(), (error: unknown) => {
    listed((item) => ({ ...item, ...before }));
    pages.onStatus?.(moveRefusalWords(error, i18next.t("moveToDialog:toast.moveFailed")), "error");
  }).catch(() => undefined);
}
