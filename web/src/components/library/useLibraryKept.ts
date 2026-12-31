import { useTranslation } from "react-i18next";
import { parentLockHolds } from "@/components/moveRefusedDestinations";
import { dimmedRowTip, type DimmedRowTip, type DimmedRowTipWidth } from "@/lib/dimmedRowTips";
import { fullAccessReason, usePageActionAccessReader } from "@/lib/pageActionAccessContext";
import { readPagesKept, usePagesKept, type ChosenMoveKept, type ChosenPage, type PagesKept } from "@/lib/pageMoveKept";
import { pageLookup } from "@/lib/pageIndex";
import { usePageNames } from "@/lib/pageNames";
import type { PageTrashKept } from "@/lib/pageTrashKept";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import type { Page } from "@/types";
import type { DatabaseAlone } from "./libraryDatabaseChanges";

/** How many of those kept where they are the words name, the rest counted. */
const NAMED = 3;

/** Why the chosen rows' "옮기기" and "휴지통으로 이동" are dimmed, none while all of them go; and whether the second is offered at all. */
export type LibraryKept = { moveTip?: DimmedRowTip; trashTip?: DimmedRowTip; trashOffered: boolean };

/**
 * What the chosen rows' "옮기기" and "휴지통으로 이동" do, by the rules of a
 * page's own menus (usePageMoveRow, usePageTrashRow). One chosen says what
 * it takes, as its "⋯" does, and a locked one that it is locked, where its
 * "⋯" has the lock in the bar over it; of several, one kept where it is
 * keeps them all, and the words name those kept — where every one of them is
 * only held for now (useFullAccessReason), what holds the first. No
 * "휴지통으로 이동" is offered where every one tops a teamspace the reader
 * may not edit in, as in that page's menus. `alone` are the databases opened
 * alone among them, by their row's id, each leaving the page it is in, with
 * those of them locked (useDatabasesLocked); `pages` the reader's own, whose
 * locks keep what is under them from moving. `ask` answers for a key pressed
 * before all of it was read.
 */
export function useLibraryKept(chosen: readonly Page[], guest: boolean, pages: readonly Page[], alone: ReadonlyMap<string, DatabaseAlone>,
  lockedAlone: ReadonlySet<string>): LibraryKept & { ask(lockedNow: ReadonlySet<string>): Promise<LibraryKept> } {
  const { t } = useTranslation("rowMenu");
  const names = usePageNames(), access = usePageActionAccessReader(), lookup = pageLookup(pages);
  const fromOf = (id: string) => alone.get(id)?.pageId ?? id;
  const read = (databasesLocked: ReadonlySet<string>) => chosen.map((page): ChosenPage => {
    const database = alone.get(page.id);
    return database ? { id: page.id, holder: database.pageId, parentId: lookup(database.pageId)?.parentId ?? "", locked: databasesLocked.has(database.containerId) }
      : { id: page.id, parentId: page.parentId, locked: lockedForMeHere(page), lockedAbove: parentLockHolds(page, lookup) };
  });

  const moveWords = (why: ChosenMoveKept, id: string) => (why === "access" ? fullAccessReason(t, access.busy(fromOf(id)), t("dimmed.move"))
    : why === "above" ? t("dimmed.moveAbove") : why === "teamspace" ? t("dimmed.moveTeamspace") : t(`dimmed.${why}`));
  const trashWords = (why: PageTrashKept | "access") => (why === "access" ? t("dimmed.editPage") : why === "above" ? t("dimmed.trash")
    : why === "teamspace" ? t("dimmed.trashTeamspace") : t("dimmed.locked"));

  /** Of several, those that take more access are named before those a lock keeps; one only held for now is named beside others alone. */
  function tipOf<Why extends string>(kept: ReadonlyMap<string, Why>, words: (why: Why, id: string) => string, some: "moveSome" | "trashSome",
    width: DimmedRowTipWidth, held: (id: string) => boolean = () => false) {
    const those = chosen.filter((page) => kept.has(page.id)), free = those.filter((page) => !held(page.id));
    if (!those.length) return undefined;
    if (chosen.length === 1 || !free.length) return dimmedRowTip(words(kept.get(those[0].id)!, those[0].id), width);
    const closed = free.filter((page) => !kept.get(page.id)!.startsWith("locked")), named = closed.length ? closed : free;
    const list = named.slice(0, NAMED).map((page) => names.title(page)).join(", "), count = named.length - NAMED, said = closed.length ? some : "lockedSome";
    if (count <= 0) return dimmedRowTip(t(`dimmed.${said}`, { names: list }));
    return dimmedRowTip(said === "moveSome" ? t("dimmed.moveSomeMore", { names: list, count })
      : said === "trashSome" ? t("dimmed.trashSomeMore", { names: list, count }) : t("dimmed.lockedSomeMore", { names: list, count }));
  }

  const kept = ({ move, trash }: PagesKept): LibraryKept => ({
    moveTip: tipOf(move, moveWords, "moveSome", "wrapped", (id) => Boolean(access.busy(fromOf(id)))),
    trashTip: tipOf(trash, trashWords, "trashSome", "widest"),
    trashOffered: !chosen.length || !chosen.every((page) => trash.get(page.id) === "teamspace"),
  });
  return {
    ...kept(usePagesKept(read(lockedAlone), guest)),
    ask: async (lockedNow) => kept(await readPagesKept(access, read(lockedNow), guest)),
  };
}
