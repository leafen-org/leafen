import { useTranslation } from "react-i18next";
import type { AppInstall, AppTenancy } from "@/appPlatformWire.generated";
import { AppGrantRow, grantChosenText } from "./AppGrantRow";
import styles from "./AdministratorApps.module.css";

/** The server's own tenancy: its workspaces outside any organization, whose choice the server's administrators make. */
const SERVER_TENANCY = "server";

/** How many organizations the row names, the rest counted. */
const NAMED_MOST = 5;

/**
 * An installed app's reach on its row in the app catalog: who may use it.
 * A new install opens to every organization's members until an organization
 * turns it off or chooses its people in its own settings › Apps, which the
 * row says, naming each that did and whom it chose in the words those
 * settings have; the catalog chooses only for the server's workspaces outside
 * any organization. An app installed before that names the organizations that
 * turned it on, or, which no one may use yet, says where one does.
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
  const given = install.grants.some((grant) => grant.on);
  const chosen = install.grants.find((grant) => grant.tenancyKey === server?.key);
  const differ = install.removedAt ? [] : tenancies.flatMap((tenancy) => {
    const grant = install.grants.find((item) => item.tenancyKey === tenancy.key);
    if (tenancy.key === SERVER_TENANCY || !grant) return [];
    const open = Boolean(grant.on && grant.everyone);
    if (install.openByDefault ? open : !grant.on) return [];
    return [{ key: tenancy.key, name: tenancy.name, who: open ? t("apps.reachAll") : grant.on ? grantChosenText(t, grant) : t("apps.reachOff") }];
  });
  return (
    <>
      {!install.removedAt && !install.openByDefault && !given ? (
        <span className={styles.nobodyNote} data-app-nobody>{t("apps.nobodyYet")}</span>
      ) : null}
      <div className={styles.grants}>
        <span className={styles.grantsTitle}>{t("apps.users")}</span>
        <span data-app-reach={install.openByDefault ? "open" : "chosen"}>
          {t(!install.openByDefault ? "apps.reachChosen" : differ.length ? "apps.reachBut" : "apps.reachOpen")}</span>
        {differ.slice(0, NAMED_MOST).map((organization) => (
          <span key={organization.key} data-app-reach-organization={organization.key}><bdi>{organization.name}</bdi> · {organization.who}</span>
        ))}
        {differ.length > NAMED_MOST ? <span>{t("apps.reachMore", { count: differ.length - NAMED_MOST })}</span> : null}
        {server ? (
          <AppGrantRow tenancyKey={server.key} tenancyName={server.name || t("apps.serverTenancy")}
            // Off there, it is no one's now; those it is for again are in the window that chooses them.
            grant={chosen ? (chosen.on ? chosen : undefined)
              : install.openByDefault ? { tenancyKey: server.key, everyone: true, userIds: [], groupIds: [] } : undefined}
            disabled={busy || Boolean(install.removedAt)} onEveryone={(value) => onEveryone(server, value)} onChoose={() => onChoose(server)} />
        ) : null}
      </div>
    </>
  );
}
