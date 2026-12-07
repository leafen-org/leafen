import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import type { Page } from "@/types";
import { useGuestEditsPageAbove, usePageLeavesAbove, usePageMoveRefused } from "./pageActionAccessContext";
import { movesFromPage } from "./pageReaderChrome";

/** A dimmed row's tip, as the attributes its row carries (iconTips.ts). */
export type DimmedRowTip = Record<string, string>;

/**
 * How wide a dimmed row's reason runs before it wraps: up to 400px, up to
 * 300px, at 240px, or at the row's own width.
 */
export type DimmedRowTipWidth = "widest" | "wide" | "wrapped" | "row";

/**
 * Why a menu row is dimmed, said in the dark tip beside it once the pointer
 * has rested on it a moment (about 0.18 s), as Notion's — one rule for every
 * menu whose dimmed row has a reason. The tip stands 6px off the row's start
 * side, its middle on the row's, and on its end side where the start has no
 * room (iconTips.ts, `data-tip-side="beside"`). Seen in Notion in Chrome at
 * 1440: a teamspace's "…" (2026-11-11, wrapped at the row's width), a view
 * menu's "보기 복제" at its views' limit (2026-11-12, up to 300px), a page's,
 * a database's and a row's page's "⋯" and "더 보기" to a guest given edit
 * (2026-11-29, two tabs, dpr 1: start side), and an inline database's block
 * menu "간단한 표로 전환" to that guest (2026-11-29, two tabs: end side, the
 * menu at the window's left). A row with no reason, or one that isn't dimmed,
 * takes nothing.
 */
export function dimmedRowTip(reason: string | undefined, width: DimmedRowTipWidth = "wide"): DimmedRowTip {
  if (!reason) return {};
  const size = width === "widest" ? "data-tip-widest" : width === "wide" ? "data-tip-wide" : width === "wrapped" ? "data-tip-wrapped" : "data-tip-row-width";
  return { "data-icon-tip": reason, "data-tip-side": "beside", "data-tip-wait": "row", [size]: "" };
}

/**
 * The reasons of a page's dimmed rows, one rule for every menu that offers
 * them — a page's "⋯" and a row's page's, and a sidebar row's "…" — each in
 * Leafen's own words and as wide as Notion's: "페이지 내용 복사하기" and
 * "내보내기", dimmed for a guest without full access (copiesPageContents),
 * up to 300px; "옮기기" without full access (usePageMoveRow), wrapped at
 * 240; and "휴지통으로 이동", dimmed for a guest under no page above they
 * edit (useGuestEditsPageAbove), up to 400px, in one line — both, for anyone,
 * where the page above isn't theirs to edit (usePageLeavesAbove) (seen 2026-11-29 in
 * Chrome at 1440, dpr 2, two tabs at different times: a guest's page "⋯" and
 * sidebar "…" on the page topping what is shared with them, and the sidebar's
 * "옮기기" on a page under one they edit). A row dimmed for another reason (a
 * lock) takes no tip here: Notion's were not seen.
 */
export function usePageMenuDimmedTips(): {
  contents: DimmedRowTip; export: DimmedRowTip; contentsOff: DimmedRowTip; exportsOff: DimmedRowTip; move: DimmedRowTip; moveAbove: DimmedRowTip; trash: DimmedRowTip;
} {
  const { t } = useTranslation("rowMenu");
  return useMemo(() => ({
    contents: dimmedRowTip(t("dimmed.copyContents")),
    export: dimmedRowTip(t("dimmed.export")),
    // The page's export kept in by its organization or teamspace (usePageExportsOff).
    contentsOff: dimmedRowTip(t("dimmed.copyContentsOff")),
    exportsOff: dimmedRowTip(t("dimmed.exportsOff")),
    move: dimmedRowTip(t("dimmed.move"), "wrapped"),
    // The page above not theirs to edit (usePageLeavesAbove): "옮기기" says so, as "휴지통으로 이동" does.
    moveAbove: dimmedRowTip(t("dimmed.moveAbove"), "wrapped"),
    trash: dimmedRowTip(t("dimmed.trash"), "widest"),
  }), [t]);
}

/** A page menu's "옮기기": whether it is lit, and dimmed, the tip saying why (usePageMoveRow). */
export type PageMoveRow = { moves: boolean; tip?: DimmedRowTip };

/**
 * "옮기기" of a page, one rule for every menu of it — its "⋯", its sidebar
 * row's "…" and the phone's sheets of both: lit only for one who holds the
 * page's full access (movesFromPage) and may take the page out of the one it
 * is in (usePageLeavesAbove), a member's, an owner's and a guest's alike, as
 * the server's move asks both (page_move_access.go); a guest's, besides, only
 * under a page above they edit (useGuestEditsPageAbove), so not the page
 * topping what is shared with them (Notion's sidebar, seen 2026-11-16 in two
 * tabs). Dimmed, its tip says what is missing, the full access first, as
 * Notion's: a member given edit sees "옮기기" dimmed in the page's "⋯" and in
 * its sidebar row's "…", each with the tip that moving it takes full access
 * (seen 2026-12-03 in Chrome, two tabs at different times, a member of a
 * teamspace whose members were given edit on the page). `fullAccess` is
 * whether they hold it, as read.
 */
export function usePageMoveRow(page: Pick<Page, "id" | "parentId">, guest: boolean, fullAccess: boolean): PageMoveRow {
  const editsAbove = useGuestEditsPageAbove(page.parentId, guest), leavesAbove = usePageLeavesAbove(page.id);
  const { move, moveAbove } = usePageMenuDimmedTips();
  const full = movesFromPage(fullAccess), above = editsAbove && leavesAbove;
  return useMemo(() => ({ moves: full && above, tip: !full ? move : above ? undefined : moveAbove }), [full, above, move, moveAbove]);
}

/**
 * "옮기기"'s tip while the person can't move what it moves for want of full
 * access to the pages named (movesFromPage, usePageMoveRefused): the page
 * blocks leave and the sub-pages among them, or a database row's page; the
 * page's own "⋯" tip, wrapped at 240 as Notion's. Nothing while they may
 * move it, or before the pages' access is read.
 */
export function usePageMoveTip(pageIds: readonly string[]): DimmedRowTip | undefined {
  const refused = usePageMoveRefused(pageIds);
  const { move } = usePageMenuDimmedTips();
  return pageIds.some(refused) ? move : undefined;
}
