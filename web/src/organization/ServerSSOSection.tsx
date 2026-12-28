import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import type { SSOManagementSnapshot } from "@/enterpriseSAMLWire.generated";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import local from "@/components/settings/SettingsRows.module.css";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { Plus } from "@/icons/leafen";
import { useOptionalProductToast } from "@/lib/productToast";
import { onServerSettingsChanged, ownServerSettingsChangeJustMade } from "@/lib/serverSettingsEvents";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { ServerSSOSectionProps } from "@/lib/organizationModule";
import { ServerSSOCompanyGroups } from "./ServerSSOCompanyGroups";
import { ServerSSOConnection } from "./ServerSSOConnection";
import { ServerSSODomains } from "./ServerSSODomains";
import { ServerSSONameDialog } from "./ServerSSODialogs";
import { readSSOSnapshot, ssoConnectionsApi } from "./ssoConnectionsApi";
import { EmailListRefused } from "./ssoEmailListRefusal";

/**
 * The server management page's single sign-on section: sign-in is the
 * server's, one for every app. Its SSO connections, each with its SAML
 * settings, SCIM directory, company groups, managed people and
 * administrators; the server's one list of verified domains, each signing
 * in through one connection; the server's own company groups, which need no
 * connection; and what moving an organization's sign-in to the server
 * decided. The server's administrator keeps all of it, a
 * connection's administrators their connections. The parts a link opens the
 * page at — from "신원" domains, saml and scim, from the drive's console
 * groups — are named with data-settings-part (useSettingsPartReveal.ts).
 */
export function ServerSSOSection({ session, onOpenManagedPeople }: ServerSSOSectionProps) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const toast = useOptionalProductToast();
  const [snapshot, setSnapshot] = useState<SSOManagementSnapshot | null>(null);
  const [failed, setFailed] = useState("");
  const [reads, setReads] = useState(0);
  const [adding, setAdding] = useState(false);
  const [busy, setBusy] = useState("");

  // What the section shows, read again after each change; a change answers
  // with the piece it changed, the rest following from the server.
  const reread = useCallback(() => setReads((value) => value + 1), []);
  // So is it once the server's settings changed elsewhere — another
  // administrator, an agent, another tab — or the page comes back with what
  // it may have missed (lib/serverSettingsEvents.ts): an open dialog's
  // settings not changed in it show the new values, and a save keeps them
  // (2026-12-22: a dialog opened after another administrator's change showed
  // the button name read before it). A change made here a moment ago is
  // already read.
  useEffect(() => onServerSettingsChanged((missed) => {
    if (missed || !ownServerSettingsChangeJustMade()) reread();
  }), [reread]);
  useEffect(() => {
    const controller = new AbortController();
    readSSOSnapshot(session, controller.signal).then((next) => {
      setSnapshot(next);
      setFailed("");
    }, (error: unknown) => {
      if (!controller.signal.aborted) setFailed(settingsErrorMessage(error, t("serverSSO.readFailed")));
    });
    return () => controller.abort();
  }, [session, reads, t]);

  // Why it failed is said over the page, or by the open dialog that asked (say).
  const run = async (key: string, action: () => Promise<unknown>, say?: (failure: string) => void) => {
    setBusy(key);
    try {
      await action();
      reread();
      return true;
    } catch (error) {
      // A list refused for its lines is the administrators dialog's to point at.
      if (error instanceof EmailListRefused) throw error;
      (say ?? toast?.notify)?.(settingsErrorMessage(error, t("serverSSO.changeFailed")));
      return false;
    } finally {
      setBusy("");
    }
  };

  if (!snapshot) {
    return failed ? <ListNotice role="alert" onRetry={reread} data-server-sso-read-failed>{failed}</ListNotice>
      : <div className={styles.notice} data-tone="neutral" aria-busy="true">{t("serverSSO.reading")}</div>;
  }
  const names = new Map(snapshot.connections.map((connection) => [connection.id, connection.name]));
  return (
    <div data-server-sso>
      {snapshot.notices.length ? (
        <section className={styles.section} role="region" aria-label={t("serverSSO.noticesTitle")} data-server-sso-notices>
          <div className={styles.sectionTitle}>{t("serverSSO.noticesTitle")}</div>
          {snapshot.notices.map((notice) => (
            <div key={notice.id} className={styles.securityRow} data-server-sso-notice={notice.kind}>
              <div className={styles.securityInstruction}>
                <strong>{names.get(notice.connectionId) ?? ""}</strong>
                <span>{t(notice.kind === "domain_kept" ? "serverSSO.noticeKept" : "serverSSO.noticeDropped",
                  { domain: notice.domain, other: notice.otherName })}</span>
              </div>
              {snapshot.administrator ? (
                <button type="button" className={styles.secondaryButton} disabled={busy === `notice:${notice.id}`}
                  onClick={() => void run(`notice:${notice.id}`, () => ssoConnectionsApi.dismissNotice(session, notice.id))}>
                  {t("serverSSO.noticeDismiss")}
                </button>
              ) : null}
            </div>
          ))}
        </section>
      ) : null}
      {/* The section's name is its heading's alone: its first part opens on its lead line and the way to add one. */}
      <section className={styles.section} role="region" aria-label={t("serverSSO.connectionsLead")} data-server-sso-connections>
        <div className={styles.securityRow}>
          <div className={styles.securityInstruction}>
            <strong>{t("serverSSO.connectionsLead")}</strong>
            <span>{t("serverSSO.connectionsDescription")}</span>
          </div>
          {snapshot.administrator ? (
            <button type="button" className={local.addLink} data-server-sso-add onClick={() => setAdding(true)}>
              <Plus size="small" aria-hidden="true" />{t("serverSSO.addConnection")}
            </button>
          ) : null}
        </div>
        {snapshot.connections.length === 0 ? <p className={local.empty}>{t("serverSSO.noConnections")}</p> : null}
      </section>
      {snapshot.connections.map((connection) => (
        <ServerSSOConnection key={connection.id} session={session} connection={connection} domains={snapshot.domains}
          administrator={snapshot.administrator} busy={busy} run={run} reread={reread} onOpenManagedPeople={onOpenManagedPeople} />
      ))}
      <ServerSSODomains session={session} snapshot={snapshot} busy={busy} run={run} />
      {snapshot.administrator ? <ServerSSOCompanyGroups session={session} /> : null}
      {adding ? (
        <ServerSSONameDialog title={t("serverSSO.addConnection")} initial="" busy={busy === "add"}
          onClose={() => setAdding(false)}
          onSave={(name, say) => run("add", () => ssoConnectionsApi.create(session, name), say)} />
      ) : null}
    </div>
  );
}
