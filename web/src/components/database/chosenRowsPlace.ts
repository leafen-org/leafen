import { useEffect, useRef } from "react";
import type { copiesPlace, CopiesPlace } from "./viewRowOrder";

/** What copies of the rows chosen in a view would be made of and where they would go (copiesPlace), by the lines chosen. */
export type CopiesAt = (lines: readonly string[]) => ReturnType<typeof copiesPlace>;

const ASKED = "leafen:chosen-rows-place";
type ChosenPlace = { rowIds: string[]; place?: CopiesPlace };

/** The rows chosen in the page's view, and where rows put in below them go: as copies of them do, after the last one shown. None chosen, neither. */
export function chosenRowsPlace(): ChosenPlace {
  const asked: ChosenPlace = { rowIds: [] };
  window.dispatchEvent(new CustomEvent<ChosenPlace>(ASKED, { detail: asked }));
  return asked;
}

/** Has a view answer chosenRowsPlace while it has rows chosen. */
export function useChosenRowsPlace(chosen: ReadonlySet<string>, at: CopiesAt | undefined) {
  const latest = useRef({ chosen, at });
  latest.current = { chosen, at };
  useEffect(() => {
    const answer = (event: Event) => {
      const { chosen: lines, at: copiesAt } = latest.current, asked = (event as CustomEvent<ChosenPlace>).detail;
      if (!asked || !lines.size || !copiesAt) return;
      const { rowIds, place } = copiesAt([...lines]);
      asked.rowIds.push(...rowIds);
      asked.place ??= place;
    };
    window.addEventListener(ASKED, answer);
    return () => window.removeEventListener(ASKED, answer);
  }, []);
}
