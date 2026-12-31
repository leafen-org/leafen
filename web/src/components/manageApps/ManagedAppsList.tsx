import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { AdministratorService, AdministratorServiceList } from "@/administratorWire.generated";
import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import { AppRowIcon } from "@/components/admin/AppRowIcon";
import { waitingDoors } from "@/components/admin/PlatformAppDoors";
import { managedByText } from "@/components/admin/PlatformAppManagers";
import { chosenText } from "@/components/admin/PlatformAppWho";
import type { PlatformApp, PlatformGroup, PlatformStorage } from "@/components/admin/platformAppsApi";
import type { PlatformRemoved } from "@/components/admin/platformExportApi";
import { formatFileSize } from "@/components/database/files";
import { selfUpdateText, tooNewText } from "@/components/admin/selfUpdateWords";
import { serverServiceLine } from "@/components/serverAdmin/serverServices";
import { displayDate, displayDateTime } from "@/lib/displayDate";
import { bringsNeeded, isPagesService, type ManagedApps } from "./managedAppsModel";
import css from "./ManageApps.module.css";
import { listed } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";
import { fromTo } from "../../../../shared-web/src/fromTo";

const KEPT: Readonly<Record<string, "manageApps.keptMessenger" | "manageApps.keptDrive" | "manageApps.keptOffice">> = {
  messenger: "manageApps.keptMessenger", drive: "manageApps.keptDrive", office: "manageApps.keptOffice",
};

/**
 * "앱 관리" › "설치됨": one line an app, its one thing to do at its end, as a
 * NAS's package center lists them — first the apps with a newer version, then
 * the services Leafen makes and the apps installed here, and under a heading
 * of their own those off, drawn pale, to turn on. A line of an
 * installed app opens what it is and may do (`onAbout`). A service's line
 * says how many people use it and what it stores; turned off, what it keeps.
 */
export function ManagedAppsList({ managed, list, groups, inviteLinksBlocked, busy, onAbout, onUpdate, onRemove, onTurnOff, onTurnOn, onOwners, onExportData, onDeleteData }: {
  managed: ManagedApps;
  list: AdministratorServiceList | null;
  groups: readonly PlatformGroup[];
  /** The server blocks every app's invite links, whatever each is set to. */
  inviteLinksBlocked: boolean;
  busy: boolean;
  onAbout(app: PlatformApp): void;
  onUpdate(entry: AppCatalogEntry): void;
  onRemove(app: PlatformApp): void;
  onTurnOff(service: AdministratorService): void;
  onTurnOn(service: AdministratorService): void;
  /** Opens who owns a service's workspaces, for the server's owner. */
  onOwners(service: AdministratorService, name: string): void;
  onExportData(app: { id: string; name: string }): void;
  onDeleteData(app: PlatformRemoved): void;
}) {
  const { t } = useTranslation(["desktopLanding", "serverConsole"]);
  // The one place a service's name comes from reads the server's words first (serverServices.ts).
  const { t: named } = useTranslation(["serverConsole", "desktopLanding"]);
  const services = list?.items ?? [];
  const nameOf = (service: AdministratorService) => serverServiceLine(service, named)?.name ?? service.name ?? service.id;
  const iconOf = (service: AdministratorService) => serverServiceLine(service, named)?.icon ?? "";
  const audience = (app: PlatformApp) => (app.who?.of === "some" ? app.who.nobody ? t("serverConsole:apps.platform.rowNobody")
    : t("manageApps.someGroups", { names: chosenText(app.who.people ?? [], (app.who.groups ?? []).map((id) => groups.find((group) => group.ID === id)?.Name ?? "").filter(Boolean), named) })
    : app.audience?.length ? t("manageApps.someGroups", { names: listed(app.audience.map((id) => groups.find((group) => group.ID === id)?.Name ?? "").filter(Boolean)) })
    : t(app.guests ? "manageApps.everyoneAndGuests" : "manageApps.everyone"));
  // An app whose rooms take invite links says whether it may, on or off: the line is where an administrator looks for it, and opens where it is set.
  const inviteLinks = (app: PlatformApp) => t(!app.guestsOn ? "serverConsole:apps.platform.rowGuestsOff"
    : inviteLinksBlocked ? "serverConsole:apps.platform.rowGuestsBlocked"
      : app.addressOn ? "serverConsole:apps.platform.rowGuestsAddress" : "serverConsole:apps.platform.rowGuests");
  const tooNew = (app: PlatformApp) => {
    const found = managed.tooNew.find((each) => each.app.id === app.id);
    return found ? tooNewText(found.newer, named) : "";
  };
  // What it keeps, where it keeps files in the drive: its data, those files and its trash, each apart.
  const keptData = ({ storage }: { storage?: PlatformStorage }) => (storage?.filesKept
    ? t("serverConsole:apps.platform.keptData", { size: formatFileSize(storage.dataBytes) }) : "");
  const keptFiles = ({ storage }: { storage?: PlatformStorage }) => (storage?.filesBytes === undefined ? ""
    : t("serverConsole:apps.platform.keptFiles", { kept: formatFileSize(storage.filesBytes), trash: formatFileSize(storage.trashBytes ?? 0) }));
  const facts = (app: PlatformApp) => [t("manageApps.installedApp"), app.paused ? t("manageApps.paused") : audience(app), managedByText(app.managers, named), keptData(app), keptFiles(app),
    ...(app.takesGuests && !app.paused ? [inviteLinks(app)] : []),
    ...(waitingDoors(app).length ? [t("serverConsole:apps.platform.rowDoors", { count: waitingDoors(app).length })] : []),
    ...(app.longRunWaits ? [t("serverConsole:apps.platform.rowLongRunWaits")] : []),
    ...(app.problem ? [t(app.dataAhead ? "serverConsole:apps.platform.dataAhead" : "serverConsole:apps.platform.unavailable")] : []),
    tooNew(app)];
  return (
    <>
      <ul className={css.list} data-managed-apps="">
        {managed.updates.map(({ app, entry }) => (
          <Line key={app.id} id={app.id} name={app.name} icon={app.icon} facts={[fromTo(app.version, entry.version), selfUpdateText(entry, named), tooNew(app)]}
            onAbout={() => onAbout(app)}>
            <button type="button" className={css.primary} disabled={busy} onClick={() => onUpdate(entry)} data-managed-update={entry.version}>{t("manageApps.update")}</button>
          </Line>
        ))}
        {managed.services.map((service) => {
          const name = nameOf(service);
          return (
            <Line key={service.id} id={service.id} name={name} icon={iconOf(service)}
              facts={[t("manageApps.builtIn"), t(service.switchable ? "manageApps.on" : "manageApps.alwaysOn"),
                t("serverConsole:services.people", { count: service.people }), t("serverConsole:services.storage", { size: formatFileSize(service.storageBytes) })]}>
              {service.workspaceOwners ? (
                <button type="button" className={css.button} disabled={busy} onClick={() => onOwners(service, name)} data-managed-owners={service.id}>
                  {t("serverConsole:services.owners.open")}</button>
              ) : null}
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
            {managed.off.map((service) => (
              <Line key={service.id} id={service.id} name={nameOf(service)} icon={iconOf(service)} off
                facts={[t(service.neverOn ? "manageApps.neverOn" : "manageApps.off"), !service.neverOn && KEPT[service.id] ? t(KEPT[service.id]) : "",
                  !list?.setByEnvironment && bringsNeeded(service, services) ? t("manageApps.withDrive") : ""]}>
                {list?.setByEnvironment ? <span className={css.word} data-managed-by-settings="">{t("manageApps.bySettings")}</span>
                  : <button type="button" className={css.primary} disabled={busy || service.turning} onClick={() => onTurnOn(service)} data-managed-on={service.id}
                    aria-label={t("serverConsole:services.switch.onTitle", { name: nameOf(service) })}>{t(service.turning ? "start.on.turning" : "manageApps.turnOn")}</button>}
              </Line>
            ))}
          </ul>
        </section>
      ) : null}
      {managed.removed.length ? (
        <section aria-labelledby="managed-apps-removed">
          <h3 id="managed-apps-removed" className={css.heading}>{t("manageApps.removedData")}</h3>
          <ul className={css.list} data-managed-apps-removed="">
            {managed.removed.map((app) => (
              <Line key={app.id} id={app.id} name={app.name} off
                facts={[t("serverConsole:apps.platform.removedNote", { date: displayDate(app.removedAt), size: formatFileSize(app.storageBytes) }), managedByText(app.managers, named), keptFiles(app)]}>
                {app.takesOut ? (
                  <button type="button" className={css.button} disabled={busy} onClick={() => onExportData(app)} data-managed-export-data={app.id}
                    aria-label={t("serverConsole:apps.platform.export.title", { name: app.name })}>{t("serverConsole:apps.platform.export.begin")}</button>
                ) : null}
                <button type="button" className={css.button} disabled={busy} onClick={() => onDeleteData(app)} data-managed-delete-data={app.id}>{t("manageApps.deleteData")}</button>
              </Line>
            ))}
          </ul>
        </section>
      ) : null}
      {managed.taken.length ? (
        <section aria-labelledby="managed-apps-taken">
          <h3 id="managed-apps-taken" className={css.heading}>{t("manageApps.takenData")}</h3>
          <ul className={css.list} data-managed-apps-taken="">
            {managed.taken.map((app) => (
              <Line key={app.id} id={app.id} name={app.name} off facts={[t("serverConsole:apps.platform.export.goneNote", { date: displayDateTime(app.ends) })]}>
                <button type="button" className={css.button} disabled={busy} onClick={() => onExportData(app)} data-managed-download-data={app.id}
                  aria-label={t("serverConsole:apps.platform.export.title", { name: app.name })}>{t("serverConsole:apps.platform.export.download")}</button>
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
        <span className={css.name} {...ownWords()}>{name}</span>
        <span className={css.facts}>{facts.filter(Boolean).join(" · ")}</span>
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
