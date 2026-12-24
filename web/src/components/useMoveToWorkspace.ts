import { createElement, useCallback } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { WarningIcon } from "@/icons/leafen/automationIcons";
import { useOptionalProductToast } from "@/lib/productToast";
import { movePageToWorkspace, PAGE_WORKSPACE_MOVE_CLOSED_PAGES, planPageWorkspaceMove, type PageWorkspaceMovePlan } from "@/lib/pageWorkspaceMoveService";
import { organizationErrorCodes } from "@/organizationWire.generated";
import type { Page, Session, Workspace } from "@/types";
import type { MoveDestination } from "./pageMoveDialogModel";
import { useProductPages } from "./product/productPagesContext";
import { confirmActions } from "./ConfirmActionDialog";
import { useMoveCopy } from "./useMoveCopy";
import { untitledPageDisplayTitle } from "../lib/pageTitle";
import { plainTitleOf } from "@/lib/closedMentions";
import { moveRefusalWords } from "@/lib/moveRefusalWords";

/**
 * A page "옮기기" sends to another workspace on this server moves there,
 * whole: it keeps its
 * address, and the server cuts what can't come
 * along. The press closes the popover and says the move is being looked at;
 * the card then offers both, a copy that keeps the page there beside the
 * move: "복제하기" first —
 * the page stays and the other workspace gets a copy, by the copy's road
 * (useMoveCopy) — and "옮기기", marked as the one that takes the page away,
 * with what it will cut, counted by the server's plan, after its paragraph.
 * Moved, "페이지 옮기는 중" shows until the page is there, and it stays open
 * where it is. A database's page (`row`) goes there as a copy, as
 * before (useMoveCopy), and so does a page the person may not move — one they
 * lack full access to, and one with pages under it closed to the person,
 * which the server refuses to move: the copy card then says why first. The
 * database's pages chosen together with it (`also`) are copied after it.
 */
export function useMoveToWorkspace(
  session: Session, movingPage: Page | undefined, to: Workspace | undefined, row: boolean, onStarted: () => void, also?: readonly Page[],
) {
  const { t } = useTranslation("moveToDialog");
  const productPages = useProductPages();
  const toast = useOptionalProductToast();
  const copy = useMoveCopy(session, movingPage, to, onStarted, also);
  return useCallback(async (destination: MoveDestination) => {
    if (row) return copy(destination);
    if (!movingPage || !to) return;
    const target = {
      workspaceId: to.id,
      parentId: destination.type === "page" ? destination.id : "",
      teamspaceId: destination.type === "place" ? destination.place.teamspaceId : "",
    };
    onStarted();
    const preparing = t("moveToDialog:move.preparing");
    toast?.notify(preparing, "default", undefined, "progress", undefined, undefined, true);
    let plan: PageWorkspaceMovePlan;
    try {
      plan = (await planPageWorkspaceMove(session, movingPage.id, target)).plan;
    } catch (caught) {
      toast?.dismissMessage(preparing);
      if (caught instanceof LeafenApiError && caught.status === 404) {
        await copy(destination);
        return;
      }
      const blocked = caught instanceof LeafenApiError && caught.code === organizationErrorCodes.sharingSecurityBlocked;
      toast?.notify(blocked ? t("moveToDialog:toast.copyBlockedByOrganization") : moveRefusalWords(caught, t("moveToDialog:toast.moveFailed")), "error");
      return;
    }
    toast?.dismissMessage(preparing);
    // Pages under it closed to the mover keep it from moving (the server
    // refuses the move): it goes as a copy, which takes only the pages they
    // open, its card saying why first.
    const closed = plan.closedPages ?? 0;
    if (closed) return copy(destination, to, true, t("moveToDialog:move.closedPages", { count: closed }));
    const chosen = await confirmActions({
      message: t("moveToDialog:move.chooseTitle", { workspace: to.name }), icon: createElement(WarningIcon),
      notes: [t("moveToDialog:move.duplicateNote"), t("moveToDialog:move.moveNote"), ...moveNotes(t, plan)],
      actions: [
        { value: "duplicate", label: t("moveToDialog:copy.confirmAction") },
        { value: "move", label: t("moveToDialog:move.confirmAction"), danger: true },
      ],
    });
    if (chosen === "duplicate") return copy(destination, to, false);
    if (chosen !== "move") return;
    const progress = t("moveToDialog:move.progress");
    toast?.notify(progress, "default", undefined, "progress", undefined, undefined, true);
    try {
      await movePageToWorkspace(session, movingPage.id, target);
      await productPages?.refreshPages?.();
      toast?.dismissMessage(progress);
      toast?.notify(t("moveToDialog:toast.movedTo", {
        title: plainTitleOf(movingPage) || untitledPageDisplayTitle(movingPage), place: to.name }), "default");
    } catch (caught) {
      toast?.dismissMessage(progress);
      const closedNow = caught instanceof LeafenApiError && caught.code === PAGE_WORKSPACE_MOVE_CLOSED_PAGES;
      toast?.notify(closedNow ? t("moveToDialog:toast.moveClosedPages") : moveRefusalWords(caught, t("moveToDialog:toast.moveFailed")), "error");
    }
  }, [copy, movingPage, onStarted, productPages, row, session, t, to, toast]);
}

/** What the plan says will be cut, a sentence each, or that nothing is. */
function moveNotes(t: (key: string, options?: Record<string, unknown>) => string, plan: PageWorkspaceMovePlan): string[] {
  const { cut, across } = plan;
  const notes = [
    cut.relationProperties ? t("moveToDialog:move.cutRelations", { count: cut.relationProperties, values: cut.relationValues,
      valuesText: t("move.cutRelationValues", { count: cut.relationValues }) }) : "",
    cut.peopleLosingAccess
      ? t(cut.peopleLosingAccessAtLeast ? "moveToDialog:move.cutPeopleAtLeast" : "moveToDialog:move.cutPeople", { count: cut.peopleLosingAccess }) : "",
    cut.shares ? t("moveToDialog:move.cutShares", { count: cut.shares }) : "",
    cut.publicLinks + cut.guestLinks ? t("moveToDialog:move.cutLinks", { count: cut.publicLinks + cut.guestLinks }) : "",
    cut.favorites ? t("moveToDialog:move.cutFavorites", { count: cut.favorites }) : "",
    across.linkedViewsOut + across.linkedViewsIn
      ? t("moveToDialog:move.cutLinkedViews", { count: across.linkedViewsOut + across.linkedViewsIn }) : "",
  ].filter(Boolean);
  const between = across.mentionsOut + across.mentionsIn;
  // A synced copy keeps showing its original across the two workspaces, to
  // those who can open both (the server's page_workspace_move_synced_copies.go).
  const synced = (across.syncedCopiesOut ?? 0) + (across.syncedCopiesIn ?? 0);
  return [
    ...(notes.length ? [t("moveToDialog:move.cutsFollow"), ...notes] : [t("moveToDialog:move.nothingCut")]),
    ...(between ? [t("moveToDialog:move.across", { count: between })] : []),
    ...(synced ? [t("moveToDialog:move.acrossSynced", { count: synced })] : []),
    ...(across.sharedFiles ? [t("moveToDialog:move.sharedFiles", { count: across.sharedFiles })] : []),
  ];
}
