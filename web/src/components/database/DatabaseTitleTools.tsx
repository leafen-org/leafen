"use client";

import { createContext, useContext } from "react";
import { DotsHorizontal, Plus } from "@/icons/leafen";
import styles from "./databaseSheet";
import { useDatabaseOwnPage } from "./databaseFullPageLink";
import { useDatabaseLock } from "./databaseStructureLock";
import own from "./DatabaseTitleTools.module.css";

/**
 * Where a database with several tabs puts its title's "⋯": a slot its view
 * (DatabaseView) hands the title it shows over the tabs, filled by the tabs
 * (DatabaseViewTabs). None where its view gives none.
 */
export const DatabaseTitleToolsSlotContext = createContext<((slot: HTMLSpanElement | null) => void) | null>(null);

/** The title's place for its "⋯", right after its name. */
export function DatabaseTitleToolsSlot() {
  const setSlot = useContext(DatabaseTitleToolsSlotContext);
  return setSlot ? <span ref={setSlot} className={own.slot} data-title-tools-slot /> : null;
}

/**
 * Over a database's title, while the pointer is on it: "+" adds a view where
 * the one view's tools stand in the title row, and "⋯" ("컬렉션 작업") opens
 * the title's actions, a database of one tab or several alike (Notion's, seen
 * 2026-10-10 and 2026-12-02).
 */
export function DatabaseTitleTools({ addLabel, actionsLabel, addOpen, actionsOpen, onAdd, onActions }: {
  addLabel: string;
  actionsLabel: string;
  addOpen: boolean;
  actionsOpen: boolean;
  /** Absent with several tabs: their row has its own "+". */
  onAdd?(opener: HTMLElement): void;
  onActions(opener: HTMLElement): void;
}) {
  return (
    <div className={styles.viewTitleTools} data-view-title-tools>
      {onAdd ? (
        <button type="button" className={styles.viewTitleTool} aria-label={addLabel} aria-haspopup="dialog"
          aria-expanded={addOpen} data-add-view-opener data-press-keeps-focus onClick={(event) => onAdd(event.currentTarget)}>
          <Plus size="small" />
        </button>
      ) : null}
      <button type="button" className={styles.viewTitleTool} aria-label={actionsLabel} aria-haspopup="dialog"
        aria-expanded={actionsOpen} data-view-title-actions onClick={(event) => onActions(event.currentTarget)}>
        <DotsHorizontal size="small" />
      </button>
    </div>
  );
}

// An inline database whose views a lock alone holds — its own, its page's or
// both — for one who may edit it still shows "⋯" after its title while the
// pointer is on the title's row, with no "+": its view's link, a copy of its
// view (which opens the copy's settings, as an unlocked one's does) and the
// database opened alone, as Notion's (seen 2026-12-08 in Chrome, two tabs at
// two times: "보기 링크 복사", "보기 복제", a line, "데이터베이스 보기" for
// each of the three locks, "데이터베이스 보기" alone with several tabs as
// unlocked (DatabaseViewTabs titleActions); a copy made under either lock
// showed with its settings open). One who may only read it, its own page's
// lock and a view block's lock leave its title as before.
const LOCK_HELD_ACTIONS = new Set(["link", "duplicate", "database"]);

/** Whether a lock alone holds the inline database's views, for one who may edit it. */
export function useViewsHeldByLockAlone(viewsReadOnly: boolean) {
  const lock = useDatabaseLock();
  const ownPage = useDatabaseOwnPage();
  return viewsReadOnly && !ownPage && Boolean(lock && !lock.page && !lock.views && lock.unlockForEveryone);
}

/** The title's actions, those such a lock leaves where it holds. */
export function lockHeldTitleActions<T extends { id: string }>(actions: T[], held: boolean) {
  return held ? actions.filter(({ id }) => LOCK_HELD_ACTIONS.has(id)) : actions;
}
