import type { ContentGraph } from "@/contentGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/**
 * The page/principal histories open now, by scope
 * (`workspace/page/principal`): what reaches one from outside its editor —
 * a server-owned command, its drop, join or blocks, whether it ends one —
 * goes through the history its editor holds here (nativeEditorUndoOwner).
 */
export type CommandHanded = "done" | "undone";

export type NativeEditorHistoryScope = {
  /** `shown`: its step shows what it does as it is taken, and lands at once (recordShownNativeEditorCommand). */
  command(key: string, step: (forward: boolean) => Promise<boolean>, handed?: CommandHanded, shown?: boolean): boolean;
  /** Takes a command's step out of it, both ways; `taken`: what it did was taken back by a notice's button, as ⌘Z of it: the latest step, ⌘⇧Z does it again. */
  drop(key: string, taken?: boolean): void;
  latest(key: string): boolean;
  join(step: (forward: boolean) => Promise<boolean>): boolean;
  /** Takes back the action `step` was joined to, refused while it is still the latest, as if never made. */
  refuse(step: (forward: boolean) => Promise<boolean>): boolean;
  adopt(key: string, ids: readonly string[]): boolean;
  /** Blocks a server-owned half brings and takes away itself, kept out of the step the page takes them in by. */
  keepOut(ids: readonly string[]): void;
  /** Ends the history: nothing done before can be taken back or done again. */
  forget(): void;
  /** The line its latest step made is a page's first, made by a press: no step while nothing is written on it (unwrittenFirstLine.ts). */
  firstLine(blockId: string): void;
  /** Whether a command is a step the history can take back still: in it, and not undone. */
  holds(key: string): boolean;
  /** Takes the history's latest step back, as ⌘Z on its page does. */
  back(): void;
  /** Whether it has a step to take back, or, `forward`, one to do again. */
  undoable(forward?: boolean): boolean;
  /** When the step ⌘Z would take back was done, or, `forward`, the one ⌘⇧Z would do again was taken back; undefined for none. */
  lastAt(forward?: boolean): number | undefined;
  /** A step outside the page's graph and text that the next action made within `within` ms, and that `takes`, takes with it, as one ⌘Z. */
  joinNext(step: (forward: boolean) => void, within: number, takes?: (graph: ContentGraph) => boolean): void;
  /** Once the ⌘Z and ⌘⇧Z pressed so far have begun: at once, or as the last of those waiting their turn goes. */
  begun(): Promise<void>;
  /** The history's latest step, which a change coming later may join (follow); null with none. */
  latestStep(): unknown;
  /** A change that comes later to a step: one ⌘Z with it while it is the latest, else a step of its own; null when it was undone. */
  follow(step: unknown, change: () => void): unknown;
  /** The page as its editor has it now, read anew or not; a reader's has none. */
  adapter?(): NativeEditorGraphAdapter;
};

/** The history a page's editor keeps for its reader, by workspace, page and person. */
export function nativeEditorScopeKey(page: { workspaceId: string; pageId: string; session?: { user: { id: string } } | null }) {
  return `${page.workspaceId}/${page.pageId}/${page.session?.user.id ?? ""}`;
}

const scopes = new Map<string, NativeEditorHistoryScope>();

export function holdNativeEditorScope(scope: string, history: NativeEditorHistoryScope) {
  scopes.set(scope, history);
}

export function letGoOfNativeEditorScope(scope: string, history: NativeEditorHistoryScope) {
  if (scopes.get(scope) === history) scopes.delete(scope);
}

export function nativeEditorScope(scope: string) {
  return scopes.get(scope);
}

/** Whether the history of a page/principal has a step to take back, or, `forward`, one to do again. */
export function nativeEditorScopeUndoable(scope: string, forward = false) {
  return scopes.get(scope)?.undoable(forward) ?? false;
}

/**
 * Whose ⌘Z, or, `forward`, ⌘⇧Z it is with several pages open at once — a
 * page and the side peek over it — and the focus in no text: that of the page
 * whose step is the latest, wherever was pressed since, as one history over
 * all of them would have it. By their editors' pages; null where none of them
 * has a step.
 */
export function pageUndoingNext(pageIds: readonly string[], forward: boolean): string | null {
  let next: string | null = null, latest = Number.NEGATIVE_INFINITY;
  for (const [scope, history] of scopes) {
    const pageId = scope.split("/")[1], at = pageIds.includes(pageId) ? history.lastAt(forward) : undefined;
    if (at !== undefined && at > latest) [next, latest] = [pageId, at];
  }
  return next;
}

/**
 * Once the ⌘Z and ⌘⇧Z pressed so far in the history of a page/principal have
 * begun — at once, or, pressed while a step before them was on its way to
 * the server, as their turn comes (nativeEditorUndoOwner) — for what reads the
 * page as a step left it.
 */
export function nativeEditorStepsBegun(scope: string) {
  return scopes.get(scope)?.begun() ?? Promise.resolve();
}

// The commands that went in a history, the latest of them (a history keeps 200).
const recorded = new Set<string>();

// A server-owned command a history waits for, taken in place of a step of its own (catchNativeEditorCommand).
const catching = new Map<string, { named(key: string): boolean; take(step: (forward: boolean) => Promise<boolean>): void }>();

/**
 * The next server-owned command of a history that `named` names, within
 * `within` ms, goes to `take` and makes no step of its own: it is a half
 * of a step made at the press that set it off (joinComingNativeEditorCommand).
 */
export function catchNativeEditorCommand(scope: string, named: (key: string) => boolean,
  take: (step: (forward: boolean) => Promise<boolean>) => void, within: number) {
  const catcher = { named, take };
  catching.set(scope, catcher);
  window.setTimeout(() => { if (catching.get(scope) === catcher) catching.delete(scope); }, within);
}

/** A server-owned command goes in the history of a page/principal, if one is open. */
export function recordInNativeEditorScope(scope: string, key: string, step: (forward: boolean) => Promise<boolean>, handed?: CommandHanded, shown?: boolean) {
  const catcher = catching.get(scope);
  if (catcher && !handed && catcher.named(key) && scopes.has(scope)) {
    catching.delete(scope);
    catcher.take(step);
    return true;
  }
  if (!scopes.get(scope)?.command(key, step, handed, shown)) return false;
  recorded.add(key);
  if (recorded.size > 400) recorded.delete(recorded.keys().next().value!);
  return true;
}

/**
 * The "실행 취소" of the notice that said a command: ⌘Z of the history that
 * holds it: it takes back the
 * history's latest step — the command, or a step made after it (a checkbox
 * ticked two seconds after the date came back alone, the date staying) — and
 * ⌘⇧Z does it again at once, ⌘Z after that taking it back again. Once the
 * history holds the command no more there is no step (the notice of dates
 * moved with a date, pressed after the row's window the date was set in has
 * closed, or once a row's window has opened over the page it was set on,
 * takes nothing back; pressed in the window still open it takes back the
 * date and the dates moved with it): it has ended (forget), gone with its page, or taken the
 * step back itself. A command no history took — a page without one — is the
 * notice's `own` to take back.
 */
export function stepBackNativeEditorCommand(key: string, own: () => void) {
  if (!recorded.has(key)) return own();
  for (const history of scopes.values()) if (history.holds(key)) return history.back();
}

/** A command leaves whichever open history holds it, both ways (NativeEditorHistoryScope drop). */
export function dropNativeEditorCommandWherever(key: string) {
  for (const history of scopes.values()) history.drop(key);
}

/** Whether an open history holds a command still as a step it can take back. */
export function nativeEditorCommandHeld(key: string) {
  return [...scopes.values()].some((history) => history.holds(key));
}

/**
 * A row opened in a peek over the page ends every history behind it: once a
 * side or center peek of a row has opened, ⌘Z there or on the page after it
 * closed takes back nothing done before — a cell, the page's text, a new row
 * — nor what was done in it; what is done after it closed is taken back as
 * before. The row's own page keeps
 * its history (`keep`).
 */
export function forgetNativeEditorHistories(keep: (scope: string) => boolean) {
  for (const [scope, history] of [...scopes]) if (!keep(scope)) history.forget();
}
