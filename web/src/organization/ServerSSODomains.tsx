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
  const choices = [{ value: "", label: t("serverSSO.domainNoConnection") },
    ...snapshot.connections.map((connection) => ({ value: connection.id, label: connection.name }))];
  const move = async (row: ServerDomain) => {
    const chosen = await confirmChoice({
      message: t("serverSSO.domainMoveTitle", { domain: row.domain }), confirmLabel: t("serverSSO.domainMove"),
      choices, current: row.connectionId,
    });
    if (chosen === null || chosen === row.connectionId) return;
    await run(`domain:${row.domain}`, () => ssoConnectionsApi.moveDomain(session, row.domain, chosen));
  };
  return (
    // The part is named apart from its first row, "인증된 도메인", as 신원's domains are.
    <section className={styles.section} role="region" aria-label={t("identityDomainsTitle")} data-server-sso-domains data-settings-part="domains">
      <div className={styles.sectionTitle}>{t("identityDomainsTitle")}</div>
      <WorkspaceOrganizationDomains domains={rows} canManage={snapshot.administrator} disabled={busy.startsWith("domain:")}
        connection={{ title: t("serverSSO.domainsConnectionColumn"), of: (row) => names.get(row.connectionId) ?? t("serverSSO.domainNoConnection"),
          // Which company's people sign in by it is asked where there are two to tell apart, and stays none until it is said.
          choices: snapshot.connections.length > 1 ? choices : undefined }}
        onAdd={async (domain, onRefused, chosen) => {
          try {
            const listed = await ssoConnectionsApi.addDomain(session, domain, chosen ?? snapshot.connections[0]?.id ?? "");
            // One the same connection holds already is answered as it stands, where another's is refused: said alike.
            // One just added is never verified, and is given a record of its own.
            if (listed.status === "verified" || snapshot.domains.some((held) => held.recordValue === listed.recordValue)) {
              onRefused(t("serverSSO.domainListed"));
            }
          } catch (error) {
            onRefused(settingsErrorMessage(error, t("serverSSO.changeFailed")));
          }
          // The list as it is now: with the domain added, or with one said to be there that this window hadn't read.
          await run("domain:add", async () => undefined);
        }}
        onVerify={(row) => void run(`domain:${row.domain}`, () => ssoConnectionsApi.verifyDomain(session, row.domain))}
        onRemove={(row) => void run(`domain:${row.domain}`, () => ssoConnectionsApi.removeDomain(session, row.domain))}
        menu={(row) => [{ key: "move", label: t("serverSSO.domainMove"), run: () => void move(row) }]} />
    </section>
  );
}
