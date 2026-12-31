import type * as Y from "yjs";

/** A range of a block's collaborative text, held at its first and last characters. */
export type SuggestedRange = { start: Y.RelativePosition; end: Y.RelativePosition };
export type SuggestedMarks = Record<string, boolean | string>;

/** The key that took words out: Backspace leaves the caret before them, Delete after. */
export type SuggestingKey = "backspace" | "delete";

/** The line the words are in, where the suggestion was over lines and they are in another than the step's own. */
type InLine = { in?: string };

/**
 * What one suggestion did to a block's text or the page's blocks, as its undo takes it back:
 * the person's own words suggested in (`own`), their own suggested words
 * taken out again (`gone`), standing words they suggested away or
 * formatted (`marked`), the same taken back (`unmarked`), and their own
 * suggested words formatted as they are (`restyled`). Words a key took out
 * keep that key, so their undo and redo leave the caret where it did.
 */
export type SuggestingOp = InLine & (
  | { type: "own"; chars: SuggestedRange[]; text: string; marks: SuggestedMarks; key?: SuggestingKey }
  | { type: "gone"; at: Y.RelativePosition; text: string; marks: SuggestedMarks; key?: SuggestingKey }
  | { type: "marked" | "unmarked"; range: SuggestedRange; how: "delete" | "format"; marks?: SuggestedMarks; key?: SuggestingKey }
  | { type: "restyled"; range: SuggestedRange; from: SuggestedMarks; to: SuggestedMarks }
  // A block suggested after the line (Enter at its end, "+", a "/" row), and the same taken back.
  | { type: "block" | "noblock"; blockId: string; blockType: string; firstChild: boolean; picked: boolean }
  // A suggestion the edit started (a break in a line, blocks suggested away, a block turned on its own): rejected.
  | { type: "thread"; id: string }
  // The person's own suggested block turned within its suggestion.
  | { type: "turned"; from: string; to: string });

/** Typing and deleting group as a word typed does; anything else is a step of its own. */
export type SuggestingStepKind = "typing" | "deleting" | "other";

/** `at` is when it was asked for, none once taken back or made again, and `stepped` when that was; `over` is the edit over lines it is of. */
type Step = { blockId: string; ops: SuggestingOp[]; kind: SuggestingStepKind; at: number; stepped?: number; over?: string };

/** How long a pause in typing or deleting starts a new step, as the page's own undo groups typing. */
const GROUP_MS = 1000;
const LIMIT = 100;

/**
 * The person's suggestions in suggesting mode as undo steps: ⌘Z and ⌘⇧Z
 * take back and make again what was typed, deleted and formatted while
 * suggesting (typed words, a word suggested away and bold over a word each
 * go with one ⌘Z, and ⌘⇧Z suggests the typed words again; a line Enter
 * suggested goes with the next ⌘Z). Each step is taken back through the
 * suggestion route, as the
 * suggestion was made (`replay`), which answers with the step that makes it
 * again. A step holds its ops in the order they were done; undo and redo
 * each replay them last first, so ⌘⇧Z makes letters typed in a row again
 * first to last and leaves the caret after the last, as typing did. A step
 * that can't be taken back — a break or turn that grew a suggestion made
 * before it — ends the undo there (`barrier`).
 */
export class SuggestingHistory {
  private past: (Step | null)[] = [];
  private future: Step[] = [];

  constructor(private readonly replay: (blockId: string, ops: SuggestingOp[]) => Promise<SuggestingOp[] | null>) {}

  /** `at` is when the suggestion was asked for: steps group by the person's presses, not the route's answers. */
  record(blockId: string, ops: SuggestingOp[], kind: SuggestingStepKind, at = Date.now(), over?: string) {
    if (!ops.length) return;
    this.future = [];
    if (over) {
      // Each line of an edit over lines suggests its own part, all of them one step.
      const lines = ops.map(op => ({ ...op, in: blockId })), step = [...this.past].reverse().find(made => made?.over === over);
      if (step) step.ops.push(...lines); else this.past.push({ blockId, ops: lines, kind, at, over });
      return;
    }
    const last = this.past.at(-1), now = at;
    if (last && kind !== "other" && last.kind === kind && last.blockId === blockId && now - last.at < GROUP_MS) {
      last.ops.push(...ops);
      last.at = now;
      return;
    }
    this.past.push({ blockId, ops: [...ops], kind, at: now });
    if (this.past.length > LIMIT) this.past.shift();
  }

  /** A suggestion this undo can't take back: undo stops before it. */
  barrier() {
    this.future = [];
    if (this.past.at(-1) !== null) this.past.push(null);
  }

  /** When what ⌘Z (or ⌘⇧Z) takes next was last done, for the page's own changes to go in turn with it; none when there is none. */
  lastAt(forward: boolean) {
    const step = (forward ? this.future : this.past).at(-1);
    return step ? step.stepped ?? step.at : undefined;
  }

  /** Takes the last step back; false when there is none to take back. */
  undo() {
    const step = this.past.at(-1);
    if (!step) return false;
    this.past.pop();
    void this.replay(step.blockId, [...step.ops].reverse()).then(made => {
      // Held in the order the undo took them back: the redo, last first, goes in the order they were first done.
      if (made?.length) this.future.push({ ...step, ops: made, at: 0, stepped: Date.now() });
    });
    return true;
  }

  /** Makes the last step taken back again; false when there is none. */
  redo() {
    const step = this.future.pop();
    if (!step) return false;
    void this.replay(step.blockId, [...step.ops].reverse()).then(made => {
      if (made?.length) this.past.push({ ...step, ops: made, at: 0, stepped: Date.now() });
    });
    return true;
  }

  clear() {
    this.past = [];
    this.future = [];
  }
}
