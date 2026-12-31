import { Suspense, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { lazyScreen } from "@/lib/lazyScreen";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { DotsHorizontal, MoveToTopIcon, StarSlashIcon, Trash } from "@/icons/leafen";
import { AnchoredIconPicker } from "@/components/page/AnchoredEmojiPicker";
import { confirmDatabasePagesTrash, confirmDatabasePageTrashWithSprints } from "@/components/editor/databaseBlockRemoval";
import { hasExplicitPageIcon } from "@/components/page/PageIcon";
import { PageRenamePopover } from "@/components/page/PageRenamePopover";
import { pageTitleKept } from "@/lib/typedDraftSender";
import { pageChangeLanded, sayPageChangeFailure } from "@/lib/pageChangeFailureWords";
import type { TextSpan } from "@/lib/types";
import type { PagePresentationChange } from "@/components/page/pagePresentation";
import { movePopoverAnchorOf, type MovePopoverAnchor } from "@/components/movePopoverPlacement";
import { copyText } from "@/lib/copyText";
import type { NativePageMetadataChange } from "@/lib/nativePageMetadata";
import { dimmedButtonTip, type DimmedRowTip } from "@/lib/dimmedRowTips";
import { usePageActionAccessReader } from "@/lib/pageActionAccessContext";
import { openPagePeek } from "@/lib/pagePeek";
import { pageMoveKey } from "@/lib/productWindows";
import type { ProductStatusSink } from "@/lib/productStatus";
import { useProductToast } from "@/lib/productToast";
import { rowMenuDocumentStats } from "@/lib/rowMenuDocumentStats";
import { serverUrl } from "@/lib/serverOrigin";
import type { Page, Session } from "@/types";
import { LibrarySelectionMenu, type LibrarySelectionKind, type LibrarySelectionMenuAction } from "./LibrarySelectionMenu";
import { announcePageVisitsChanged } from "./useLibraryData";
import styles from "./LibrarySelection.module.css";
import { pageRenameBox, untitledPageDisplayTitle } from "../../lib/pageTitle";
import { POPOVER_MARGIN } from "@/lib/popoverPlacement";
import { inlineStartX } from "@/lib/readingDirection";
import { wordAndCharacterCounts } from "@/lib/wordAndCharacterCounts";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { pageArchiveRoot } from "@/lib/pageArchive";
import { pageLookup } from "@/lib/pageIndex";
import { archivesPages, useWorkspaceGuest } from "@/lib/pageReaderChrome";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import { inlineDatabasePeekHref } from "@/lib/pagePeek";
import { pushRoute } from "@/lib/router";
import { useProductPages } from "@/components/product/productPagesContext";
import { InlineDatabaseMoveDialog, useInlineDatabaseChanges, type InlineDatabaseRowData } from "@/components/sidebar/useInlineDatabaseChanges";
import type { LibraryPage } from "@/workspaceMembershipWire.generated";
import { archiveDatabasesAlone, databaseAloneOf, databasesLocked, trashDatabasesAlone, useDatabasesLocked, useLibraryTrashAhead } from "./libraryDatabaseChanges";
import { libraryArchiveChoice, type LibraryRowArchive } from "./libraryArchiveChoice";
import { databaseShownArchived } from "@/lib/renameShownAtPress";
import { LibraryDatabasesMove } from "./LibraryDatabasesMove";
import { useLibraryKept } from "./useLibraryKept";

const MoveToDialog = lazyScreen(() => (
  import("@/components/MoveToDialog").then(({ MoveToDialog: Dialog }) => ({ default: Dialog }))
), { typedOnOpen: true });

/** No database chosen alone: the changes it would take read nothing. */
const NO_DATABASE: InlineDatabaseRowData = { containerId: "", pageId: "", workspaceId: "", title: "", favorite: false, revision: 0 };

/** The icon picker is this wide, under the bar's "…". */
const PICKER_WIDTH = 408;
const RENAME_WIDTH = 380;

/** What the library's chosen pages can have done to them, as their sidebar rows' menus do. */
export type LibraryPageActions = {
  /** Every page the reader has, where "옮기기" may put them. */
  pages: Page[];
  setFavorite: (pageId: string, favorite: boolean) => Promise<unknown>;
  changePageMetadata: (page: Page, change: NativePageMetadataChange, signal?: AbortSignal) => Promise<boolean | Page | void>;
  /** Renames a page; spans keep its mentions and formatting (PageRenamePopover). */
  changePageTitle: (page: Page, title: string, base?: undefined, titleSpans?: TextSpan[]) => unknown;
  onPageChange: (page: Page) => void;
  onStatus?: ProductStatusSink;
};

/**
 * The chosen pages' bar: "N개 선택됨",
 * which clears the choice, in the favorites and the private pages "즐겨찾기
 * 상단으로 이동" or "개인 페이지 상단으로 이동" and, among the favorites, a
 * struck star that takes them out, "휴지통으로 이동" and "…", whose menu
 * (`LibrarySelectionMenu`) opens the icon picker, the rename box and "옮기기"
 * where it was. Delete moves the chosen pages to the trash, a database among
 * them asking first, and Escape clears the choice. A database a
 * page's body holds, listed once opened alone, takes them as its sidebar
 * row's menu does (useInlineDatabaseChanges, libraryDatabaseChanges.ts).
 */
export function LibrarySelectionBar({
  session, workspaceId, chosen, recents, favorites = false, toTop, favoritePageIds, rowPageIds, rowDetails, actions, hrefOf, onOpenPage, onClear, menuRequest,
  onMenuRequestTaken, onChoose,
}: {
  session: Session;
  workspaceId: string;
  /** The chosen pages, in the order the rows show them. */
  chosen: readonly Page[];
  recents: boolean;
  /** The view is the favorites, whose chosen pages may leave them here. */
  favorites?: boolean;
  /** The view's "… 상단으로 이동", where it is put in order by hand (useLibraryRowOrder). */
  toTop?: { label: string; move(chosen: readonly Page[]): void };
  favoritePageIds: readonly string[];
  /** The chosen pages that are a database's rows, which open, copy and leave "최근" but take no other change here. */
  rowPageIds: ReadonlySet<string>;
  /** What the server read of those, which names a database a page's body holds that the reader opened alone (databaseAloneOf). */
  rowDetails?: ReadonlyMap<string, LibraryPage>;
  actions: LibraryPageActions;
  /** Where a page opens, a database row's page in its database. */
  hrefOf: (page: Page) => string;
  onOpenPage: (page: Page, newTab: boolean) => void;
  onClear: () => void;
  /** Chooses these rows again: the rows moved, once their notice's "실행 취소" takes the move back. */
  onChoose?: (ids: readonly string[]) => void;
  /** A row's right click: the menu opens at that point. */
  menuRequest?: { x: number; y: number; at: number; pressed?: boolean; beside?: { left: number; right: number; top: number; bottom: number } } | null;
  onMenuRequestTaken?: () => void;
}) {
  const { t } = useTranslation(["library", "rowMenu", "common", "blockHandle"]);
  const { notify, dismissMessage } = useProductToast();
  const access = usePageActionAccessReader();
  // Opened from the row itself (its handle or a right click), the menu also
  // carries the view's "… 상단으로 이동", which the bar has as its own button.
  const [menu, setMenu] = useState<{ x: number; y: number; button: DOMRect; beside?: { left: number; right: number; top: number; bottom: number };
    fromRow?: boolean; pressed?: boolean } | null>(null);
  useEffect(() => {
    if (!menuRequest) return;
    setMenu({ x: menuRequest.x, y: menuRequest.y, button: new DOMRect(menuRequest.x, menuRequest.y, 0, 0), beside: menuRequest.beside, fromRow: true,
      pressed: menuRequest.pressed });
    onMenuRequestTaken?.();
  }, [menuRequest, onMenuRequestTaken]);
  const [icon, setIcon] = useState<{ top: number; left: number } | null>(null);
  const [rename, setRename] = useState<{ top: number; left: number } | null>(null);
  const [move, setMove] = useState<MovePopoverAnchor | null>(null);
  const [busy, setBusy] = useState(false);
  const productPages = useProductPages();
  const ids = chosen.map((page) => page.id);
  const rechoose = onChoose && (() => onChoose(ids));
  const single = chosen.length === 1 ? chosen[0] : null;
  // The databases a page's body holds among them, opened alone: the page holding each is the one edited.
  const aloneById = new Map(chosen.flatMap((page) => {
    const alone = databaseAloneOf(rowDetails?.get(page.id));
    return alone ? [[page.id, alone] as const] : [];
  }));
  const alone = [...aloneById.values()];
  const pagesChosen = chosen.filter((page) => !aloneById.has(page.id));
  const accessIds = chosen.map((page) => aloneById.get(page.id)?.pageId ?? page.id);
  const editable = pagesChosen.every((page) => !rowPageIds.has(page.id));
  // A full-page database and one opened alone are two kinds.
  const kinds = new Set(chosen.map((page) => (aloneById.has(page.id) ? "alone" : page.kind === "database" ? "database" : "page")));
  const kind: LibrarySelectionKind = kinds.size > 1 ? "mixed" : kinds.has("page") ? "page" : "database";
  const canEdit = useSyncExternalStore(access.subscribe, () => accessIds.every((id) => access.canEdit(id)), () => false);
  const changes = canEdit && editable;
  const guest = useWorkspaceGuest(workspaceId);
  // One database opened alone chosen: its name and icon change as its sidebar row's menu changes them.
  const singleAlone = single ? aloneById.get(single.id) ?? null : null;
  const listedAlone = singleAlone && productPages?.inlineDatabases?.find((item) => item.containerId === singleAlone.containerId);
  const aloneFavorite = singleAlone && productPages?.databaseFavorites?.find((item) => item.containerId === singleAlone.containerId);
  const aloneRow: InlineDatabaseRowData = single && singleAlone ? {
    ...(listedAlone || { title: single.title, titleSpans: single.titleSpans, icon: single.icon, iconType: single.iconType }),
    containerId: singleAlone.containerId, pageId: singleAlone.pageId, workspaceId,
    favorite: aloneFavorite?.favorite ?? false, revision: aloneFavorite?.revision ?? 0,
  } : NO_DATABASE;
  const databaseChanges = useInlineDatabaseChanges(session, aloneRow, Boolean(singleAlone) && (menu !== null || icon !== null));
  // What their "휴지통으로 이동" asks about, read while they stay chosen, for the question to show at the press.
  useLibraryTrashAhead(session, alone, pagesChosen);
  // "옮기기" and "휴지통으로 이동" go by the rules of each one's own menus, one that stays keeping them all, with why.
  const { moveTip, trashTip, trashOffered, ask } = useLibraryKept(chosen, guest, actions.pages, aloneById, useDatabasesLocked(session, alone));
  // "보관" while none is archived, "보관 취소" while all are (libraryArchiveChoice).
  const lookup = pageLookup(actions.pages);
  const rowArchive = (page: Page): LibraryRowArchive => {
    const one = aloneById.get(page.id);
    if (one) {
      const listed = productPages?.inlineDatabases?.find((item) => item.containerId === one.containerId);
      if (listed?.viewBlock || page.viewBlock) return "none";
      return databaseShownArchived(one.containerId, listed?.archived === true) ? "archived" : "active";
    }
    const root = pageArchiveRoot(page, lookup);
    return !root ? "active" : root.id === page.id ? "archived" : "under";
  };
  const archive = libraryArchiveChoice(chosen.map(rowArchive), {
    guest: !archivesPages(guest), locked: pagesChosen.some((page) => !page.archivedAt && lockedForMeHere(page)),
  });

  // Every chosen page's change starts at the press, each shown in its frame
  // (changePageMetadata): one after another, the second icon of two waited
  // for the first's answer, 193–237 ms on a NAS-class server at CPU ×2.
  async function eachPage(change: NativePageMetadataChange, pages: readonly Page[] = chosen) {
    const signal = new AbortController().signal;
    return Promise.all(pages.map(async (page) => {
      const result = pageChangeLanded(await actions.changePageMetadata(page, change, signal));
      if (typeof result === "object") actions.onPageChange(result);
      return typeof result === "object" ? result : { ...page, ...change } as Page;
    }));
  }

  // A key pressed right after choosing waits for what the bar's buttons read, and says why where they are dimmed.
  const askNow = async () => ask(await databasesLocked(session, alone));
  const sayWhy = (tip: DimmedRowTip) => notify(tip["data-icon-tip"]);

  async function trash() {
    if (busy || !editable || chosen.length === 0) return;
    setBusy(true);
    try {
      const { trashTip: stays } = await askNow();
      if (stays) {
        sayWhy(stays);
        return;
      }
      // Databases ask first: one as its
      // sidebar row's "휴지통으로 이동" asks (with its sprints), several once for their sources;
      // those opened alone with the rest, their blocks leaving their pages (trashDatabasesAlone).
      const databases = pagesChosen.filter((page) => page.kind === "database"), beside = pagesChosen.length - databases.length;
      let withIt: Page[] = [];
      if (alone.length > 0) {
        if (!await trashDatabasesAlone(session, alone, databases, beside)) return;
        void productPages?.refreshPages?.();
      } else if (databases.length === 1) {
        const sprints = await confirmDatabasePageTrashWithSprints(session, databases[0], beside);
        if (!sprints) return;
        withIt = sprints.flatMap((id) => actions.pages.find((page) => page.id === id) ?? []);
      } else if (databases.length > 1 && !await confirmDatabasePagesTrash(session, databases, beside)) return;
      const trashed = await eachPage({ inTrash: true }, [...pagesChosen, ...withIt]);
      onClear();
      if (trashed.length === 0) return;
      notify(t("rowMenu:toast.movedToTrash"), "success", {
        label: t("rowMenu:trashDatabase.restore"),
        onClick: async () => {
          try {
            await eachPage({ inTrash: false }, trashed);
          } catch (error) {
            sayPageChangeFailure(notify, error, t("rowMenu:toast.couldntRestorePage"));
          }
        },
      });
    } catch (error) {
      sayPageChangeFailure(notify, error, t("rowMenu:toast.couldntMoveToTrash"));
    } finally {
      setBusy(false);
    }
  }

  // ⌘⇧P moves them as the "…" does, its list over the bar's "…".
  const barRef = useRef<HTMLDivElement>(null);
  async function moveByKey() {
    if (busy || !editable || chosen.length === 0) return;
    const { moveTip: stays } = await askNow();
    if (stays) sayWhy(stays);
    else setMove(movePopoverAnchorOf(barRef.current?.querySelector("[data-library-selection-more]")));
  }

  // Delete takes the chosen pages to the trash and Escape lets them go,
  // unless a field, a menu or a window has the key; ⌘⇧P moves them from a
  // field and from their own menu, which names it, too, as an open page's does.
  const keysOpen = !icon && !rename && !move && !databaseChanges.renaming;
  useEffect(() => {
    if (!keysOpen) return undefined;
    const keydown = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (event.defaultPrevented) return;
      if (pageMoveKey(event) && !target?.closest("[role='dialog']")) {
        event.preventDefault();
        setMenu(null);
        void moveByKey();
        return;
      }
      // A row's own box keeps the keys working; a text field doesn't.
      if (menu || target?.closest("input:not([type='checkbox']), textarea, [contenteditable='true'], [role='dialog'], [role='menu']")) return;
      if (event.key === "Escape") {
        event.preventDefault();
        onClear();
      } else if ((event.key === "Delete" || event.key === "Backspace") && !event.metaKey && !event.ctrlKey) {
        event.preventDefault();
        void trash();
      }
    };
    document.addEventListener("keydown", keydown);
    return () => document.removeEventListener("keydown", keydown);
  });

  function changeIcon(change: PagePresentationChange, pages: readonly Page[] = chosen) {
    setIcon(null);
    // The choice stays, one row or several given an icon or none.
    if (singleAlone) {
      databaseChanges.changeIcon(change);
      return;
    }
    void eachPage(change, pages)
      .catch((error: unknown) => sayPageChangeFailure(notify, error, t("rowMenu:toast.couldntChangeIcon")));
  }

  // Archived, it says so at the press with "보관 취소", which puts them all back once
  // the writes land; the choice stays; a refusal takes the notice back.
  async function archiveChosen(archiving: boolean, pages: readonly Page[] = pagesChosen, databases = alone) {
    // The databases show it from the press too, beside the pages (archiveDatabasesAlone).
    const writing = Promise.all([eachPage({ isArchived: archiving }, pages),
      databases.length > 0 ? archiveDatabasesAlone(session, databases, archiving, productPages?.inlineDatabases) : null]);
    const said = t("rowMenu:toast.archivedPage");
    if (archiving) notify(said, "success", { label: t("rowMenu:actions.unarchive"), onClick: () => void writing.then(() => archiveChosen(false, pages, databases), () => undefined) });
    try {
      await writing;
    } catch (error) {
      if (archiving) dismissMessage(said);
      sayPageChangeFailure(notify, error, t(archiving ? "rowMenu:toast.couldntArchivePage" : "rowMenu:toast.couldntUnarchivePage"));
    }
  }

  function act(action: LibrarySelectionMenuAction, menuRect: DOMRect | null) {
    const button = menu?.button;
    setMenu(null);
    const top = (menuRect?.top ?? button?.bottom ?? 0) + 4;
    if (action === "moveTop") {
      toTop?.move(chosen);
      onClear();
    } else if (action === "favorite" && singleAlone) {
      void productPages?.setDatabaseFavorite?.(aloneRow, !aloneRow.favorite).then(() => onClear())
        .catch((error: unknown) => notify(heldRefusalReason(error) || t("rowMenu:toast.couldntUpdateFavorites"), "error"));
    } else if (action === "favorite" && single) {
      const favorite = favoritePageIds.includes(single.id);
      void actions.setFavorite(single.id, !favorite).then(() => {
        onClear();
      }).catch((error: unknown) => notify(heldRefusalReason(error) || t("rowMenu:toast.couldntUpdateFavorites"), "error"));
    } else if (action === "removeRecent") {
      api.removePageVisits(session, workspaceId, ids)
        .then(() => { announcePageVisitsChanged(); onClear(); })
        .catch((error: unknown) => notify(heldRefusalReason(error) || t("library:selection.couldntRemoveRecent"), "error"));
    } else if (action === "icon") {
      const center = button ? button.left + button.width / 2 : (menuRect?.left ?? 0);
      setIcon({ top, left: Math.max(POPOVER_MARGIN, center - PICKER_WIDTH / 2) });
    } else if (action === "rename") {
      const at = { top, left: Math.max(POPOVER_MARGIN, Math.min(menuRect?.left ?? POPOVER_MARGIN, window.innerWidth - RENAME_WIDTH - POPOVER_MARGIN)) };
      if (singleAlone) databaseChanges.startRename(at); else setRename(at);
    } else if (action === "newTab" && single) {
      onOpenPage(single, true);
      onClear();
    } else if (action === "sidePeek" && single) {
      onClear();
      if (singleAlone) pushRoute(inlineDatabasePeekHref(singleAlone.pageId, singleAlone.containerId, "side"));
      else openPagePeek(single.id);
    } else if (action === "copyLink") {
      void copyText(chosen.map((page) => serverUrl(hrefOf(page))).join("\n")).then((copied) => {
        if (!copied) throw new Error("Copy failed.");
        notify(t("rowMenu:toast.copiedLink"), "success");
        onClear();
      }).catch(() => notify(t("rowMenu:toast.couldntCopyLink"), "error"));
    } else if (action === "move" && menuRect && !moveTip) {
      setMove({ top: menuRect.top - 4, bottom: menuRect.top - 4, left: menuRect.left, right: menuRect.right });
    } else if (action === "archive") {
      void archiveChosen(archive !== "unarchive");
    } else if (action === "trash" && !trashTip) {
      void trash();
    }
  }

  // A database opened alone leaves the favorites as its sidebar row's star takes it out.
  function unfavorite() {
    void Promise.all(chosen.map((page) => {
      const one = aloneById.get(page.id);
      return one ? productPages?.setDatabaseFavorite?.({ ...one, workspaceId, title: page.title }, false) : actions.setFavorite(page.id, false);
    })).then(() => onClear())
      .catch((error: unknown) => notify(heldRefusalReason(error) || t("rowMenu:toast.couldntUpdateFavorites"), "error"));
  }

  // The menu's foot counts the chosen rows' titles, not their bodies, as a
  // database view's row menu does (rowMenuFoot).
  // A database's title is not counted.
  const titled = chosen.filter((page) => page.kind !== "database");
  const stats = rowMenuDocumentStats(titled.map((page) => page.title), titled.length);
  const counts = titled.length > 0 ? wordAndCharacterCounts(stats.words, stats.characters, t) : undefined;
  return (
    <div className={styles.selectionAnchor}>
      <div ref={barRef} className={styles.selectionBar} role="toolbar" aria-label={t("library:selection.actions", { count: chosen.length })}
        aria-busy={busy || undefined} data-library-selection-bar>
        <button type="button" className={styles.selectionCount} aria-label={t("library:selection.clear", { count: chosen.length })}
          data-library-selection-count onClick={onClear}>
          {t("library:selection.count", { count: chosen.length })}
        </button>
        {toTop && changes ? (
          <button type="button" className={styles.selectionAction} data-library-selection-top onClick={() => act("moveTop", null)}>
            <MoveToTopIcon size="regular" trim aria-hidden="true" />{toTop.label}
          </button>
        ) : null}
        {favorites && editable ? (
          <button type="button" className={styles.selectionIcon} aria-label={t("rowMenu:actions.removeFromFavorites")}
            title={t("rowMenu:actions.removeFromFavorites")} data-library-selection-unfavorite onClick={unfavorite}>
            <StarSlashIcon size="regular" aria-hidden="true" />
          </button>
        ) : null}
        {changes && trashOffered ? (
          <button type="button" className={styles.selectionIcon} aria-label={t("rowMenu:actions.moveToTrash")}
            {...(trashTip ? { "aria-disabled": true, ...dimmedButtonTip(trashTip) } : { title: t("rowMenu:actions.moveToTrash") })}
            aria-keyshortcuts="Delete" disabled={busy} data-library-selection-trash onClick={() => { if (!trashTip) void trash(); }}>
            <Trash size="regular" aria-hidden="true" />
          </button>
        ) : null}
        <button type="button" className={styles.selectionIcon} aria-label={t("library:selection.more")} aria-haspopup="menu"
          aria-expanded={menu !== null} data-library-selection-more
          onClick={(event) => {
            const button = event.currentTarget.getBoundingClientRect();
            // Opened at the pointer; from the keyboard, under the button.
            setMenu({ x: inlineStartX(button, 0, event.currentTarget), y: event.clientY || button.bottom, button });
          }}>
          <DotsHorizontal size="regular" aria-hidden="true" />
        </button>
      </div>
      {menu ? (
        <LibrarySelectionMenu anchor={menu} count={chosen.length} kind={kind} blocks={alone.length > 0} page={single} session={session}
          favorite={singleAlone ? aloneRow.favorite : single ? favoritePageIds.includes(single.id) : false} archive={archive}
          recents={recents} topLabel={menu.fromRow && changes ? toTop?.label : undefined} canEdit={canEdit} editable={editable} moveTip={moveTip} trashTip={trashOffered ? trashTip : null} counts={counts}
          onAction={act} onClose={() => setMenu(null)} />
      ) : null}
      {icon ? (
        <AnchoredIconPicker anchor={{ top: icon.top - 4, bottom: icon.top - 4, left: icon.left }} marker="library-selection-icon"
          onClose={() => setIcon(null)}
          picker={{
            onPick: (emoji) => changeIcon({ icon: emoji, iconType: "emoji" }),
            onPickCustomEmoji: (emoji) => changeIcon({ icon: emoji.id, iconType: "custom_emoji" }),
            onPickBuiltInIcon: (value) => changeIcon({ icon: value, iconType: "icon" }),
            // A workspace emoji added here is kept with the first page.
            uploadTarget: { workspaceId, pageId: accessIds[0] ?? "" },
            // Its tabs are the emoji and the icons alone, no upload, for one page or several, pages or databases, and
            // "제거" takes every chosen row's icon away while one has an icon.
            ...(single ? { current: single } : {}),
            onRemove: chosen.some((page) => hasExplicitPageIcon(page)) ? () => changeIcon({ icon: "", iconType: "none" }) : undefined,
          }} />
      ) : null}
      {rename && single ? (
        <PageRenamePopover page={single} {...pageRenameBox(single, untitledPageDisplayTitle(single))} at={rename}
          kept={single.kind === "database" ? undefined : pageTitleKept(single.id, () => single)}
          onTitleChange={(title, spans) => void actions.changePageTitle(single, title, undefined, spans)}
          onPresentationChange={(change) => changeIcon(change, [single])}
          onClose={() => { setRename(null); onClear(); }} />
      ) : null}
      {databaseChanges.renaming ? <PageRenamePopover {...databaseChanges.renamePopover()} at={databaseChanges.renaming}
        onClose={() => { databaseChanges.endRename(); onClear(); }} /> : null}
      {move && single && singleAlone ? (
        <InlineDatabaseMoveDialog database={aloneRow} session={session} anchor={move} onClose={() => setMove(null)} onMoved={onClear} onUndo={rechoose} />
      ) : move && alone.length > 0 ? (
        <LibraryDatabasesMove session={session} workspaceId={workspaceId} pages={pagesChosen} databases={alone} actions={actions} anchor={move}
          onClose={() => setMove(null)} onMoved={onClear} onUndo={rechoose} />
      ) : move && chosen.length > 0 ? (
        <Suspense fallback={null}>
          <MoveToDialog pageId={chosen[0].id} alsoPageIds={ids.slice(1)} pages={actions.pages} session={session} anchor={move}
            onClose={() => setMove(null)} onMoved={onClear} onUndo={rechoose} onPageChange={actions.onPageChange} onStatus={actions.onStatus} />
        </Suspense>
      ) : null}
    </div>
  );
}
