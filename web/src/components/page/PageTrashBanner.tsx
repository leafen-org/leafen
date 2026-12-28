import { pagePermanentDeleteErrorCodes } from "@/pagePermanentDeleteWire.generated";
import { api } from "@/api";
import { newId } from "@/lib/ids";
import type { NativePageMetadataChange } from "@/lib/nativePageMetadata";
import { sayPageChangeFailure } from "@/lib/pageChangeFailureWords";
import { drainPagePermanentDelete, isLegalHoldPermanentDeleteError, restoredBeforeDeletedForever } from "@/lib/nativeTrashLifecycle";
import { requestWorkspaceChangeCheck } from "@/lib/workspaceChangeCheck";
import { useProductToast } from "@/lib/productToast";
import { useDeletionUnderWay } from "@/lib/deletionUnderWay";
import { useTrashLegalHoldAnswer } from "@/lib/trashLegalHolds";
import type { Page, Session } from "@/types";
import { useTranslation } from "react-i18next";
import { DatabaseRowTrashBanner, trashHoldShown } from "../database/DatabaseRowTrashBanner";
import { confirmAction } from "../ConfirmActionDialog";
import { asPartOfStep } from "../editor/pageUndo";
import { errorField } from "@/lib/errorField";
import { deleteClosedFor, restoreClosedFor, restoresToPrivatePages } from "@/lib/pageTrash";
import { pageLookup } from "@/lib/pageIndex";
import { useShowPageInTrash } from "@/lib/pageShownInTrash";

/**
 * The banner on a page in the trash: who moved
 * it there and when, a restore, and a permanent delete that asks once more.
 * A sub-page shows the trashed page it went with, and is in the trash on its
 * own: its restore asks, then takes it alone to the top of the reader's
 * private pages, and it can be deleted forever alone. A page sent there on
 * its own whose parent followed it asks the same, and goes there the same.
 */
export function PageTrashBanner({
  page,
  pages,
  trashRoot,
  session,
  onPageMetadataChange,
  onPageDeleted,
  canDeleteForever: deletesForever,
}: {
  page: Page;
  /** The reader's pages, which say whether its parent is in the trash too. */
  pages?: readonly Page[];
  trashRoot: Page;
  session: Session;
  onPageMetadataChange?: (
    page: Page,
    change: NativePageMetadataChange,
    signal: AbortSignal,
  ) => Promise<boolean | Page | void>;
  onPageDeleted?: () => void;
  /** Whether the reader may delete pages forever: the workspace's owners and admins. */
  canDeleteForever: boolean;
}) {
  const { t } = useTranslation(["trashView"]);
  const { notify } = useProductToast();
  const underWay = useDeletionUnderWay();
  useShowPageInTrash(page.id); // What it couldn't send is asked a while before it is let go (refusedTextLetGo.ts).

  const nested = trashRoot.id !== page.id;
  // The server keeps this page from those it takes more of (deleteClosed): dim with why before the press.
  const canDeleteForever = deletesForever && !deleteClosedFor(page, trashRoot);
  const toPrivate = nested || restoresToPrivatePages(page, pageLookup(pages ?? []));
  // One a legal hold keeps says so before the press (deleting it is refused).
  const held = useTrashLegalHoldAnswer(session, page.workspaceId, true, trashRoot.trashedAt, { pageIds: [page.id] });

  async function restore() {
    if (!onPageMetadataChange) return false;
    if (toPrivate && !(await confirmAction({
      message: t("confirm.restoreToPrivate"), detail: t("confirm.restoreToPrivateDetail"),
      confirmLabel: t("actions.restore"), accent: true,
    }))) return false;
    // Refused, it said why (changePageMetadata).
    // Out of the trash by its band, as by a notice, is no step of ⌘Z.
    const result = await asPartOfStep(() => onPageMetadataChange(nested ? page : trashRoot,
      nested ? { parentId: "", teamspaceId: "" } : toPrivate ? { inTrash: false, parentId: "", teamspaceId: "" } : { inTrash: false },
      new AbortController().signal))
      .catch((error: unknown) => { sayPageChangeFailure(notify, error, t("toast.couldntRestore")); return false as const; });
    return result !== false;
  }

  async function deleteForever() {
    // A big page takes minutes, and one the connection lost the answer of
    // waits for the server: past the moment one expects, it says so until it ends.
    try {
      await underWay(() => drainPagePermanentDelete({
        pageId: page.id,
        requestId: newId(),
        request: (input, signal) => api.deletePagePermanently(session, page.id, input, signal),
      }));
    } catch (error) {
      notify(t(isLegalHoldPermanentDeleteError(error) ? "confirm.legalHoldError"
        : restoredBeforeDeletedForever(error) ? "toast.restoredMeanwhile"
          : errorField(error, "code") === pagePermanentDeleteErrorCodes.conflict ? "toast.deletingAlready" : "toast.couldntDelete"), "error");
      // Restored elsewhere since the band was drawn: the page list is read again now, which takes the band away.
      if (restoredBeforeDeletedForever(error)) requestWorkspaceChangeCheck();
      return false;
    }
    notify(t("toast.deletedForever"), "success");
    onPageDeleted?.();
    return true;
  }

  return (
    <DatabaseRowTrashBanner
      trashedAt={trashRoot.trashedAt ?? ""}
      trashedBy={trashRoot.lastEditedBy ?? ""}
      currentUserId={session.user.id}
      currentUserName={session.user.name}
      onRestore={onPageMetadataChange ? restore : undefined}
      canRestore={!restoreClosedFor(page, trashRoot)}
      onDeleteForever={deleteForever}
      canDeleteForever={canDeleteForever}
      {...trashHoldShown(held, page.id, canDeleteForever)}
    />
  );
}
