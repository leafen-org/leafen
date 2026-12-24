// What stands beside the page a file shows: a document's outline down its left,
// a deck's slides down the side. Each is as wide in any window, and in one too
// narrow for both it left the page next to nothing — so there it starts folded
// away to its button, however the person keeps it, and the page has the
// window. Unfolded there it shows till the window is wide again or the file is
// opened anew, and none of that is kept: what is kept with the person's account
// is how they like it where there is room (viewKept.ts).
import { useCallback, useEffect, useState } from "react";
import type { Control } from "../engineCalls";
import type { Line } from "./types";
import { keepView, keptLine, keptView, viewFromAccount } from "./viewKept";

const names = { docx: "outline", pptx: "thumbnails" } as const;
type Beside = keyof typeof names;

/** Narrower than this, a window hasn't the room for both (slide-rail.css goes by the same width). */
const narrow = () => window.matchMedia("not all and (min-width: 600px)");

/** Whether it shows as a file opens: as the person keeps it, where the window has the room. */
export const besideShown = (kind: Beside): boolean => !narrow().matches && (keptView(kind)[names[kind]] ?? true);

/** Whether it shows, and what folds it away and unfolds it; `on` while the file is shown so. */
export function useBesidePage(kind: Beside, on: boolean): [boolean, () => void] {
  const [shown, setShown] = useState(() => besideShown(kind));
  useEffect(() => {
    if (!on) return;
    let live = true;
    const width = narrow();
    const again = () => setShown(besideShown(kind));
    width.addEventListener("change", again);
    // As the person keeps it with their account, from another computer too.
    void viewFromAccount().then(() => live && !width.matches && again());
    return () => {
      live = false;
      width.removeEventListener("change", again);
    };
  }, [kind, on]);
  const toggle = useCallback(() => setShown((was) => (narrow().matches || keepView(kind, names[kind], !was), !was)), [kind]);
  return [shown, toggle];
}

/** Has a deck's editor show its slides down the side, or fold them away, as a file opens in this window. */
export const foldSlides = (control: Control): Promise<unknown> => control.execute("view.thumbnails", { on: besideShown("pptx") }).catch(() => undefined);

/**
 * Has them so in an editor just come, again where the person's account, once read (`restored`), has them otherwise, and as
 * the window is made too narrow for them or wide enough again, `then` told each time. Answers what stops it.
 */
export function keepSlidesBeside(control: Control, restored: Promise<unknown>, then: () => void): () => void {
  let live = true;
  let was: boolean;
  const width = narrow();
  const again = () => {
    was = besideShown("pptx");
    void foldSlides(control).then(() => live && then());
  };
  again();
  width.addEventListener("change", again);
  void restored.then(() => live && besideShown("pptx") !== was && again());
  return () => {
    live = false;
    width.removeEventListener("change", again);
  };
}

/** The View menu's line that shows and hides them: the side it is turned to is kept, but not in a window too narrow for them. */
export function slidesBesideLine(line: Line): Line {
  const kept = keptLine("pptx", names.pptx, line);
  return line === "line" || kept === "line" ? line : { ...line, do: (doing) => (narrow().matches ? line : kept).do?.(doing) };
}
