import { newId } from "@/lib/ids";
import { isTextField } from "@/lib/menuKeyboard";

/** How long after a value was saved its next save still joins the same ⌘Z step. */
export const TYPED_VALUE_MS = 2000;

/** A value as a row holds it — a table's cell, a row page's property — or none. */
export type HeldValue = { type?: string; value?: unknown; spans?: unknown } | undefined;

// A value holds nothing: none, or a cleared, empty or unchecked one.
function emptyValue(value: HeldValue) {
  const held = value?.value;
  return held === undefined || held === null || held === "" || held === false || (Array.isArray(held) && held.length === 0);
}

// A value as words, its objects' keys in one order: read back, a value's
// objects may list them in another (a row page's read sorts them, so a file
// linked read back was no longer "the same" and its ⌘Z was refused).
function canonical(value: unknown) {
  return JSON.stringify(value ?? null, (_key, held: unknown) => held && typeof held === "object" && !Array.isArray(held)
    ? Object.fromEntries(Object.keys(held).sort().map((key) => [key, (held as Record<string, unknown>)[key]])) : held);
}

/** Two values are the same: type, value and marks. */
export const sameValue = (left: HeldValue, right: HeldValue) => (
  left?.type === right?.type && canonical(left?.value) === canonical(right?.value) && canonical(left?.spans) === canonical(right?.spans)
);

/** Two values hold the same, an empty one as any other empty one. */
export const sameCell = (left: HeldValue, right: HeldValue) => (emptyValue(left) && emptyValue(right)) || sameValue(left, right);

/**
 * A value ⌘Z or ⌘⇧Z writes back, said to be one its row held (`restored`):
 * several people or pages held from before their column was limited to one
 * come back whole, where any other write of them is kept to the limit
 * (database_relation_limit.go), and pages a task waits on or holds up move no
 * dates as they come back: those the step moved come back with it
 * (database_dependency_link_shift.go). Said on the write alone, never on what is
 * shown (valuesAsShown): copied from there, it would pass the limit elsewhere.
 */
export const givenBack = <V extends { type: string; value?: unknown }>(value: V): V => (
  Array.isArray(value.value) && value.value.length > (value.type === "relation" ? 0 : 1) && (value.type === "person" || value.type === "relation")
    ? { ...value, restored: true } : value
);

/** Values written as a screen shows them, none said to be given back (givenBack). */
export function valuesAsShown<V extends { restored?: boolean } | undefined>(values: Record<string, V>): Record<string, V> {
  if (!Object.values(values).some((value) => value?.restored)) return values;
  return Object.fromEntries(Object.entries(values).map(([id, value]) => {
    if (!value?.restored) return [id, value];
    const shown = { ...value };
    delete shown.restored;
    return [id, shown];
  }));
}

// Each field typed in is one run of typing until it lets go of the focus —
// Enter, Escape, Tab or a press elsewhere ending it, its last save made by
// then — so a value typed again right after, the same cell's too, is a step
// of its own (a table's text cell: "1" and Enter, ↑, "2" and Enter within
// two seconds, then ⌘Z gives "…1" and a second ⌘Z the value before). One
// run of typing joins whatever it saves.
let typingRuns = 0, typingHeard = false;
function editableField(target: EventTarget | null) {
  return target instanceof HTMLElement && (target.isContentEditable || target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement);
}

/** Which run of typing a save is made in (a field's focus held), to join only saves of the same. */
export function typingRun() {
  if (!typingHeard && typeof document !== "undefined") {
    typingHeard = true;
    // Saves its leaving makes, as it blurs or as its own focusout is heard, come first: the run ends after them. A field
    // moved in the page with its row, by the first digit typed in it (a sort, a filter: useHeldCellEditor), has the focus
    // again by then and is typed in on: "27.5" sorted down a digit at a time goes back whole at one ⌘Z.
    document.addEventListener("focusout", (event) => {
      // So does a chosen cell, which takes an input method's letters itself (chosenCellComposition.ts), its own field going on with them.
      const { target } = event, cell = target instanceof HTMLElement && target.dataset.cellTyping !== undefined;
      if (cell || editableField(target)) queueMicrotask(() => {
        if (cell ? !target.contains(document.activeElement) : document.activeElement !== target) typingRuns += 1;
      });
    });
  }
  return typingRuns;
}

/** Whether a field is being typed in, whose saves in a row are one step. */
export const typingNow = () => typeof document !== "undefined" && isTextField(document.activeElement);

/**
 * Saves of values as steps of a page's ⌘Z, wherever a row's values are
 * saved — its table's cells, its peek, its page opened away from its
 * database alike: each save is a step as it shows, so a ⌘Z right after it takes it
 * back (2026-11-09: one recorded with the server's answer was not there
 * yet). A value saved again as it is typed in joins its step, so a typed
 * value goes back at once, while that step is still the
 * history's last, the save before came within TYPED_VALUE_MS and both
 * were typed in one run (typingRun), the value as that save left it: over
 * one saved elsewhere since, it is a step of its own, which takes back what
 * was typed here alone. What a save gives back takes its
 * step out again — or, typed, its part of it — for a save the server
 * refused. The history keeps `changes` as they are when the step is taken.
 * Values saved with dates are one step with them (`withDates`,
 * useDatabaseDateCommandHistory recordWithDates). A change that is one on
 * its own, a link drawn on a timeline, joins no other's step (`apart`).
 */
export function valueStepRecorder<Change extends { before: HeldValue; after: HeldValue }>(history: {
  /** The value a change saves, which a change of one value types on. */
  cell(change: Change): string;
  record(key: string, changes: readonly Change[], withDates: boolean): void;
  isLatest(key: string): boolean;
  drop(key: string): void;
}) {
  let typed: { key: string; cell: string; at: number; run: number; changes: Change[] } | null = null;
  return (changes: readonly Change[], withDates = false, apart = false) => {
    const cell = changes.length === 1 && !apart ? history.cell(changes[0]) : "", run = typingRun();
    const last = typed;
    if (cell && last?.cell === cell && last.run === run && Date.now() - last.at < TYPED_VALUE_MS
      && sameCell(changes[0].before, last.changes[0].after) && history.isLatest(last.key)) {
      const before = last.changes[0].after;
      last.changes[0] = { ...last.changes[0], after: changes[0].after };
      last.at = Date.now();
      return () => { if (last.changes[0].after === changes[0].after) last.changes[0] = { ...last.changes[0], after: before }; };
    }
    const step = { key: `values/${newId()}`, cell, at: Date.now(), run, changes: [...changes] };
    typed = step;
    history.record(step.key, step.changes, withDates);
    // Refused, the step leaves; of a change of many the server took in part, the values it didn't take do.
    return (refused?: (change: Change) => boolean) => {
      const kept = refused ? step.changes.filter((change) => !refused(change)) : [];
      if (kept.length) { step.changes.splice(0, step.changes.length, ...kept); return; }
      history.drop(step.key);
      if (typed === step) typed = null;
    };
  };
}
