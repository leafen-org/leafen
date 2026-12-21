// The engine as the page asks it, the one way every menu, window and pane does: its calls wait their turn rather than
// be turned away (engineRoom.ts), a protected sheet refuses what Excel's would (protectedSheet.ts), and what the page
// does as one thing is one undo (oneUndo.ts).
import type { Control } from "./engineCalls";
import type { Kind } from "./engine";
import { waitingRoom } from "./engineRoom";
import { oneUndo, type OneUndo } from "./oneUndo";
import { guarded, type Guarded } from "./protectedSheet";

export type PageEngine<Raw extends Control = Control> = Raw & OneUndo & Pick<Guarded, "takes">;

export function pageEngine<Raw extends Control>(engine: Raw, kind: Kind): PageEngine<Raw> {
  const raw: Raw = Object.assign(Object.create(engine) as Raw, { execute: waitingRoom((command, parameters) => engine.execute(command, parameters)) });
  const undone = oneUndo(raw, kind);
  const over = (control: Control): Guarded => (kind === "xlsx" ? guarded(control, raw) : { execute: control.execute, takes: async () => true });
  const { execute, takes } = over({ execute: (command, parameters) => raw.execute(command, parameters) });
  return Object.assign(Object.create(engine) as Raw, { execute, takes, one: (under?: string) => over(undone.one(under)), step: undone.step, holds: undone.holds });
}

/** The engine for one thing done (oneUndo.ts), where the control is the page's; itself where it is none of it. */
export const asOne = (control: Control, under?: string): Control => (control as Partial<OneUndo>).one?.(under) ?? control;
