"use client";

import { useTranslation } from "react-i18next";
import { PUBLIC_CONTENT_CHANGED_EVENT } from "@/components/page/pageShareEvents";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { RepeatIcon } from "@/icons/leafen";
import { canCreateNativeTeamspace } from "@/lib/nativeWorkspaceRolePolicy";
import { usePageNames } from "@/lib/pageNames";
import { convertPageToTeamspace } from "@/lib/pageTeamspaceConversion";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import type { useProductToast } from "@/lib/productToast";
import { replaceRoute } from "@/lib/router";
import { requestTeamspacesRead, useKeptTeamspaces } from "@/lib/workspaceTeamspaces";
import type { Page, Session } from "@/types";
import { confirmAction } from "./ConfirmActionDialog";

/**
 * A teamspace's page turned into a teamspace of its own, from its sidebar
 * row's "전환 › 팀스페이스": offered only to an owner of the teamspace the page is in,
 * the others keeping "위키로 전환", and only where they may make teamspaces
 * and the page's full access lets it move (the menu's `turnsWiki`). Chosen,
 * the menu closes and the window asks; "팀스페이스 만들기" makes the
 * teamspace, named as the page, with the page and its sub-pages at its top
 * (the server's one change, teamspace_page_conversion.go), and its settings
 * open on "멤버" over the page, which stays open. The server decides first,
 * as every change of who has access does; a refusal says why.
 */
export function usePageTeamspaceConversion({ page, session, close, hangsFrom, notify, onPageChange }: {
  page: Page;
  session: Session;
  close(): void;
  hangsFrom(): HTMLElement | null;
  notify: ReturnType<typeof useProductToast>["notify"];
  onPageChange?: (page: Page) => void | Promise<void>;
}): (() => void) | undefined {
  const { t } = useTranslation(["rowMenu", "teamspaceDialog", "common"]);
  const pageNames = usePageNames();
  const kept = useKeptTeamspaces(session.user.id, page.workspaceId);
  // Whether they may make teamspaces there, as the sidebar's "새 팀스페이스" asks (canCreateNativeTeamspace).
  const ownersOnly = kept?.ownersOnlyCreate;
  const makes = useProductPagesSelect((pages) => {
    const workspace = pages?.workspaces?.find(({ id }) => id === page.workspaceId);
    return Boolean(workspace && ownersOnly !== undefined && canCreateNativeTeamspace(workspace, ownersOnly));
  });
  const teamspace = page.teamspaceId ? kept?.teamspaces.find(({ id }) => id === page.teamspaceId) : undefined;
  if (!onPageChange || !teamspace || teamspace.membershipRole !== "owner" || teamspace.archivedAt || !makes
    || page.kind === "database" || page.databaseRow || page.inTrash) return undefined;
  return () => {
    const from = hangsFrom(); close(); from?.focus({ preventScroll: true });
    void (async () => {
      const yes = await confirmAction({
        message: t("rowMenu:convert.question"), detail: t("rowMenu:convert.detail"),
        confirmLabel: t("teamspaceDialog:create"), cancelLabel: t("common:actions.cancel"),
        icon: <RepeatIcon size="card" aria-hidden="true" />, accent: true, spacious: true,
        markers: { dialog: { "data-teamspace-convert-confirm": "" } },
      });
      if (!yes) return;
      try {
        // An untitled page's teamspace is named as the page reads here.
        const made = await convertPageToTeamspace(session, page.id, page.title.trim() ? undefined : pageNames.title(page));
        if (made.page) await onPageChange({ ...page, ...made.page });
        requestTeamspacesRead(page.workspaceId);
        // Its sub-pages moved with it: the sidebar reads who has which page again.
        window.dispatchEvent(new Event(PUBLIC_CONTENT_CHANGED_EVENT));
        const url = new URL(window.location.href);
        url.searchParams.set("teamspace-settings", made.teamspaceId);
        url.searchParams.set("teamspace-tab", "members");
        replaceRoute(`${url.pathname}${url.search}${url.hash}`);
      } catch (error) {
        notify(heldRefusalReason(error) || t("rowMenu:toast.couldntConvertToTeamspace"), "error");
      }
    })();
  };
}
