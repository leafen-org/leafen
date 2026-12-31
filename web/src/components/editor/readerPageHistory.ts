import { holdNativeEditorScope, letGoOfNativeEditorScope, nativeEditorScope, type NativeEditorHistoryScope } from "./nativeEditorUndoScopes";

type Step = (forward: boolean) => Promise<boolean>;
type Command = { key: string; step: Step; shown: boolean; at?: number };

// A history keeps this many steps, as a page's editor does.
const MOST_STEPS = 200;

/**
 * The history of a page someone reads: its text and blocks are not theirs to
 * change, so its editor keeps no history, but what they may change on it — a
 * row of its database shared to them to edit, sent to the trash, brought
 * back or written in — goes in this one as the server-owned step it is
 * (recordInNativeEditorScope), and ⌘Z and ⌘⇧Z on the page, or its menu's
 * "실행 취소", take it back and do it again. The server decides each as it
 * did the change, so it takes back only what they may change. One shown as
 * it is taken lands at once and goes back where it was if the server refuses
 * it; any other lands once the server has it.
 */
function createReaderPageHistory(): NativeEditorHistoryScope & { step(forward: boolean): boolean } {
  let undo: Command[] = [], redo: Command[] = [];
  let pending: Promise<void> | null = null;
  const queued: boolean[] = [];
  const push = (into: Command[], command: Command) => {
    command.at = performance.now();
    into.push(command);
    if (into.length > MOST_STEPS) into.shift();
  };
  function step(forward: boolean): boolean {
    if (pending) {
      queued.push(forward);
      return true;
    }
    const source = forward ? redo : undo, into = forward ? undo : redo;
    const command = source.at(-1);
    if (!command) return false;
    const settle = (saved: boolean) => {
      if (command.shown && !saved && into.at(-1) === command) { into.pop(); source.push(command); }
      if (!command.shown && saved && source.at(-1) === command) { source.pop(); push(into, command); }
    };
    if (command.shown) { source.pop(); push(into, command); }
    pending = command.step(forward).catch(() => false).then((saved) => {
      settle(saved);
      pending = null;
      if (!saved) queued.length = 0;
      const next = queued.shift();
      if (next !== undefined) step(next);
    });
    return true;
  }
  return {
    step,
    command(key, commandStep, handed, shown) {
      if ([...undo, ...redo].some((command) => command.key === key)) return true;
      const command = { key, step: commandStep, shown: Boolean(shown) };
      if (handed === "undone") push(redo, command);
      else { push(undo, command); if (!handed) redo = []; }
      return true;
    },
    drop(key) {
      undo = undo.filter((command) => command.key !== key);
      redo = redo.filter((command) => command.key !== key);
    },
    latest: (key) => !redo.length && undo.at(-1)?.key === key,
    holds: (key) => undo.some((command) => command.key === key),
    back() { step(false); },
    undoable: () => undo.length > 0,
    lastAt: (forward) => (forward ? redo : undo).at(-1)?.at,
    forget() { undo = []; redo = []; queued.length = 0; },
    begun: () => pending ?? Promise.resolve(),
    latestStep: () => undo.at(-1) ?? null,
    // Nothing of the page's own is changed here for a step to join or take with it.
    join: () => false,
    refuse: () => false,
    adopt: () => false,
    keepOut: () => {},
    firstLine: () => {},
    joinNext: () => {},
    follow: () => null,
  };
}

const readers = new Map<string, ReturnType<typeof createReaderPageHistory>>();

/**
 * Keeps the history of a page someone reads, by its editor's scope
 * (nativeEditorScopeKey), while its editor stands; what it gives lets it go,
 * the page's own history, where it had one before a lock held it, taking
 * its steps again.
 */
export function holdReaderPageHistory(scope: string) {
  const history = createReaderPageHistory(), before = nativeEditorScope(scope);
  readers.set(scope, history);
  holdNativeEditorScope(scope, history);
  return () => {
    letGoOfNativeEditorScope(scope, history);
    if (before && !nativeEditorScope(scope)) holdNativeEditorScope(scope, before);
    if (readers.get(scope) === history) readers.delete(scope);
  };
}

/** ⌘Z (or ⌘⇧Z) on a page someone reads: whether its history took a step. */
export function stepReaderPageHistory(scope: string, forward: boolean) {
  const history = readers.get(scope);
  return Boolean(history && nativeEditorScope(scope) === history && history.step(forward));
}

/** When what ⌘Z (or ⌘⇧Z) takes next on a page someone reads was done, as Date.now() tells it; none when there is none. */
export function readerPageHistoryLastAt(scope: string, forward: boolean) {
  const at = readers.get(scope)?.lastAt(forward);
  return at === undefined ? undefined : performance.timeOrigin + at;
}

/** Whether the history of a page someone reads holds a step to take back. */
export function readerPageHistoryUndoable(scope: string) {
  return readers.get(scope)?.undoable() ?? false;
}

const pressedToRead = new WeakSet<Event>();

/** Keeps a ⌘Z pressed on words someone only reads from the browser's own undo, which takes back another field's; it stays their page's to take. */
export function keepReadersUndoPress(event: KeyboardEvent) {
  event.preventDefault();
  pressedToRead.add(event);
}

/** Whether a ⌘Z is one so kept, for the page read. */
export const readersUndoPress = (event: KeyboardEvent) => pressedToRead.has(event);
