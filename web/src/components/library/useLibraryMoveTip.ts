import { useTranslation } from "react-i18next";
import { dimmedRowTip, usePageMoveKeptTips, type DimmedRowTip } from "@/lib/dimmedRowTips";
import { usePageActionAccessReader } from "@/lib/pageActionAccessContext";
import { usePagesMoveKept, type MovedTogether } from "@/lib/pageMoveKept";
import { usePageNames } from "@/lib/pageNames";
import type { Page } from "@/types";

/** How many of those kept where they are the tip names, the rest counted. */
const NAMED = 3;

/**
 * Why the chosen rows' "옮기기" is dimmed, by the rule of a page's own menus
 * (usePageMoveRow): one chosen says what it takes, as its "⋯" does; of
 * several, one kept where it is keeps them all, and the tip names those that
 * take more access — where every one of them is only held for now
 * (useFullAccessReason), what holds the first. Nothing while they all move.
 * `heldBy` names the page a database opened alone is in, which it leaves.
 */
export function useLibraryMoveTip(chosen: readonly Page[], guest: boolean, heldBy: (page: Page) => Pick<Page, "id" | "parentId"> | undefined): DimmedRowTip | undefined {
  const { t } = useTranslation("rowMenu");
  const names = usePageNames(), access = usePageActionAccessReader();
  const kept = usePagesMoveKept(chosen.map((page): MovedTogether => {
    const holder = heldBy(page);
    return holder ? { id: page.id, holder: holder.id, parentId: holder.parentId } : page;
  }), guest);
  const stays = chosen.flatMap((page) => {
    const why = kept.get(page.id);
    return why ? [{ page, why, from: heldBy(page)?.id ?? page.id }] : [];
  });
  const tips = usePageMoveKeptTips(stays[0]?.from ?? "");
  if (!stays.length) return undefined;
  const closed = stays.filter(({ from }) => !access.busy(from));
  if (chosen.length === 1 || !closed.length) return tips[stays[0].why];
  const named = closed.slice(0, NAMED).map(({ page }) => names.title(page)).join(", "), count = closed.length - NAMED;
  return dimmedRowTip(count > 0 ? t("dimmed.moveSomeMore", { names: named, count }) : t("dimmed.moveSome", { names: named }));
}
