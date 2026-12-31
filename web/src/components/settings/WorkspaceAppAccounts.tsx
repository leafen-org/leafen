import { Fragment, useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { confirmAction } from "@/components/ConfirmActionDialog";
import {
  appRegistrationOperations,
  type WorkspaceApp,
  type WorkspaceAppListResponse,
} from "@/appRegistrationWire.generated";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { useRowNotice } from "@/lib/useNoticeFor";
import type { Session, Workspace } from "@/types";
import table from "./DeveloperSettings.module.css";
import styles from "./SettingsItemRows.module.css";
import { AppSelect } from "@/components/AppSelect";
import { ListNotice, RowNotice } from "./SettingsRowNotice";
import { appSettingsRow } from "./WorkspaceAppRoleButton";
import { nameInitial } from "@/lib/nameInitial";

function appPath(path: string, workspaceId: string, appId = "") {
  return path.replace("{workspaceId}", encodeURIComponent(workspaceId)).replace("{appId}", encodeURIComponent(appId));
}

/** The workspace's apps listed with the session's members. */
export async function listWorkspaceApps(session: Session, workspaceId: string, signal?: AbortSignal) {
  const listed = await request<WorkspaceAppListResponse>(appPath(appRegistrationOperations.workspaceList.path, workspaceId),
    { method: appRegistrationOperations.workspaceList.method, signal }, session);
  return listed.apps;
}

/**
 * Apps installed in the workspace as their own accounts, under "설치됨": each
 * one's name, who added it and when, whether it is a member or a guest that
 * sees only the pages shared with it, and — for the workspace's owner —
 * changing that or disconnecting the app, which ends its connections. The
 * rows, and what they ask, are the other connections' (WorkspaceConnectionsSection).
 */
export function WorkspaceAppAccounts({ session, workspace, canManage, date, onCount }: {
  session: Session;
  workspace: Workspace;
  canManage: boolean;
  /** A day as the list's other rows say it. */
  date(value: number): string;
  /** Tells how many apps are installed, so an empty list says so only when none are. */
  onCount?: (count: number) => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [apps, setApps] = useState<WorkspaceApp[]>([]);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  // A change or removal that failed sits under its app's row until that row
  // reads otherwise or the next one starts.
  const [rowNotice, setRowNotice] = useRowNotice<string>((appId) => apps.find((app) => app.appId === appId)?.role);
  const load = useCallback(async () => {
    try {
      setApps(await listWorkspaceApps(session, workspace.id));
      setLoadError("");
    } catch (failure) {
      setLoadError(settingsErrorMessage(failure, t("appLoadFailed")));
    }
  }, [session, t, workspace.id]);
  useEffect(() => { void load(); }, [load]);
  useEffect(() => { onCount?.(apps.length); }, [apps.length, onCount]);
  if (apps.length === 0 && !loadError) return null;
  async function run(operation: { method: string; path: string }, app: WorkspaceApp, failed: string, body?: unknown) {
    setBusy(true);
    setRowNotice(app.appId, null);
    try {
      await request<void>(appPath(operation.path, workspace.id, app.appId), {
        method: operation.method, body: body === undefined ? undefined : JSON.stringify(body),
      }, session);
      await load();
    } catch (failure) {
      setRowNotice(app.appId, settingsErrorMessage(failure, failed));
    } finally {
      setBusy(false);
    }
  }
  async function disconnect(app: WorkspaceApp) {
    if (await confirmAction({ message: t("connectionDisconnectConfirm", { name: app.name }), detail: t("appWorkspaceRemoveConfirmDetail"),
      confirmLabel: t("connectionDisconnect"), danger: true })) {
      await run(appRegistrationOperations.workspaceRemove, app, t("connectionDisconnectFailed", { name: app.name }));
    }
  }
  const role = (app: WorkspaceApp) => app.role === "member" ? t("appAccountMember") : t("appAccountGuest");
  return (
    <div data-workspace-app-accounts>
      {apps.map((app) => (
        <Fragment key={app.appId}>
          <div className={styles.row} data-workspace-app={app.appId} data-settings-row={appSettingsRow(app.userId)}>
            <span className={styles.icon} aria-hidden="true">{nameInitial(app.name)}</span>
            <span className={styles.text}>
              <strong>{t("appAccountName", { name: app.name })}</strong>
              {/* What it reaches is the choice beside it, for one who has none, said here as the other rows say their pages. */}
              <span>{t("connectionAddedBy", { name: app.installedByName || t("auditUnknownPerson"), date: date(app.createdAt) })}{canManage ? null : ` · ${role(app)}`}</span>
            </span>
            <span className={styles.actions}>
              {canManage ? (
                <>
                  <AppSelect value={app.role} disabled={busy} aria-label={t("appAccountRole", { name: app.name })}
                    onChange={(event) => void run(appRegistrationOperations.workspaceUpdate, app, t("appFailed"), { role: event.target.value })}>
                    <option value="guest">{t("appAccountGuest")}</option>
                    <option value="member">{t("appAccountMember")}</option>
                  </AppSelect>
                  <button type="button" className={table.secondary} aria-label={t("connectionDisconnectNamed", { name: app.name })} disabled={busy}
                    data-workspace-app-remove onClick={() => void disconnect(app)}>{t("connectionDisconnect")}</button>
                </>
              ) : <span className={styles.badge}>{t("connectionInstalled")}</span>}
            </span>
          </div>
          <RowNotice text={rowNotice(app.appId)} />
        </Fragment>
      ))}
      {loadError ? <ListNotice role="alert" onRetry={() => { setLoadError(""); void load(); }} data-app-accounts-read-failed>{loadError}</ListNotice> : null}
    </div>
  );
}
