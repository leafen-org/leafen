import { useProductPagesSelect } from "@/components/product/productPagesStore";
import type { Page } from "@/types";

/**
 * What a page's bar and "⋯" offer one who may only read it or comment on it,
 * one rule for a page (TopBar, RowMenuActions), a database row's page opened
 * whole and its peek (DatabaseRowPageActions, useDatabaseRowPageMenu) alike.
 * Who opens the page's
 * updates is opensPageUpdates' own rule.
 */

/**
 * Whether the bar offers the page's share and its link: not to a guest who
 * may not edit the page, whose bar keeps its edited time, ☆ and "⋯" alone — a
 * page's, a row's page opened whole ("편집 시각 · ☆ · ⋯") and its peek ("☆ ·
 * ⋯"); a member reading it keeps them, and so does a guest who edits.
 */
export function barOffersShare(canEdit: boolean, guest: boolean): boolean {
  return canEdit || !guest;
}

/** Whether the reader is a guest of the workspace `workspaceId`. */
export function useWorkspaceGuest(workspaceId: string | undefined): boolean {
  return useProductPagesSelect((pages) => pages?.workspaces?.find(({ id }) => id === workspaceId)?.guest === true);
}

/**
 * The rows of a page's "⋯" one who may not edit it is offered, the others
 * left out rather than dimmed: "링크 복사", "페이지 내용 복사하기" (dimmed
 * for a guest), "편집 제안" to one who may comment, "알림 받기" and "더
 * 보기" with "프레젠테이션 모드" and "내보내기" (dimmed) — and no edited foot
 * under them (seen on a row's page, opened whole and in its peek, as on a
 * page: "링크 복사 · 페이지 내용 복사하기 · 알림 받기 · 더 보기" to a read
 * guest, "편집 제안" before "알림 받기" to a comment guest).
 */
const READER_ROWS = new Set(["link", "contents", "suggest", "notify", "more", "present", "export", "analytics"]);

export type PageMenuRowKey = "link" | "contents" | "send" | "duplicate" | "duplicate-private" | "move" | "merge-csv" | "history" | "analytics"
  | "theme" | "suggest" | "notify" | "lock" | "archive" | "trash" | "more" | "present" | "undo" | "import" | "export" | "read-log"
  | "connections" | "wiki";

/** Whether the page's "⋯" offers `row` to its reader: every row to one who may edit, the reader's rows alone otherwise. */
export function pageMenuOffers(row: PageMenuRowKey, canEdit: boolean): boolean {
  return canEdit || READER_ROWS.has(row);
}

/**
 * Whether one may archive or unarchive a page — a page, a database row's
 * page, a database, wherever "보관" or "보관 취소" is offered: the
 * workspace's own people, never a guest, whatever they may do on it; the
 * server refuses a guest's (page_metadata_guest.go). The page "⋯" has it
 * between "페이지 잠금" and "휴지통으로 이동", for the workspace's people. No
 * guest's has it — a guest's row page "⋯", opened whole or in its peek,
 * given edit or full access.
 */
export function archivesPages(guest: boolean): boolean {
  return !guest;
}

/**
 * The rows a guest's page "⋯" leaves out — a page's and a database row's
 * page's, opened whole or in its peek, alike:
 * "보관" (archivesPages), and Leafen's read log but with full access, which
 * it takes (read_log_routes.go). "더 보기 › 실행 취소" is a guest's given edit
 * as anyone's, while the page holds a step (pageHoldsUndo). "옮기기" is dimmed
 * without full access, a guest's or a member's, as the server's move asks it.
 * "더 보기 › 위키로 전환" and its undoing, and the sidebar row's, take full
 * access, a guest's or a member's — a page's (a row's page has none) — as
 * the server's (wiki_guest.go).
 * No guest's menu copies the page into another workspace, a
 * workspace of their own included — no "페이지 복제 ›" in a page's "⋯", a
 * row's page's, the phone's sheet or a sidebar row's, and no other workspace
 * at the foot of their "옮기기"; the page stays with the
 * workspace that shares it, as its contents and export do, and the server
 * refuses such a copy (page_duplication_guest.go). On a phone the "작업"
 * sheet's "연결 ›" is a guest's with full access alone — a page's, a
 * full-page database's and a row's page's — where the desk's "더 보기 ›
 * 연결" is a guest's given edit too.
 */
export function pageMenuGuestRows(guest: boolean, fullAccess: boolean) {
  return { archive: archivesPages(guest), readLog: !guest || fullAccess, move: movesFromPage(fullAccess),
    contents: copiesPageContents(guest, fullAccess), wiki: fullAccess, copyElsewhere: !guest, phoneConnections: !guest || fullAccess };
}

/**
 * Whether one may move a page, or blocks out of it to another page — the
 * page's "⋯" and a block's or a database row's ⋮⋮ "옮기기" alike: only with
 * the page's full access, a guest's or a member's, which the server's page,
 * row and block moves ask (page_move_access.go). The tip is the same for
 * each, "옮기기" dimmed for a guest given edit (a page's "⋯", and the ⋮⋮ of
 * a line, a toggle, a synced block, a simple table, a sub-page, an inline
 * database and a database row). Within its own page a block still moves by
 * dragging, and copying and pasting is untouched.
 */
export function movesFromPage(fullAccess: boolean): boolean {
  return fullAccess;
}

/**
 * Whether a page's copy goes to the top of one's private pages rather than
 * beside the page: a copy beside it takes leave to edit the page above, or
 * the teamspace the page tops (page_move_access.go), so where that is closed
 * to a member (usePageLeavesAbove) every menu of the page — its "⋯", its sidebar row's,
 * a phone's sheets — offers "개인 페이지로 복제" in place of "복제", with no ⌘D.
 * So does a member's sidebar row heading their Shared section, and a phone's
 * sheet of it (`sharedHead`): its copy is theirs, kept with their own pages;
 * the page's own "⋯" keeps "복제". A guest's copy keeps their own rule
 * (useGuestEditsPageAbove).
 */
export function duplicatesToPrivate(guest: boolean, aboveClosed: boolean, sharedHead = false): boolean {
  return !guest && (aboveClosed || sharedHead);
}

/**
 * Whether a page's menus — its "⋯", its sidebar row's, a phone's sheets, the
 * library's chosen rows' — have "휴지통으로 이동": none for a member on a page
 * at the top of a teamspace they may not edit in, however the page itself is
 * shared with them, which the server keeps from their trash
 * (page_move_access.go). Under a page closed to them the row stays, dimmed,
 * its tip saying why (usePageMenuDimmedTips), as a guest's does.
 */
export function offersPageTrash(page: Pick<Page, "parentId">, guest: boolean, aboveClosed: boolean): boolean {
  return guest || !aboveClosed || Boolean(page.parentId);
}

/**
 * Whether a page's short menu — its sidebar row's (a page's, a database's, an
 * inline database's, a view's row's, a link's) or its line's in a page (a
 * sub-page's, a database's, a link to a page's) — has what a pointer's
 * screen alone offers: opening the page elsewhere ("새 탭에서 열기", "사이드
 * 보기에서 열기", a computer's new window), renaming it in place ("이름
 * 바꾸기"), a database line's "CSV와 병합" and the keys beside its rows (⌘D,
 * ⌘⇧P …). A touch screen's, of any width, has none of them, the short menu
 * a phone's sheet has: a page there opens whole by its press alone — a
 * tablet's or an opened fold's has no tab or peek to open it in — and is
 * renamed on its own title, one press away, and no keyboard is at hand to
 * show keys for (an attached one's keys still act).
 */
export function pageMenuForPointer(touch: boolean): boolean {
  return !touch;
}

/** Whether the page's "⋯" ends with when and by whom it was last edited: only for one who may edit it. */
export function pageMenuShowsEditedFoot(canEdit: boolean): boolean {
  return canEdit;
}

/**
 * Whether one who may only read or comment on a page is offered to ask for
 * edit access — in the share window's band alone ("나만 이 페이지를 볼 수
 * 있습니다." or "…댓글을 달 수 있습니다." and "편집 권한 요청"), never in
 * the bar nor its "⋯": the bar stays "편집 시각 · 공유 · 링크 · ☆ · ⋯" and its
 * "⋯" has no such row. The workspace's own members ask; a guest, a
 * restricted member and a reader of an app's workspace aren't offered it (no
 * band in the window).
 */
export function shareAsksEdit({ guest, restricted, appManaged }: { guest: boolean; restricted: boolean; appManaged: boolean }): boolean {
  return !appManaged && !guest && !restricted;
}

/**
 * Whether "페이지 내용 복사하기" and "내보내기" are offered (not dimmed) to
 * whoever reads the page: to the workspace's own people whatever they may do
 * on it — a member given read or comment copies its Markdown and exports it —
 * and to a guest only with the page's full access, dimmed for one allowed to
 * edit, comment or read, a page's "⋯" and a row's page's alike, as the page
 * stays with the workspace that shares it. The server exports a guest's page by the same rule
 * (workspace_export_guest.go).
 */
export function copiesPageContents(guest: boolean, fullAccess: boolean): boolean {
  return !guest || fullAccess;
}
