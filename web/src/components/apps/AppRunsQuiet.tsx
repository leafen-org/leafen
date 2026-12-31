import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppRunHistory, AppRunHistoryList } from "@/appPlatformWire.generated";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import dialogStyles from "../admin/AdministratorApps.module.css";
import styles from "./AppRunHistoryDialog.module.css";

/**
 * The runs that changed nothing, apart from those that may be undone: an app
 * that reads as its screen opens has a run for each time, and what a person
 * looks for was lost among them. Read once asked for, a window at a time.
 */
export function AppRunsQuiet({ disabled, list, head }: {
  disabled: boolean;
  list: (cursor: string) => Promise<AppRunHistoryList>;
  /** A run's name, when and from where, as the others are headed. */
  head: (run: AppRunHistory) => { name: string; when: string };
}) {
  const { t } = useTranslation("common");
  const [runs, setRuns] = useState<AppRunHistory[] | null>(null);
  const [next, setNext] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function read() {
    setBusy(true);
    setError("");
    try {
      const listed = await list(next);
      setRuns((current) => [...(current ?? []), ...listed.runs]);
      setNext(listed.nextCursor ?? "");
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("appHost.did.failed")));
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      {runs ? (
        <>
          <p className={styles.quietTitle}>{t("appHost.did.quietTitle")}</p>
          <ul className={`${styles.runs} ${styles.quiet}`} data-app-runs-quiet>
            {runs.map((run) => {
              const { name, when } = head(run);
              return <li key={run.id} data-app-run={run.id} data-status={run.status}><span className={styles.head}><strong>{name}</strong><span>{when}</span></span></li>;
            })}
          </ul>
        </>
      ) : null}
      {!runs || next ? (
        <button type="button" className={`${dialogStyles.secondary} ${dialogStyles.listMore}`} disabled={disabled || busy} data-app-runs-show-quiet
          onClick={() => void read()}>{t(runs ? "appHost.more" : "appHost.did.quietShow")}</button>
      ) : null}
      {error ? <div className={dialogStyles.error} role="alert">{error}</div> : null}
    </>
  );
}
