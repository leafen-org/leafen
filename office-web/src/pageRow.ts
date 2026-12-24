// A document's pages one to a row in its editor. WordCraft left its own way
// puts as many in a row as the window takes, as Word does: two side by side
// zoomed out, or in a wide window, the first of them under the sidebar down the
// left. Asked for one to a row (view.onePagePerRow) it stands the page in the
// middle alone, or together with the column its comments show in: the column is
// asked for as the first comment comes and let go of with the last, along with
// the canvas's move that keeps the page clear of the sidebar
// (menus/pageClear.ts), so that the page goes from where it was to where it
// stops at once. A page fitted to the window keeps the column its room by
// itself.
import { drawn, together, type Call, type Control } from "./engineCalls";

/** What the engine's window shows, as far as where its pages stand goes: each in view, as left, top, width and height. */
export type Shown = {
  pages?: number[][];
  canvasRect?: number[];
  /** The column it shows comments and changes in beside a page, in points at 100%: 0 where there are none to show. */
  markup?: number;
  view?: { zoom?: number; fit?: string; multiPage?: boolean; singleColumn?: boolean; commentsBeside?: boolean; readMode?: boolean };
};
/** How pages are to be laid out: one to a row, with room for the column of their comments beside them or alone. */
export type Row = { comments: boolean };

/** How the pages shown are to be laid out instead, null where they are as they should be, or where the person has them fitted to the window. */
export function rowFor({ markup = 0, view = {} }: Shown): Row | null {
  if (view.fit || view.multiPage) return null;
  const comments = markup > 0;
  return view.singleColumn && Boolean(view.commentsBeside) === comments ? null : { comments };
}

const laid = ({ comments }: Row): Call => ["view.onePagePerRow", { value: true, comments }];

/** Lays the pages out so, at the size they are: a view, not a change to the file. Done once it is drawn: what the engine says of its pages before that is of neither. */
export const layRows = (control: Control, row: Row): Promise<unknown> => together(control, [laid(row)]).then(drawn, () => undefined);

/** A document just opened, at 100% as every one is, and its pages one to a row before they are seen. */
export async function openInRow(control: Control & { uiInspect: () => Promise<unknown> }): Promise<void> {
  const seen = (await control.uiInspect()) as Shown;
  const { fit, zoom = 1 } = seen.view ?? {};
  const row = rowFor({ ...seen, view: { ...seen.view, fit: "", multiPage: false } });
  const calls: Call[] = [...(row ? [laid(row)] : []), ...(fit || zoom !== 1 ? [["view.zoom", { value: 100 }] as Call] : [])];
  if (calls.length) await together(control, calls).then(drawn);
}
