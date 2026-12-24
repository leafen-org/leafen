import { TEXT_UNDO_CAPTURE_MS, type blockTextUndoManager } from "@/lib/blockTextEditing";

export type TextStackItem = ReturnType<typeof blockTextUndoManager>["undoStack"][number];

/** One step of a page's history: what one ⌘Z takes back. */
export type UndoStep<Selection> = {
  graph: boolean;
  texts: TextStackItem[];
  before?: Selection;
  after?: Selection;
  metadataStep?(forward: boolean): void;
  commandId?: object | string;
  commandStep?(forward: boolean): Promise<boolean>;
  /** Its command's step shows what it does as it is taken: it lands at once (recordShownNativeEditorCommand). */
  shown?: boolean;
  /** When it was done, or last taken back or done again (performance.now()). */
  at?: number;
};

// How many steps a page's history keeps, and of them those that changed the page's graph, which its own history keeps as many of.
const MOST_STEPS = 1000, MOST_GRAPH_STEPS = 200;

/** Lets the oldest steps of a page's history go, past the most kept. */
export function forgetOldestSteps(steps: { graph: boolean }[]) {
  let graphs = steps.reduce((count, step) => count + (step.graph ? 1 : 0), 0);
  while (steps.length > MOST_STEPS || graphs > MOST_GRAPH_STEPS) if (steps.shift()!.graph) graphs -= 1;
}

/** Puts a step where it stands now, at this moment: of the pages open at once, the latest is the next one taken (pageUndoingNext). */
export function putStep<Step extends { at?: number }>(into: Step[], step: Step) {
  step.at = performance.now();
  into.push(step);
}

/** One caption's or table cell's text changed as typed. */
export type NativeInputCapture = { key: string; from: number; to: number; time: number };

/** Whether a field's typed change goes on with the run before it: the same composition, or right where it left off and soon after the run's first. */
export function typedOn(run: { capture: NativeInputCapture; since: number }, next: NativeInputCapture, composed: boolean) {
  return next.key === run.capture.key && (composed || next.from === run.capture.to && next.time - run.since < TEXT_UNDO_CAPTURE_MS);
}
