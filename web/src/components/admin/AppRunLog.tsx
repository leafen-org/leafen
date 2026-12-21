import { useState } from "react";
import { useTranslation } from "react-i18next";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { readAppRunLog } from "./administratorAppsApi";
import styles from "./AdministratorApps.module.css";
import logStyles from "./AppRunLog.module.css";
import type { AppRunLog as AppRunLogAnswer } from "@/appPlatformWire.generated";

/**
 * A run's log in the app's jobs, for the server's administrators: the lines
 * its worker wrote (leafen_log), read when asked for under the run's line
 * and kept as they came, the app maker's own words — and, under them, that
 * the log was cut where it reached the run's limit, so its end isn't read as
 * the run's last words. Shown only for a run that wrote any.
 */
export function AppRunLog({ session, installId, runId }: { session: Session; installId: string; runId: string }) {
  const { t } = useTranslation("serverConsole");
  const [open, setOpen] = useState(false);
  const [log, setLog] = useState<AppRunLogAnswer | null>(null);
  const [error, setError] = useState("");
  async function toggle() {
    const opening = !open;
    setOpen(opening);
    if (!opening || log !== null) return;
    setError("");
    try {
      setLog(await readAppRunLog(session, installId, runId));
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("apps.readFailed", { context: "plugin" })));
    }
  }
  return (
    <>
      <button type="button" className={logStyles.toggle} aria-expanded={open} data-app-run-log-toggle onClick={() => void toggle()}>
        {t(open ? "apps.jobs.hideLog" : "apps.jobs.showLog")}
      </button>
      {open && log !== null ? <pre className={logStyles.log} data-app-run-log>{log.logs.replace(/\n$/u, "")}</pre> : null}
      {open && log?.cut ? <span className={logStyles.cut} data-app-run-log-cut>{t("apps.jobs.logCut")}</span> : null}
      {open && error ? <span className={styles.runError} role="alert">{error}</span> : null}
    </>
  );
}
