// The app's own build files (its modules and styles under /assets/) that
// failed in this page, or came cut short, fetched anew past every cache by
// the one rule every app on the server keeps (shared-web/src/appFiles.ts):
// against the sizes the build lists in sw-precache.json, whose offline worker
// keeps only whole files (public/sw.js). A style sheet cut short is measured
// once the start has settled (startSettled.ts).
import {
  drawFailedStylesAgain,
  fetchFailedAppFilesAgain,
  listenForAppFiles,
  mendAppFilesRead,
  noteModuleFailure,
  watchCutAppFiles as watchCutFiles,
} from "../../../shared-web/src/appFiles";
import { whenStartSettled } from "./startSettled";

listenForAppFiles({ base: "/", list: "/sw-precache.json", workerKeepsWhole: true });

export { drawFailedStylesAgain, fetchFailedAppFilesAgain, mendAppFilesRead, noteModuleFailure };

/**
 * Once the start has settled, measures the build files a page read from the
 * browser's cache with no offline worker in charge, calling `cutStyle` when a
 * style sheet it drew with came cut short: the page shows without part of
 * its styles until it loads again.
 */
export function watchCutAppFiles(cutStyle: () => void): void {
  watchCutFiles(whenStartSettled, cutStyle);
}
