// What was typed before the spreadsheet had its file, put in by its own commands for a cell's editing: each acts on the
// cell chosen as it is asked, where a key on its canvas is heard at its next picture, and what it did is looked at before
// the next, so that nothing is written but in the cell it was typed for.
import type { EngineControl } from "./engine";

type Key = { key: string; shiftKey: boolean };
const moved: Record<string, [number, number]> = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] };
/** How long the engine may take to do what it was given. */
const takesMs = 2_000;

/** Writes in the cell chosen, or does with it what a key does; false where that isn't known to have been done in its place. */
export async function writeInSheet(control: EngineControl, one: string | Key): Promise<boolean> {
  const editor = async () => ((await control.uiInspect()) as { editor?: { cell: string; text: string } | null }).editor ?? null;
  const open = await editor();
  /** Once the cell written in is as it should be by now: the engine takes what it is given at its next picture. */
  const becomes = async (as: (now: { cell: string; text: string } | null) => boolean) => {
    for (const end = performance.now() + takesMs; performance.now() < end; await new Promise((done) => window.setTimeout(done, 15))) if (as(await editor())) return true;
    return false;
  };
  const begin = async (text: string) => {
    await control.request("ui.edit.begin", { text });
    const now = await editor();
    // A locked cell isn't begun, and the engine says why.
    return !now || now.text === text;
  };
  const holds = (text: string) => becomes((now) => now?.text === text && now.cell === open?.cell);
  if (typeof one === "string") return open ? control.request("ui.text", { text: one }).then(() => holds(open.text + one)) : begin(one);
  const { key, shiftKey } = one;
  if (key === "Escape") return open ? control.request("ui.edit.cancel").then(() => true) : true;
  if (key === "Backspace") return open ? control.request("ui.key", { key }).then(() => holds(open.text.replace(/.$/su, ""))) : begin("");
  if (key === "Delete") return open ? true : control.execute("edit.clearContents").then(() => true);
  const way = shiftKey ? -1 : 1;
  const by = key === "Enter" ? [way, 0] : key === "Tab" ? [0, way] : moved[key];
  if (!by) return false;
  if (!open) return control.execute("selection.move", { dr: by[0], dc: by[1], extend: shiftKey && key in moved }).then(() => true);
  // As the engine's own key, which goes back under the first of the cells a row was tabbed through.
  await control.request("ui.key", { key, shift: shiftKey });
  return becomes((now) => !now);
}
