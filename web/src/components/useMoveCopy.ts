import { createElement, useCallback } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { WarningIcon } from "@/icons/leafen/automationIcons";
import { pageHref } from "@/lib/navigation";
import { duplicateNativePage } from "@/lib/pageDuplicationService";
import { useOptionalProductToast } from "@/lib/productToast";
import { pushRoute } from "@/lib/router";
import { organizationErrorCodes } from "@/organizationWire.generated";
import type { Page, Session, Workspace } from "@/types";
import type { MoveDestination } from "./pageMoveDialogModel";
import { useProductPages } from "./product/productPagesContext";
import { confirmAction } from "./ConfirmActionDialog";
import { untitledPageDisplayTitle } from "../lib/pageTitle";
import { plainTitleOf } from "@/lib/closedMentions";
import { moveRefusalWords } from "@/lib/moveRefusalWords";

const NONE: readonly Page[] = [];

/**
 * A page "옮기기" copies to another workspace where it can't move there
 * (useMoveToWorkspace: a database's page, or one the reader lacks full
 * access to): once
 * the reader confirms, the copy goes where they chose and the page stays
 * where it is. A database's page goes as a
 * page, its body without its values.
 * It warns in a card with a mark, a title and two paragraphs;
 * once confirmed the popover closes (`onStarted`), "페이지 복제 중" shows
 * with "무시하기" while the copy is made, and the copy opens. The confirmed
 * card's "복제하기" asks nothing again (`ask` false), and no destination puts
 * the copy at the top of its private pages. A page that could have moved
 * there but for pages under it closed to the reader says so first (`why`).
 * A guest makes no such copy (pageMenuGuestRows' copyElsewhere). Rows chosen
 * together (`also`) go one after another in their order, the notice counting
 * those that went; none of them opens, and one refused ends it there.
 */
export function useMoveCopy(session: Session, movingPage: Page | undefined, workspace: Workspace | undefined, onStarted: () => void, also: readonly Page[] = NONE) {
  const { t } = useTranslation("moveToDialog");
  const productPages = useProductPages();
  const toast = useOptionalProductToast();
  return useCallback(async (destination: MoveDestination | null, to: Workspace | undefined = workspace, ask = true, why = "") => {
    if (!movingPage || !to) return;
    const several = also.length > 0;
    if (ask && !await confirmAction({ message: t(several ? "moveToDialog:copy.titleMany" : "moveToDialog:copy.title"), icon: createElement(WarningIcon),
      notes: [...(why ? [why] : []), t(several ? "moveToDialog:copy.staysMany" : "moveToDialog:copy.stays"), t("moveToDialog:copy.mayDiffer")],
      confirmLabel: t("moveToDialog:copy.confirmAction"), danger: "filled-white" })) return;
    onStarted();
    const progress = t("moveToDialog:copy.progress");
    toast?.notify(progress, "default", { label: t("moveToDialog:copy.dismiss"), onClick: () => {}, autoDismissMs: null, dismissible: false },
      "progress");
    const into = {
      parentId: destination?.type === "page" ? destination.id : "",
      workspaceId: to.id,
      teamspaceId: destination?.type === "place" ? destination.place.teamspaceId : "",
    };
    let count = 0;
    const said = () => { if (count) toast?.notify(t("moveToDialog:toast.copiedCount", { count, workspace: to.name }), "default"); };
    try {
      if (several) {
        for (const page of [movingPage, ...also]) {
          await duplicateNativePage(session, page, new AbortController().signal, into);
          count += 1;
        }
        await productPages?.refreshPages?.();
        toast?.dismissMessage(progress);
        return said();
      }
      const copied = await duplicateNativePage(session, movingPage, new AbortController().signal, into);
      await productPages?.refreshPages?.();
      toast?.dismissMessage(progress);
      toast?.notify(t("moveToDialog:toast.copied", {
        workspace: to.name, title: plainTitleOf(movingPage) || untitledPageDisplayTitle(movingPage) }), "default");
      pushRoute(pageHref(copied.targetRootPageId));
    } catch (caught) {
      toast?.dismissMessage(progress);
      said();
      // The organization's sharing security may keep its pages in their workspace.
      const blocked = caught instanceof LeafenApiError && caught.code === organizationErrorCodes.sharingSecurityBlocked;
      toast?.notify(blocked ? t("moveToDialog:toast.copyBlockedByOrganization") : moveRefusalWords(caught, t("moveToDialog:toast.copyFailed")), "error");
    }
  }, [also, movingPage, onStarted, productPages, session, t, toast, workspace]);
}
