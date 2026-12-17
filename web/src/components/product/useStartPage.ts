import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { api } from "@/api";
import { pageHref } from "@/lib/navigation";
import { libraryHref, pagesStartAt, replaceRoute } from "@/lib/router";
import { libraryOpeningView } from "@/components/library/libraryViewOrder";
import { readLastOpenedPage, readStartPage } from "@/lib/startPage";
import { accountLastPage, takeUnrememberedLanding } from "@/lib/landingWorkspace";
import type { Page, Session, Workspace } from "@/types";
import { pageTrashRoot } from "@/lib/pageTrash";
import { onReloadKeepingPlace, takeKeptPlace } from "@/lib/reloadKeepingPlace";
import { setStartChoosing, startChoosingNow } from "@/lib/startChoice";
import { isQuickSearchWindow } from "@/lib/quickSearchWindow";

type StartTarget = { page: Page } | { library: true } | null;

// A reload the app made by itself on Home comes back on Home, not on the
// start page: a tab in the background that took a new build at rest showed
// the last page when brought forward. A reload of the person's
// own at the pages' entrance still opens the start page. Another account's
// sign-out that goes back to one on Home comes back on Home too.
let keptHome = false;

/**
 * Opens a workspace's start page (`lib/startPage.ts`) when
 * the pages start at their entrance (lib/pagesEntrance.ts — the service
 * chooser's "페이지" card leads there) and when the person switches
 * workspace, and, for someone new there, its landing page.
 * Started where this browser remembers no workspace of the person's, it
 * opens where their account last was (lib/landingWorkspace.ts).
 * The entrance opened later inside the product stays home, where "내 작업" lives —
 * but for a guest, who has no Home, it opens their start page (GuestHome.tsx).
 */
export function useStartPage({
  session,
  pathname,
  loaded,
  pages,
  workspace,
  workspaces,
  openPage,
  openLibrary,
}: {
  session: Session;
  pathname: string;
  loaded: boolean;
  pages: readonly Page[];
  workspace: Workspace | null;
  /** Every workspace the person is in, where their account's last place is looked for. */
  workspaces: readonly Workspace[];
  openPage: (page: Page, replace?: boolean) => void;
  openLibrary: (workspace: Workspace, replace?: boolean) => void;
}) {
  useState(() => { if (takeKeptPlace<boolean>("home") === true) keptHome = true; });
  const pagesRef = useRef(pages);
  pagesRef.current = pages;
  const workspacesRef = useRef(workspaces);
  workspacesRef.current = workspaces;
  // A page of the workspace's the list holds, not under a page in the trash (in the trash too).
  const usablePage = useCallback((id: string | null | undefined, workspaceId: string) => {
    const page = id ? pagesRef.current.find((item) => item.id === id) : undefined;
    return page && page.workspaceId === workspaceId && !pageTrashRoot(page, (parentId) => pagesRef.current.find((item) => item.id === parentId)) ? page : null;
  }, []);
  // The desktop app's command search window holds the search alone, no page.
  const startedAtEntrance = useRef(pagesStartAt(pathname) && !isQuickSearchWindow());
  // The entrance kept as Home is Home shown there — a window's address that went
  // back to it, its window over Home — not a start still choosing its page,
  // which a reload chooses again (an account's language applied late).
  useEffect(() => onReloadKeepingPlace("home", () => (pagesStartAt(window.location.pathname) && !startChoosingNow() ? true : null)), []);
  // Started at the entrance, the first screen waits for the start page.
  useLayoutEffect(() => {
    if (startedAtEntrance.current && !keptHome && !started.current) setStartChoosing(true);
    return () => setStartChoosing(false);
  }, []);
  const started = useRef(false);

  const startTarget = useCallback(async (target: Workspace): Promise<StartTarget> => {
    const choice = readStartPage(session.user.id, target.id);
    if (choice === "library") return { library: true };
    const usable = (id: string | null | undefined) => usablePage(id, target.id);
    if (choice === "sidebar_top_page") {
      // The sidebar's first row, once it has this workspace's layout and
      // teamspaces and draws its pages.
      for (let attempt = 0; attempt < 60; attempt += 1) {
        const row = document.querySelector("aside[data-app-sidebar][data-sections-ready] [data-tree-page-id]");
        const page = usable(row?.getAttribute("data-tree-page-id"));
        if (page) return { page };
        await new Promise((resolve) => window.setTimeout(resolve, 50));
      }
      return null;
    }
    const visits = await api.readPageVisits(session, target.id).catch(() => null);
    for (const visit of visits?.visits ?? []) {
      const page = usable(visit.pageId);
      if (page) return { page };
    }
    // Someone who hasn't opened a page here yet, as when they just joined,
    // starts on the workspace's landing page when they can read it.
    if (visits && visits.visits.length === 0) {
      const landing = usable(target.landingPageId);
      if (landing) return { page: landing };
    }
    // Without the server's visits, as when it can't be reached, the page
    // this device opened last.
    const kept = usable(readLastOpenedPage(session.user.id, target.id));
    if (kept) return { page: kept };
    // A workspace the person prepared has no visit yet: it opens on the first
    // page they made there, its welcome page, rather than leaving it behind
    // Home. Someone who joined a workspace made by others, with no landing
    // page, starts on Home — not on whatever
    // shared page the list holds first.
    const first = pagesRef.current.find((page) => page.workspaceId === target.id && page.createdBy === session.user.id
      && !pageTrashRoot(page, (parentId) => pagesRef.current.find((item) => item.id === parentId)));
    if (first) return { page: first };
    // A guest has no Home (GuestHome.tsx): one who has opened none of the
    // pages shared with them yet starts on the first their sidebar lists.
    if (!target.guest) return null;
    for (let attempt = 0; attempt < 60; attempt += 1) {
      for (const row of document.querySelectorAll("aside[data-app-sidebar][data-sections-ready] [data-tree-page-id]")) {
        const page = usable(row.getAttribute("data-tree-page-id"));
        if (page) return { page };
      }
      await new Promise((resolve) => window.setTimeout(resolve, 50));
    }
    const listed = pagesRef.current.map(({ id }) => usable(id)).find(Boolean);
    return listed ? { page: listed } : null;
  }, [session, usablePage]);

  useEffect(() => {
    // Loaded with no workspace to open: nothing to choose, nothing to wait for.
    if (loaded && !workspace && !started.current) setStartChoosing(false);
    if (started.current || !loaded || !workspace) return;
    started.current = true;
    // Taken by the start that opens a page, not by a mount that didn't get here.
    const home = keptHome;
    keptHome = false;
    const unremembered = takeUnrememberedLanding(session.user.id);
    if (!startedAtEntrance.current || home) {
      setStartChoosing(false);
      return;
    }
    // Its page's workspace becomes the one shown (useAuthenticatedBootstrap's route pick).
    const accountPlace = unremembered ? accountLastPage(session, workspacesRef.current, usablePage) : Promise.resolve(null);
    void accountPlace.then((page): Promise<StartTarget> | StartTarget => (page ? { page } : startTarget(workspace))).then((target) =>
      target ? ("page" in target ? pageHref(target.page.id) : libraryHref(libraryOpeningView(session.user.id, workspace))) : null).then((href) => {
      // The person may have gone elsewhere while it was read.
      if (href && pagesStartAt(window.location.pathname)) replaceRoute(href);
    }, () => undefined).finally(() => setStartChoosing(false));
  }, [loaded, session, startTarget, usablePage, workspace]);

  /**
   * Opens `target`'s start page after switching to it, or else `fallback`;
   * given `asked`, in place of the address it was asked from, and only while
   * the person is still there and it is still asked.
   */
  return useCallback(async (target: Workspace, fallback: () => void, asked?: () => boolean) => {
    const from = window.location.pathname;
    const found = await startTarget(target);
    const replace = asked !== undefined;
    if (replace && (!asked() || window.location.pathname !== from)) return;
    if (!found) fallback();
    else if ("page" in found) openPage(found.page, replace);
    else openLibrary(target, replace);
  }, [openLibrary, openPage, startTarget]);
}
