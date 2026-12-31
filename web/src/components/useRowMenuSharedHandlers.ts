"use client";

import { type RefObject, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { copyPageLink } from "@/components/editor/pageLinkClipboard";
import { openPageInNewTab, readPageLinkToCopy } from "@/lib/databasePageLink";
import { newWikiDatabaseNames } from "@/lib/fullPageDatabase";
import { withLoadDeadline } from "@/lib/lazyScreen";
import { usePageNames } from "@/lib/pageNames";
import type { useProductToast } from "@/lib/productToast";
import { forgetTurningWiki, showTurningWiki, turningWikiMade } from "@/lib/turningWikis";
import { announceWikiChange, forgetNewWiki, markNewWiki } from "@/lib/wikiChangeEvents";
import type { Page, Session } from "@/types";
import { createWikiService, type WikiMutationOutcome, type WikiPageSummary } from "@/wikiApi";
import { type MovePopoverAnchor, movePopoverAnchorOf } from "./movePopoverPlacement";
import { parentLockHolds } from "./moveRefusedDestinations";
import { useProductPagesNow } from "./product/productPagesStore";
import { confirmWikiUndo } from "./wikiUndoConfirm";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { usePageTeamspaceConversion } from "./usePageTeamspaceConversion";

/** RowMenu's run of a change that keeps the menu busy until it is done. */
export type RowMenuRunOperation = <T>(operation: (signal: AbortSignal) => Promise<T>, options?: {
  closeAfter?: boolean;
  onFailure?: (error: unknown) => void;
  onSuccess?: (result: T) => void | Promise<void>;
}) => void;
/** RowMenu's run of a change that goes on past the menu, which closes. */
export type RowMenuRunPastMenu = <T>(operation: (signal: AbortSignal) => Promise<T>, options: {
  onFailure(error: unknown): void;
  onSuccess(result: T): void;
}) => void;

function wikiSummaryFromPage(page: Page): WikiPageSummary {
  return {
    id: page.id,
    workspaceId: page.workspaceId,
    title: page.title,
    parentId: page.parentId,
    icon: page.icon,
    iconType: page.iconType,
    wikiRevision: page.wikiRevision ?? 0,
    verifiedAt: page.verifiedAt ?? "",
    verifiedBy: page.verifiedBy ?? "",
    verificationExpiresAt: page.verificationExpiresAt ?? "",
  };
}

/** The page a page again, its wiki undone: its database went with the wiki. */
const pageAfterWiki = (current: Page, result: WikiMutationOutcome): Page => ({
  ...current,
  isWiki: result.isWiki,
  wikiRootId: result.wikiRootId,
  wikiDataSourceId: undefined,
  wikiRevision: result.page.wikiRevision,
  verifiedAt: result.page.verifiedAt,
  verifiedBy: result.page.verifiedBy,
  verificationExpiresAt: result.page.verificationExpiresAt,
});

/**
 * The handlers every variant of a page's menu shares (its full menu, a
 * sidebar row's short one, a phone's sheets): copying its link and its
 * contents, moving it, opening it in a new tab, renaming it, turning it
 * into a wiki or back, and into a teamspace of its own for an owner of its
 * teamspace (usePageTeamspaceConversion). RowMenu keeps the busy and close
 * handling they run in.
 */
export function useRowMenuSharedHandlers({ page, pages, session, anchor, menuRef, hangsFrom, close, notify, runOperation, runPastMenu, onPageChange, onRename }: {
  page: Page;
  /** The pages the menu knows, the one it is under among them, whose lock may keep it where it is (parentLockHolds). */
  pages: readonly Page[];
  session: Session;
  /** Where the menu was placed by a point, not hung from a bar's button. */
  anchor: unknown;
  menuRef: RefObject<HTMLDivElement | null>;
  hangsFrom(): HTMLElement | null;
  close(): void;
  notify: ReturnType<typeof useProductToast>["notify"];
  runOperation: RowMenuRunOperation;
  runPastMenu: RowMenuRunPastMenu;
  onPageChange?: (page: Page) => void | Promise<void>;
  onRename?: () => void;
}) {
  const pageNames = usePageNames();
  const { t } = useTranslation(["rowMenu", "topBar"]);
  const [moveOpen, setMoveOpen] = useState(false);
  const [moveAnchor, setMoveAnchor] = useState<MovePopoverAnchor | null>(null);
  // The page as the list holds it now: a title typed since the menu opened stays with the page a wiki change gives back.
  const productPagesNow = useProductPagesNow();
  const listedNow = () => productPagesNow()?.pages.find(({ id }) => id === page.id) ?? page;

  // The page is drawn as the wiki from the press, the menu closed (lib/turningWikis.ts), and as the page again if refused.
  // Its notice, once made, names the page and undoes it.
  function turnIntoWiki() {
    // The new wiki greets its maker as it first draws.
    markNewWiki(page.id);
    runPastMenu((signal) => {
      const made = createWikiService(api, session, page.id).convert(wikiSummaryFromPage(page), signal, newWikiDatabaseNames());
      showTurningWiki(page.id, made);
      return made;
    }, {
      onFailure: () => {
        forgetNewWiki(page.id);
        notify(t("topBar:wikiUpdateFailed"), "error");
      },
      onSuccess: (made) => {
        announceWikiChange(page.id);
        // Its undo, the action's own turning-back arrow before it, takes the wiki back with no further word.
        // It stays ten seconds.
        notify(t("topBar:wikiCreated", { title: pageNames.title(listedNow()) }), "success", {
          label: t("rowMenu:actions.undo"), icon: "undo",
          autoDismissMs: 10_000,
          onClick: async () => {
            try {
              pageAgain(await createWikiService(api, session, page.id).undo(made.page, new AbortController().signal));
            } catch (error) {
              notify(heldRefusalReason(error) || t("topBar:wikiUpdateFailed"), "error");
            }
          },
        });
      },
    });
  }

  function pageAgain(undone: WikiMutationOutcome) {
    void onPageChange?.(pageAfterWiki(listedNow(), undone));
    forgetTurningWiki(page.id);
    announceWikiChange(page.id);
  }

  // Undoing a wiki whose pages are its database's asks over the closed menu first, answered back on what the menu hung
  // from (confirmWikiUndo), and ends without a notice. One still being made is undone once it is.
  async function undoWiki() {
    if (page.wikiDataSourceId) {
      const from = hangsFrom(); close(); from?.focus({ preventScroll: true });
      if (!await confirmWikiUndo(page)) return;
    }
    runOperation(async (signal) => {
      const turning = turningWikiMade(page.id), made = turning && await turning.catch(() => null);
      // Refused, there is no wiki to undo, which its own notice says.
      if (made === null) return null;
      return createWikiService(api, session, page.id).undo(made?.page ?? wikiSummaryFromPage(page), signal);
    }, {
      onFailure: () => notify(t("topBar:wikiUpdateFailed"), "error"),
      onSuccess: (undone) => { if (undone) pageAgain(undone); },
    });
  }

  const copyLink = () => runPastMenu(async () => {
    if (!(await copyPageLink(await readPageLinkToCopy(session, page), page.id, pageNames.title(page)))) throw new Error("Copy failed.");
  }, {
    onFailure: () => notify(t("rowMenu:toast.couldntCopyLink"), "error"),
    onSuccess: () => notify(t("rowMenu:toast.copiedLink"), "success"),
  });
  // "페이지 내용 복사하기": its blocks as their copy gives them (pageContentsCopy.ts).
  const copyContents = () => runOperation(async (signal) => {
    const { copyPageContents } = await withLoadDeadline(() => import("./pageContentsCopy"));
    return copyPageContents(session, page, signal);
  }, {
    onFailure: () => notify(t("rowMenu:toast.couldntCopyContents"), "error"),
    onSuccess: (copied) => notify(t(copied ? "rowMenu:toast.copiedContents" : "rowMenu:toast.nothingToCopy"), copied ? "success" : "default"),
  });
  const openMove = () => {
    // "옮기기" opens right under what opened the menu, 8px above where the menu was;
    // from a bar's "…" (a peek's) lined up with the button, as the page's own bar's.
    const bar = anchor ? null : movePopoverAnchorOf(hangsFrom()), menu = movePopoverAnchorOf(menuRef.current);
    setMoveAnchor(bar ? { ...bar, top: bar.top - 4, bottom: bar.bottom - 4 } : menu ? { ...menu, top: menu.top - 12, bottom: menu.top - 12 } : null);
    setMoveOpen(true);
  };
  // Its own address, a full-page database's view with it, nothing of the address open now (openPageInNewTab).
  const openInNewTab = () => { openPageInNewTab(page, session.user.id); close(); };
  // Under a page locked for the reader it has neither "옮기기" nor the sidebar's "이름 바꾸기" (parentLockHolds).
  const held = parentLockHolds(page, (id) => pages.find((listed) => listed.id === id));
  const rename = onRename && !held ? () => { close(); onRename(); } : undefined;
  const wikiRoot = page.isWiki && page.wikiRootId === page.id;
  const wiki = !onPageChange ? undefined : wikiRoot ? () => void undoWiki() : page.wikiRootId ? undefined : turnIntoWiki;
  const toTeamspace = usePageTeamspaceConversion({ page, session, close, hangsFrom, notify, onPageChange });
  return { copyLink, copyContents, openMove: held ? undefined : openMove, moveOpen, setMoveOpen, moveAnchor, openInNewTab, rename, wiki,
    toTeamspace: held ? undefined : toTeamspace };
}
