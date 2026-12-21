// What this tab still has to send the server itself and can't keep on the
// device for later — blocks moving between pages, from the press till the
// server has them, their ⌘Z's way back too — makes leaving, reloading or
// closing the tab ask first while its changes are on their way ("Leave
// site?").
// Left without it, a move cut short stayed half done: a line made a page
// where it stood, with its link, the page not where it went.

import { losesTab } from "../../../shared-web/src/tabRest";

let held = 0;
// On its way to the server, a moment is enough.
losesTab(() => held > 0 && "soon");

function askBeforeLeaving(event: BeforeUnloadEvent) {
  event.preventDefault();
  event.returnValue = "";
}

/** Holds the tab from being left without asking till the answer is called; each hold is let go once. */
export function holdLeaving(): () => void {
  if (held++ === 0) window.addEventListener("beforeunload", askBeforeLeaving);
  let holding = true;
  return () => {
    if (!holding) return;
    holding = false;
    if (--held === 0) window.removeEventListener("beforeunload", askBeforeLeaving);
  };
}
