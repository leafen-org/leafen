// Where in a document the person is, in its editor and as its pages are read in Viewing (editorModes.tsx): the page at the
// top of the view, and how far down it the view begins. Each is brought to where the other was, so that the document stays
// where it is as it goes from one to the other.
import type { EngineControl } from "./engine";
import { drawn } from "./engineCalls";

export type Seen = { page: number; /** Of the page's height; under 0 where the view begins above it. */ into: number };

type Box = [left: number, top: number, width: number, height: number];
type Inspected = { canvasRect?: Box | null; pages?: Box[]; pageIndexes?: number[] };
/** Between two pages, as either draws them; one is near enough, as the place is looked at again. */
const between = 12;

const inspected = async (control: EngineControl) => (await control.uiInspect().catch(() => null)) as Inspected | null;
/** The first page the view shows some of, by the pages' boxes and where the view begins. */
function seenIn(pages: Box[], numbers: number[], top: number): Seen | null {
  const at = pages.findIndex(([, y, , height]) => y + height > top);
  return at < 0 ? null : { page: numbers[at], into: (top - pages[at][1]) / pages[at][3] };
}

export async function editorSeen(control: EngineControl): Promise<Seen | null> {
  const { canvasRect, pages, pageIndexes } = (await inspected(control)) ?? {};
  return canvasRect && pages && pageIndexes ? seenIn(pages, pageIndexes, canvasRect[1]) : null;
}

/** Has the editor show a place, unless it is where the person left it (`from`), which the editor shows still. */
export async function seeInEditor(control: EngineControl, { page, into }: Seen, from: Seen | null): Promise<void> {
  if (from && from.page === page && Math.abs(from.into - into) < 0.01) return;
  // Turned towards it by the pages there are between, then by what is left once the page shows.
  for (let turn = 0; turn < 8; turn++) {
    const { canvasRect, pages, pageIndexes } = (await inspected(control)) ?? {};
    if (!canvasRect || !pages?.length || !pageIndexes) return;
    const [left, top, width, height] = canvasRect;
    const near = Math.max(0, pageIndexes.indexOf(page) < 0 ? (page > pageIndexes[0] ? pages.length - 1 : 0) : pageIndexes.indexOf(page));
    const [, y, , high] = pages[near];
    const by = top - (y + (page - pageIndexes[near]) * (high + between)) - into * high;
    if (Math.abs(by) < 1) return;
    await control.request("ui.wheel", { x: left + width / 2, y: top + height / 2, dy: by }).catch(() => undefined);
    await drawn();
    if (pageIndexes[near] === page) return;
  }
}

/** The document read, and its pages. */
function read(): { root: HTMLElement; pages: HTMLElement[] } | null {
  const root = document.querySelector<HTMLElement>(".office-stage > main.light.docx:not([hidden])");
  return root && { root, pages: [...root.querySelectorAll<HTMLElement>("section.docx")] };
}

export function readingSeen(): Seen | null {
  const { root, pages } = read() ?? {};
  if (!root || !pages) return null;
  const boxes = pages.map((page): Box => ((box) => [box.x, box.y, box.width, box.height])(page.getBoundingClientRect()));
  return seenIn(boxes, pages.map((_, index) => index), root.getBoundingClientRect().top);
}

export function seeInReading({ page, into }: Seen): void {
  const { root, pages } = read() ?? {};
  const at = pages?.[Math.min(page, pages.length - 1)]?.getBoundingClientRect();
  if (root && at) root.scrollTo({ top: root.scrollTop + at.top - root.getBoundingClientRect().top + into * at.height });
}
