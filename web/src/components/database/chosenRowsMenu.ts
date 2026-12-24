import { useEffect, useRef } from "react";
import { VIEW_CHOICE_ROOT } from "./viewChoiceSteps";
import type { SelectedRowsMenu } from "./useRowContextMenu";

// A menu opened on one of several rows chosen in a view — a right press on it, ⌘/ — is theirs together, in a table, a
// list, a gallery, a board, a calendar and a timeline alike. The menu's opener asks the view the press was in what it has
// chosen (chosenRowsWith), and the view, whichever it is, answers with how its own keys copy and trash them.

const CHOSEN_ROWS_ASKED = "leafen:chosen-rows-asked";
/** The rows a view has chosen, and what its menu does with them; their titles where the view draws them its own way. */
export type ChosenRows = Omit<SelectedRowsMenu, "titles" | "byKey"> & { titles?: readonly string[] };
type ChosenRowsAsked = { chosen: ChosenRows | null };

/** What the view holding `element` has chosen, where that is several rows with this one among them. */
export function chosenRowsWith(element: Element | null | undefined, rowId: string): ChosenRows | null {
  const detail: ChosenRowsAsked = { chosen: null };
  element?.closest(`[${VIEW_CHOICE_ROOT}]`)?.dispatchEvent(new CustomEvent<ChosenRowsAsked>(CHOSEN_ROWS_ASKED, { detail, bubbles: true }));
  return detail.chosen && detail.chosen.rowIds.length > 1 && detail.chosen.rowIds.includes(rowId) ? detail.chosen : null;
}

/** A view answers what it has chosen, read as it is asked; `root` is what `VIEW_CHOICE_ROOT` marks. */
export function useChosenRowsAnswered(root: { current: HTMLElement | null }, read: () => ChosenRows | null) {
  const latest = useRef(read);
  latest.current = read;
  useEffect(() => {
    const asked = (event: Event) => {
      if (root.current && event.target === root.current) (event as CustomEvent<ChosenRowsAsked>).detail.chosen = latest.current();
    };
    document.addEventListener(CHOSEN_ROWS_ASKED, asked);
    return () => document.removeEventListener(CHOSEN_ROWS_ASKED, asked);
  }, [root]);
}
