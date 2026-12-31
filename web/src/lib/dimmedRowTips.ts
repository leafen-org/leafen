import { useCallback, useMemo } from "react";
import { useTranslation } from "react-i18next";
import type { Page } from "@/types";
import { useFullAccessReason, useGuestEditsPageAbove, usePageLeavesAbove, usePageMoveRefused } from "./pageActionAccessContext";
import { pageMoveKept, type PageMoveKept } from "./pageMoveKept";
import { pageTrashKept } from "./pageTrashKept";
import { useOptionalProductToast } from "./productToast";

/** A dimmed row's tip, as the attributes its row carries (iconTips.ts). */
export type DimmedRowTip = Record<string, string>;

/**
 * How wide a dimmed row's reason runs before it wraps: up to 400px, up to
 * 300px, at 240px, or at the row's own width.
 */
export type DimmedRowTipWidth = "widest" | "wide" | "wrapped" | "row";

/**
 * Why a menu row is dimmed, said in the dark tip beside it once the pointer
 * has rested on it a moment (about 0.18 s) — one rule for every menu whose
 * dimmed row has a reason. The tip stands 6px off the row's start side, its
 * middle on the row's, and on its end side where the start has no room
 * (iconTips.ts, `data-tip-side="beside"`): a teamspace's "…" (wrapped at the
 * row's width), a view menu's "보기 복제" at its views' limit (up to 300px), a
 * page's, a database's and a row's page's "⋯" and "더 보기" to a guest given
 * edit (start side), and an inline database's block menu "간단한 표로 전환"
 * to that guest (end side, the menu at the window's left). A row with no
 * reason, or one that isn't dimmed, takes nothing.
 */
export function dimmedRowTip(reason: string | undefined, width: DimmedRowTipWidth = "wide"): DimmedRowTip {
  if (!reason) return {};
  const size = width === "widest" ? "data-tip-widest" : width === "wide" ? "data-tip-wide" : width === "wrapped" ? "data-tip-wrapped" : "data-tip-row-width";
  return { "data-icon-tip": reason, "data-tip-side": "beside", "data-tip-wait": "row", [size]: "" };
}

/**
 * The reasons of a page's dimmed rows, one rule for every menu that offers
 * them — a page's "⋯" and a row's page's, and a sidebar row's "…" — each in
 * Leafen's own words, each as wide as its words need: "페이지 내용 복사하기" and
 * "내보내기", dimmed for a guest without full access (copiesPageContents),
 * up to 300px; "옮기기" without full access (usePageMoveRow), wrapped at
 * 240; and "휴지통으로 이동", dimmed for a guest under no page above they
 * edit (useGuestEditsPageAbove), up to 400px, in one line — both, for anyone,
 * where the page above isn't theirs to edit (usePageLeavesAbove) (a guest's
 * page "⋯" and sidebar "…" on the page topping what is shared with them, and
 * the sidebar's "옮기기" on a page under one they edit). A row dimmed for
 * another reason (a lock) takes no tip here; "옮기기" of a page held for now
 * says what holds it (useMoveDimmedTip).
 */
export function usePageMenuDimmedTips(): {
  contents: DimmedRowTip; export: DimmedRowTip; contentsOff: DimmedRowTip; exportsOff: DimmedRowTip; moveAbove: DimmedRowTip; moveTeamspace: DimmedRowTip; trash: DimmedRowTip;
} {
  const { t } = useTranslation("rowMenu");
  return useMemo(() => ({
    contents: dimmedRowTip(t("dimmed.copyContents")),
    export: dimmedRowTip(t("dimmed.export")),
    // The page's export kept in by its organization or teamspace (usePageExportsOff).
    contentsOff: dimmedRowTip(t("dimmed.copyContentsOff")),
    exportsOff: dimmedRowTip(t("dimmed.exportsOff")),
    // The page above not theirs to edit (usePageLeavesAbove): "옮기기" says so, as "휴지통으로 이동" does.
    moveAbove: dimmedRowTip(t("dimmed.moveAbove"), "wrapped"),
    // At the top of a teamspace a member may not edit in, whose menus have no "휴지통으로 이동" (usePageTrashRow).
    moveTeamspace: dimmedRowTip(t("dimmed.moveTeamspace"), "wrapped"),
    trash: dimmedRowTip(t("dimmed.trash"), "widest"),
  }), [t]);
}

/** "옮기기"'s tip where the page can't be moved for want of its full access, or for what holds it for now. */
export function useMoveDimmedTip(pageId: string): DimmedRowTip {
  const { t } = useTranslation("rowMenu");
  const reason = useFullAccessReason(pageId, t("dimmed.move"));
  return useMemo(() => dimmedRowTip(reason, "wrapped"), [reason]);
}

/** A page menu's "옮기기": whether it is lit, and dimmed, the tip saying why (usePageMoveRow). */
export type PageMoveRow = { moves: boolean; tip?: DimmedRowTip };

/**
 * "옮기기" of a page, one rule for every menu of it — its "⋯", its sidebar
 * row's "…" and the phone's sheets of both: lit only for one who holds the
 * page's full access (movesFromPage) and may take the page out of the one it
 * is in, or the teamspace it tops (usePageLeavesAbove), a member's, an owner's and a guest's alike, as
 * the server's move asks both (page_move_access.go); a guest's, besides, only
 * under a page above they edit (useGuestEditsPageAbove), so not the page
 * topping what is shared with them. Dimmed, its tip says what is missing,
 * the full access first: a member given edit sees "옮기기" dimmed in the
 * page's "⋯" and in its sidebar row's "…", each with the tip that moving it
 * takes full access. `fullAccess` is
 * whether they hold it, as read. `alone`: the menu of a database the page's
 * body holds, opened alone, which leaves the page and not what is above it.
 */
export function usePageMoveRow(page: Pick<Page, "id" | "parentId">, guest: boolean, fullAccess: boolean, alone = false): PageMoveRow {
  const editsAbove = useGuestEditsPageAbove(page.parentId, guest), leavesAbove = usePageLeavesAbove(page.id) || alone;
  const tips = usePageMoveKeptTips(page.id), kept = pageMoveKept(page, guest, fullAccess, editsAbove && leavesAbove);
  return useMemo(() => ({ moves: !kept, tip: kept && tips[kept] }), [kept, tips]);
}

/** What a page's dimmed "옮기기" says, by what keeps it where it is (pageMoveKept). */
export function usePageMoveKeptTips(pageId: string): Record<PageMoveKept, DimmedRowTip> {
  const { moveAbove, moveTeamspace } = usePageMenuDimmedTips(), move = useMoveDimmedTip(pageId);
  return useMemo(() => ({ access: move, above: moveAbove, teamspace: moveTeamspace }), [move, moveAbove, moveTeamspace]);
}

/**
 * A page menu's "휴지통으로 이동": whether the menu has it, whether it is
 * lit, and dimmed, the tip saying why (usePageTrashRow).
 */
export type PageTrashRow = { offered: boolean; trashes: boolean; tip?: DimmedRowTip };

/**
 * "휴지통으로 이동" of a page, one rule for every menu of it (pageTrashKept).
 * A locked page's is dimmed with no tip, its lock standing in the bar over
 * it. `alone`: as usePageMoveRow's.
 */
export function usePageTrashRow(page: Pick<Page, "id" | "parentId">, guest: boolean, locked: boolean, alone = false): PageTrashRow {
  const editsAbove = useGuestEditsPageAbove(page.parentId, guest), leavesAbove = usePageLeavesAbove(page.id) || alone;
  const { trash } = usePageMenuDimmedTips(), kept = pageTrashKept(page, guest, locked, editsAbove && leavesAbove);
  return useMemo(() => ({ offered: kept !== "teamspace", trashes: !kept, tip: kept === "above" ? trash : undefined }), [kept, trash]);
}

/** A dimmed row's reason on a button of a bar, whose tip stands under it. */
export function dimmedButtonTip(tip: DimmedRowTip | undefined): DimmedRowTip {
  return tip?.["data-icon-tip"] ? { "data-icon-tip": tip["data-icon-tip"], "data-tip-wide": "" } : {};
}

/** Says a dimmed row's reason in a toast, where its key was pressed and opens nothing: ⌘⇧P on a page or a row they may not move. */
export function useSayDimmed() {
  const notify = useOptionalProductToast()?.notify;
  return useCallback((tip: DimmedRowTip | undefined) => {
    const reason = tip?.["data-icon-tip"];
    if (reason) notify?.(reason, "error");
  }, [notify]);
}

/**
 * "옮기기"'s tip while the person can't move what it moves for want of full
 * access to the pages named (movesFromPage, usePageMoveRefused): the page
 * blocks leave and the sub-pages among them, or a database row's page; the
 * page's own "⋯" tip, wrapped at 240, of the first that can't. Nothing while they may
 * move it, or before the pages' access is read.
 */
export function usePageMoveTip(pageIds: readonly string[]): DimmedRowTip | undefined {
  const refused = usePageMoveRefused(pageIds);
  const first = pageIds.find(refused) ?? "", move = useMoveDimmedTip(first);
  return first ? move : undefined;
}
