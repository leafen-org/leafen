import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { AdministratorSettings } from "../../administratorWire.generated";
import type { Session } from "../../types";
import { AdministratorProviderRedirect } from "./AdministratorProviderRedirect";
import { SettingField, SettingSwitch } from "./AdministratorSettingRows";
import type { EarlierOIDC, ProviderField } from "./AdministratorSignInSettings";
import styles from "./AdministratorSettingsPage.module.css";
import { typedValues } from "../../../../shared-web/src/typedValues";

/**
 * The generic OIDC login where the server still keeps it in its settings: the
 * app's window meets servers of an earlier release (lib/earlierServer.ts),
 * which have no OIDC on their SSO connections and say no connection of it.
 */
export function AdministratorEarlierOIDC({ session, settings, oidc, busy, errorOf, issuerError, onOIDC, onProviderReturn }: {
  session: Session;
  settings: AdministratorSettings;
  oidc: EarlierOIDC;
  busy: boolean;
  errorOf(field: ProviderField): string;
  issuerError: string;
  onOIDC(change: Partial<EarlierOIDC>): void;
  onProviderReturn(settings: AdministratorSettings): void;
}) {
  const { t } = useTranslation("serverConsole");
  // The scopes as typed, a space after the last one too, while they say the settings' own.
  const [typed, setTyped] = useState("");
  const kept = oidc.scopes.join(" ");
  return (
    <section className={styles.section} aria-labelledby="administrator-oidc-title" data-administrator-provider="oidc">
      <div id="administrator-oidc-title" className={styles.sectionTitle}>{t("providers.genericOidc")}</div>
      <div className={styles.settingRows}>
        <SettingSwitch title={t("providers.useOidc")} on={oidc.enabled} disabled={busy} onChange={(enabled) => onOIDC({ enabled })} />
        {oidc.enabled ? (
          <>
            <AdministratorProviderRedirect uri={settings.providers.oidc.redirectUri} earlier={settings.providers.oidc.registeredRedirectUri}
              added={settings.providers.oidc.redirectAdded} provider="oidc" session={session} onSettings={onProviderReturn} />
            <SettingField title={t("providers.displayName")} error={errorOf("oidcName")}>
              <input value={oidc.name} onChange={(event) => onOIDC({ name: event.target.value })} disabled={busy} />
            </SettingField>
            <SettingField title={t("providers.issuer")} error={issuerError}>
              <input type="url" value={oidc.issuer} placeholder="https://login.example.com" onChange={(event) => onOIDC({ issuer: event.target.value })} disabled={busy} />
            </SettingField>
            <SettingField title={t("providers.clientId")} error={errorOf("oidcClientId")}>
              <input value={oidc.clientId} onChange={(event) => onOIDC({ clientId: event.target.value })} disabled={busy} />
            </SettingField>
            <SettingField title={t("providers.clientSecret")} error={errorOf("oidcSecret")}>
              <input type="password" autoComplete="new-password" value={oidc.clientSecret ?? ""} placeholder={settings.providers.oidc.secretConfigured ? t("providers.secretSet") : ""}
                onChange={(event) => onOIDC({ clientSecret: event.target.value, clearSecret: false })} disabled={busy} />
            </SettingField>
            <SettingField title={t("providers.scopes")} error={errorOf("oidcScopes")}>
              <input value={typedValues(typed, "spaces").join(" ") === kept ? typed : kept} disabled={busy}
                onChange={(event) => { setTyped(event.target.value); onOIDC({ scopes: typedValues(event.target.value, "spaces") }); }} />
            </SettingField>
          </>
        ) : settings.providers.oidc.secretConfigured ? (
          <SettingSwitch title={t("providers.clearSecret")} on={oidc.clearSecret} disabled={busy} onChange={(clearSecret) => onOIDC({ clearSecret, clientSecret: null })} />
        ) : null}
      </div>
    </section>
  );
}
