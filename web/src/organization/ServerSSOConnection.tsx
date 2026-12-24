import { useCallback, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import i18next from "i18next";

import type { ServerDomain, SSOConnection } from "@/enterpriseSAMLWire.generated";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { SettingsRowMenu } from "@/components/settings/SettingsRowMenu";
import type { EnterpriseActionRunner, EnterpriseOperationContext } from "@/lib/enterpriseSettingsAdapter";
import { errorField } from "@/lib/errorField";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { ConnectionLoginMethod } from "./enterprise/ConnectionLoginMethod";
import { EnterpriseScimProvisioning } from "./enterprise/EnterpriseScimProvisioning";
import type { EnterpriseActionResult } from "./enterprise/EnterpriseActionFeedback";
import { ManagedUserPolicies } from "./ManagedUserPolicies";
import { ServerSSOCompanyGroups } from "./ServerSSOCompanyGroups";
import { ServerSSOEmailsDialog, ServerSSONameDialog } from "./ServerSSODialogs";
import { connectionIdentitySnapshot, createConnectionIdentityService, ssoConnectionsApi } from "./ssoConnectionsApi";
import { joinSentences, listed } from "@/lib/sentenceGap";

type Run = (key: string, action: () => Promise<unknown>, say?: (failure: string) => void) => Promise<boolean>;

/**
 * One SSO connection: its name and what it holds (the server's administrator
 * renames it, chooses its administrators or deletes it), its SAML or OIDC
 * sign-in and SCIM directory, its company groups, and its managed people. It points
 * at no app's organization: each app lets the people it signs in join by
 * its own ways.
 */
export function ServerSSOConnection({ session, connection, domains, administrator, busy, run, reread, onOpenManagedPeople }: {
  session: Session;
  connection: SSOConnection;
  domains: ServerDomain[];
  administrator: boolean;
  busy: string;
  run: Run;
  reread: () => void;
  onOpenManagedPeople?: (connectionId: string) => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [renaming, setRenaming] = useState(false);
  const [choosing, setChoosing] = useState(false);
  // The SAML and SCIM settings' own saves, as the identity settings run them.
  const [identityBusy, setIdentityBusy] = useState("");
  const [result, setResult] = useState<EnterpriseActionResult>({ action: "", error: "" });
  const [reads, setReads] = useState(0);
  const service = useMemo(() => createConnectionIdentityService(session), [session]);
  const snapshot = useMemo(() => connectionIdentitySnapshot(connection, domains, reads), [connection, domains, reads]);
  const controller = useRef<AbortController | null>(null);
  const runAction = useCallback<EnterpriseActionRunner>(async <T,>(key: string,
    operation: (context: EnterpriseOperationContext) => Promise<T>) => {
    controller.current?.abort();
    controller.current = new AbortController();
    const context: EnterpriseOperationContext = {
      sessionIdentity: session.user.id, organizationId: connection.id, requestGeneration: reads,
      snapshotIdentity: snapshot.snapshotIdentity, signal: controller.current.signal,
    };
    setIdentityBusy(key);
    setResult({ action: key, error: "" });
    try {
      const answer = await operation(context);
      setReads((value) => value + 1);
      reread();
      return answer;
    } catch (error) {
      if (error instanceof Error && error.name === "AbortError") return undefined;
      const code = errorField(error, "code");
      setResult({ action: key, error: settingsErrorMessage(error, i18next.t("settingsErrors:requestFailed")),
        code: typeof code === "string" ? code : undefined });
      return undefined;
    } finally {
      setIdentityBusy("");
    }
  }, [connection.id, reads, reread, session.user.id, snapshot.snapshotIdentity]);

  const remove = async () => {
    const alone = connection.accountsByItAlone;
    if (!await confirmAction({ message: t("serverSSO.removeConfirm", { name: connection.name }),
      detail: joinSentences([t("serverSSO.removeConfirmDetail"), alone > 0 ? t("serverSSO.removeConfirmAlone", { count: alone }) : ""]), confirmLabel: t("remove"), danger: true })) return;
    await run(`remove:${connection.id}`, () => ssoConnectionsApi.remove(session, connection.id));
  };
  const shared = { busy: identityBusy, result, runAction, service, snapshot, organizationId: connection.id, canManageSecurity: true };
  return (
    <>
      <section className={styles.section} role="region" aria-label={connection.name} data-server-sso-connection={connection.id}>
        <div className={styles.sectionTitle}>{connection.name}</div>
        <div className={styles.securityRow}>
          <div className={styles.securityInstruction}>
            <strong>{t("serverSSO.connectionTitle")}</strong>
            <span>{t("serverSSO.connectionSummary", {
              domains: domains.filter((domain) => domain.connectionId === connection.id).length,
              people: connection.managedPeople, groups: connection.companyGroups,
            })}</span>
          </div>
          {administrator ? (
            <SettingsRowMenu label={t("organizationMemberMenu", { name: connection.name })} data={{ "data-server-sso-connection-menu": connection.id }} rows={[
              { key: "rename", label: t("serverSSO.rename"), run: () => setRenaming(true) },
              { key: "administrators", label: t("serverSSO.administratorsEdit"), run: () => setChoosing(true) },
              { key: "remove", label: t("serverSSO.remove"), danger: true, disabled: busy === `remove:${connection.id}`, run: () => void remove() },
            ]} />
          ) : null}
        </div>
        <div className={styles.securityRow}>
          <div className={styles.securityInstruction}>
            <strong>{t("serverSSO.administratorsTitle")}</strong>
            <span>{connection.administrators.length
              ? listed(connection.administrators.map((person) => person.name ? `${person.name} · ${person.email}` : person.email))
              : t("serverSSO.noAdministrators")}</span>
          </div>
        </div>
        {onOpenManagedPeople ? (
          <div className={styles.securityRow}>
            <div className={styles.securityInstruction}>
              <strong>{t("serverSSO.managedPeopleTitle")}</strong>
              <span>{t("serverSSO.managedPeopleDescription", { count: connection.managedPeople })}</span>
            </div>
            <button type="button" className={styles.secondaryButton} data-server-sso-managed={connection.id}
              onClick={() => onOpenManagedPeople(connection.id)}>{t("serverSSO.openManaged")}</button>
          </div>
        ) : null}
      </section>
      <ConnectionLoginMethod session={session} connection={connection} administrator={administrator} {...shared} />
      <EnterpriseScimProvisioning {...shared} serviceAddress={connection.oidcRedirectUri}
        reread={() => { setReads((value) => value + 1); reread(); }} />
      <ServerSSOCompanyGroups session={session} connection={connection} reread={reread} />
      <section className={styles.section} role="region" aria-label={t("serverSSO.policiesTitle")} data-server-sso-policies={connection.id}>
        <div className={styles.sectionTitle}>{t("serverSSO.policiesTitle")}</div>
        <ManagedUserPolicies session={session} connectionId={connection.id} />
      </section>
      {renaming ? (
        <ServerSSONameDialog title={t("serverSSO.rename")} initial={connection.name} busy={busy === `rename:${connection.id}`}
          onClose={() => setRenaming(false)}
          onSave={(name, say) => run(`rename:${connection.id}`, () => ssoConnectionsApi.rename(session, connection.id, name), say)} />
      ) : null}
      {choosing ? (
        <ServerSSOEmailsDialog title={t("serverSSO.administratorsEdit")} note={t("serverSSO.administratorsDescription")}
          initial={connection.administrators.map((person) => person.email)} busy={busy === `administrators:${connection.id}`}
          onClose={() => setChoosing(false)}
          onSave={(change, say) => run(`administrators:${connection.id}`, () => ssoConnectionsApi.setAdministrators(session, connection.id, change), say)} />
      ) : null}
    </>
  );
}
