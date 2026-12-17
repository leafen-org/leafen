import { afterNextPaint } from "@/lib/afterPress";
import type { ContentGraph } from "@/contentGraph";
import { type BlockTurnChoice, chosenAfterTurn, turnBlocksInto } from "./blockTurnInto";
import { editorDescendantIds } from "./editorBlockIndex";
import type { EditorSelection, NativeEditorGraphAdapter } from "./editorRuntimeTypes";

// As many lines as a turn draws anew in its press's own frame on a slow computer.
const LINES_IN_THE_PRESS = 60;

function drawsManyLines(graph: ContentGraph, blockIds: readonly string[]) {
  return graph.blocks.length > LINES_IN_THE_PRESS && editorDescendantIds(graph, blockIds).size > LINES_IN_THE_PRESS;
}

// A turn waits for its menu's last frame: a press more on the menu on its way out does nothing.
let waits = false;

/**
 * "전환" from a block's menu: one step of the page's history with what was
 * held as it began — ⌘Z gives the lines back chosen as they were, no caret —
 * and the menu closes after it (`close`), giving back what it held.
 *
 * A turn that draws many lines anew (a toggle of 300 lines into code lets them
 * all out after it) takes a few frames: the menu goes from the screen as it is
 * pressed and the lines turn after that frame. It closes, and gives the focus
 * back, only once they have, as for a few lines. A phone's sheet stays until
 * the lines have turned.
 */
export function turnFromBlockMenu({ adapter, blockIds, choice, run, setSelection, close }: {
  adapter: NativeEditorGraphAdapter; blockIds: readonly string[]; choice: BlockTurnChoice;
  run?: (change: () => void) => void; setSelection?: (next: EditorSelection) => void; close(): void;
}) {
  if (waits) return;
  const turn = () => {
    const change = () => {
      const chosen = chosenAfterTurn(choice, blockIds, turnBlocksInto(adapter, blockIds, choice));
      if (chosen) setSelection?.(chosen);
    };
    if (run) run(change); else change();
    close();
  };
  const menus = drawsManyLines(adapter.graph, blockIds)
    ? [...document.querySelectorAll<HTMLElement>("[data-block-menu-panel], [data-block-submenu]")] : [];
  if (!menus.length) { turn(); return; }
  const show = (shown: boolean) => menus.forEach((menu) => { menu.style.opacity = shown ? "" : "0"; });
  show(false);
  waits = true;
  afterNextPaint(() => {
    waits = false;
    try { turn(); } finally { show(true); }
  });
}
