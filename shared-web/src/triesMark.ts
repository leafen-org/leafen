// The mark of a server apps are tried on (`leafen serve --try-apps`), on the
// windows that bring their own pages: the desktop and the phone app's. Every
// page such a server answers itself has it already (internal/app
// try_apps_mark.go); these ask the server for its public settings as they
// start, which say so (triesApps), and draw the very same mark, the server's
// own script, which is there once however often it is asked for.
import { serverOrigin } from "./serverOrigin";

const mark = import.meta.glob("../../internal/platform/try_mark.js");

/** Draws the mark where the server's public settings say apps are tried on it. */
export function markTries(config: unknown): void {
  if (!config || typeof config !== "object" || (config as { triesApps?: unknown }).triesApps !== true) return;
  document.documentElement.dataset.triesApps = serverOrigin();
  for (const draw of Object.values(mark)) void draw().catch(() => undefined);
}
