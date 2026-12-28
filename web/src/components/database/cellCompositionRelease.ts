import { afterNextPaint } from "@/lib/afterPress";
import { imeComposing } from "@/lib/fieldKeyBoundary";

/**
 * The chosen cells taking an input method's text themselves
 * (chosenCellComposition.ts), each with what lets it go. A cell taking it
 * keeps the focus from its own fields — the focus put in one stays on the
 * cell — so whatever opens a field of a chosen cell lets it go first.
 */
const taking = new WeakMap<HTMLElement, () => void>();

/** Notes `cell` as taking an input method's text, until `release` (or releaseCellComposition). */
export function holdCellComposition(cell: HTMLElement, release: () => void) {
  taking.set(cell, release);
}

/**
 * Has a chosen cell take an input method's text (`take`) once the frame that
 * shows it chosen is painted — or at the input method's first key, where that
 * frame is late: what the key composes then goes into the cell.
 */
export function takeCompositionOncePainted(take: () => void) {
  const now = () => {
    callOff();
    window.removeEventListener("keydown", key, true);
    take();
  };
  const key = (event: KeyboardEvent) => { if (imeComposing(event)) now(); };
  const callOff = afterNextPaint(now);
  window.addEventListener("keydown", key, true);
}

/** Whether `cell` takes an input method's text now. */
export function cellTakesComposition(cell: HTMLElement): boolean {
  return taking.has(cell);
}

/** Lets `cell` take no input method's text any more, as before its field takes the focus. */
export function releaseCellComposition(cell: HTMLElement) {
  const release = taking.get(cell);
  if (!release) return;
  taking.delete(cell);
  release();
}
