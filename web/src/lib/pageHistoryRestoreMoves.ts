import type { TFunction } from "i18next";

/** What restoring a version moves to the trash, said before it is restored. */
export type PageHistoryRestoreMoves = { laterSubPages?: boolean; laterRows?: number };

/** The same as a phone's question says it, `databases` for a restore that brings the page's databases back too. */
export function pageHistoryRestoreMovesText(t: TFunction, moves: PageHistoryRestoreMoves | null, databases: boolean) {
  const said = [
    moves?.laterSubPages ? t("updatesPanel:versions.restoreItems.laterSubPages") : "",
    databases && moves?.laterRows ? t("updatesPanel:versions.restoreItems.laterRows", { count: moves.laterRows }) : "",
  ].filter(Boolean);
  return said.length > 0 ? said.join("\n") : undefined;
}
