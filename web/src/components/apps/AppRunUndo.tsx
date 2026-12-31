import { useTranslation } from "react-i18next";
import type { AppRunHistory } from "@/appPlatformWire.generated";
import dialogStyles from "../admin/AdministratorApps.module.css";
import styles from "./AppRunHistoryDialog.module.css";

/**
 * The app's own undo of one of its runs, beside Leafen's of each page: what it
 * does with its button, or what came of it. A run is undone one way — once a
 * page of it was (`reverted`), the app isn't offered it.
 */
export function AppRunUndo({ run, reverted, busy, onUndo }: { run: AppRunHistory; reverted: boolean; busy: boolean; onUndo: () => void }) {
  const { t } = useTranslation("common");
  if (run.undone) {
    return (
      <span className={styles.undone} role="status" data-app-run-undone={run.undone}>{t(run.undone === "done" ? "appHost.did.undone"
        : run.undone === "running" ? "appHost.did.undoing" : "appHost.did.undonePartly")}</span>
    );
  }
  if (!run.undoAction || reverted) return null;
  return (
    <span className={styles.page}>
      <span className={styles.undoBody}>{t(run.pages.length ? "appHost.did.undoBody" : "appHost.did.undoBodyAlone")}</span>
      <button type="button" className={dialogStyles.secondary} disabled={busy} data-app-run-undo onClick={onUndo}>{t("appHost.did.undo")}</button>
    </span>
  );
}

/**
 * The runs as listed once one was undone by its app: the undo is a run
 * itself, first in the list with what it changed, and the runs already there
 * stand as the server has them now, with what was read of them further on.
 */
export function runsReadAgain(current: AppRunHistory[], listed: AppRunHistory[]) {
  const now = new Map(listed.map((run) => [run.id, run]));
  const known = new Set(current.map((run) => run.id));
  return [
    ...listed.filter((run) => !known.has(run.id)),
    ...current.map((run) => {
      const read = now.get(run.id);
      if (!read) return run;
      const reverted = new Map(read.pages.map((page) => [page.pageId, { reverted: page.reverted, closed: page.closed }]));
      return { ...run, status: read.status, undone: read.undone, undoAction: read.undoAction, undoInput: read.undoInput,
        pages: run.pages.map((page) => reverted.has(page.pageId) ? { ...page, ...reverted.get(page.pageId) } : page) };
    }),
  ];
}
