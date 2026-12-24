import type { TFunction } from "i18next";
import { formatFileSize } from "@/components/database/files";
import { plainDigitsText } from "@/components/database/numberFormat";

// What an app's run came to, in the words of whoever reads it: the jobs
// window's runs, and the webhooks' rows in both kinds of app's windows.

// What Leafen itself records of a failed run reads in the person's language;
// anything else is the app's or the runtime's own words, kept as they came.
/** Milliseconds as seconds to one decimal, at the mark the screen's numbers take ("12.3", "12,3"). */
export const secondsText = (ms: number) => plainDigitsText((ms / 1000).toFixed(1));

/** How long a run took, in the seconds people read past the first one. */
export function runDuration(ms: number, t: TFunction) {
  return ms < 1000 ? t("apps.jobs.duration", { ms }) : t("apps.jobs.durationSeconds", { seconds: secondsText(ms) });
}

// A failed run's record keeps a code (appRunFailure on the server); a
// refusal keeps the app's own reason. Records kept before the codes hold the
// worker's words, put the same way where known. No worker's text shows.
// context "plugin" names a page plugin where the words name what ran, as the plugins' windows do.
export function runFailure(error: string, t: TFunction, context?: "plugin") {
  const at = error.indexOf(":");
  const code = at < 0 ? error : error.slice(0, at);
  const detail = at < 0 ? "" : error.slice(at + 1);
  const limit = (text: string) => {
    const seconds = /^(\d+)s$/u.exec(text);
    return t("apps.jobs.failure.pastLimit", { limit: seconds ? t("apps.jobs.durationSeconds", { seconds: seconds[1] }) : text });
  };
  switch (code) {
    case "refused": return detail;
    case "past_limit": return limit(detail);
    case "busy": return t("apps.jobs.failure.busy", { context });
    case "server_restarted": return t("apps.jobs.failure.serverRestarted");
    case "output_too_large": return t("apps.jobs.failure.outputTooLarge", { count: Number(detail), bytes: detail });
    case "worker_stopped": return t("apps.jobs.failure.workerStopped", { context });
    case "module_too_large": return t("apps.jobs.failure.moduleTooLarge", { context, limit: formatFileSize(Number(detail)) });
    case "module_not_loaded": return t("apps.jobs.failure.moduleNotLoaded", { context });
  }
  const past = /^the call ran past (.+)$/u.exec(error);
  if (past) return limit(past[1]);
  if (error === "the app's workers are busy") return t("apps.jobs.failure.busy", { context });
  if (error === "the server restarted") return t("apps.jobs.failure.serverRestarted");
  const output = /^the output is larger than (\d+) bytes$/u.exec(error);
  if (output) return t("apps.jobs.failure.outputTooLarge", { count: Number(output[1]), bytes: output[1] });
  if (error.startsWith("the worker stopped")) return t("apps.jobs.failure.workerStopped", { context });
  return t("apps.jobs.failure.other", { context });
}
