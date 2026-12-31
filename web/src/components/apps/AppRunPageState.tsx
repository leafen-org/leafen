import { useCallback, useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { LeafenApiError } from "@/apiErrors";
import { request } from "@/apiTransport";
import {
  appPlatformErrorCodes, appPlatformOperations, type AppRunHistory, type AppRunPage, type AppRunPageUndoInput, type AppRunPageUndone, type UsableApp,
} from "@/appPlatformWire.generated";
import { PageHistoryRevertLines, PageHistoryRevertWindow } from "@/components/PageHistoryRevertWindow";
import { FileText, ListIcon, Trash } from "@/icons/leafen";
import { commitNativePageMetadata } from "@/lib/nativePageMetadata";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import dialogStyles from "../admin/AdministratorApps.module.css";
import panelStyles from "../PageHistoryRestorePanel.module.css";
import revertStyles from "../PageHistoryRevertPanel.module.css";
import styles from "./AppRunHistoryDialog.module.css";

type RunPage = {
  session: Session;
  usable: Pick<UsableApp, "installId" | "tenancyKey">;
  /** The plugin's name, as its window has it. */
  name: string;
  run: AppRunHistory;
  page: AppRunPage;
};

const CLOSED = { trash: "appHost.did.inTrash", readOnly: "appHost.did.readOnly", locked: "appHost.did.locked" } as const;

/** Whether a run's page says here how it stands, or is undone here, rather than by its page's history. */
export function appRunPageHere(page: AppRunPage) {
  return Boolean(page.reverted || page.closed || page.made);
}

/**
 * A page a run changed that is undone already, that can't be here — it is in
 * the trash, locked, or its person may only view it —, or that the run made: undone,
 * that one goes to the trash, once its window said what goes with it, and
 * comes back from there with "실행 취소". `onStands` hears whether it is undone.
 */
export function AppRunPageState({ busy, onStands, ...of }: RunPage & { busy: boolean; onStands: (undone: boolean) => void }) {
  const { t } = useTranslation(["common", "updatesPanel"]);
  const { session, page } = of;
  const [asking, setAsking] = useState(false);
  const [undone, setUndone] = useState(false);
  const [bringing, setBringing] = useState(false);
  const [failed, setFailed] = useState("");
  const stands = (now: boolean) => { setUndone(now); onStands(now); };
  async function bringBack() {
    setBringing(true);
    setFailed("");
    try {
      await commitNativePageMetadata(session, await api.readPage(session, page.pageId), { inTrash: false });
      stands(false);
    } catch (failure) {
      setFailed(settingsErrorMessage(failure, t("appHost.did.revertFailed")));
    } finally {
      setBringing(false);
    }
  }
  const why = failed ? <AppRunFailed>{failed}</AppRunFailed> : null;
  if (undone) {
    return <>
      <span className={styles.done} role="status">{t("appHost.did.madeInTrash")}</span>
      <button type="button" className={dialogStyles.secondary} disabled={busy || bringing} data-app-run-revert-undo
        onClick={() => void bringBack()}>{t("updatesPanel:versions.undoRevert")}</button>
      {why}
    </>;
  }
  if (page.reverted) return <span className={styles.done} data-app-run-reverted>{t("appHost.did.reverted")}</span>;
  if (page.closed) {
    return <span className={styles.done} data-app-run-closed={page.closed}>{t(CLOSED[page.closed])}</span>;
  }
  return <>
    <button type="button" className={dialogStyles.secondary} disabled={busy} data-app-run-revert data-app-run-made
      onClick={() => setAsking(true)}>{t("appHost.did.revert")}</button>
    {why}
    {asking ? <AppRunMadePage {...of} onClose={() => setAsking(false)} onUndone={() => { setAsking(false); stands(true); }} /> : null}
  </>;
}

/** What undoing a page a run made asks about: the page goes to the trash with what is in it, by whom ever written. */
function AppRunMadePage({ session, usable, name, run, page, onClose, onUndone }: RunPage & { onClose: () => void; onUndone: () => void }) {
  const { t } = useTranslation(["common", "updatesPanel"]);
  const [counted, setCounted] = useState<AppRunPageUndone | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const path = `${appPlatformOperations.undoRunPage.path.replace("{installId}", encodeURIComponent(usable.installId))
    .replace("{runId}", encodeURIComponent(run.id)).replace("{pageId}", encodeURIComponent(page.pageId))}?${new URLSearchParams({ tenancy: usable.tenancyKey })}`;
  const send = useCallback((input: AppRunPageUndoInput) => request<AppRunPageUndone>(path, { method: "POST", body: JSON.stringify(input) }, session), [path, session]);
  const why = useCallback((failure: unknown) => settingsErrorMessage(failure, t("appHost.did.revertFailed")), [t]);
  useEffect(() => {
    let live = true;
    send({ dryRun: true }).then((now) => { if (live) setCounted(now); }, (failure) => { if (live) setError(why(failure)); });
    return () => { live = false; };
  }, [send, why]);
  async function undo() {
    if (!counted) return;
    setBusy(true);
    setError(null);
    try {
      await send({ changed: counted.changed });
      onUndone();
    } catch (failure) {
      const changed = failure instanceof LeafenApiError && failure.code === appPlatformErrorCodes.runPageChanged;
      const again = changed ? await send({ dryRun: true }).catch(() => null) : null;
      if (again) setCounted(again);
      setError(again ? t("updatesPanel:versions.revertCountedAgain") : why(failure));
      setBusy(false);
    }
  }
  return createPortal(
    <PageHistoryRevertWindow connection={name} compact busy={busy} ready={Boolean(counted)} error={error} onClose={onClose} onConfirm={() => void undo()}>
      <div aria-live="polite" aria-busy={!counted && !error}>
        <h3 className={`${panelStyles.historyRestoreHeading} ${panelStyles.historyRestoreHeadingFirst}`}>{t("updatesPanel:versions.revertItems.heading")}</h3>
        {counted ? <PageHistoryRevertLines kind="undone" lines={[
          { key: "page", icon: Trash, text: t("appHost.did.madeToTrash"), more: t("updatesPanel:versions.revertItems.rowsRemovedHint") },
          ...(counted.pages ? [{ key: "inside", icon: FileText, text: t("appHost.did.madeWithPages", { count: counted.pages }) }] : []),
          ...(counted.changed ? [{ key: "written", icon: ListIcon, text: t("appHost.did.madeWithChanges") }] : []),
        ]} /> : <p className={revertStyles.none}>{error ? "" : t("updatesPanel:versions.revertCounting")}</p>}
      </div>
    </PageHistoryRevertWindow>, document.body);
}

/** Why what was asked of a line couldn't be done, under that line. */
export function AppRunFailed({ children }: { children: string }) {
  return <span className={styles.failed} role="alert" data-app-run-failed>{children}</span>;
}
