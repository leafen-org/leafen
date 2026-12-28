import { useEffect, useMemo, useState } from "react";
import type { GraphRow } from "@/contentGraph";
import { useTranslation } from "react-i18next";
import { useRowPageReads } from "@/components/database/useRowPageReads";
import { copyText } from "@/lib/copyText";
import { createDatabaseRowPageService } from "@/lib/databaseRowPageService";
import { pageHref } from "@/lib/navigation";
import { openPageInNewTab } from "@/lib/databasePageLink";
import { holdTypingWhile, requestPageTitleFocus } from "@/lib/pageTitleFocus";
import { openPagePeek } from "@/lib/pagePeek";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { editorName } from "@/lib/peopleDirectory";
import { pageEditedActivity, usePageLastEditVia } from "@/lib/pageEditedActivity";
import { useProductToast } from "@/lib/productToast";
import { createRelationDatabaseSearch } from "@/lib/relationDatabaseSearch";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { holdRowsGone, rowsDrawn, rowsHolderPage, writeRowPage } from "@/lib/rowsShownAtPress";
import { serverUrl } from "@/lib/serverOrigin";
import { searchWorkspacePages } from "@/lib/workspacePageSearch";
import type { ToastAction } from "@/lib/toastStackView";
import type { Session } from "@/types";
import { usePageTreeContext } from "./pageTreeContext";
import { SidebarViewRowMenu } from "./SidebarViewRowMenu";
import { databaseRowMoveSubject } from "@/components/database/DatabaseRowMovePopover";
import { moveRowPageAsking } from "@/components/database/rowPagesMove";
import { useAccessHold, usePageActionAccess } from "@/lib/pageActionAccessContext";
import { knownPathAboveId, rememberDrawnRowPiece, rowPiecePage } from "@/lib/pagePathPieces";
import { readPagePathAhead } from "@/lib/usePagePathsAbove";
import { focusOpenerAfterPaint } from "@/lib/focusGiveBack";
import { addFailedNotice } from "./addFailedNotice";
import { usePageMoveTip } from "@/lib/dimmedRowTips";
import { moveRefusalWords } from "@/lib/moveRefusalWords";
import { copyRowPageAsStep, trashRowPageAsStep } from "../database/rowPageSteps";
import { askRowsTrash } from "../database/rowTrashAsk";
import { createRowTrashAlong } from "../database/rowTrashAlong";

/**
 * A view section's row's "하위 페이지 추가"(+) and "삭제, 복제 등…"(…), as on
 * page rows: "+" makes a page
 * inside the row's page and opens it, "…" opens a sidebar page's menu at
 * the button — favorite, link, duplicate, rename, move, trash, a new tab and
 * the side peek — made on the row's page.
 */
export function useSidebarViewRowActions({ session, workspaceId, rowTitle, rowMark, onChanged, onRename }: {
  session: Session;
  workspaceId: string;
  rowTitle: (rowId: string) => string;
  /** The row's icon, as the section draws it. */
  rowMark: (rowId: string) => { icon?: string | null; iconType?: string | null };
  /** The section reads its rows again after a change. */
  onChanged: () => void;
  /** Starts renaming the row where the section shows it, or where its menu was right-pressed open (`pressedAt`). */
  onRename: (rowId: string, pressedAt?: { x: number; y: number }) => void;
}) {
  const { t } = useTranslation(["rowMenu", "pageTreeItem"]);
  const { notify, dismissMessage } = useProductToast();
  const { onCreateSubpage, onOpenPage, onPageChange, pageAccess } = usePageTreeContext();
  const { set: setSnapshot, of: rowPageOf } = useRowPageReads();
  const [menu, setMenu] = useState<{ rowId: string; anchor: { x: number; y: number; rightPress?: boolean }; trigger: HTMLElement } | null>(null);
  const service = useMemo(() => createDatabaseRowPageService(session, setSnapshot), [session]);
  // The open page's graph, whose databases — and the sidebar's sections
  // beside it, this one among them — a row leaves at the press.
  const store = useOpenPageGraphStore();
  // Each choice writes through a service of its own, beside the menu's reads,
  // which keep each row's page apart (useRowPageReads).
  const writer = () => createDatabaseRowPageService(session, () => {});
  const searchMoveTargets = useMemo(() => {
    const search = createRelationDatabaseSearch(session, workspaceId, { addsRows: true });
    return async (query: string, signal: AbortSignal) => {
      const [databases, pages] = await Promise.all([
        search(query, signal),
        query ? searchWorkspacePages(session, query, 20, workspaceId, { signal, places: true }) : Promise.resolve({ pages: [] }),
      ]);
      return [
        ...databases.map(({ id, title }) => ({ id, title, kind: "database" as const })),
        ...pages.pages.map(({ id, title }) => ({ id, title, kind: "page" as const })),
      ];
    };
  }, [session, workspaceId]);

  // Focus goes back to the "…" unless what was chosen takes it elsewhere.
  function close(returnFocus = true) {
    const trigger = menu?.trigger;
    setMenu(null);
    if (returnFocus) focusOpenerAfterPaint(trigger);
  }

  // The menu closes at the press and what was chosen goes on behind it; a
  // row it takes out of the section (`leaves`) goes at once, from the open
  // page's databases and the sidebar's sections as they drew it, and is as it was when the server refuses
  // (a press answers on the next frame; the open
  // page's table showed it once the server had moved it, 988 ms on a NAS).
  // What it says it says at the press, and takes back when the server refuses. A result the sidebar shows
  // says nothing more. One kept for a server
  // out of reach (the trash, rowTrashKept.ts) stays as shown.
  function run(action: () => Promise<unknown>, success: string | null, failure: string | ((error: unknown) => string), undo?: ToastAction,
    leaves?: { drawn: readonly GraphRow[] }) {
    close();
    const release = leaves ? holdRowsGone(store, leaves.drawn) : () => undefined;
    if (success) notify(success, "success", undo);
    return action().then((done) => {
      // Kept where it is by its person's answer (moveRowPageAsking), it is back, with nothing said.
      release(done === "kept" ? "kept" : done === false);
      if (done === false && success) dismissMessage(success);
      onChanged();
      return true;
    }, (error: unknown) => {
      release(true);
      if (success) dismissMessage(success);
      notify(typeof failure === "string" ? failure : failure(error), "error");
      return false;
    });
  }
  const trashRefused = (error: unknown) => notify(heldRefusalReason(error) || t("rowMenu:toast.couldntRestorePage"), "error");

  // A page inside the row's page opens at its title, taking what is typed
  // meanwhile, its path whole from its first frame: the row names itself as
  // the piece above it, under the piece the server named above the row —
  // read as the pointer came to it (approachRow), as its access is. A path
  // not read by then is drawn once the server reads the new page's.
  async function addSubpage(target: string) {
    const above = knownPathAboveId(target);
    if (above) rememberDrawnRowPiece(rowPiecePage({ id: target, title: rowTitle(target), ...rowMark(target) }, above, workspaceId));
    await holdTypingWhile(async () => {
      try {
        if (!await pageAccess.read(target)) return;
        const page = await onCreateSubpage(target, workspaceId);
        if (!page) return;
        onPageChange(page);
        requestPageTitleFocus(page.id);
        onOpenPage(page, false);
      } catch (error) {
        notify(...addFailedNotice(error, t("pageTreeItem:pageAccessRequired")));
      }
    });
  }

  const rowId = menu?.rowId ?? "";
  const access = usePageActionAccess(rowId, Boolean(menu));
  const row = rowId ? rowPageOf(rowId) : null;
  // What its "휴지통으로 이동" asks by is read once the open menu's row says it holds sub-items.
  const trashAlong = useMemo(() => createRowTrashAlong(session), [session]), holdsSubitems = Boolean(row?.row.holdsSubitems);
  useEffect(() => { if (rowId) trashAlong.readAhead({ id: rowId, holdsSubitems }); }, [holdsSubitems, rowId, trashAlong]);
  // Its rows follow the row's access and its page's role, read as it opens: it shows once they are in (useAccessHold).
  const held = useAccessHold(menu ? rowId : null, !access.known || !row);
  const moveTip = usePageMoveTip(menu ? [rowId] : []);
  const via = usePageLastEditVia(session, rowId, row ? row.row.lastEditedBy || row.row.createdBy || null : null, Boolean(menu && row));
  const rowMenu = menu ? (
    <SidebarViewRowMenu
      anchor={menu.anchor}
      held={held}
      busy={false}
      edited={row ? { name: editorName(row.row.lastEditedBy || row.row.createdBy, session.user.id), at: row.row.updatedAt,
        editorId: row.row.lastEditedBy || row.row.createdBy || null, via, activity: pageEditedActivity(row.row, session.user.id) } : null}
      favorite={row?.row.favorite ?? false}
      moveTargets={[{ id: "", title: t("rowMenu:moveTopLevel"), kind: "page" }]}
      readOnly={!access.canEdit || !row || row.accessRole === "view" || row.accessRole === "comment"}
      searchMoveTargets={searchMoveTargets}
      title={rowTitle(rowId)}
      onClose={() => close()}
      onCopyLink={() => {
        close();
        void copyText(serverUrl(pageHref(rowId))).then((copied) => notify(t(copied ? "rowMenu:toast.copiedLink" : "rowMenu:toast.couldntCopyLink"), copied ? "success" : "error"));
      }}
      onDuplicate={() => void run(
        () => copyRowPageAsStep({ session, rowId, store, settled: onChanged, refused: trashRefused }, writer().duplicate(rowId)), null,
        (error) => moveRefusalWords(error, t("rowMenu:toast.couldntDuplicatePage")),
      )}
      onFavorite={(favorite) => void run(
        () => writer().setFavorite(rowId, favorite), null, t("rowMenu:toast.couldntUpdateFavorites"),
      )}
      onMove={(destination) => run(
        () => moveRowPageAsking(writer(), rowId, destination),
        t("pageTreeItem:movedPage"), (error) => moveRefusalWords(error, t("pageTreeItem:couldntMovePage")), undefined, { drawn: rowsDrawn(store, [rowId]) },
      ).then(() => undefined)}
      onOpenInNewTab={() => {
        close(false);
        openPageInNewTab({ id: rowId }, session.user.id);
      }}
      onOpenInSidePeek={() => {
        close(false);
        openPagePeek(rowId);
      }}
      moveSubject={row ? databaseRowMoveSubject(row, rowTitle(rowId)) : undefined}
      moveTip={moveTip}
      onMoved={onChanged}
      onRename={() => {
        if (!access.canEdit || !row || row.accessRole === "view" || row.accessRole === "comment") return;
        close(false);
        onRename(rowId, menu?.anchor.rightPress ? menu.anchor : undefined);
      }}
      onTrash={async () => {
        // One taking sub-items with it asks first, as from its database
        // (rowTrashAsk.ts), the menu closed at the press; kept, the focus
        // goes back to the "…" and the row stays.
        if (row?.row.holdsSubitems) {
          const trigger = menu?.trigger;
          close(false);
          if (!await askRowsTrash(t, 1, await trashAlong.of(row.row), trigger)) return;
        }
        // "복원하기" puts it back where it was drawn, at the press — once the
        // trash is written, whose hold would take it out again meanwhile.
        const drawn = rowsDrawn(store, [rowId], true), place = { pageId: rowsHolderPage(store, drawn), drawn };
        let restore = () => {};
        const trashing = run(() => writeRowPage(session, rowId, "trash", place), t("rowMenu:toast.movedToTrash"),
          t("rowMenu:toast.couldntMoveToTrash"), { label: t("rowMenu:trashDatabase.restore"), onClick: () => restore() }, { drawn });
        restore = trashRowPageAsStep({ session, rowId, store, place, settled: onChanged, refused: trashRefused }, trashing);
      }}
    />
  ) : null;

  return {
    addSubpage,
    approachRow: (target: string) => {
      void pageAccess.read(target).catch(() => undefined);
      readPagePathAhead(session, workspaceId, target);
    },
    // It opens where a sidebar page's does, its top left on the button.
    openRowMenu: (target: string, trigger: HTMLElement, point: { x: number; y: number; rightPress?: boolean }) => {
      setMenu({ rowId: target, anchor: point, trigger });
      void service.refresh(target).catch(() => {});
    },
    rowMenu,
  };
}
