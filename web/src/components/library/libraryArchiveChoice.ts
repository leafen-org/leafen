/**
 * A chosen row's archive: archived itself, archived with a page above it, or
 * neither — or none to have, a view block's (a linked view's, a dashboard's,
 * a link's still waiting for its source), whose menus keep no "보관", as
 * Notion's library and sidebar rows (seen 2026-12-08 in Chrome, two tabs at
 * different times).
 */
export type LibraryRowArchive = "archived" | "under" | "active" | "none";

/**
 * The library menu's "보관" row for the rows chosen, one or several, as
 * Notion's library offers it (seen 2026-12-08 in Chrome in a Business
 * workspace, two tabs at different times): "보관" while none of them is
 * archived, "보관 취소" while all of them are, and no row while some are and
 * some aren't — nor for a guest, under an archived page, over a page
 * locked here, as one page's menu leaves it out, or with a view block.
 */
export function libraryArchiveChoice(rows: readonly LibraryRowArchive[], { guest, locked }: { guest: boolean; locked: boolean }) {
  if (guest || rows.length === 0 || rows.includes("under") || rows.includes("none")) return undefined;
  if (rows.every((row) => row === "archived")) return "unarchive" as const;
  if (rows.every((row) => row === "active")) return locked ? undefined : "archive" as const;
  return undefined;
}
