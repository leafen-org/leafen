import type { Dispatch, SetStateAction } from "react";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { unlockedInThisTab } from "./pageUnlockSession";

/**
 * Locking a database page for everyone ("⋯ › 페이지 잠금") or unlocking it
 * ("모든 사용자에 대해 잠금 해제" under its bar's "잠금") shows at the press,
 * as a page's lock does (the page list takes it at once, usePageMenuActions.ts):
 * its "잠금" comes or goes, and its title, properties and body stop or start
 * taking edits, in the press's own frame. Waiting for the server, the chip
 * went 290 to 363 ms after the press on a NAS-class server at CPU ×2
 * (2026-12-09). The server is told after, by the presses in the order made
 * (rowValuesKept.ts sendRowLock), each kept on the device until it has it;
 * one it refuses puts back the lock
 * shown before the press, the caller saying so (a press answers on the next
 * frame, the server is reconciled last). Of presses made on one page before
 * the server answered, the last one decides what shows, and a read of the
 * page meanwhile shows it as pressed (withRowLockPressed) — read before the
 * server had it, it would draw the lock back a moment — and so does the read
 * once the server has it (`readAgain`). Locking leaves this tab's own unlock
 * of the page standing, as the server keeps everyone's own unlocks
 * (pageUnlockSession.ts); unlocking ends what the page showed of it. Every
 * place that locks a database page for everyone goes through here: its page
 * opened whole (StandaloneRowPage.tsx), peeked from a view
 * (databaseRowPageService.ts) and a template's (DatabaseTemplateEditor.tsx).
 */

/** A database page's lock as it shows: for everyone, by whom, and undone for the person. */
export type RowPageLock = Pick<DatabaseRowPageSnapshot["row"], "locked" | "lockedBy" | "unlockedForMe">;

type LockedRow = { id: string } & RowPageLock;

// Each page's last press, numbered across pages so a number is never reused.
const pressed = new Map<string, { lock: RowPageLock; press: number }>();
let presses = 0;

/** The snapshot showing `lock`; the same snapshot when it already does. */
export function withRowPageLock<S extends { row: LockedRow }>(snapshot: S, lock: RowPageLock): S {
  const { row } = snapshot;
  if (row.locked === lock.locked && row.lockedBy === lock.lockedBy && row.unlockedForMe === lock.unlockedForMe) return snapshot;
  return { ...snapshot, row: { ...row, ...lock } };
}

/** A read of the page, shown with the lock last pressed on it while the server is still to have it. */
export function withRowLockPressed<S extends { row: LockedRow }>(snapshot: S): S {
  const press = pressed.get(snapshot.row.id);
  return press ? withRowPageLock(snapshot, press.lock) : snapshot;
}

/**
 * Locks the page `row` shows for everyone, by `by`, or unlocks it, shown
 * first (`show`); true once the server has it, or the device keeps it for
 * the server (`write`), the page read again (`readAgain`, which may fail)
 * when no later press came.
 */
export async function rowLockShownFirst(row: LockedRow, locked: boolean, by: string,
  change: { show(lock: RowPageLock): void; write(): Promise<unknown>; readAgain?(): Promise<unknown> }) {
  const press = ++presses;
  const before: RowPageLock = { locked: row.locked, lockedBy: row.lockedBy, unlockedForMe: row.unlockedForMe };
  // Already so, it stays as it shows; locked, it names who locked it, as the server does.
  const lock: RowPageLock = row.locked === locked ? before
    : { locked, lockedBy: locked ? by : "", unlockedForMe: locked && unlockedInThisTab(row.id) };
  pressed.set(row.id, { lock, press });
  const last = () => pressed.get(row.id)?.press === press;
  change.show(lock);
  try {
    await change.write();
    if (last()) await change.readAgain?.().catch(() => undefined);
    return true;
  } catch (error) {
    if (last()) {
      pressed.delete(row.id);
      change.show(before);
    }
    throw error;
  } finally {
    if (last()) pressed.delete(row.id);
  }
}

/** The same for a database page drawn from its snapshot held as a component's state (`shown`, as drawn at the press). */
export function rowLockShownFirstIn(setSnapshot: Dispatch<SetStateAction<DatabaseRowPageSnapshot | null>>, shown: DatabaseRowPageSnapshot,
  locked: boolean, by: string, write: () => Promise<unknown>, readAgain?: () => Promise<unknown>) {
  const rowId = shown.row.id;
  return rowLockShownFirst(shown.row, locked, by, {
    show: (lock) => setSnapshot((current) => (current?.row.id === rowId ? withRowPageLock(current, lock) : current)), write, readAgain,
  });
}
