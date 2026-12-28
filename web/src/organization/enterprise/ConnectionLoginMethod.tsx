import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";

import type { SSOConnection, SSOMethod } from "@/enterpriseSAMLWire.generated";
import type { EnterpriseActionRunner, EnterpriseIdentityService, EnterpriseIdentitySnapshot } from "@/lib/enterpriseSettingsAdapter";
import type { Session } from "@/types";
import { AppSelect } from "@/components/AppSelect";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { ConnectionOIDCLogin } from "./ConnectionOIDCLogin";
import { ConnectionSAMLLogin } from "./ConnectionSAMLLogin";
import type { EnterpriseActionResult } from "./EnterpriseActionFeedback";

/** The login a connection uses: the one that is on, else the one set up, else SAML. */
function methodOf(connection: SSOConnection): SSOMethod {
  if (connection.oidc?.enabled) return "oidc";
  if (connection.provider?.enabled) return "saml";
  return connection.oidc && !connection.provider ? "oidc" : "saml";
}

/**
 * How an SSO connection logs its people in: with SAML or with OpenID Connect,
 * one at a time. Choosing one shows its settings and changes nothing; turning
 * it on turns the other off and keeps what that one was set to. A server of
 * an earlier release knows SAML alone.
 */
export function ConnectionLoginMethod({ session, connection, administrator, ...shared }: {
  session: Session;
  connection: SSOConnection;
  /** The server's administrator, not only this connection's. */
  administrator: boolean;
  busy: string;
  canManageSecurity: boolean;
  organizationId: string;
  runAction: EnterpriseActionRunner;
  service: EnterpriseIdentityService;
  snapshot: EnterpriseIdentitySnapshot;
  result: EnterpriseActionResult;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const used = methodOf(connection);
  const [shown, setShown] = useState<SSOMethod>(used);
  useEffect(() => setShown(used), [connection.id, used]);
  if (connection.oidc === undefined) return <ConnectionSAMLLogin {...shared} />;
  const other = shown === "oidc" ? connection.provider?.enabled : connection.oidc?.enabled;
  return (
    <>
      <section className={styles.section} role="region" aria-label={t("ssoLogin.title")} data-connection-login={used} data-settings-part="saml">
        <div className={styles.sectionTitle}>{t("ssoLogin.title")}</div>
        <div className={styles.securityRow}>
          <div className={styles.securityInstruction}>
            <strong>{t("ssoLogin.method")}</strong>
            <span>{other ? t("ssoLogin.otherOn", { method: t(shown === "oidc" ? "ssoLogin.saml" : "ssoLogin.oidc") }) : t("ssoLogin.methodDescription")}</span>
          </div>
          <AppSelect aria-label={t("ssoLogin.method")} look="setting" menuWidth={240} value={shown} data-connection-login-method
            onChange={(event) => setShown(event.target.value as SSOMethod)}>
            <option value="saml">{t("ssoLogin.saml")}</option>
            <option value="oidc">{t("ssoLogin.oidc")}</option>
          </AppSelect>
        </div>
      </section>
      {shown === "oidc" ? (
        <ConnectionOIDCLogin session={session} connection={connection} administrator={administrator} hasDomains={shared.snapshot.saml.domains.length > 0} busy={shared.busy}
          runAction={shared.runAction} result={shared.result} />
      ) : <ConnectionSAMLLogin {...shared} />}
    </>
  );
}
