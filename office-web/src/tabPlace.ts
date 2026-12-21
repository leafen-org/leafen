// Where the person was in a file being edited, kept as the tab it is in rests
// in the Leafen app's window and gone back to as it opens again (shared-web
// tabRest.ts): a document's caret, a workbook's sheet and chosen cells, a
// presentation's slide. A document only scrolled through, its caret left
// behind, comes back at the caret, as a word processor reopens one: the
// engine says where its caret is, not which page shows. What was changed
// needs nothing here — a tab with a change not in the drive yet doesn't rest.
import { onTabRests, takeTabSeen } from "@leafen/shared-web/tabRest";

import type { Kind } from "./engine";

type Control = { execute: (command: string, params?: object) => Promise<unknown> };
type Spot = { path: number[]; off: number; story: unknown };
type Place = { docx?: Spot; xlsx?: { sheet: string; range: string; active: string }; pptx?: number };

const NAME = "leafen.office.place";
const kept = takeTabSeen<{ at: string; place: Place }>(NAME);

async function placeNow(kind: Kind, control: Control): Promise<Place | null> {
  if (kind === "docx") {
    const { focus } = (await control.execute("document.selection")) as { focus: Spot };
    return focus.story === "body" && (focus.path[0] > 0 || focus.off > 0) ? { docx: { path: focus.path, off: focus.off, story: focus.story } } : null;
  }
  if (kind === "xlsx") {
    const { sheets, activeSheet, selection, activeCell } = (await control.execute("document.inspect")) as {
      sheets: { name: string }[]; activeSheet: number; selection?: string; activeCell?: string;
    };
    const sheet = sheets[activeSheet]?.name;
    return sheet && selection && activeCell ? { xlsx: { sheet, range: selection, active: activeCell } } : null;
  }
  const { index } = (await control.execute("slide.inspect")) as { index: number };
  return index > 0 ? { pptx: index } : null;
}

async function goTo({ docx, xlsx, pptx }: Place, control: Control): Promise<void> {
  if (docx) {
    // The engine scrolls only as far as shows the caret: from the document's end back to it, it comes near the view's top.
    await control.execute("caret.docEnd");
    await control.execute("caret.set", { pos: docx });
  }
  if (xlsx) {
    await control.execute("sheet.activate", { sheet: xlsx.sheet });
    await control.execute("selection.set", { range: xlsx.range, active: xlsx.active });
  }
  if (pptx !== undefined) await control.execute("slide.go", { index: pptx });
}

let following: (() => void) | undefined;

/** Keeps where the person is in the file an editor has open from now on, and takes them back to where its tab had rested; whether it did. */
export function followPlace(kind: Kind, control: Control): boolean {
  following?.();
  following = onTabRests(async () => {
    const place = await placeNow(kind, control);
    return place ? { [NAME]: JSON.stringify({ at: window.location.pathname, place }) } : null;
  });
  if (!kept || kept.at !== window.location.pathname) return false;
  // A place no longer there — its paragraph, sheet or slide gone meanwhile — leaves the file as it opened.
  void goTo(kept.place, control).catch(() => undefined);
  return true;
}
