import { useTranslation } from "react-i18next";

import type { ServerDomain, SSOManagementSnapshot } from "@/enterpriseSAMLWire.generated";
import { confirmChoice } from "@/components/ConfirmActionDialog";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { ssoConnectionsApi } from "./ssoConnectionsApi";
import { WorkspaceOrganizationDomains } from "./WorkspaceOrganizationDomains";

type Run = (key: string, action: () => Promise<unknown>) => Promise<boolean>;

/**
 * The server's one list of verified domains, each signing in through one
 * SSO connection or none: its administrator adds, checks, gives to a
 * connection and removes them; a connection's administrators read theirs.
 */
export function ServerSSODomains({ session, snapshot, busy, run }: {
  session: Session;
  snapshot: SSOManagementSnapshot;
  busy: string;
  run: Run;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const names = new Map(snapshot.connections.map((connection) => [connection.id, connection.name]));
  const rows = snapshot.domains.map((domain) => ({ ...domain, id: domain.domain }));
  const move = async (row: ServerDomain) => {
    const chosen = await confirmChoice({
      message: t("serverSSO.domainMoveTitle", { domain: row.domain }), confirmLabel: t("serverSSO.domainMove"),
      choices: [{ value: "", label: t("serverSSO.domainNoConnection") },
        ...snapshot.connections.map((connection) => ({ value: connection.id, label: connection.name }))],
    });
    if (chosen === null || chosen === row.connectionId) return;
    await run(`domain:${row.domain}`, () => ssoConnectionsApi.moveDomain(session, row.domain, chosen));
  };
  return (
    // The part is named apart from its first row, "인증된 도메인", as 신원's domains are.
    <section className={styles.section} role="region" aria-label={t("identityDomainsTitle")} data-server-sso-domains data-settings-part="domains">
      <div className={styles.sectionTitle}>{t("identityDomainsTitle")}</div>
      <WorkspaceOrganizationDomains domains={rows} canManage={snapshot.administrator} disabled={busy.startsWith("domain:")}
        connection={{ title: t("serverSSO.domainsConnectionColumn"), of: (row) => names.get(row.connectionId) ?? t("serverSSO.domainNoConnection") }}
        onAdd={async (domain, onRefused) => {
          try {
            await ssoConnectionsApi.addDomain(session, domain, snapshot.connections[0]?.id ?? "");
            await run("domain:add", async () => undefined);
          } catch (error) {
            onRefused(settingsErrorMessage(error, t("serverSSO.changeFailed")));
          }
        }}
        onVerify={(row) => void run(`domain:${row.domain}`, () => ssoConnectionsApi.verifyDomain(session, row.domain))}
        onRemove={(row) => void run(`domain:${row.domain}`, () => ssoConnectionsApi.removeDomain(session, row.domain))}
        menu={(row) => [{ key: "move", label: t("serverSSO.domainMove"), run: () => void move(row) }]} />
    </section>
  );
}
