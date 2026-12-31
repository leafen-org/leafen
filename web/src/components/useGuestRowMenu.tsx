import { useTranslation } from "react-i18next";
import { LeafenApiError, request } from "@/apiTransport";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { PUBLIC_CONTENT_CHANGED_EVENT } from "@/components/page/pageShareEvents";
import { usePageMoveRow, usePageTrashRow } from "@/lib/dimmedRowTips";
import { useGuestEditsPageAbove, usePageLeavesAbove } from "@/lib/pageActionAccessContext";
import { duplicatesToPrivate, pageMenuGuestRows } from "@/lib/pageReaderChrome";
import { useProductToast } from "@/lib/productToast";
import type { Page, Session } from "@/types";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { publicMutationErrorCodes } from "@/publicMutationWire.generated";

type GuestRowMenuInput = {
  session: Session;
  page: Page;
  pages: readonly Page[];
  /** Whether the reader is a guest in the page's workspace. */
  guest: boolean;
  /** Whether they edit the page, and whether they have its full access (usePageFullAccess: their edit until its read answers, and outside the product). */
  canEdit: boolean;
  fullAccess: boolean;
  /** Whether the page's lock stops their changes. */
  lockedForMe: boolean;
  /** The favorites' copy of the page. */
  favoritesList: boolean;
  /** The menu is of a database the page's body holds, opened alone: its copy, move and trash leave the page, not what is above it. */
  alone: boolean;
  close(): void;
};

/**
 * The rows a guest's sidebar menus (RowMenuSidebarActions, and the phone's
 * sheet) show, by their access to the page and to the page above it:
 * "복제" under a page above they edit, and no copy into
 * another workspace anywhere (pageMenuGuestRows: the
 * page topping what is shared with them has no "복제 대상 ›"). Their "옮기기"
 * and "휴지통으로 이동" are anyone's (usePageMoveRow, usePageTrashRow): lit
 * under a page they edit, the first only with full access; so is
 * "위키로 전환" (`turnsWiki`): offered with full access alone. Reading or
 * commenting, the foot "이 블록은 제한되어 있어…" shows only on a page whose
 * access is cut below the page above's, one under a page they edit.
 */
export type GuestSidebarRows = {
  duplicate: boolean;
  restrictedFoot: boolean;
};

/**
 * What a guest's page menus (RowMenu) do: copy
 * follows whether they edit the page above (useGuestEditsPageAbove), no copy
 * goes into another workspace (pageMenuGuestRows), the page topping what is
 * shared with them has "나가기" (usePageLeave, a member's too),
 * and their sidebar menus' rows follow their access (GuestSidebarRows).
 * Anyone's "옮기기" and "휴지통으로 이동" in those menus follow the one rule
 * of every menu of the page (usePageMoveRow, usePageTrashRow), the first
 * read with their full access (their edit until its read answers, and
 * outside the product).
 */
export function useGuestRowMenu({ session, page, pages, guest, canEdit, fullAccess, lockedForMe, favoritesList, alone, close }: GuestRowMenuInput) {
  const editsAbove = useGuestEditsPageAbove(page.parentId, guest);
  // Anyone's page leaves the page it is in, or the teamspace it tops — moved or thrown away — only if they edit there (usePageLeavesAbove).
  const leavesAbove = usePageLeavesAbove(page.id) || alone;
  const move = usePageMoveRow(page, guest, fullAccess, alone), trash = usePageTrashRow(page, guest, lockedForMe, alone);
  const sharedHead = useSharedSectionHead(page, pages, guest, favoritesList);
  const leave = usePageLeave({ session, page, sharedHead, close });
  // Turning it into a wiki, or back, is anyone's with full access alone, as the server asks (wiki_guest.go).
  const turnsWiki = pageMenuGuestRows(guest, canEdit && fullAccess).wiki;
  const rows: GuestSidebarRows | undefined = guest ? {
    duplicate: canEdit && editsAbove,
    restrictedFoot: !canEdit && editsAbove,
  } : undefined;
  // A member's sidebar row heading their Shared section, and its phone sheet, copy it to their private pages (duplicatesToPrivate).
  const memberHead = sharedHead && !guest;
  const sidebar = { sharedHead: memberHead, toPrivate: duplicatesToPrivate(guest, !leavesAbove, memberHead) };
  return { editsAbove, leavesAbove, trash, move, leave, rows, turnsWiki, toPrivate: duplicatesToPrivate(guest, !leavesAbove), sidebar };
}

/**
 * "나가기" on a page topping what is shared with someone: beside "즐겨찾기에
 * 추가" in its sidebar row's menu — a guest's page topping what they open, and
 * a member's page heading their Shared section, whoever made it: one shared
 * with them, one of their own they shared with others, and one of their own
 * left under a page they no longer open once that page moved into someone
 * else's private pages. It asks nothing: the menu closes at the press, and
 * once the server has taken their own share — or, on a page of their own,
 * their own access — away (POST /pages/{id}/leave) the page leaves their
 * sidebar while the page they read stays. From the page itself, or a page
 * under it, they stay at its address, where it reads as any page they can't
 * open (PageNoAccess, as a page whose access was taken away while open).
 * The row is the server's to refuse first, as a sharing change is; a
 * refusal says so — the owner of a page nobody else has full access to is
 * told, as the share window tells them for their own row, to give someone
 * else full access first or move the page to the trash, and keeps it.
 * undefined where the menu has no such row: a favorite's
 * copy, a page under one they also open, and a member's page outside their
 * Shared section or open to everyone in the workspace, which the section
 * leaves out.
 */
function usePageLeave({ session, page, sharedHead, close }: Pick<GuestRowMenuInput, "session" | "page" | "close"> & { sharedHead: boolean }): (() => void) | undefined {
  const { t } = useTranslation("rowMenu");
  const { notify } = useProductToast();
  if (!sharedHead) return undefined;
  return () => {
    close();
    void (async () => {
      try {
        await request<void>(`/pages/${encodeURIComponent(page.id)}/leave`, { method: "POST" }, session);
      } catch (error) {
        if (error instanceof LeafenApiError && error.code === publicMutationErrorCodes.lastFullAccess) {
          await confirmAction({ message: t("leaveKeepsFullAccess.message"), confirmLabel: t("leaveKeepsFullAccess.ok"), cancelLabel: null });
          return;
        }
        notify(heldRefusalReason(error) || t("toast.couldntLeavePage"), "error");
        return;
      }
      // Who has a page decides where the sidebar shows it, so the list is read again.
      window.dispatchEvent(new Event(PUBLIC_CONTENT_CHANGED_EVENT));
    })();
  };
}

/**
 * Whether the page's row heads what is shared with its reader: a guest's
 * page topping what they open, and a member's page heading their Shared
 * section — not a favorite's copy, a page under one they also open, nor one
 * open to everyone in the workspace, which the section leaves out.
 */
function useSharedSectionHead(page: Page, pages: readonly Page[], guest: boolean, favoritesList: boolean) {
  const listed = useProductPagesSelect((product) => Boolean(product?.sharedPageIds?.includes(page.id))
    && !product?.workspaceWidePageIds?.includes(page.id));
  return (guest || listed) && !favoritesList && !pages.some((other) => other.id === page.parentId);
}
