import { Extension } from "@tiptap/core";
import { closeHistory } from "@tiptap/pm/history";
import { Plugin, PluginKey, type Transaction } from "@tiptap/pm/state";
import { TEXT_UNDO_CAPTURE_MS } from "@/lib/blockTextEditing";

type Run = { since: number; composition?: number };
const typedRun = new PluginKey<Run>("nativeFieldTypedRuns");
const noRun: Run = { since: 0 };

/**
 * A field's typing — a title, a cell's text — goes back a run at a time, as the body's does (blockTextUndoManager):
 * what is typed TEXT_UNDO_CAPTURE_MS after a run's first key starts a step of its own, where the field's history
 * counts from the last key and took a title typed without a pause back whole. A composition is never cut in two.
 */
export const FieldTypedRuns = Extension.create({
  name: "nativeFieldTypedRuns",
  addProseMirrorPlugins() {
    // Counted as they start (typingOverLines).
    let compositions = 0;
    const compositionOf = (transaction: Transaction) => transaction.getMeta("composition") === undefined ? undefined : compositions;
    const starts = (run: Run, transaction: Transaction) => {
      const composition = compositionOf(transaction);
      return !transaction.getMeta("appendedTransaction") && transaction.time - run.since >= TEXT_UNDO_CAPTURE_MS
        && !(composition !== undefined && composition === run.composition);
    };
    return [new Plugin<Run>({
      key: typedRun,
      props: { handleDOMEvents: { compositionstart: () => { compositions += 1; return false; } } },
      filterTransaction(transaction, state) {
        const run = typedRun.getState(state);
        if (run && transaction.docChanged && transaction.getMeta("addToHistory") !== false && starts(run, transaction)) closeHistory(transaction);
        return true;
      },
      state: {
        init: () => noRun,
        apply(transaction, run) {
          if (!transaction.docChanged || transaction.getMeta("addToHistory") === false) return run;
          // A step taken back or done again ends the run.
          if (transaction.getMeta("history$")) return noRun;
          return { since: starts(run, transaction) ? transaction.time : run.since, composition: compositionOf(transaction) };
        },
      },
    })];
  },
});
