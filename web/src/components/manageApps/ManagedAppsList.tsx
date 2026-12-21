import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { AdministratorService, AdministratorServiceList } from "@/administratorWire.generated";
import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import { AppRowIcon } from "@/components/admin/AppRowIcon";
import type { PlatformApp, PlatformGroup, PlatformRemoved } from "@/components/admin/platformAppsApi";
import { formatFileSize } from "@/components/database/files";
import { serverServiceLine } from "@/components/serverAdmin/serverServices";
import { displayDate } from "@/lib/displayDate";
import { isPagesService, waitsForNeeded, type ManagedApps } from "./managedAppsModel";
import css from "./ManageApps.module.css";

const KEPT: Readonly<Record<string, "manageApps.keptMessenger" | "manageApps.keptDrive" | "manageApps.keptOffice">> = {
  messenger: "manageApps.keptMessenger", drive: "manageApps.keptDrive", office: "manageApps.keptOffice",
};

/**
 * "앱 관리" › "설치됨": one line an app, its one thing to do at its end, as a
 * NAS's package center lists them — first the apps with a newer version, then
 * the services Leafen makes and the apps installed here, and under a heading
 * of their own those turned off, drawn pale, to turn on again. A line of an
 * installed app opens what it is and may do (`onAbout`). A service's line
 * says how many people use it and what it stores; turned off, what it keeps.
 */
export function ManagedAppsList({ managed, list, groups, busy, onAbout, onUpdate, onRemove, onTurnOff, onTurnOn, onDeleteData }: {
  managed: ManagedApps;
  list: AdministratorServiceList | null;
  groups: readonly PlatformGroup[];
  busy: boolean;
  onAbout(app: PlatformApp): void;
  onUpdate(entry: AppCatalogEntry): void;
  onRemove(app: PlatformApp): void;
  onTurnOff(service: AdministratorService): void;
  onTurnOn(service: AdministratorService): void;
  onDeleteData(app: PlatformRemoved): void;
}) {
  const { t } = useTranslation(["desktopLanding", "serverConsole"]);
  // The one place a service's name comes from reads the server's words first (serverServices.ts).
  const { t: named } = useTranslation(["serverConsole", "desktopLanding"]);
  const services = list?.items ?? [];
  const nameOf = (service: AdministratorService) => serverServiceLine(service, named)?.name ?? service.name ?? service.id;
  const iconOf = (service: AdministratorService) => serverServiceLine(service, named)?.icon ?? "";
  const audience = (app: PlatformApp) => (app.audience?.length
    ? t("manageApps.someGroups", { names: app.audience.map((id) => groups.find((group) => group.ID === id)?.Name ?? "").filter(Boolean).join(", ") })
    : t(app.guests ? "manageApps.everyoneAndGuests" : "manageApps.everyone"));
  const facts = (app: PlatformApp) => [t("manageApps.installedApp"), app.paused ? t("manageApps.paused") : audience(app),
    ...(app.problem ? [t("serverConsole:apps.platform.unavailable")] : [])];
  return (
    <>
      <ul className={css.list} data-managed-apps="">
        {managed.updates.map(({ app, entry }) => (
          <Line key={app.id} id={app.id} name={app.name} icon={app.icon} facts={[`${app.version} → ${entry.version}`]} onAbout={() => onAbout(app)}>
            <button type="button" className={css.primary} disabled={busy} onClick={() => onUpdate(entry)} data-managed-update={entry.version}>{t("manageApps.update")}</button>
          </Line>
        ))}
        {managed.services.map((service) => {
          const name = nameOf(service);
          return (
            <Line key={service.id} id={service.id} name={name} icon={iconOf(service)}
              facts={[t("manageApps.builtIn"), t(service.switchable ? "manageApps.on" : "manageApps.alwaysOn"),
                t("serverConsole:services.people", { count: service.people }), t("serverConsole:services.storage", { size: formatFileSize(service.storageBytes) })]}>
              {service.switchable && !isPagesService(service) && !list?.setByEnvironment ? (
                <button type="button" className={css.button} disabled={busy} onClick={() => onTurnOff(service)} data-managed-off={service.id}
                  aria-label={t("serverConsole:services.switch.offTitle", { name })}>{t("manageApps.turnOff")}</button>
              ) : null}
            </Line>
          );
        })}
        {managed.apps.map((app) => (
          <Line key={app.id} id={app.id} name={app.name} icon={app.icon} facts={facts(app)} onAbout={() => onAbout(app)}>
            <button type="button" className={css.button} disabled={busy} onClick={() => onRemove(app)} data-managed-remove={app.slug}
              aria-label={t("serverConsole:apps.removeConfirmTitle", { name: app.name })}>{t("manageApps.remove")}</button>
          </Line>
        ))}
      </ul>
      {managed.off.length ? (
        <section aria-labelledby="managed-apps-off">
          <h3 id="managed-apps-off" className={css.heading}>{t("manageApps.turnedOff")}</h3>
          <ul className={css.list} data-managed-apps-off="">
            {managed.off.map((service) => {
              const waits = waitsForNeeded(service, services);
              return (
                <Line key={service.id} id={service.id} name={nameOf(service)} icon={iconOf(service)} off
                  facts={[t("manageApps.off"), ...(KEPT[service.id] ? [t(KEPT[service.id])] : [])]}>
                  {list?.setByEnvironment ? <span className={css.word} data-managed-by-settings="">{t("manageApps.bySettings")}</span>
                    : waits ? <span className={css.word} data-managed-needs={service.needs}>{t("manageApps.needsDrive")}</span>
                      : <button type="button" className={css.primary} disabled={busy} onClick={() => onTurnOn(service)} data-managed-on={service.id}
                        aria-label={t("serverConsole:services.switch.onTitle", { name: nameOf(service) })}>{t("manageApps.turnOn")}</button>}
                </Line>
              );
            })}
          </ul>
        </section>
      ) : null}
      {managed.removed.length ? (
        <section aria-labelledby="managed-apps-removed">
          <h3 id="managed-apps-removed" className={css.heading}>{t("manageApps.removedData")}</h3>
          <ul className={css.list} data-managed-apps-removed="">
            {managed.removed.map((app) => (
              <Line key={app.id} id={app.id} name={app.name} off
                facts={[t("serverConsole:apps.platform.removedNote", { date: displayDate(app.removedAt), size: formatFileSize(app.storageBytes) })]}>
                <button type="button" className={css.button} disabled={busy} onClick={() => onDeleteData(app)} data-managed-delete-data={app.id}>{t("manageApps.deleteData")}</button>
              </Line>
            ))}
          </ul>
        </section>
      ) : null}
    </>
  );
}

/** One app's line: its icon, its name over what it is, and its one thing to do; with `onAbout` its icon and words open what it is and may do. */
function Line({ id, name, icon, facts, off = false, onAbout, children }: {
  id: string;
  name: string;
  icon?: string;
  facts: readonly string[];
  off?: boolean;
  onAbout?(): void;
  children?: ReactNode;
}) {
  const words = (
    <>
      <AppRowIcon className={css.icon} name={name} iconUrl={icon} />
      <span className={css.words}>
        <span className={css.name}>{name}</span>
        <span className={css.facts}>{facts.join(" · ")}</span>
      </span>
    </>
  );
  return (
    <li className={css.row} data-managed-app={id} data-off={off ? "" : undefined}>
      {onAbout ? <button type="button" className={css.about} onClick={onAbout} data-managed-about="">{words}</button> : <span className={css.about}>{words}</span>}
      {children}
    </li>
  );
}
