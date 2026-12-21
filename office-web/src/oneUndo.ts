// One thing the page does, one undo. The engine keeps a step for each command, and what a person asks for with one
// press — a checklist, a ready-made table, a row moved — takes the page several: undone, it all goes at once, and comes
// back at once, as the original's does. Each such thing is sent through an engine of its own (`one`), which has the
// engine say what its undo list holds before and after the commands sent together. They are done within one frame, so
// what the list has more of is theirs: a letter the person typed between two frames is a step of the person's own, and
// parts what was done before it from what came after. Undone, the list is asked first whether what was done last is
// still such a thing whole, by how long the list is and the names at its top; anything else is undone a step at a time.
// The presentations' engine tells nothing of its list: its steps stay one by one.
import { doneSince } from "./enteredCells";
import { perFrame, together, type Call, type Control } from "./engineCalls";
import type { Kind } from "./engine";

type List = { depth: number; undo: string[]; redo: string | null };
/** Steps done as one thing: how many, how long the list was with them, the names at its top then, and their first one's. */
type Thing = { count: number; depth: number; top: string[]; first: string | null };

export type OneUndo = {
  /**
   * The engine for one thing done, however many commands it takes. `under` names the engine's own step, right before
   * the first of them, that they finish: the Enter a list's next box follows.
   */
  one: (under?: string) => Control;
  /** Undoes, or does again, what was done last. */
  step: (way: "undo" | "redo") => Promise<unknown>;
  /** Whether any thing of several steps was done: until then the engine's own keys do as well. */
  holds: () => boolean;
};

/** How many names are kept of the list's top, and how many things are remembered. */
const named = 8;
const most = 200;

export function oneUndo(control: Control, kind: Kind): OneUndo {
  let things: Thing[] = [];
  const told = new Set<Promise<unknown>>();
  const read = async (): Promise<List | null> => {
    if (kind === "pptx") return null;
    if (kind === "xlsx") {
      const list = (await control.execute("history.list", {}).catch(() => null)) as { undo?: string[]; redo?: string[] } | null;
      return list?.undo ? { depth: list.undo.length, undo: list.undo, redo: list.redo?.[0] ?? null } : null;
    }
    const list = (await control.execute("edit.undoHistory", {}).catch(() => null)) as { undo?: string[]; depth?: number; redo?: string | null } | null;
    return list?.undo ? { depth: list.depth ?? list.undo.length, undo: list.undo, redo: list.redo ?? null } : null;
  };
  const topOf = ({ undo }: List) => undo.slice(0, named);
  const sameTop = (one: string[], other: string[]) => one.length === other.length && one.every((name, at) => name === other[at]);

  const one = (under?: string): Control => {
    if (kind === "pptx") return control;
    let open = false;
    let begun = false;
    let last: Thing | null = null;
    let line: Promise<unknown> = Promise.resolve();
    const add = (before: List | null, after: List | null) => {
      if (!before || !after) return void (last = null);
      // A list as long as it gets drops its oldest steps: what is new is told by the names then.
      const made = after.depth - before.depth || (sameTop(topOf(before), topOf(after)) ? 0 : doneSince(before.undo, after.undo)?.length ?? 0);
      if (made < 0) last = null;
      if (made <= 0) return;
      if (last && last.depth === before.depth && sameTop(last.top, topOf(before))) {
        last.count += made;
      } else {
        const finished = !begun && under !== undefined && before.undo[0] === under;
        last = { count: made + (finished ? 1 : 0), depth: 0, top: [], first: finished ? under : after.undo[made - 1] ?? null };
        // What was undone before this can't be done again, and what was further up the list is no more.
        const from = after.depth - last.count;
        things = [...things.filter((thing) => thing.depth <= from), last].slice(-most);
      }
      begun = true;
      last.depth = after.depth;
      last.top = topOf(after);
    };
    return {
      execute: (command, parameters) => {
        if (!open) {
          open = true;
          const before = read();
          // Once all that is sent at this moment has been.
          const after = Promise.resolve().then(() => ((open = false), read()));
          line = line.then(async () => add(await before, await after));
          const mine = line;
          told.add(mine);
          void mine.finally(() => told.delete(mine));
        }
        return control.execute(command, parameters ?? {});
      },
    };
  };

  const step = async (way: "undo" | "redo") => {
    await Promise.all(told);
    const now = things.some(({ count }) => count > 1) ? await read() : null;
    const thing = now && things.filter(({ count, depth, top, first }) => count > 1
      && (way === "undo" ? depth === now.depth && sameTop(top, topOf(now)) : depth - count === now.depth && now.redo !== null && (first ?? now.redo) === now.redo)).at(-1);
    if (!thing) return control.execute(`edit.${way}`, {});
    if (kind === "xlsx") return control.execute(`edit.${way}`, { steps: thing.count });
    if (way === "undo") return control.execute("edit.undoTo", { count: thing.count });
    for (let left = thing.count; left > 0; left -= perFrame) {
      await together(control, Array.from({ length: Math.min(left, perFrame) }, (): Call => ["edit.redo"]));
    }
  };
  let turn: Promise<unknown> = Promise.resolve();
  return {
    one,
    // One after another, however fast the keys come: each is told by the list the one before it left.
    step: (way) => {
      const mine = turn.then(() => step(way));
      turn = mine.catch(() => undefined);
      return mine;
    },
    holds: () => things.some(({ count }) => count > 1),
  };
}
