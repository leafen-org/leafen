import { menuKeyHint } from "@/lib/menuKeyHint";
import { useTranslation } from "react-i18next";
import type { GraphBlock } from "@/contentGraph";
import { useProductPages } from "@/components/product/productPagesContext";
import { useOptionalProductToast } from "@/lib/productToast";
import { matchesKeyboardShortcut, type KeyboardShortcutEventLike, type KeyboardShortcutId } from "@/lib/keyboardShortcuts";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";

/** Runs the database menu's row whose keys were pressed while the menu is open, ⌘⇧↵ and ⌘⇧R. */
export function runDatabaseMenuShortcut(database: BlockMenuDatabase | undefined, event: KeyboardShortcutEventLike & { preventDefault(): void }) {
  const row = database?.rows.find((candidate) => candidate.shortcut && !candidate.disabled && matchesKeyboardShortcut(candidate.shortcut, event));
  if (!row) return false;
  event.preventDefault();
  row.run();
  return true;
}
import { copyText } from "@/lib/copyText";
import { dimmedRowTip } from "@/lib/dimmedRowTips";
import { addressToCopy } from "@/lib/databasePageLink";
import { chosenDatabaseView } from "@/lib/databaseViewChoice";
import { inlineDatabaseFullPage, inlineDatabaseFullPageHref, inlineDatabaseShownName } from "@/lib/inlineDatabaseFullPage";
import { inlineDatabasePeekHref } from "@/lib/pagePeek";
import { requestInlineDatabase } from "@/lib/inlineDatabaseRequests";
import { useRouter } from "@/lib/router";
import { archivesPages, pageMenuForPointer, useWorkspaceGuest } from "@/lib/pageReaderChrome";
import { touchScreen } from "@/lib/screenKind";
import { useFullAccessReason, usePageFullAccess } from "@/lib/pageActionAccessContext";
import type { BlockTurnChoice } from "./blockTurnInto";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { inlineDatabaseViews } from "./InlineDatabaseBlock";
import { databaseViewBlock } from "@/lib/nativeDataSourceManagement";
import { keepFreshDatabaseTurned } from "@/lib/freshDatabases";
import { trashHeldDatabase } from "./heldDatabaseTrash";
import type { GuidePlace } from "@/lib/guideSections";
import type { MenuLine } from "@/lib/menuOrder";

/** A row of an inline database's own block menu: at its top, in "추가 옵션", among the ways to open it, or before "휴지통으로 이동". */
export type BlockMenuDatabaseRow = { id: MenuLine; label: string; en: string; place: "top" | "more" | "open" | "trash"; run(): void;
  attributes?: Record<string, unknown>;
  /** The keys that run it while the menu is open, shown beside it. */
  shortcut?: KeyboardShortcutId;
  /** What else opens it, shown beside it, as ⌥Click. */
  hint?: string;
  /** Why it can't be chosen now, shown over it while it is dimmed. */
  disabled?: string;
  /** Drawn with a switch, on or off (the lock row). */
  switched?: boolean };

/** What an inline database's own block menu offers beside a block's turn into a page, duplicate, move and delete. */
export type BlockMenuDatabase = {
  /**
   * Its "복제 ›" offers "콘텐츠 제외 복제" too, on the line of a database
   * with pages of its own, inline or full-page. A view block's — a linked
   * view's, a dashboard's, a link's still waiting for its source, inline or
   * full-page — is "복제 ⌘D" alone, having no pages to leave out.
   */
  copiesWithoutContent?: boolean;
  /** A linked database whose views are locked keeps no duplicate, move or trash in its menu. */
  structureLocked?: boolean;
  /** Its page's lock holds its block, not the database: no duplicate or move, its trash its own (heldByPageLock). */
  heldByPage?: { trash?(): void };
  /** "데이터베이스 · 표": the kind of its shown view. */
  header: string;
  rows: BlockMenuDatabaseRow[];
  /** Its link, which opens it alone; without one the menu copies the block's. */
  onCopyLink?: () => void;
  /** A sub-page block's menu (useBlockPageMenu), which turns and colors as a block does. */
  page?: true;
  /** What a sub-page block turns into, as a line does but for "페이지 위치". */
  turnChoices?: BlockTurnChoice[];
  /** The guide's section its last row opens, under its foot: a database's, inline or full-page (MenuGuideRow). */
  guide?: GuidePlace;
};

/**
 * An inline database's block menu: "간단한 표로 전환", its icon, a favorite,
 * its lock, its name (⌘⇧R) and a CSV merge — in that order, a linked
 * database's without the simple table and the merge; opening it alone as a
 * page here, in a new tab or in the side peek, its link, which opens it so.
 * "보관" — "보관 취소" once archived, whose notice "보관된 페이지" offers
 * "보관 취소" — stays before "휴지통으로 이동".
 * "간단한 표로 전환" asks full access to the page and is dimmed with its
 * reason without it. A touch screen's, of any width, has no name, CSV merge nor
 * the new tab and side peek, and shows no keys: "페이지로 열기" stays
 * (pageMenuForPointer).
 */
/**
 * Five rows stand above the opening rows: when there are more, the first four
 * and "추가 옵션" with the rest, in every view (a one-view table, with
 * "간단한 표로 전환", folds its rename and merge under it; a board, a table
 * among other views or a favorite has them in the menu).
 */
function overflowingToMore(rows: BlockMenuDatabaseRow[], leftOut = 0) {
  const standing = rows.filter((row) => row.place === "top" || row.place === "more");
  const room = standing.length + leftOut > 5 ? 4 : 5;
  return rows.map((row) => {
    const index = standing.indexOf(row);
    return index < 0 ? row : { ...row, place: index < room ? "top" as const : "more" as const };
  });
}

/**
 * The rows standing at the top of a database's or a sub-page's block menu, in
 * order; on a touch screen with "아래에 삽입" (`insertBelow`) after its turn and
 * its icon, before its favorite, where every other block's menu has it — a
 * sub-page's 전환, 색, 아이콘 편집, 아래에 삽입, 즐겨찾기에 추가; an inline
 * database's 페이지로 전환, 간단한 표로 전환, 아이콘 편집, 아래에 삽입,
 * 즐겨찾기에 추가, 데이터베이스 잠금.
 */
export function databaseMenuTopRows(rows: BlockMenuDatabaseRow[], insertBelow: (() => void) | undefined, label: string) {
  const top = rows.filter((row) => row.place === "top");
  if (!insertBelow) return top;
  const at = top.findIndex((row) => row.id !== "to-table" && row.id !== "edit-icon");
  const below: BlockMenuDatabaseRow = { id: "insert-below", label, en: "insert below", place: "top", run: insertBelow };
  return at < 0 ? [...top, below] : [...top.slice(0, at), below, ...top.slice(at)];
}

/** The view an inline database shows its reader, whose kind its menu's head names ("데이터베이스 · 표"). */
export function inlineDatabaseShownView(adapter: NativeEditorGraphAdapter, block: GraphBlock, views = inlineDatabaseViews(adapter.graph, block).views) {
  return chosenDatabaseView(views, adapter.session?.user.id, block.id, block.content.viewId);
}

export function useBlockDatabaseMenu(adapter: NativeEditorGraphAdapter, block: GraphBlock, onDone: () => void,
  notify: (message: string, tone?: "default" | "success" | "error") => void, open = false): BlockMenuDatabase | undefined {
  const { t } = useTranslation(["blockHandle", "databaseView", "pageArchive", "rowMenu"]);
  const router = useRouter();
  const toast = useOptionalProductToast();
  const productPages = useProductPages();
  // A guest archives no database (archivesPages).
  const archives = archivesPages(useWorkspaceGuest(adapter.workspaceId));
  const session = adapter.session, pageId = adapter.pageId, isDatabase = block.type === "inline_database";
  // The page's full access, which a simple table asks, read as the menu opens: until its read answers — offline too — as the
  // menu's other rows, by the person's edit, nothing dimmed for a read not answered (holdsFullAccess).
  const reads = open && Boolean(session) && isDatabase;
  const canManage = usePageFullAccess(reads ? pageId : "", reads);
  const simpleTableClosed = useFullAccessReason(reads ? pageId : "", t("blockHandle:database.simpleTableNeedsFullAccess"));
  const viewAdapter = adapter.database.databaseViewAdapter;
  if (block.type !== "inline_database" || adapter.fixedBody || !viewAdapter) return undefined;
  // A view block's menu — a linked database's, a waiting link's or a
  // dashboard's (databaseViewBlock) — keeps its icon, favorite, "이름 바꾸기
  // ⌘⇧R", its lock, the
  // ways to open it and its link; it has no simple table, CSV merge or
  // archive, and its "복제 ⌘D" opens no rows beside it. Its lock locks the block's views, and is named so, "보기 잠금",
  // after its rename. A linked
  // database's icon and "이름 바꾸기" are its own name's and icon's, its
  // source's staying as they are. Once locked, a database's
  // menu, linked or not, keeps only the favorite, the opens, the link and
  // "여기에서 발표"; the lock's switch goes too, the lock mark by the title
  // unlocking it.
  const { memberIds, views } = inlineDatabaseViews(adapter.graph, block);
  const viewBlock = databaseViewBlock(block, adapter.graph.views);
  const view = inlineDatabaseShownView(adapter, block, views);
  const titleSource = adapter.graph.dataSources.find((candidate) => candidate.id === memberIds[0]);
  const locked = block.content.locked === true;
  const archived = block.content.archived === true;
  const editable = !adapter.readOnly && !adapter.database.structureLocked;
  // On a page locked for someone who may edit it, its menu is its own still, the page's lock holding its block alone:
  // its favorite, its lock, the ways to open it, its link, "휴지통으로 이동" and "여기에서 발표" — no turn, icon,
  // rename, duplicate or move; locked itself, no lock or trash (the switch locks it, the menu staying open as a
  // locked database's, and the trash takes it off the page).
  const heldByPageLock = adapter.readOnly && adapter.database.lockableUnderPageLock === true;
  const lockable = editable || heldByPageLock;
  const href = adapter.session && view ? inlineDatabaseFullPageHref(adapter.pageId, block.id, view.id) : undefined;
  const ask = (request: "icon" | "rename") => () => { onDone(); requestInlineDatabase(block.id, request); };
  const openImport = productPages?.openImport;
  const where = { pageId: adapter.pageId, workspaceId: adapter.workspaceId, currentUserId: adapter.session?.user.id };
  // Kept among the reader's favorites from the block menu;
  // once it is one, the menu has no favorite row, so its rename and merge stand
  // in the menu with the room.
  const setFavorite = productPages?.setDatabaseFavorite;
  const favorite = productPages?.databaseFavorites?.some((item) => item.containerId === block.id && item.favorite) === true;
  // Only a database whose one view is a table turns into a simple table: a
  // second view of any kind, a table too, takes the row away, and it comes
  // back once that view is gone.
  const table = views.length === 1 && view?.type === "table";
  // A touch screen's has no rename, CSV merge nor opens elsewhere (pageMenuForPointer); "페이지로 열기" stays.
  const pointer = pageMenuForPointer(touchScreen());
  const lockRow = (label: "lockDatabase" | "lockViews", en: string): BlockMenuDatabaseRow => ({ id: "lock", label: t(`databaseView:${label}`), en,
    place: "top", switched: false, run: () => viewAdapter.setLocked(block, true), attributes: { "data-database-lock": "unlocked" } });
  const rows: (BlockMenuDatabaseRow | false)[] = [
    editable && !viewBlock && !locked && table && { id: "to-table", label: t("blockHandle:database.turnIntoSimpleTable"), en: "turn into simple table",
      // Dimmed without full access, its reason beside it (dimmedRowTips.ts).
      place: "top", attributes: { "data-database-simple-table": true, ...(canManage ? {} : dimmedRowTip(simpleTableClosed)) },
      disabled: canManage ? undefined : simpleTableClosed,
      run: () => { onDone(); void import("./simpleTableFromDatabase").then(({ simpleTableFromDatabase }) => {
        let tooLarge = false;
        adapter.changeLayout((graph) => {
          const turned = simpleTableFromDatabase(graph, block, view!, where);
          tooLarge = !turned;
          // One just made comes back with the turn's Undo as it was made (freshDatabases.ts).
          if (turned) keepFreshDatabaseTurned(view!.dataSourceId);
          return turned;
        });
        if (tooLarge) notify(t("blockHandle:database.tooLargeToTurn"), "error");
      }); } },
    editable && !locked && !!titleSource && { id: "edit-icon", label: t("blockHandle:database.editIcon"), en: "edit icon", place: "top", run: ask("icon") },
    !!session && !!setFavorite && !favorite && { id: "favorite", label: t("rowMenu:actions.addToFavorites"),
      en: "add to favorites", place: "top", attributes: { "data-database-favorite": "off" },
      run: () => {
        onDone();
        // Listed at once by the name it goes by (inlineDatabaseShownName), one of several unnamed by its sources'.
        const opened = inlineDatabaseFullPage(adapter.graph, block.id);
        void setFavorite!({ containerId: block.id, pageId: adapter.pageId, workspaceId: adapter.workspaceId, title: opened ? inlineDatabaseShownName(opened).title : "" }, true)
          .catch((error: unknown) => notify(heldRefusalReason(error) || t("rowMenu:toast.couldntUpdateFavorites"), "error"));
      } },
    // Switched on, it stays open, now as a locked database's.
    lockable && !locked && !viewBlock && lockRow("lockDatabase", "lock database"),
    editable && pointer && !locked && (viewBlock || !!titleSource) && { id: "rename", label: t("blockHandle:media.rename"), en: "rename", place: "more",
      run: ask("rename"), shortcut: "renamePage" },
    lockable && !locked && viewBlock && lockRow("lockViews", "lock views"),
    editable && pointer && !viewBlock && !locked && !!openImport && !!view && { id: "merge-csv", label: t("blockHandle:database.mergeCSV"), en: "merge with csv", place: "more", run: () => {
      onDone();
      // Named by the name it goes by (inlineDatabaseShownName), one of several by its own, not its first source's.
      const opened = inlineDatabaseFullPage(adapter.graph, block.id);
      openImport!({ pageId: adapter.pageId, title: opened ? inlineDatabaseShownName(opened).title : titleSource?.title ?? "", format: "csv", mergeIntoPage: true,
        mergeDataSourceId: view!.dataSourceId, mergeDataSourceIds: memberIds,
        mergeSourceName: adapter.graph.dataSources.find((source) => source.id === view!.dataSourceId)?.title });
    } },
    !!href && { id: "open-page", label: t("blockHandle:database.openAsPage"), en: "open as page", place: "open", run: () => { onDone(); router.push(href!); } },
    pointer && !!href && { id: "open-tab", label: t("blockHandle:database.openInNewTab"), en: "open in new tab", place: "open",
      run: () => { onDone(); window.open(href, "_blank", "noopener,noreferrer"); }, shortcut: "openInNewTab" },
    pointer && !!href && { id: "open-side", label: t("blockHandle:database.openInSidePeek"), en: "open in side peek", place: "open",
      hint: menuKeyHint("⌥Click"),
      run: () => { onDone(); router.push(inlineDatabasePeekHref(adapter.pageId, block.id, "side", view?.id)); } },
    !adapter.readOnly && !viewBlock && !locked && archives && { id: "archive", label: t(archived ? "pageArchive:unarchive" : "blockHandle:database.archive"),
      en: archived ? "unarchive" : "archive", place: "trash", attributes: { "data-database-archive": archived ? "archived" : "shown" },
      run: () => {
        onDone();
        viewAdapter.setArchived(block, !archived);
        if (!archived) {
          toast?.notify(t("pageArchive:archivedPages"), "default", {
            label: t("pageArchive:unarchive"), onClick: () => viewAdapter.setArchived({ ...block, content: { ...block.content, archived: true } }, false),
          });
        }
      } },
  ];
  return {
    header: view ? t("blockHandle:database.header", { view: t(`databaseView:viewTypes.${view.type}`) }) : t("blockHandle:database.title"),
    guide: "databases",
    // A view block's copy is one press (copiesWithoutContent).
    copiesWithoutContent: !viewBlock,
    // A calendar's or timeline's "날짜 지우기" isn't here; the rows around it stand as they do.
    rows: overflowingToMore(rows.filter((row): row is BlockMenuDatabaseRow => row !== false), view?.type === "calendar" || view?.type === "timeline" ? 1 : 0),
    ...(locked ? { structureLocked: true } : {}),
    ...(heldByPageLock ? { heldByPage: { trash: viewAdapter.trashHeldDatabase && (() => {
      onDone();
      void trashHeldDatabase(adapter, block, viewAdapter.trashHeldDatabase!, toast);
    }) } } : {}),
    ...(href ? { onCopyLink: () => {
      onDone();
      // The view the address names rides on it, else the one shown (addressToCopy).
      void copyText(addressToCopy(block.id, view?.id ?? null)).then((ok) => notify(ok ? t("blockHandle:database.copiedLink") : t("blockHandle:notifications.couldNotCopyLink"),
        ok ? "success" : "error"));
    } } : {}),
  };
}
