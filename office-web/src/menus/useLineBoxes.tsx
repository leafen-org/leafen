// The small boxes of the page's that stand by what is written in an editor: Insert › Emoji's (EmojiWindow.tsx), and under
// the cells Data › Split text to columns parted, its separators (SplitBox.tsx). They open where the engine takes the keys,
// which it keeps by the caret or the cell chosen for what puts letters together, and once one is shut the keys are the
// document's again.
import { useCallback, useRef, useState, type ReactNode } from "react";
import { fromStart } from "@leafen/shared-web/readingSides";
import type { EngineControl, Kind } from "../engine";
import { drawn } from "../engineCalls";
import { t, type MessageKey } from "../i18n";
import { keysToDocument } from "../keysBack";
import { asOne } from "../pageEngine";
import { whyNot } from "../protectedSheet";
import { EmojiWindow } from "./EmojiWindow";
import { cellsOf, named, TooLarge, type Cells, type Range } from "./sheetCells";
import { SplitBox } from "./SplitBox";
import { splitText } from "./splitText";
import "./split-box.css";

/** Where one opens by what is written: under the line, or over it where there is no room. */
export type ByLine = { start: number; top: number; over: number };
type Run = (command: string, params?: object) => Promise<unknown>;

/** Where the keys go in the editor: under the caret's line, or the cell chosen; the middle of the page, under the toolbar, in one that doesn't say. */
function byLine(): ByLine {
  const stage = document.querySelector(".office-stage");
  const box = stage?.querySelector("input")?.getBoundingClientRect();
  if (box) return { start: Math.max(8, fromStart(box.left) - 4), top: box.bottom + 7, over: box.bottom - 16 };
  const top = (stage?.getBoundingClientRect().top ?? 100) + 40;
  return { start: window.innerWidth / 2 - 185, top, over: top };
}

/** Puts words where the person writes in a sheet, as if typed: at the caret of the cell being written in, or after what the cell chosen has, which is then written in. */
async function typeInCell(control: EngineControl, run: Run, words: string) {
  const { mode } = (await control.uiInspect()) as { mode?: string };
  if (mode === "Ready") await run("edit.beginEdit");
  keysToDocument();
  document.execCommand("insertText", false, words);
}

const choose = (control: EngineControl, range: Range) => control.execute("selection.set", { range: named(range), active: named(range).split(":")[0] });

/** The most rows whose last one is looked for: under a longer list the box stands at the sheet's foot. */
const near = 25;
/** Under the end of a column's cells, where the cell after the last of them begins. */
async function underCells(control: EngineControl, { from, to }: Range): Promise<ByLine> {
  const seen = to[1] - from[1] < near;
  const cell: [number, number] = [from[0] + 1, seen ? to[1] : from[1]];
  await control.execute("selection.set", { range: named({ from, to: cell }), active: named({ from: cell, to: cell }).split(":")[0] });
  // The engine moves its box as it draws.
  await drawn();
  await drawn();
  const at = byLine();
  return { start: at.start + 6, top: seen ? at.top + 3 : Infinity, over: at.over };
}

export function useLineBoxes({ kind, control, takes, tell, again }: {
  /** A Hangul file's has no control: its words go in by its line's command. */
  kind: Kind | "hwp" | null;
  control: EngineControl | null;
  /** Whether what is to be put in will be taken, told where not. */
  takes?: (command: string) => Promise<boolean>;
  tell?: (what: MessageKey | { words: string }) => void;
  /** Reads where the person is again, for what the menus show. */
  again?: () => void;
}): { emoji: (run: Run) => Promise<void>; split: () => Promise<void>; boxes: ReactNode } {
  const [emoji, setEmoji] = useState<{ at: ByLine; put: (words: string) => unknown } | null>(null);
  const [parting, setParting] = useState<{ at: ByLine; covered: number } | null>(null);
  /** The cells as they were before any of it was parted, and whether they are parted now. */
  const cells = useRef<Cells | null>(null);
  const parted = useRef(false);
  /** One after another, however fast they are chosen or written. */
  const turn = useRef<Promise<unknown>>(Promise.resolve());

  const shut = useCallback(() => (setEmoji(null), setParting(null), void window.setTimeout(keysToDocument)), []);
  const open = useCallback(async (run: Run) => {
    const at = byLine();
    if (kind === "xlsx" && takes && !(await takes("insert.symbol"))) return;
    control?.wordsSoon?.("😀");
    setEmoji({ at, put: kind === "xlsx" && control ? (words) => typeInCell(control, run, words) : (text) => run(kind === "docx" ? "text.insert" : "ext:leafen-paste", { text }) });
  }, [kind, control, takes]);

  // What the sheet wouldn't take is told, and the box, having nothing to choose for, goes.
  const inTurn = useCallback((what: () => Promise<unknown>) => (turn.current = turn.current.then(what)
    .catch((error: unknown) => (tell?.(error instanceof TooLarge ? "data.tooLarge" : whyNot(error)), shut())).finally(() => again?.())), [tell, again, shut]);
  const whole = useCallback(async () => {
    if (!control || !parted.current) return;
    parted.current = false;
    await control.step("undo");
  }, [control]);
  /** Parts the cells as they were at a separator: what it was parted at before is taken back first, so that all of it is one undo. */
  const part = useCallback((separator: string | null) => inTurn(async () => {
    const from = cells.current;
    if (!control || !from) return;
    await whole();
    const one = asOne(control);
    const run: Run = (command, params) => one.execute(command, params);
    // Refused, the cells chosen are those that were: the box looked for its place beside them.
    const done = separator === "" ? "whole" : await splitText(run, from, separator).catch((error: unknown) => choose(control, from.range).then(() => Promise.reject(error)));
    parted.current = typeof done === "object";
    await choose(control, typeof done === "object" ? done.to : from.range);
    if (done === "past") tell?.({ words: t("split.past") });
    setParting((shown) => shown && { ...shown, covered: typeof done === "object" ? done.covered : 0 });
  }), [control, inTurn, whole, tell]);
  const split = useCallback(async () => {
    if (!control || !takes || !(await takes("data.textToColumns"))) return;
    await inTurn(async () => {
      parted.current = false;
      cells.current = await cellsOf((command, params) => control.execute(command, params), "chosen");
      const chosen = cells.current?.range;
      const at = chosen ? await underCells(control, chosen) : byLine();
      // Chosen again before they are parted: an undo chooses what was chosen then.
      if (chosen) await choose(control, chosen);
      setParting({ at, covered: 0 });
    });
    await part(null);
  }, [control, takes, inTurn, part]);

  return {
    emoji: open,
    split,
    boxes: (
      <>
        {emoji && <EmojiWindow at={emoji.at} onClose={shut} onPick={(picked) => (shut(), void emoji.put(picked))} />}
        {parting && <SplitBox at={parting.at} covered={parting.covered} onPart={(separator) => void part(separator)} onUndo={() => (shut(), void inTurn(whole))} onClose={shut} />}
      </>
    ),
  };
}
