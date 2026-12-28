import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import type { SCIMConfiguration } from "@/enterpriseSCIMWire.generated";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { CopyableValue } from "@/components/settings/CopyableValue";
import local from "@/components/settings/SettingsRows.module.css";
import { SettingsRowMenu } from "@/components/settings/SettingsRowMenu";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { SwitchMark } from "@/components/Switch";
import { Plus } from "@/icons/leafen";
import { displayDateTime } from "@/lib/displayDate";
import type { EnterpriseActionRunner, EnterpriseIdentityService, EnterpriseIdentitySnapshot } from "@/lib/enterpriseSettingsAdapter";
import { serverUrl } from "@/lib/serverOrigin";
import { DirectoryProblems } from "./DirectoryProblems";
import { EnterpriseActionFeedback, type EnterpriseActionResult } from "./EnterpriseActionFeedback";
import { ScimTokenDialog } from "./EnterpriseIdentityDialogs";
import { ScimSetupGuide } from "./ProviderSetupGuide";
import css from "./ssoDirectory.module.css";

/**
 * A connection's SCIM directory: whether it is on, the address and tokens its
 * identity provider takes with each provider's own steps, and whether it
 * works — when it last asked, whom and which groups it sent, and what of late
 * was refused and why.
 */
export function EnterpriseScimProvisioning({ busy, canManageSecurity, runAction, service, snapshot, result, serviceAddress, reread }: {
  busy: string;
  canManageSecurity: boolean;
  runAction: EnterpriseActionRunner;
  service: EnterpriseIdentityService;
  snapshot: EnterpriseIdentitySnapshot;
  result: EnterpriseActionResult;
  /** An address of the server's outward origin, which the identity provider reaches it at. */
  serviceAddress: string;
  /** Reads the connection again, to see what the directory sent since. */
  reread: () => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [creatingToken, setCreatingToken] = useState(false);
  const [scim, setScim] = useState<SCIMConfiguration>(snapshot.scim);
  useEffect(() => setScim(snapshot.scim), [snapshot, snapshot.snapshotIdentity]);

  // The address given to the identity provider is the server's outward one,
  // which the server says; this window's address only without it.
  const path = "/api/leafen/v1/scim/v2";
  const origin = /^https?:\/\/[^/]+/u.exec(serviceAddress)?.[0];
  const endpoint = origin ? origin + path : typeof window === "undefined" ? path : serverUrl(path);

  async function saveScim(enabled: boolean) {
    const next = await runAction("scim", (context) => service.updateSCIM(context, {
      enabled,
      provisioningMode: "scim_v2",
      deprovisionAction: "deactivate",
    }));
    if (next) setScim(next);
  }

  async function createToken(label: string) {
    const next = await runAction("token:create", (context) => service.createSCIMToken(context, {
      label: label || t("enterpriseDefaultTokenLabel"),
    }));
    if (!next) return null;
    setScim(next.configuration);
    return next.token.token;
  }

  async function revokeToken(id: string, label: string) {
    // Ending a token's sync at once asks first, as removing a member does.
    if (!await confirmAction({ message: t("tokenRevokeConfirm", { name: label }), detail: t("tokenRevokeConfirmDetail"),
      confirmLabel: t("enterpriseRevoke"), danger: true })) return;
    const next = await runAction(`token:${id}`, (context) => service.revokeSCIMToken(context, id));
    if (next) setScim(next);
  }

  const { check } = scim;
  return (
    <section className={styles.section} role="region" aria-label={t("enterpriseScimTitle")} data-scim-section data-settings-part="scim">
      <div className={styles.sectionTitle}>{t("enterpriseScimTitle")}</div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("enterpriseEnableScim")}</strong>
          <span>{t("enterpriseScimDescription")}</span>
        </div>
        <button type="button" role="switch" aria-checked={scim.enabled} aria-label={t("enterpriseEnableScim")}
          disabled={!canManageSecurity || busy === "scim"} data-scim-enabled onClick={() => void saveScim(!scim.enabled)}>
          <SwitchMark on={scim.enabled} />
        </button>
      </div>
      <dl className={local.values}>
        <dt>{t("enterpriseScimEndpoint")}</dt><dd><CopyableValue value={endpoint} /></dd>
      </dl>
      <ScimSetupGuide address={endpoint} />
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("enterpriseScimTokensTitle")}</strong>
          <span>{t("enterpriseScimTokensDescription")}</span>
        </div>
        {canManageSecurity ? (
          <button type="button" className={local.addLink} disabled={!scim.enabled} data-scim-token-add onClick={() => setCreatingToken(true)}>
            <Plus size="small" aria-hidden="true" />{t("enterpriseCreateToken")}
          </button>
        ) : null}
      </div>
      <table className={local.table}>
        <thead>
          <tr><th>{t("enterpriseTokenLabel")}</th><th>{t("enterpriseTokenUsedColumn")}</th><th aria-label={t("domainActionsColumn")} /></tr>
        </thead>
        <tbody>
          {scim.tokens.length ? scim.tokens.map((token) => (
            <tr key={token.id}>
              <td><strong>{token.label}</strong></td>
              <td>
                {token.lastUsedAt > 0 ? displayDateTime(token.lastUsedAt) : t("enterpriseNeverUsed")}
              </td>
              <td className={local.actions}>
                {canManageSecurity && token.status === "active" ? (
                  <SettingsRowMenu label={t("organizationMemberMenu", { name: token.label })} data={{ "data-scim-token-menu": token.id }} rows={[
                    { key: "revoke", label: t("enterpriseRevoke"), danger: true, disabled: busy === `token:${token.id}`,
                      run: () => void revokeToken(token.id, token.label) },
                  ]} />
                ) : token.status === "revoked" ? t("tokenStatusRevoked") : token.status === "expired" ? t("tokenStatusExpired") : token.status}
              </td>
            </tr>
          )) : <tr><td colSpan={3} className={local.empty}>{t("enterpriseScimNoTokens")}</td></tr>}
        </tbody>
      </table>
      <div className={styles.securityRow} data-scim-check>
        <div className={styles.securityInstruction}>
          <strong>{t("ssoDirectory.checkTitle")}</strong>
          <span className={css.check}>
            <span data-scim-check-received>{check.lastReceivedAt > 0
              ? t("ssoDirectory.lastReceived", { time: displayDateTime(check.lastReceivedAt) }) : t("ssoDirectory.nothingReceived")}</span>
            <span>{t("ssoDirectory.people", { count: check.people })}</span>
            {check.peopleOff ? <span>{t("ssoDirectory.peopleOff", { count: check.peopleOff })}</span> : null}
            <span>{t("ssoDirectory.groups", { count: check.groups })}</span>
          </span>
        </div>
        <button type="button" className={styles.secondaryButton} data-scim-check-again onClick={reread}>{t("ssoDirectory.checkAgain")}</button>
      </div>
      <DirectoryProblems problems={check.problems} />
      <EnterpriseActionFeedback result={creatingToken ? { ...result, action: "" } : result} actions={["scim", "token:"]} />
      {creatingToken ? (
        <ScimTokenDialog busy={busy === "token:create"} result={result} onCreate={createToken} onClose={() => setCreatingToken(false)} />
      ) : null}
    </section>
  );
}
