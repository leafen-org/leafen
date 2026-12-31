import { useTranslation } from "react-i18next";
import { appLetsChanged } from "../../../../shared-web/src/appLets";
import { openServicePlace } from "@/components/auth/commonSignIn";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { useInstalledServiceApps } from "@/components/serviceChooser/installedServiceApps";
import type { MCPConnectionListApp, MCPConnectionListAppUse } from "@/mcpConnectionListWire.generated";
import { displayDate, displayDateTime } from "@/lib/displayDate";
import { useRowNotice } from "@/lib/useNoticeFor";
import type { Session } from "@/types";
import { SettingsRowMenu } from "./SettingsRowMenu";
import { styles } from "./workspaceSettingsOverviewStyles";
import { ownWords } from "@/lib/textDirection";

type PersonAppConnectionsProps = {
  session: Session;
  apps: MCPConnectionListApp[];
  busy: ReadonlySet<string>;
  /** Takes back the app's connection, answering what failed or "". */
  revoke: (connectionId: string, revokedNotice: string) => Promise<string>;
};

/**
 * The installed apps the person let work as them, each as they allowed it
 * on first opening it, listed beside the agents that work as them
 * (internal/app/mcp_connection_list_apps.go): what it may do in each
 * service, when they allowed it and when it last worked, and in its menu
 * "열기", which opens the app where they may use it now, and "철회", which
 * the app's own page offers too. Withdrawn, what the app tries to do as them
 * is refused, and it asks again as they open it. With none, nothing is drawn
 * and nothing is read.
 */
export function PersonAppConnections(props: PersonAppConnectionsProps) {
  return props.apps.length ? <PersonAppList {...props} /> : null;
}

function PersonAppList({ session, apps, busy, revoke }: PersonAppConnectionsProps) {
  const { t } = useTranslation("workspaceSettingsDialog");
  // A withdrawal that failed sits under its row until the row reads otherwise or the next one starts.
  const [rowNotice, setRowNotice] = useRowNotice<string>((id) => apps.find((app) => app.id === id)?.uses
    .map((use) => `${use.service}:${use.may}`).join(" "));
  // Where each app opens, by the id the person's connection keeps: the apps
  // they may open now, as the service chooser has them. One they may not
  // open, or one the platform doesn't name by its id, has no "열기".
  const installed = useInstalledServiceApps(session);
  const places = new Map<string, string>(installed.apps.flatMap((card) => (card.id ? [[`app:${card.id}`, card.path] as const] : [])));
  // A service by its name in this screen's words, one the screen doesn't know by the server's title.
  const service = (use: MCPConnectionListAppUse) => t(`personApps.services.${use.service}`, { defaultValue: use.title });
  const uses = (app: MCPConnectionListApp) => app.uses
    .map((use) => use.service === "invitations" ? t("personApps.invites")
      : t(use.may === "change" ? "personApps.changes" : "personApps.reads", { service: service(use) })).join(" · ");
  const withdraw = async (app: MCPConnectionListApp) => {
    const confirmed = await confirmAction({ message: t("personApps.withdrawConfirm", { name: app.name }),
      detail: t("personApps.withdrawConfirmDetail"), confirmLabel: t("personApps.withdraw"), danger: true });
    if (!confirmed) return;
    setRowNotice(app.id, null);
    const failed = await revoke(app.id, t("personApps.withdrawn", { name: app.name }));
    if (failed) setRowNotice(app.id, failed);
    // Its own page, open in another tab, hears of it.
    else appLetsChanged(app.appId);
  };
  return (
    <section className={styles.rowGroup} data-person-apps>
      <div className={styles.sectionTitle}>{t("personApps.title")}</div>
      <div className={styles.plainList}>
        {apps.map((app) => {
          const place = places.get(app.appId);
          return (
            <div className={styles.securityRow} key={app.id} data-person-app-connection={app.appId}>
              <div className={styles.securityInstruction}>
                <strong {...ownWords()}>{app.name}</strong>
                <span data-person-app-uses>{uses(app)}</span>
                <span>
                  <span data-person-app-allowed>{t("personApps.allowed", { date: displayDate(app.allowedAt) })}</span>
                  {" · "}
                  <span data-person-app-last-used>
                    {app.lastUsedAt ? t("agents.lastUsed", { date: displayDateTime(app.lastUsedAt) }) : t("agents.neverUsed")}
                  </span>
                </span>
                {rowNotice(app.id) ? (
                  <div className={styles.errorText} role="alert" data-person-app-error>{rowNotice(app.id)}</div>
                ) : null}
              </div>
              <SettingsRowMenu label={t("organizationMemberMenu", { name: app.name })} data={{ "data-person-app-menu": app.id }} rows={[
                ...(place ? [{ key: "open", label: t("personApps.open"), data: { "data-person-app-open": "" },
                  run: () => openServicePlace(place, false) }] : []),
                // Set apart below "열기", as an agent's "연결 해제" is below its other rows.
                { key: "withdraw", label: t("personApps.withdraw"), danger: true, separatorBefore: Boolean(place),
                  data: { "data-person-app-withdraw": "" },
                  disabled: busy.has(`revoke:${app.id}`), run: () => void withdraw(app) },
              ]} />
            </div>
          );
        })}
      </div>
    </section>
  );
}
