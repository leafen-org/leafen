export {
  appendYgoRecoveryUpdate,
  compactYgoRecoveryUpdates,
  forgetYgoRecoveryPage,
  listYgoRecoveryLocalEdits,
} from "./lib/ygoRecoveryLog";
// A page's copy is read with the text written down as the page last went put in it first.
export { hearPageTextLeft, replayYgoRecoveryUpdates, writeDownPageText } from "./lib/pageTextLeaving";
