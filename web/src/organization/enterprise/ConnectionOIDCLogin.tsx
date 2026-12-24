import { useState } from "react";
import { useTranslation } from "react-i18next";

import type { OIDCConfigurationInput, OIDCProvider, SSOConnection } from "@/enterpriseSAMLWire.generated";
import type { EnterpriseActionRunner } from "@/lib/enterpriseSettingsAdapter";
import type { Session } from "@/types";
import { AppSelect } from "@/components/AppSelect";
import { CopyableValue } from "@/components/settings/CopyableValue";
import local from "@/components/settings/SettingsRows.module.css";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { SwitchMark } from "@/components/Switch";
import { connectionOIDCApi } from "../connectionOIDCApi";
import { ConnectionOIDCDialog } from "./ConnectionOIDCDialog";
import { ConnectionOIDCTrial } from "./ConnectionOIDCTrial";
import { EnterpriseActionFeedback, type EnterpriseActionResult } from "./EnterpriseActionFeedback";
import { LoginSetupGuide } from "./ProviderSetupGuide";

/** The login's settings as the dialog edits them; the client's secret only when a new one was typed. */
function draftOf(provider: OIDCProvider | null): OIDCConfigurationInput {
  return {
    enabled: provider?.enabled ?? false, name: provider?.name, issuer: provider?.issuer ?? "", clientId: provider?.clientId ?? "",
    clientSecret: "", scopes: provider?.scopes, people: provider?.people, enforcement: provider?.enforcement,
    accountCreation: provider?.accountCreation,
  };
}

/**
 * An SSO connection's OpenID Connect login: the redirect URI its provider is
 * given, which holds from before the first save, what the provider gave, whom
 * it logs in, a try of it that logs no one in, and whom it is required of.
 * Each switch and choice saves at once, and what shows is what was saved. A
 * save sends only what it changes, so what another administrator changed
 * meanwhile stays. A login that takes whoever its provider vouches for is the
 * server administrators' alone to change (organization/enterprise_oidc_config.go).
 */
export function ConnectionOIDCLogin({ session, connection, administrator, hasDomains, busy, runAction, result }: {
  session: Session;
  connection: SSOConnection;
  administrator: boolean;
  /** A domain on the server's list, verified or not yet, is the connection's. */
  hasDomains: boolean;
  busy: string;
  runAction: EnterpriseActionRunner;
  result: EnterpriseActionResult;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "serverConsole"]);
  const provider = connection.oidc;
  const [editing, setEditing] = useState<OIDCConfigurationInput | null>(null);
  const held = provider?.people === "anyone" && !administrator;
  // Before the first save, whom it will log in, as the server chooses then (organization/enterprise_oidc_config.go oidcPeople).
  const people = provider?.people ?? (administrator && !hasDomains ? "anyone" : "domains");
  const locked = held || busy !== "";

  async function save(change: Partial<OIDCConfigurationInput>) {
    const saved = await runAction("oidc", (context) => connectionOIDCApi.save(session, connection.id, change, context.signal));
    return Boolean(saved);
  }

  // Turning it on asks for what the provider gave when none is saved; turning
  // it off also ends requiring it, which only holds while it is on.
  function setEnabled(enabled: boolean) {
    if (enabled && !provider?.secretConfigured) setEditing({ ...draftOf(provider), enabled: true });
    else void save(enabled ? { enabled } : { enabled, enforcement: "optional" });
  }

  async function setReturnAdded(added: boolean) {
    await runAction("oidc:return", (context) => connectionOIDCApi.setReturnAdded(session, connection.id, added, context.signal));
  }

  const earlier = provider?.registeredRedirectUri;
  return (
    <section className={styles.section} role="region" aria-label={t("ssoOidc.title")} data-oidc-section>
      <div className={styles.sectionTitle}>{t("ssoOidc.title")}</div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("ssoOidc.enable")}</strong>
          <span>{t(held ? "ssoOidc.administratorsOnly" : "ssoOidc.enableDescription")}</span>
          {held ? null : (
            <button type="button" className={local.rowButton} disabled={locked} data-oidc-edit onClick={() => setEditing(draftOf(provider))}>
              {t("ssoOidc.edit")}
            </button>
          )}
        </div>
        <button type="button" role="switch" aria-checked={provider?.enabled ?? false} aria-label={t("ssoOidc.enable")} disabled={locked}
          data-oidc-enabled onClick={() => setEnabled(!provider?.enabled)}>
          <SwitchMark on={provider?.enabled ?? false} />
        </button>
      </div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("enterpriseSamlValuesTitle")}</strong>
          <span>{t("serverConsole:providers.redirectHint")}</span>
        </div>
      </div>
      <dl className={local.values}>
        <dt>{t("serverConsole:providers.redirectUri")}</dt><dd data-oidc-redirect-uri><CopyableValue value={connection.oidcRedirectUri} /></dd>
        {provider ? <><dt>{t("serverConsole:providers.issuer")}</dt><dd><code>{provider.issuer}</code></dd></> : null}
      </dl>
      <LoginSetupGuide address={connection.oidcRedirectUri} />
      {earlier ? (
        <div className={local.moved} data-oidc-return-moved={provider?.redirectAdded ? "added" : "earlier"}>
          <p>{t(provider?.redirectAdded ? "serverConsole:providers.returnAdded" : "serverConsole:providers.returnMoved", { earlier })}</p>
          <button type="button" className={local.rowButton} disabled={busy !== ""} onClick={() => void setReturnAdded(!provider?.redirectAdded)}>
            {t(provider?.redirectAdded ? "serverConsole:providers.returnUndo" : "serverConsole:providers.returnAdd")}
          </button>
        </div>
      ) : null}
      {provider?.secretConfigured ? <ConnectionOIDCTrial key={`${connection.id}:${provider.revision}`} session={session} connectionId={connection.id} /> : null}
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("ssoOidc.people")}</strong>
          <span>{t(people === "domains" ? "ssoOidc.peopleDomainsDescription" : "ssoOidc.peopleAnyoneDescription")}</span>
        </div>
        <AppSelect aria-label={t("ssoOidc.people")} look="setting" menuWidth={280} value={people} data-oidc-people
          disabled={locked || !provider || !administrator}
          onChange={(event) => void save({ people: event.target.value as OIDCProvider["people"] })}>
          <option value="anyone">{t("ssoOidc.peopleAnyone")}</option>
          <option value="domains">{t("ssoOidc.peopleDomains")}</option>
        </AppSelect>
      </div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("enterpriseEnforcement")}</strong>
          <span>{t("ssoOidc.enforcementDescription")}</span>
        </div>
        <AppSelect aria-label={t("enterpriseEnforcement")} look="setting" menuWidth={280} value={provider?.enforcement ?? "optional"} data-oidc-enforcement
          disabled={locked || !provider?.enabled}
          onChange={(event) => void save({ enforcement: event.target.value as OIDCProvider["enforcement"] })}>
          <option value="optional">{t("enterpriseOptional")}</option>
          <option value="required_for_verified_domains">{t("ssoOidc.requiredDomains")}</option>
          <option value="required_for_all_members">{t("ssoOidc.requiredAll")}</option>
        </AppSelect>
      </div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("enterpriseAutoCreate")}</strong>
          <span>{t("ssoOidc.autoCreateDescription")}</span>
        </div>
        <button type="button" role="switch" aria-checked={provider?.accountCreation === "automatic"} aria-label={t("enterpriseAutoCreate")}
          disabled={locked || !provider?.enabled} data-oidc-account-creation
          onClick={() => void save({ accountCreation: provider?.accountCreation === "automatic" ? "off" : "automatic" })}>
          <SwitchMark on={provider?.accountCreation === "automatic"} />
        </button>
      </div>
      <EnterpriseActionFeedback result={editing ? { ...result, action: "" } : result} actions={["oidc"]} />
      {editing ? (
        <ConnectionOIDCDialog initial={editing} current={draftOf(provider)} secretKept={provider?.secretConfigured ?? false} connectionName={connection.name}
          button={people === "anyone"} busy={busy === "oidc"} result={result} onSave={save} onClose={() => setEditing(null)} />
      ) : null}
    </section>
  );
}
