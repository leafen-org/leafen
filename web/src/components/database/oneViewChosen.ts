import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";
import { WINDOW_OVER } from "./rowsOrCells";
import { chosenRowsOf } from "./viewGroupLines";

type ViewChoice = {
  chosen: ReadonlySet<string>;
  letGo(): void;
  /** Its choice as last settled here, and the press it was made at. */
  settled: ReadonlySet<string>;
  at: number;
};

// The views shown, each with its choice, and those told to let it go, till they are drawn so.
const views = new Map<HTMLElement, ViewChoice>(), lettingGo = new Set<HTMLElement>();
// The presses and keys so far; the view that chose last, at which of them, and the one that had before that press.
let press = 0, last: HTMLElement | null = null, lastAt = 0, before: HTMLElement | null = null, listening = 0;
const pressed = () => { press += 1; };

const NONE: ReadonlySet<string> = new Set();
const beside = (view: HTMLElement) => [...views].filter(([other]) => other !== view && other.closest(WINDOW_OVER) === view.closest(WINDOW_OVER));

function sameRows(left: ReadonlySet<string>, right: ReadonlySet<string>) {
  const one = chosenRowsOf(left), two = chosenRowsOf(right);
  return one.size === two.size && [...one].every((row) => two.has(row));
}

/**
 * The views on a page choose rows one at a time: rows chosen in one, however
 * they come to be, let go of those chosen in every other beside it, a side
 * peek's and the page's behind it too. Each kept its own: with a row chosen
 * in two tables, "1개 선택됨" stood over both, and Delete took the row of
 * whichever heard the key first, not the one just chosen. The focus goes from
 * the others with their rows, so the keys are the rows' just chosen. Rows a
 * step of ⌘Z or ⌘D chooses in every view showing them stay chosen in the one
 * that had chosen last, or, that one not showing them, the first to.
 */
export function useOneViewChosen(root: RefObject<HTMLElement | null>, chosen: ReadonlySet<string>, letGo: () => void) {
  const choice = useRef<ViewChoice>({ chosen, letGo, settled: NONE, at: -1 }).current;
  choice.chosen = chosen;
  choice.letGo = letGo;
  useLayoutEffect(() => {
    const view = root.current, settled = choice.settled;
    choice.settled = chosen;
    if (!view) return;
    views.set(view, choice);
    // The same rows drawn again are no choice made.
    if (lettingGo.delete(view) || !chosen.size || chosen.size === settled.size && [...chosen].every((line) => settled.has(line))) return;
    choice.at = press;
    if (lastAt !== press) before = last;
    const others = beside(view), active = document.activeElement;
    for (const [other, theirs] of others) {
      if (!theirs.chosen.size || lettingGo.has(other)) continue;
      // Chosen by the same step: there already, or as the views settle now.
      const settling = theirs.settled !== theirs.chosen;
      const together = (settling || theirs.at === press) && sameRows(chosen, theirs.chosen);
      const theirsStays = together && before !== view && (before === other || !settling);
      lettingGo.add(theirsStays ? view : other);
      (theirsStays ? choice : theirs).letGo();
      if (theirsStays) return;
    }
    last = view;
    lastAt = press;
    // The keys are these rows': a card, a box or a button of another view's lets the focus Shift and a press left on it go.
    if (active instanceof HTMLElement && !active.isContentEditable && !active.matches("textarea, select, input:not([type=checkbox])")
      && others.some(([other]) => other.contains(active))) active.blur();
  }, [choice, chosen, root]);
  useLayoutEffect(() => () => {
    for (const [view, theirs] of views) if (theirs === choice) { views.delete(view); lettingGo.delete(view); }
  }, [choice]);
  useEffect(() => {
    if (!listening++) for (const kind of ["pointerdown", "keydown"]) window.addEventListener(kind, pressed, true);
    return () => {
      if (--listening) return;
      for (const kind of ["pointerdown", "keydown"]) window.removeEventListener(kind, pressed, true);
      last = before = null;
    };
  }, []);
}

/** Whether a view beside this one has rows chosen, for which it doesn't take back those it set aside. */
export function chosenBeside(view: HTMLElement | null) {
  return view !== null && beside(view).some(([, theirs]) => theirs.chosen.size > 0);
}
