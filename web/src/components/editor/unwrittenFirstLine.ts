import type { ContentGraph } from "@/contentGraph";
import type { EditorHistory } from "./editorHistoryModel";

type Owned<Action> = {
  undo: Action[];
  history(): EditorHistory;
  remember(next: EditorHistory): void;
  graph(): ContentGraph;
  textLength(blockId: string): number;
};

/**
 * The first line a press makes on a page with none stands for the empty
 * line such a page holds before anything is written on it: while nothing is
 * written on it, and nothing else done after it, it is no step of the
 * page's history. A step taken back then — ⌘Z, the page menu's "실행 취소" —
 * goes past it to the step before, the title typed before the press coming
 * back with one press and the empty line staying, and the page menu offers
 * no "실행 취소" for it alone. Written on — or anything else done after it —
 * it is a step of its own: the words typed on it go with the first ⌘Z, the
 * line with the next, the page's starter back (pageFirstLine.ts).
 */
export function unwrittenFirstLine<Action>(own: Owned<Action>) {
  let line: { action: Action; blockId: string; edit: EditorHistory["past"][number] } | null = null;
  // Still the history's latest step, the line it made still there, empty and alone.
  const standing = () => {
    if (!line || own.undo.at(-1) !== line.action || own.history().past.at(-1) !== line.edit) return false;
    const graph = own.graph(), id = line.blockId;
    return graph.blocks.some((block) => block.id === id && block.type === "paragraph")
      && !graph.blocks.some((block) => block.parentId === id) && own.textLength(id) === 0;
  };
  return {
    /** The history's latest step made this line, a page's first, from nothing (pageFirstLine). */
    made(blockId: string) {
      const action = own.undo.at(-1), edit = own.history().past.at(-1);
      const alone = edit?.blocks.length === 1 && edit.blocks[0].id === blockId && !edit.blocks[0].before;
      line = action !== undefined && edit && alone ? { action, blockId, edit } : null;
    },
    /** A step the history takes after it writes it in as a step of its own. */
    followed(action: Action) { if (line && line.action !== action) line = null; },
    /** Whether the history's latest step is such a line, nothing written on it yet. */
    holds: standing,
    /** Takes it out of the history, the line staying as made: whether it did. */
    forget() {
      if (!standing()) return false;
      own.undo.pop();
      const history = own.history();
      own.remember({ ...history, past: history.past.slice(0, -1) });
      line = null;
      return true;
    },
  };
}
