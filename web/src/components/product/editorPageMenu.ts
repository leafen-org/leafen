import { useMemo, useRef } from "react";
import type { EditorMoveContext, EditorPageMenu } from "@/components/editor/editorRuntimeTypes";
import type { usePageFavorites } from "./usePageFavorites";
import type { usePageMenuActions } from "./usePageMenuActions";

type PageMenuActions = ReturnType<typeof usePageMenuActions>;
type PageFavoriteService = ReturnType<typeof usePageFavorites>["pageFavoriteService"];

/**
 * What a page block's own menu does to its page — its favorite, its settings,
 * its copy — as the page's menu in the sidebar does it, the same in every body
 * the app edits: the open page's, a database page's opened whole, a page or a
 * row in a side or center peek (the product pages carry it to those,
 * RowPageBodyEditor) — a sub-page line has its page menu in a database
 * page's body too. Its
 * actions are the app's of the moment, asked for as a row is pressed.
 */
export function useEditorPageMenu(favoritePageIds: readonly string[], favorites: PageFavoriteService,
  actions: () => PageMenuActions): EditorPageMenu {
  const now = useRef({ favorites, actions });
  now.current = { favorites, actions };
  return useMemo(() => ({
    favoritePageIds,
    onPageMetadataChange: (...change: Parameters<PageMenuActions["changePageMetadata"]>) => now.current.actions().changePageMetadata(...change),
    onDuplicatePage: (...copy: Parameters<PageMenuActions["duplicatePage"]>) => now.current.actions().duplicatePage(...copy),
    onFavoriteChange: (pageId: string, favorite: boolean) => now.current.favorites.setFavorite(pageId, favorite).then(() => undefined),
  }), [favoritePageIds]);
}

/**
 * What a body's editor is drawn with besides its graph, the same as the app
 * redraws — its moves made anew told a long page's views each edit — with the
 * page menu its page blocks' menus use (useEditorPageMenu).
 */
export function usePageEditorMoveContext<Bridge extends { moveContext: EditorMoveContext }>(
  editorBridge: Bridge | undefined, pageMenu: EditorPageMenu | undefined,
): EditorMoveContext | undefined {
  return useMemo(() => editorBridge && (pageMenu ? { ...editorBridge.moveContext, pageMenu } : editorBridge.moveContext),
    [editorBridge, pageMenu]);
}
