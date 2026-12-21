import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { ContentGraph, GraphRow } from "@/contentGraph";
import { copyText } from "@/lib/copyText";
import type { DatabaseRowPageService } from "@/lib/databaseRowPageService";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { pageHref } from "@/lib/navigation";
import { isLegalHoldPermanentDeleteError, restoredBeforeDeletedForever } from "@/lib/nativeTrashLifecycle";
import { useDeletionUnderWay } from "@/lib/deletionUnderWay";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { chooseStepRows } from "@/lib/stepRowChoice";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { useProductToast } from "@/lib/productToast";
import { holdRowsShown, rowsHolderPage, rowsWithSubitems, withoutRows, withRowsArchived, withRowsAsDrawn, writeRowPage } from "@/lib/rowsShownAtPress";
import { sendRowTrash } from "@/lib/rowTrashKept";
import { serverUrl } from "@/lib/serverOrigin";
import type { ToastAction } from "@/lib/toastStackView";
import type { Session } from "@/types";
import { noteChangeStep, noteSavedChange, takeNoticedBack } from "../editor/pageChangeSteps";
import { presentationBefore, type PagePresentationChange } from "../page/pagePresentation";
import { rowPagePresentationInput } from "./RowPageHeader";
import { askRowsTrash } from "./rowTrashAsk";

/**
 * What a database view does to its rows' pages, from their menus and their
 * pages' top bars: archive, look, lock, trash, delete for good, link and
 * favorite. Each reads the views again where the row changed in them, and
 * says only what the views don't already show.
 */
export function useDatabaseRowActions({ session, service, reread, rowPageSnapshot, openedRowPage, rowPageOf, rowsTrashed, asksTrash, closeRow, pageId }: {
  session: Session | null;
  /** The page holding the rows' database, where their trash is kept for a server out of reach (rowTrashKept.ts). */
  pageId?: string | null;
  service: DatabaseRowPageService | null;
  reread: () => Promise<unknown> | undefined;
  /** A row page read, the opened row's own, and each row's last (useRowPageReads). */
  rowPageSnapshot: DatabaseRowPageSnapshot | null;
  openedRowPage?: DatabaseRowPageSnapshot | null;
  rowPageOf?: (rowId: string) => DatabaseRowPageSnapshot | null;
  rowsTrashed?: (rowIds: readonly string[], drawn?: readonly GraphRow[], letGo?: () => void) => ((taken?: boolean) => void) | void;
  /** Asks before rows take sub-items along where these views don't show them ("내 작업"), in place of counting them here. */
  asksTrash?: (rowIds: readonly string[]) => Promise<boolean>;
  closeRow: () => void;
}) {
  const { t } = useTranslation(["rowMenu", "pageTreeItem", "databaseView", "tableView", "pageArchive"]);
  const { notify, dismissMessage } = useProductToast();
  const underWay = useDeletionUnderWay();
  const [busy, setBusy] = useState(false);
  // The open page's graph, which the views draw: a row sent to the trash or
  // the archive leaves them at the press.
  const store = useOpenPageGraphStore();
  // Rows sent to the trash from here with their sub-items, as the views drew
  // them: the toast's "복원하기" puts them back at the press.
  const trashedHere = useRef(new Map<string, readonly GraphRow[]>());
  async function run(action: () => Promise<unknown>, success: string | null, failure: string | ((error: unknown) => string), undo?: ToastAction) {
    setBusy(true);
    try {
      await action();
      if (success) notify(success, "success", undo);
      return true;
    } catch (error) {
      notify(typeof failure === "string" ? failure : failure(error), "error");
      return false;
    } finally {
      setBusy(false);
    }
  }
  // Trash and archive show on the views at the press (`shown`, held over
  // every graph the page reads meanwhile); the server is written after and
  // the views read the page again. One the server refuses is taken back
  // (`back`) before that read, and the toast says so (a press answers on the
  // next frame, the server is reconciled
  // last). The row's page, open beside the views, reads its own again.
  // What it says comes at the press too ("휴지통으로 이동됨 · 복원하기"), and goes when
  // the server refuses; what it offers ("복원하기", "보관 취소") waits for the write
  // and the read, whose hold would undo it meanwhile. Kept for a server out
  // of reach (rowTrashKept.ts, rowValuesKept.ts), it stays as shown, the outbox
  // showing it so, and what it offers comes at once; the page is read once
  // the server has it.
  // `held` hears how to stop holding it shown early: a ⌘Z taking it back meanwhile.
  async function shownFirst(shown: (graph: ContentGraph) => ContentGraph, back: (graph: ContentGraph) => ContentGraph, rowIds: readonly string[],
    write: (session: Session, rowIds: readonly string[]) => Promise<"sent" | "kept">, success: string | null, failure: string, undo?: ToastAction,
    atOnce = false, held?: (release: () => void) => void) {
    const release = holdRowsShown(store, shown, back, atOnce);
    held?.(() => release());
    let written = false, kept = false, settle = () => {};
    const settled = new Promise<void>((resolve) => { settle = resolve; });
    if (success) notify(success, "success", undo && { ...undo, onClick: () => { void settled.then(undo.onClick); } });
    try {
      if (!session) throw new Error("Database row writes need a session.");
      kept = (await write(session, rowIds)) === "kept";
      written = true;
    } catch (error) {
      release(true);
      if (success) dismissMessage(success);
      notify(heldRefusalReason(error) || failure, "error");
    }
    const reading = Promise.resolve(reread()).catch(() => undefined);
    if (kept) release("kept");
    else await reading;
    release();
    settle();
    const open = (openedRowPage ?? rowPageSnapshot)?.row.id;
    if (open && rowIds.includes(open)) void service?.refresh(open).catch(() => {});
    return written;
  }
  function setArchived(rowId: string, archived: boolean): Promise<boolean> {
    const archiving = writeArchived(rowId, archived);
    noteChangeStep(rowId, archiving, (forward) => writeArchived(rowId, forward ? archived : !archived, false), { shown: true, ...(archived ? { notice: "archive" } : {}) });
    return archiving;
  }
  async function writeArchived(rowId: string, archived: boolean, said = true): Promise<boolean> {
    const drawn = store?.get().rows.filter(({ id }) => id === rowId) ?? [], place = { pageId: rowsHolderPage(store?.get(), drawn, pageId) };
    return shownFirst(withRowsArchived(new Set([rowId]), archived, session?.user.id), withRowsAsDrawn(drawn), [rowId],
      (writer) => writeRowPage(writer, rowId, archived ? "archive" : "unarchive", place),
      archived && said ? t("toast.archivedPage") : null, t(archived ? "toast.couldntArchivePage" : "toast.couldntUnarchivePage"),
      // "보관된 페이지 · 보관 취소".
      archived ? { label: t("pageArchive:unarchive"), onClick: () => { void takeNoticedBack("archive", rowId, () => writeArchived(rowId, false)); } } : undefined);
  }
  // An icon or cover is the row page's; the page and the views read it again. Whether the server took it, the page read
  // again or not: a newer change's read, or the page gone meanwhile, leaves this one's unfinished.
  async function savePresentation(rowId: string, change: PagePresentationChange) {
    if (!service) return false;
    try {
      const holder = rowsHolderPage(store?.get(), store?.get().rows.filter(({ id }) => id === rowId) ?? [], pageId);
      if (await service.setPresentation(rowId, rowPagePresentationInput(change), holder)) await reread();
      return true;
    } catch (error) {
      notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error");
      return false;
    }
  }
  function changePresentation(rowId: string, change: PagePresentationChange) {
    const shown = (rowPageOf?.(rowId) ?? [rowPageSnapshot, openedRowPage].find((read) => read?.row.id === rowId))?.row ?? null;
    const before = shown ? presentationBefore(shown as PagePresentationChange, change) : null;
    const saving = savePresentation(rowId, change);
    if (before) noteSavedChange(rowId, saving, before, change, (step) => savePresentation(rowId, step));
    return saving;
  }
  // A locked row page keeps its values in the views too; whether the server took it.
  async function changeLock(change: () => Promise<unknown> | undefined, failed: string) {
    try {
      if (!await change()) return false;
      await reread();
      return true;
    } catch (error) {
      // An item gone to the trash meanwhile says so, and to restore it (productErrorHeldMeaning.ts).
      notify(heldRefusalReason(error) || failed, "error");
      return false;
    }
  }
  // Rows that take sub-items to the trash with them ask first (rowTrashAsk.ts), counted from the rows here.
  function trashAsks(rowIds: readonly string[]): Promise<boolean> {
    if (asksTrash) return asksTrash(rowIds);
    const chosen = new Set(rowIds).size;
    return askRowsTrash(t, chosen, rowsWithSubitems(store?.get().rows ?? [], rowIds, true).size - chosen);
  }
  // Trash hides the rows with their sub-items, selected rows together; ones
  // trashed from here come back as they were drawn. `atOnce` hides them in
  // one drawing, not behind the frames that follow (holdRowsShown); `asked`
  // says the person already answered trashAsks for them.
  async function changeTrash(rowIds: string | readonly string[], trash: boolean, atOnce = false, asked = false): Promise<boolean> {
    const ids = typeof rowIds === "string" ? [rowIds] : rowIds;
    if (trash && !asked && !await trashAsks(ids)) return false;
    const rows = store?.get().rows ?? [];
    const leaving = rowsWithSubitems(rows, ids, trash), drawn = rows.filter(({ id }) => leaving.has(id));
    for (const id of trash ? ids : []) {
      const own = rowsWithSubitems(drawn, [id], true), its = drawn.filter((row) => own.has(row.id));
      if (its.length) trashedHere.current.set(id, its);
    }
    const coming = ids.flatMap((id) => trashedHere.current.get(id) ?? []);
    const holder = rowsHolderPage(store?.get(), trash ? drawn : coming, pageId);
    // Rows trashed are a step of the page's ⌘Z from the press, which brings them back as drawn at once: taken back
    // before the answer, they are no longer kept hidden for it, the server told after the trash. Refused, the step
    // goes.
    let letGo = () => {};
    const stepped = trash ? rowsTrashed?.(ids, drawn, () => letGo()) : undefined;
    const moved = await shownFirst(trash ? withoutRows(leaving) : withRowsAsDrawn(coming),
      trash ? withRowsAsDrawn(drawn) : withoutRows(new Set(coming.map(({ id }) => id))), ids,
      (writer, rowIds) => sendRowTrash(writer, rowIds, trash, { pageId: holder, drawn: trash ? drawn : coming }),
      trash ? t("toast.movedToTrash") : null, t(trash ? "toast.couldntMoveToTrash" : "toast.couldntRestorePage"),
      trash ? { label: t("trashDatabase.restore"), onClick: () => { stepped?.(true); void restoreChosen(ids); } } : undefined, atOnce,
      (release) => { letGo = () => release(); });
    if (!moved) stepped?.();
    if (moved && !trash) for (const id of ids) trashedHere.current.delete(id);
    return moved;
  }
  // Rows the toast's "복원하기" brings back, its step taken back with it as ⌘Z of it does, are chosen again in their
  // places, as the page's ⌘Z leaves them, "1개 선택됨" kept: at once
  // where they come back drawn as they were, else once the server has them.
  async function restoreChosen(ids: readonly string[]) {
    const choose = () => chooseStepRows(ids);
    const shownBack = ids.every((id) => trashedHere.current.has(id));
    const restoring = changeTrash(ids, false);
    if (shownBack) choose();
    if (await restoring && !shownBack) choose();
  }
  async function deleteForever(rowId: string) {
    const deleted = await run(async () => {
      // One the connection lost the answer of waits for the server, saying meanwhile it is under way.
      await underWay(async () => { await service?.deletePermanently(rowId); });
      await reread();
    }, t("toast.deletedPageForever"), (error) => {
      // Restored elsewhere since the row was read: said so, and the views read the page again.
      if (restoredBeforeDeletedForever(error)) void Promise.resolve(reread()).catch(() => undefined);
      return t(isLegalHoldPermanentDeleteError(error) ? "toast.legalHoldKeepsPage"
        : restoredBeforeDeletedForever(error) ? "trashView:toast.restoredMeanwhile" : "toast.couldntDeletePageForever");
    });
    if (deleted) closeRow();
    return deleted;
  }
  // The row's link and favorite, from its menu and its page's top bar.
  const copyLink = async (rowId: string) => {
    if (await copyText(serverUrl(pageHref(rowId)))) notify(t("toast.copiedLink"), "success");
    else notify(t("toast.couldntCopyLink"), "error");
  };
  const setFavorite = async (rowId: string, favorite: boolean) => { await run(
    async () => { await service?.setFavorite(rowId, favorite); },
    null, t("toast.couldntUpdateFavorites"),
  ); };
  return { busy, run, setArchived, changePresentation, changeLock, trashAsks, changeTrash, deleteForever, copyLink, setFavorite };
}
