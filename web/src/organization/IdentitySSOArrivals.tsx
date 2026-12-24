import { useState } from "react";
import { useTranslation } from "react-i18next";
import i18next from "i18next";

import type { ServerSignInState } from "@/enterpriseSAMLWire.generated";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import local from "@/components/settings/SettingsRows.module.css";
import { SettingsRowMenu } from "@/components/settings/SettingsRowMenu";
import { ArrowDown } from "@/icons/leafen";
import { displayDate } from "@/lib/displayDate";
import { useOptionalProductToast } from "@/lib/productToast";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { serverSignInApi } from "./ssoConnectionsApi";
import { ownWords } from "@/lib/textDirection";

/**
 * "신원"'s place of 계정 자동 생성, which is the documents' own: the
 * organization's workspaces, with the one each verified domain's newcomers
 * land in — someone the server first signs in with single sign-on, or whom
 * an SSO connection's directory sends, becomes its member. Its identity
 * administrators choose the workspace from a row's menu, for a domain whose
 * sign-in is the organization's or theirs to keep (canNameArrival), and stop
 * any the organization names; a domain with none leaves its newcomers to be
 * invited.
 */
export function IdentitySSOArrivals({ session, workspaceId, state, onChanged }: {
  session: Session;
  workspaceId: string;
  state: ServerSignInState;
  onChanged: (next: ServerSignInState) => void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const toast = useOptionalProductToast();
  const [busy, setBusy] = useState("");
  const landing = new Map(state.arrivals.map((arrival) => [arrival.domain, arrival.workspaceId]));
  const namable = new Set(state.domains.filter((domain) => domain.canNameArrival).map((domain) => domain.domain));
  const domains = state.domains.map((domain) => domain.domain).filter((domain) => namable.has(domain) || landing.has(domain));
  const set = async (domain: string, target: string) => {
    setBusy(domain);
    try {
      onChanged(await serverSignInApi.setArrival(session, workspaceId, domain, target));
    } catch (error) {
      toast?.notify(settingsErrorMessage(error, i18next.t("settingsErrors:requestFailed")));
    } finally {
      setBusy("");
    }
  };
  // One domain reads as before, a tag and its menu row with no domain named.
  const named = (key: string, domain: string) => (domains.length > 1 ? t(`${key}Domain`, { domain }) : t(key));
  return (
    <div className={local.dimmable} data-identity-sso-arrivals>
      <div className={styles.securityInstruction} data-saml-linked-workspaces>
        <strong>{t("enterpriseLinkedWorkspace")}</strong>
        <span>{t("identityServerSignIn.arrivalsDescription")}</span>
      </div>
      {domains.length === 0 ? (
        <p className={local.empty}>{t(state.domains.length ? "identityServerSignIn.arrivalsNotYours" : "identityServerSignIn.arrivalsNoDomains")}</p>
      ) : null}
      <table className={`${local.table} ${local.linkedTable}`}>
        <thead>
          <tr>
            <th aria-sort="ascending">
              <span className={local.sorted}>{t("enterpriseLinkedColumnName")}<ArrowDown pixels={12} aria-hidden="true" /></span>
            </th>
            <th>{t("enterpriseLinkedColumnMembers")}</th>
            <th>{t("enterpriseLinkedColumnCreated")}</th>
            <th aria-label={t("domainActionsColumn")} />
          </tr>
        </thead>
        <tbody>
          {state.workspaces.map((workspace) => {
            const here = domains.filter((domain) => landing.get(domain) === workspace.id);
            const rows = domains.flatMap((domain) => here.includes(domain)
              ? [{ key: `stop:${domain}`, label: named("identityServerSignIn.arrivalsStop", domain), disabled: busy !== "",
                run: () => void set(domain, "") }]
              : namable.has(domain) ? [{ key: `here:${domain}`, label: named("enterpriseLinkedNewAccountsHere", domain), disabled: busy !== "",
                run: () => void set(domain, workspace.id) }] : []);
            return (
              <tr key={workspace.id} data-saml-linked-workspace={workspace.id}>
                <td>
                  <span className={local.linkedName}>
                    <span {...ownWords()}>{workspace.name}</span>
                    {workspace.id === workspaceId ? <span className={local.tag}>{t("current")}</span> : null}
                    {here.map((domain) => (
                      <span key={domain} className={local.tag} data-saml-new-accounts={domain}>{named("enterpriseLinkedNewAccounts", domain)}</span>
                    ))}
                  </span>
                </td>
                <td>{t("enterpriseLinkedMemberCount", { count: workspace.memberCount })}</td>
                <td>{displayDate(workspace.createdAt)}</td>
                <td className={local.actions}>
                  {rows.length ? <SettingsRowMenu label={t("organizationMemberMenu", { name: workspace.name })} rows={rows} /> : null}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
