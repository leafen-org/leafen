import { type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";

import { AppSelect } from "@/components/AppSelect";
import { CopyableValue } from "@/components/settings/CopyableValue";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { WayTrans } from "@/lib/WayTrans";
import css from "./ssoDirectory.module.css";

/** One identity provider's steps, by their words' keys in ssoDirectory; fields go under the step they are filled in at. */
type ProviderSteps = {
  name: string;
  steps: readonly string[];
  /** The provider's own label of each field and its value: one of the guide's named values, or the text itself. */
  fields?: ReadonlyArray<readonly [label: string, value: string]>;
  fieldsAt?: string;
};

/**
 * How to set something up on the identity provider's side: pick the
 * provider, and its steps show in its admin console's own labels, with the
 * values that go in its fields.
 */
function ProviderSetupGuide({ title, description, providers, values, name }: {
  title: string;
  description: string;
  providers: Readonly<Record<string, ProviderSteps>>;
  values?: Readonly<Record<string, ReactNode>>;
  /** Which guide it is, for the steps' data attribute. */
  name: string;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [chosen, setChosen] = useState("");
  const provider = chosen ? providers[chosen] : undefined;
  return (
    <>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{title}</strong>
          <span>{description}</span>
        </div>
        <AppSelect aria-label={title} look="setting" value={chosen} data-provider-guide={name} onChange={(event) => setChosen(event.target.value)}>
          <option value="">{t("ssoDirectory.guideChoose")}</option>
          {Object.entries(providers).map(([key, each]) => <option key={key} value={key}>{each.name}</option>)}
        </AppSelect>
      </div>
      {provider ? (
        <ol className={css.steps} data-provider-guide-steps={`${name}-${chosen}`}>
          {provider.steps.map((step) => (
            <li key={step}>
              <WayTrans t={t} i18nKey={`ssoDirectory.${step}`} components={{ b: <strong /> }} />
              {step === provider.fieldsAt ? (
                <dl className={css.fields}>
                  {provider.fields?.map(([label, value]) => (
                    <div key={label} style={{ display: "contents" }}><dt>{label}</dt><dd>{values?.[value] ?? value}</dd></div>
                  ))}
                </dl>
              ) : null}
            </li>
          ))}
        </ol>
      ) : null}
    </>
  );
}

const loginProviders = {
  authentik: {
    name: "authentik",
    steps: ["authentikLoginMake", "authentikLoginFields", "authentikLoginCopy", "authentikLoginVerified"],
    fields: [["Authorization Flow", "default-provider-authorization-implicit-consent"], ["Redirect URIs/Origins", "address"]],
    fieldsAt: "authentikLoginFields",
  },
} as const;

/** Making the application people log in to Leafen with, for the connection's OpenID Connect login: the redirect URI shows where its field takes it. */
export function LoginSetupGuide({ address }: { address: string }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return <ProviderSetupGuide name="login" title={t("ssoDirectory.guideTitle")} description={t("ssoDirectory.guideDescription")} providers={loginProviders}
    values={{ address: <CopyableValue value={address} /> }} />;
}

const scimProviders = {
  authentik: {
    name: "authentik",
    steps: ["authentikMake", "authentikFields", "authentikAttach"],
    fields: [["URL", "address"], ["Token", "token"]],
    fieldsAt: "authentikFields",
  },
  okta: {
    name: "Okta",
    steps: ["oktaTurnOn", "oktaFields", "oktaToApp", "oktaGroups"],
    fields: [["SCIM connector base URL", "address"], ["Unique identifier field for users", "userName"],
      ["Supported provisioning actions", "Push New Users, Push Profile Updates, Push Groups"], ["Authentication Mode", "HTTP Header"],
      ["Authorization", "token"]],
    fieldsAt: "oktaFields",
  },
  entra: {
    name: "Microsoft Entra ID",
    steps: ["entraOpen", "entraFields", "entraAssign", "entraStart"],
    fields: [["Tenant URL", "address"], ["Secret Token", "token"]],
    fieldsAt: "entraFields",
  },
} as const;

/** Setting the connection's directory up over SCIM: the address to copy shows where its field takes it; the token is copied as it is made. */
export function ScimSetupGuide({ address }: { address: string }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  return <ProviderSetupGuide name="scim" title={t("ssoDirectory.guideTitle")} description={t("ssoDirectory.guideDescription")} providers={scimProviders}
    values={{ address: <CopyableValue value={address} />, token: t("ssoDirectory.guideToken") }} />;
}

const claimProviders = {
  authentik: { name: "authentik", steps: ["claimAuthentikScope"] },
  okta: {
    name: "Okta",
    steps: ["claimOktaFilter", "claimOktaScope"],
    fields: [["Group claim type", "Filter"], ["Group claims filter", "groups · Matches regex · .*"]],
    fieldsAt: "claimOktaFilter",
  },
  entra: { name: "Microsoft Entra ID", steps: ["claimEntraAdd", "claimEntraNames"] },
} as const;

/** Having the identity provider send a person's groups with their login, in the ID token or at userinfo. */
export function GroupsClaimGuide() {
  const { t } = useTranslation("workspaceSettingsDialog");
  return <ProviderSetupGuide name="groups-claim" title={t("ssoDirectory.claimGuideTitle")} description={t("ssoDirectory.claimGuideDescription")} providers={claimProviders} />;
}
