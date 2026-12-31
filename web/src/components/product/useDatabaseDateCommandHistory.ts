import { useCallback, useRef } from "react";
import { dropNativeEditorCommand, nativeEditorCommandIsLatest, recordCommittedNativeEditorCommand, recordShownNativeEditorCommand } from "@/components/editor/nativeEditorUndoOwner";
import { landingNativeEditorCommand } from "@/components/editor/nativeEditorCommandSteps";
import { newId } from "@/lib/ids";
import type { GraphOperation } from "@/contentGraph";
import { peekPageOwningCommands } from "@/components/editor/editorScope";
import { authenticatedProductErrorMessage } from "@/lib/authenticatedProductErrors";
import type { DatesMoved } from "@/lib/datesShownAhead";
import type { ProductStatusSink } from "@/lib/productStatus";

/** How long after a move with dates the date command its dates' write brings may still join its step. */
const DATES_JOIN_MOVE_MS = 5_000;

type DateStep = (forward: boolean) => Promise<boolean>;
/**
 * Dates shown moved ahead of their save (recordDatesShown): the rows they
 * move, till each is answered, and what shows them back, the step they take once landed (`joined`:
 * read again after it), the key of the step they are (none once a move's
 * step took them in, `into` naming it), and what lands the date commands the save's answers
 * name (`commands`, one for each request it went as), or lets it go.
 */
type DatesAhead = { rows: Set<string>; show: DatesMoved["show"]; step: DateStep; joined: DateStep; key: string | null; into?: string;
  commands: DateStep[]; land(): void; fail(): void };

/**
 * A step of dates set, alone or with the values written with them (`step`:
 * cells pasted, filled or cleared over a date's column, a paste's new rows):
 * all of it shows at the key, the dates too, the server's command for them
 * following it. Shown once that command was back and the page read again, a
 * paste stood as pasted for a second after its ⌘Z on a slow network, a
 * second ⌘Z pressed meanwhile took back what was done before the paste, and
 * with the server out of reach nothing came back. The dates' command goes
 * first: behind a paste's rows going to the trash it came last by seconds.
 */
const shownWithDates = (dates: DatesAhead, reread: () => Promise<boolean>, step?: DateStep): DateStep => async (forward) => {
  dates.show(forward);
  const moved = dates.step(forward), done = await Promise.all([step?.(forward) ?? true, moved]);
  // For the dates the server moved with them; without the server, what shows stands.
  void reread().catch(() => false);
  return done.every(Boolean);
};

/**
 * Date commands and a table's changes of values use the same page/principal
 * history as native text and blocks. A date's is read again after each step,
 * for the dates the server moved with it; values are shown as they are saved.
 * A change made in a peek over the page, a row's values or properties, goes
 * in the peek's page history, where ⌘Z there takes it back; but the peeked
 * row's own going to the trash (`going`), which closes the peek, in the
 * history of the page it leaves.
 */
export function useDatabaseDateCommandHistory(input: {
  workspaceId?: string;
  pageId: string | null;
  principalId: string;
  sessionIdentity: string;
  restore(pageId: string, mutationId: string, forward: boolean): Promise<boolean>;
  reread(): Promise<boolean>;
  onStatus: ProductStatusSink;
}) {
  const latest = useRef(input);
  latest.current = input;
  // The history each command went in, by its key.
  const scopes = useRef(new Map<string, string>());
  const recordCommand = useCallback((key: string, step: (forward: boolean) => Promise<boolean>, reread: boolean, shown = false, going?: readonly string[]) => {
    const captured = input;
    if (!captured.workspaceId || !captured.pageId) return false;
    const scope = `${captured.workspaceId}/${captured.pageId}/${captured.principalId}`;
    const current = () => latest.current.workspaceId === captured.workspaceId && latest.current.pageId === captured.pageId
      && latest.current.principalId === captured.principalId && latest.current.sessionIdentity === captured.sessionIdentity;
    if (!current()) return false;
    const stepped = async (forward: boolean) => {
      if (!current()) return false;
      try {
        if (!await step(forward) || !current()) return false;
        return reread ? await latest.current.reread() && current() : true;
      } catch (error) {
        if (current()) latest.current.onStatus(authenticatedProductErrorMessage(error, "contentGraphUpdate"), "error");
        return false;
      }
    };
    const peek = peekPageOwningCommands();
    const peekScope = peek && peek !== captured.pageId && !going?.includes(peek) ? `${captured.workspaceId}/${peek}/${captured.principalId}` : null;
    for (const into of peekScope ? [peekScope, scope] : [scope]) {
      if ((shown ? recordShownNativeEditorCommand : recordCommittedNativeEditorCommand)(into, key, stepped)) {
        // Only a recent command is asked about; a history keeps 200.
        scopes.current.set(key, into);
        if (scopes.current.size > 200) scopes.current.delete(scopes.current.keys().next().value!);
        return true;
      }
    }
    return false;
  }, [input.workspaceId, input.pageId, input.principalId, input.sessionIdentity]);
  const recordDateCommand = useCallback((key: string, step: (forward: boolean) => Promise<boolean>) => recordCommand(key, step, true), [recordCommand]);
  const recordValueCommand = useCallback((key: string, step: (forward: boolean) => Promise<boolean>) => recordCommand(key, step, false), [recordCommand]);
  // A table's values taken back or written again show as the step is taken: it lands at once (recordShownNativeEditorCommand).
  const recordShownValueCommand = useCallback((key: string, step: (forward: boolean) => Promise<boolean>, going?: readonly string[]) => recordCommand(key, step, false, true, going), [recordCommand]);
  // Whether the page's history ends with a step, nothing done or undone since.
  const isLatestCommand = useCallback((key: string) => {
    const current = latest.current;
    return !!current.workspaceId && !!current.pageId
      && nativeEditorCommandIsLatest(scopes.current.get(key) ?? `${current.workspaceId}/${current.pageId}/${current.principalId}`, key);
  }, []);
  // A row's move whose dates another write moved at once (a timeline's bar
  // carried along the days and up or down) is one step with the date command
  // that write brings, still the history's latest when it comes, the group and the dates back together.
  // So are the values a save writes with dates (cells pasted, filled or cleared over a date's column): its dates
  // shown a moment before are the step's own, and none are waited for (`coming`).
  const joining = useRef<{ key: string; until: number; dates: DateStep[] } | null>(null);
  // Dates shown moved and not yet answered, oldest first (recordDatesShown).
  const ahead = useRef<DatesAhead[]>([]);
  const rereadLatest = useCallback(() => latest.current.reread(), []);
  const restoring = (authorityPageId: string, mutationId: string) => (forward: boolean) => latest.current.restore(authorityPageId, mutationId, forward);
  const recordWithDates = useCallback((key: string, step: (forward: boolean) => Promise<boolean>, coming = true) => {
    const join = { key, until: Date.now() + DATES_JOIN_MOVE_MS, dates: [] as DateStep[] };
    // Its dates shown moved a moment before, still the history's latest step, are this step's own.
    const shown = ahead.current.at(-1);
    if (shown?.key && isLatestCommand(shown.key)) {
      const dates = scopes.current.get(shown.key);
      if (dates) dropNativeEditorCommand(dates, shown.key);
      shown.key = null;
      shown.into = key;
      if (!coming) return recordCommand(key, shownWithDates(shown, rereadLatest, step), false, true);
      join.dates.push(shown.joined);
    } else if (coming) joining.current = join;
    else return recordCommand(key, step, false, true);
    return recordCommand(key, async (forward) => {
      if (!forward) for (const dates of [...join.dates].reverse()) if (!await dates(false)) return false;
      if (!await step(forward)) return false;
      if (forward) for (const dates of join.dates) if (!await dates(true)) return false;
      return true;
    }, false);
  }, [isLatestCommand, recordCommand]);
  /**
   * Dates of rows shown moved before their save is answered — a bar moved
   * or stretched, a card carried to another day, a date cell set — are a
   * step of the page's ⌘Z from the moment they show: a ⌘Z pressed before the
   * answer shows them back and takes back the date command it names once it
   * is there, the dates the server moved with them too (a ⌘Z pressed right after a bar's move
   * took back nothing while the save was on its way, and only a second press
   * took it back). The step joins a move's carried along the days with it,
   * as the date command did (recordWithDates). What it gives is called
   * once the save is answered or refused: a date command not landed by then
   * — none came, or it was refused — takes the step out again.
   */
  const recordDatesShown = useCallback(({ rowIds, show }: DatesMoved) => {
    if (!rowIds.length) return undefined;
    const landing = landingNativeEditorCommand(() => Promise.resolve(true));
    let landed = false;
    const entry: DatesAhead = { rows: new Set(rowIds), show, step: landing.step, key: null, commands: [], land: () => undefined, fail: () => undefined,
      joined: async (forward) => await landing.step(forward) && (!landed || await rereadLatest()) };
    const join = joining.current;
    if (join && Date.now() <= join.until && isLatestCommand(join.key)) {
      joining.current = null;
      join.dates.push(entry.joined);
    } else {
      entry.key = `dates-shown/${newId()}`;
      if (!recordCommand(entry.key, shownWithDates(entry, rereadLatest), false, true)) return undefined;
    }
    entry.land = () => {
      landed = true;
      landing.land(async (forward) => {
        for (const command of forward ? entry.commands : [...entry.commands].reverse()) if (!await command(forward)) return false;
        return true;
      });
    };
    entry.fail = () => {
      landing.fail();
      const scope = entry.key && scopes.current.get(entry.key);
      if (scope) dropNativeEditorCommand(scope, entry.key!);
    };
    ahead.current.push(entry);
    return () => {
      const index = ahead.current.indexOf(entry);
      if (index < 0) return;
      ahead.current.splice(index, 1);
      if (entry.commands.length) entry.land();
      else entry.fail();
    };
  }, [isLatestCommand, recordCommand]);
  // A save's date command lands the dates shown moved ahead of it whose rows
  // it writes, the oldest first, and answers the key of the step it is; else
  // it is a step of its own, or joins a move's. A save sent as several
  // requests brings one for each, all of them that step: the first alone
  // landed it, and a paste's ⌘Z took back only what its last request wrote.
  // A link drawn on a timeline is its later task's. `landing`, a write that may move dates, kept on this device before
  // the server tells whether it does, lands the step it shows and is none otherwise.
  const onDateCommand = useCallback((authorityPageId: string, mutationId: string, operations: readonly GraphOperation[] = [], landing = false) => {
    const rowIds = operations.flatMap((operation) => operation.kind === "upsertRow" ? [operation.row.id]
      : operation.kind === "upsertDependencyEdge" ? [operation.dependencyEdge.successorRowId] : []);
    const shown = ahead.current.find((entry) => rowIds.some((id) => entry.rows.has(id)));
    if (shown) {
      shown.commands.push(restoring(authorityPageId, mutationId));
      for (const id of rowIds) shown.rows.delete(id);
      if (!shown.rows.size) {
        ahead.current.splice(ahead.current.indexOf(shown), 1);
        shown.land();
      }
      return shown.key ?? shown.into;
    }
    if (landing) return undefined;
    const restore = restoring(authorityPageId, mutationId);
    const join = joining.current;
    joining.current = null;
    if (join && Date.now() <= join.until && isLatestCommand(join.key)) {
      join.dates.push(async (forward) => await restore(forward) && latest.current.reread());
      return;
    }
    recordDateCommand(`${authorityPageId}/${mutationId}`, restore);
    return undefined;
  }, [isLatestCommand, recordDateCommand]);
  // A step recorded as its edit showed leaves the history when the save is refused, or a notice's button took back what it did (`taken`).
  const dropCommand = useCallback((key: string, taken?: boolean) => {
    const scope = scopes.current.get(key);
    if (scope) dropNativeEditorCommand(scope, key, taken);
  }, []);
  return { onDateCommand, recordDateCommand, recordDatesShown, recordValueCommand, recordShownValueCommand, recordWithDates, isLatestCommand, dropCommand };
}
