import { useTranslation } from "react-i18next";
import type { AppInstall, AppTenancy } from "@/appPlatformWire.generated";
import { AppGrantRow } from "./AppGrantRow";
import styles from "./AdministratorApps.module.css";

/** The server's own tenancy: its workspaces outside any organization, whose choice the server's administrators make. */
const SERVER_TENANCY = "server";

/**
 * An installed app's reach on its row in the app catalog: who may use it.
 * A new install opens to every organization's members until an organization
 * turns it off in its own settings › Apps, which the row says; the catalog
 * chooses only for the server's workspaces outside any organization. An app
 * installed before that, which no one may use yet, says where an
 * organization turns it on.
 */
export function AppReach({ install, tenancies, busy, onEveryone, onChoose }: {
  install: AppInstall;
  tenancies: readonly AppTenancy[];
  busy: boolean;
  onEveryone(tenancy: AppTenancy, value: boolean): void;
  onChoose(tenancy: AppTenancy): void;
}) {
  const { t } = useTranslation("serverConsole");
  const server = tenancies.find((tenancy) => tenancy.key === SERVER_TENANCY);
  const given = install.grants.some((grant) => grant.everyone || grant.userIds.length || grant.groupIds?.length);
  return (
    <>
      {!install.removedAt && !install.openByDefault && !given ? (
        <span className={styles.nobodyNote} data-app-nobody>{t("apps.nobodyYet")}</span>
      ) : null}
      <div className={styles.grants}>
        <span className={styles.grantsTitle}>{t("apps.users")}</span>
        <span data-app-reach={install.openByDefault ? "open" : "chosen"}>{t(install.openByDefault ? "apps.reachOpen" : "apps.reachChosen")}</span>
        {server ? (
          <AppGrantRow tenancyKey={server.key} tenancyName={server.name || t("apps.serverTenancy")}
            grant={install.grants.find((item) => item.tenancyKey === server.key)
              ?? (install.openByDefault ? { tenancyKey: server.key, everyone: true, userIds: [], groupIds: [] } : undefined)}
            disabled={busy || Boolean(install.removedAt)} onEveryone={(value) => onEveryone(server, value)} onChoose={() => onChoose(server)} />
        ) : null}
      </div>
    </>
  );
}
