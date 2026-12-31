import { pageHref } from "@/lib/navigation";
import { pagePeekHref } from "@/lib/pagePeek";
import { pushRoute } from "@/lib/router";
import { collectContentGraphToFirstRow } from "@/lib/authenticatedContentGraph";
import { graphEditsDatabase, graphTakesNewRows } from "@/lib/databaseEditableAlone";
import { holdTypingForField, holdTypingWhile, requestPageTitleFocus } from "@/lib/pageTitleFocus";
import type { Page, Session } from "@/types";
import type { SidebarLayoutShortcut, SidebarOpenMode } from "@/workspaceMembershipWire.generated";
import { sidebarShortcutOpenMode } from "./sidebarLayoutModel";
import { createSidebarViewRow, focusNewRowTitle, heldSidebarGraph, sidebarShortcutView } from "./sidebarViewNewRow";
import { markFreshRow } from "@/components/database/freshRows";
import { markDraftPage } from "@/components/page/draftPageLeaving";
import { templateRowTakesTitleFocus } from "@/lib/templateRowFocus";

export type SidebarShortcutActions = {
  session: Session | null;
  /** The workspace the sidebar shows, where a database's new page is made here first. */
  workspaceId?: string;
  pages: readonly Page[];
  openSettings(): void;
  openLibrary(): void;
  /** Opens the library's documents. */
  openDocuments(): void;
  openMyTasks(): void;
  /** Opens a page as a full page. */
  openPage(page: Page): void;
  /**
   * Makes a page among the private pages without opening it: "새 페이지"'s
   * last; a database, which starts as one, first.
   */
  /** A draft (draftPageLeaving.ts) when `draft`. */
  createRootPage(database: boolean, draft?: boolean): Promise<Page | null>;
  /** Makes a page in a page without opening it. */
  createSubpage(parentId: string): Promise<Page | null>;
};

/** Opens a page where a shortcut or section says: beside the open page, over its center or full. */
export function openSidebarPageIn(pageId: string, mode: SidebarOpenMode, actions: Pick<SidebarShortcutActions, "pages" | "openPage">) {
  const page = actions.pages.find((candidate) => candidate.id === pageId);
  if (mode !== "full") pushRoute(pagePeekHref(pageId, mode));
  else if (page) actions.openPage(page);
  else pushRoute(pageHref(pageId));
}

/**
 * A shortcut does what it names: a new page in its page (or at the top of the private pages)
 * and a page open where the shortcut says, a full page at first; a new
 * database starts at the top of the private pages and opens; a database's
 * new page is a row first in it, from the shortcut's template, opened where
 * the shortcut says with the cursor in its title; the settings,
 * the library, its documents, the tasks and an app open. A database's new
 * page is made on this device at the press from the database as read ahead
 * (useSidebarShortcutAhead), as a view section's "+" makes its row, and goes
 * to the server behind (a press answers on the
 * next frame); read first at the press, it opened two round trips later and
 * not at all with the server out of reach. Not read yet, the
 * database is read first, as before.
 */
export async function openSidebarShortcut(shortcut: SidebarLayoutShortcut, actions: SidebarShortcutActions) {
  if (shortcut.kind === "settings") actions.openSettings();
  else if (shortcut.kind === "library") actions.openLibrary();
  else if (shortcut.kind === "documents") actions.openDocuments();
  else if (shortcut.kind === "my_tasks") actions.openMyTasks();
  else if (shortcut.kind === "app") pushRoute(`/apps/${encodeURIComponent(shortcut.pageId)}`);
  else if (shortcut.kind === "page") openSidebarPageIn(shortcut.pageId, sidebarShortcutOpenMode(shortcut), actions);
  else if (shortcut.kind === "new_database_page") {
    const session = actions.session;
    if (!session) return;
    await holdTypingForField(async () => {
      const view = sidebarShortcutView(shortcut);
      const held = actions.workspaceId ? heldSidebarGraph(session, view.pageId, view.dataSourceId) : undefined;
      const read = held ?? await collectContentGraphToFirstRow(session, view.pageId, view.dataSourceId).catch(() => null);
      if (!read || !graphTakesNewRows(read, view.dataSourceId)) return false;
      const here = held && actions.workspaceId ? { workspaceId: actions.workspaceId, shown: () => {} } : undefined;
      const made = await createSidebarViewRow(session, view, read.graph, here, true).catch(() => null);
      // One kept for a server out of reach waits to be sent; its page can't open meanwhile.
      if (!made || made.kept) return false;
      const { rowId } = made;
      // Left untouched it goes (freshRows.ts); a template's page stays, and one its database's reader made, whose going is not theirs to say.
      if (!shortcut.templateId && graphEditsDatabase(read, view.dataSourceId)) markFreshRow(rowId, shortcut.pageId, made.values);
      // Its title takes the caret with what was typed meanwhile, as any new page's; a template's not on a touch screen.
      const caret = !shortcut.templateId || templateRowTakesTitleFocus();
      if (caret) requestPageTitleFocus(rowId);
      openSidebarPageIn(rowId, sidebarShortcutOpenMode(shortcut), { pages: [], openPage: () => {} });
      if (caret) focusNewRowTitle(rowId);
      return true;
    });
  } else if (shortcut.kind === "new_database") await holdTypingWhile(async () => {
    const database = await actions.createRootPage(true).catch(() => null);
    if (database) { requestPageTitleFocus(database.id); actions.openPage(database); }
  });
  else await holdTypingWhile(async () => {
    // A private page it opens full is a draft until something is put in it (draftPageLeaving.ts).
    const draft = !shortcut.pageId && sidebarShortcutOpenMode(shortcut) === "full";
    const page = await (shortcut.pageId ? actions.createSubpage(shortcut.pageId) : actions.createRootPage(false, draft)).catch(() => null);
    if (page) {
      requestPageTitleFocus(page.id);
      if (draft) markDraftPage(page);
      openSidebarPageIn(page.id, sidebarShortcutOpenMode(shortcut), { ...actions, pages: [...actions.pages, page] });
    }
  });
}
