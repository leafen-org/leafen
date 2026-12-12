export {
  appendYgoRecoveryUpdate,
  forgetYgoRecoveryPage,
  listYgoRecoveryLocalEdits,
} from "./lib/ygoRecoveryLog";
export { compactYgoRecoveryUpdates } from "./lib/ygoRecoveryCompaction";
export { sealYgoRecoveryInClear } from "./lib/ygoRecoveryCarry";
// A page's copy is read with the text written down as the page last went put in it first.
export { hearPageTextLeft, replayYgoRecoveryUpdates, writeDownPageText } from "./lib/pageTextLeaving";
