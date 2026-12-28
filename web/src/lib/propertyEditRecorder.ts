import type { GraphProperty } from "@/contentGraph";
import type { RecordProperties } from "@/lib/propertyEditSteps";
import { TYPED_VALUE_MS, typingRun } from "@/lib/valueSteps";

/**
 * Edits of properties as steps of a page's ⌘Z, a table's and a row page's
 * opened away from its database alike: each as it is sent, edits to the same
 * properties in a row, as a name typed, being one step in one run of typing
 * (typingRun). `step` puts back what the step changed, or makes it again.
 */
export function propertyEditRecorder(history: {
  record(key: string, step: (forward: boolean) => Promise<boolean>): void;
  isLatest(key: string): boolean;
  drop(key: string): void;
  step(from: readonly GraphProperty[], to: readonly GraphProperty[]): Promise<boolean>;
}): RecordProperties {
  let last: { key: string; ids: string; at: number; run: number; before: readonly GraphProperty[]; after: readonly GraphProperty[] } | null = null;
  return (step) => {
    const ids = step.key.split("/")[1], run = typingRun(), held = last;
    if (held?.ids === ids && held.run === run && Date.now() - held.at < TYPED_VALUE_MS && history.isLatest(held.key)) {
      const { after } = held;
      held.after = step.after;
      held.at = Date.now();
      return () => { if (held.after === step.after) held.after = after; };
    }
    const kept = { key: step.key, ids, at: Date.now(), run, before: step.before, after: step.after };
    last = kept;
    history.record(step.key, (forward) => forward ? history.step(kept.before, kept.after) : history.step(kept.after, kept.before));
    return () => history.drop(step.key);
  };
}
