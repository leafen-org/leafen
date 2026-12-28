/**
 * The rows a step of the page's ⌘Z leaves chosen in the views that show
 * them, so the person sees what the step touched: ⌘Z chooses the
 * rows the step had chosen before it — rows moved, back in their places; a
 * copy's rows it was made from; rows brought back from the trash — wherever
 * the focus is and whatever was chosen since (a press on the page's empty
 * room having let them go); ⌘⇧Z gives back what the views had chosen when
 * that ⌘Z was pressed, letting go of the rest: a move or copy taken back and
 * done again leaves its rows chosen, as they were at the ⌘Z, but after a
 * press that let them go it leaves none, and after another row was ticked
 * that one.
 *
 * Each view choosing rows (useTableRowChoice, cardSelection) listens for
 * both: it adds what it has chosen to a read, and chooses the rows named
 * once it shows one of them.
 */

/** The rows to choose, each view choosing those it shows once it shows one; `only`: the others are let go. */
export const TABLE_ROWS_RESTORED_EVENT = "leafen:table-rows-restored";
export type StepRowsChosen = { rowIds?: readonly string[]; only?: boolean };

/** Asks the views what they have chosen, each adding its chosen lines to `chosen`. */
export const VIEW_CHOICE_READ_EVENT = "leafen:view-choice-read";
export type ViewChoiceRead = { chosen: string[] };

/**
 * Has the views choose `rowIds` (lines or rows) as they show them; `only`, letting go of what else they have chosen. Each
 * asking is a list of its own: copies pasted were named as made a moment before by the same list, taken for the one
 * already chosen, and offline the paste left none chosen.
 */
export function chooseStepRows(rowIds: readonly string[], only = false) {
  window.dispatchEvent(new CustomEvent<StepRowsChosen>(TABLE_ROWS_RESTORED_EVENT, { detail: { rowIds: [...rowIds], only } }));
}

/**
 * At a step that puts the caret back in the page's words — its text's or its
 * title's —: the views let go of the rows and cards chosen since, as a press
 * in the words does. Left chosen beside the caret, the next letter went into
 * the line while the bar over the table still said a row was chosen.
 */
export function letViewRowsGo() {
  if (viewRowsChosen().length) chooseStepRows([], true);
}

// What the views had chosen when a step was taken back, for the step done again.
const chosenAtUndo = new WeakMap<object, readonly string[]>();

function viewRowsChosen() {
  const read: ViewChoiceRead = { chosen: [] };
  window.dispatchEvent(new CustomEvent<ViewChoiceRead>(VIEW_CHOICE_READ_EVENT, { detail: read }));
  return [...new Set(read.chosen)];
}

/**
 * A step that changes rows' values, with what the views had chosen as it was made: ⌘Z chooses that again — the rows
 * the bar over a table gave the value to, though let go since; none for a value written with none chosen, so a row
 * ticked after it is let go — and ⌘⇧Z gives back what they had at the ⌘Z.
 */
export function steppingWithItsChoice(step: (forward: boolean) => Promise<boolean>) {
  const before = viewRowsChosen(), made = {};
  return (forward: boolean) => {
    if (forward) chooseAsAtUndo(made);
    else {
      keepChoiceForRedo(made);
      if (before.length) chooseStepRows(before, true); else letViewRowsGo();
    }
    return step(forward);
  };
}

/** At a step's ⌘Z: keeps what the views have chosen, which its ⌘⇧Z gives back. */
export function keepChoiceForRedo(step: object) {
  chosenAtUndo.set(step, viewRowsChosen());
}

/** At a step's ⌘⇧Z: gives back what the views had chosen at its ⌘Z; false when it was never taken back here. */
export function chooseAsAtUndo(step: object) {
  const kept = chosenAtUndo.get(step);
  if (!kept) return false;
  chooseStepRows(kept, true);
  return true;
}
