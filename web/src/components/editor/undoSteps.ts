import { TEXT_UNDO_CAPTURE_MS } from "@/lib/blockTextEditing";

// How many steps a page's history keeps, and of them those that changed the page's graph, which its own history keeps as many of.
const MOST_STEPS = 1000, MOST_GRAPH_STEPS = 200;

/** Lets the oldest steps of a page's history go, past the most kept. */
export function forgetOldestSteps(steps: { graph: boolean }[]) {
  let graphs = steps.reduce((count, step) => count + (step.graph ? 1 : 0), 0);
  while (steps.length > MOST_STEPS || graphs > MOST_GRAPH_STEPS) if (steps.shift()!.graph) graphs -= 1;
}

/** One caption's or table cell's text changed as typed. */
export type NativeInputCapture = { key: string; from: number; to: number; time: number };

/** Whether a field's typed change goes on with the run before it: the same composition, or right where it left off and soon after the run's first. */
export function typedOn(run: { capture: NativeInputCapture; since: number }, next: NativeInputCapture, composed: boolean) {
  return next.key === run.capture.key && (composed || next.from === run.capture.to && next.time - run.since < TEXT_UNDO_CAPTURE_MS);
}
