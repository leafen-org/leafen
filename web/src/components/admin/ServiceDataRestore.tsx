import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import type {
  AdministratorDataService as DataService,
  AdministratorScheduledBackup as Schedule,
  AdministratorScheduledBackupSnapshot as Snapshot,
} from "../../administratorWire.generated";
import type { Session } from "../../types";
import dialogStyles from "../WorkspaceCreateDialog.module.css";
import { displayDateTime } from "@/lib/displayDate";
import { Backdrop, useOverlayLayer } from "../../lib/overlayLayer";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import { SettingRow } from "./AdministratorSettingRows";
import { BackupSnapshotList } from "./BackupSnapshotList";
import { listed } from "@/lib/sentenceGap";
import { readServerPlatformApps } from "./platformAppsApi";
import { APP_SERVICE, serviceDataName } from "./serviceDataName";

// While the server starts again for a service's restore, it is asked this often whether it is back.
const BACK_POLL_MS = 1500;

/**
 * A service's restore leaves the server's data, and the history devices know
 * it by, as they were: nothing tells the page it is over but the server
 * answering again with no restore waiting. While waiting, the schedule is read
 * this way until then, and handed on (onBack) — the page stays where it is,
 * its services read anew.
 */
export function useServiceRestoreBack(session: Session, waiting: boolean, onBack: (schedule: Schedule) => void) {
  const onBackRef = useRef(onBack);
  onBackRef.current = onBack;
  useEffect(() => {
    if (!waiting) return undefined;
    const controller = new AbortController();
    let timer = 0;
    const look = () => {
      api.scheduledBackup(session, controller.signal).then((result) => {
        if (result.schedule.restorePending) timer = window.setTimeout(look, BACK_POLL_MS);
        else onBackRef.current(result.schedule);
      }, () => { if (!controller.signal.aborted) timer = window.setTimeout(look, BACK_POLL_MS); });
    };
    timer = window.setTimeout(look, BACK_POLL_MS);
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [session, waiting]);
}

/**
 * A service as the page names it: in the screens' own words where they have
 * one, an installed app by the name it gives — read only where an app keeps
 * data here —, or by its address's word while it isn't installed or the name
 * hasn't come, and any other as the server knows it.
 */
export function useServiceDataName(session: Session, services: readonly Pick<DataService, "service">[] | undefined) {
  const { t } = useTranslation("serverConsole");
  const apps = services?.some((service) => service.service.startsWith(APP_SERVICE)) ?? false;
  const [appNames, setAppNames] = useState<ReadonlyMap<string, string>>(new Map());
  useEffect(() => {
    if (!apps) return undefined;
    const controller = new AbortController();
    api.administratorServices(session, controller.signal).then(
      ({ items }) => { if (!controller.signal.aborted) setAppNames(new Map(items.map(({ id, name }) => [id, name ?? ""]))); }, () => undefined);
    return () => controller.abort();
  }, [apps, session]);
  return (service: string) => {
    return (service.startsWith(APP_SERVICE) && appNames.get(`app:${service.slice(APP_SERVICE.length)}`)) || serviceDataName(service, t);
  };
}

/**
 * Restore and move's services that keep their data in a file of their own,
 * one line each: whether the file opened as the server started — and why
 * not, a service left under maintenance while the rest of the server serves —
 * how its last restore alone went, and "백업에서 복원", which picks a backup
 * that holds the service's data and hands it to the restore's confirmation.
 */
export function ServiceDataRestore({ services, snapshots, unread, locked, serviceName, nameOf, onChoose }: {
  services: readonly DataService[];
  /** A service as the page names it (useServiceDataName). */
  serviceName: (service: string) => string;
  /** The backups the restore lists, each naming the services it holds; null until they are read. */
  snapshots: readonly Snapshot[] | null;
  /** They couldn't be read, which the restore above says why: whether one holds a service isn't known. */
  unread: boolean;
  /** While a restore runs or waits, no other is chosen. */
  locked: boolean;
  /** A backup as the restore's lines name it. */
  nameOf: (snapshot: string) => string;
  onChoose: (service: string, snapshot: Snapshot) => void;
}) {
  const { t } = useTranslation("serverConsole");
  const [picking, setPicking] = useState<string | null>(null);
  if (services.length === 0) return null;
  const holding = (service: string) => (snapshots ?? []).filter((snapshot) => snapshot.services?.includes(service));
  const held = (service: string) => (unread && !snapshots?.length ? "unread" : !snapshots || holding(service).length > 0 ? "" : "none");
  return (
    <section className={styles.section} aria-labelledby="administrator-service-data-title" data-service-data>
      <div id="administrator-service-data-title" className={styles.sectionTitle}>{t("serviceData.title")}</div>
      <p className={`${styles.settingNote} ${dataStyles.lead}`}>{t("serviceData.meta")}</p>
      <div className={styles.settingRows}>
        {services.map((service) => (
          <SettingRow key={service.service} title={serviceName(service.service)} data-service-data-row={service.service}
            data-service-maintenance={service.maintenance || undefined} description={<ServiceState service={service} nameOf={nameOf} without={held(service.service)} />}>
            <button type="button" className={styles.secondaryButton} disabled={locked || holding(service.service).length === 0}
              onClick={() => setPicking(service.service)} data-service-data-restore={service.service}>
              {t("serviceData.restore")}
            </button>
          </SettingRow>
        ))}
      </div>
      {picking ? (
        <PickDialog title={t("serviceData.pickTitle", { service: serviceName(picking) })} snapshots={holding(picking)}
          onClose={() => setPicking(null)} onChoose={(snapshot) => { const service = picking; setPicking(null); onChoose(service, snapshot); }} />
      ) : null}
    </section>
  );
}

/** Which installed apps keep files in the drive, said as its data is about to go back to an earlier time: theirs go back with it. */
export function AppsGoingBack({ session, service }: { session: Session; service: string }) {
  const { t } = useTranslation("serverConsole");
  const [apps, setApps] = useState<readonly string[]>([]);
  useEffect(() => {
    if (service !== "drive") return undefined;
    let here = true;
    readServerPlatformApps(session).then((overview) => {
      if (here) setApps((overview?.apps ?? []).filter((app) => app.storage?.filesKept).map((app) => app.name));
    }, () => undefined);
    return () => { here = false; };
  }, [session, service]);
  return apps.length ? <p className={dialogStyles.message} data-restore-apps="">{t("restore.appsGoBack", { names: listed(apps) })}</p> : null;
}

// Whether its file opened at this start, and why not, or was found damaged after; then its last restore alone, and
// why it can't be restored now — said in the line, as a turned-off button shows no hint.
function ServiceState({ service, nameOf, without }: {
  service: DataService;
  nameOf: (snapshot: string) => string;
  /** Why no backup is there to restore it from: none holds it, or they couldn't be read; "" where one is, or while they are read. */
  without: "" | "none" | "unread";
}) {
  const { t } = useTranslation("serverConsole");
  const restoredAt = service.lastRestoreAt ? displayDateTime(service.lastRestoreAt) || service.lastRestoreAt : "";
  return (
    <>
      {service.maintenance
        ? t("serviceData.maintenance", { reason: t(`serviceData.reason.${service.maintenance}`, { defaultValue: t("serviceData.reason.step") }) })
        : service.damaged ? t("serviceData.damaged") : t("serviceData.open")}
      {/* A step's fault is the program's to put right: an older backup is no way out of it, and loses what came since. */}
      {service.maintenance === "step" ? ` ${t("serviceData.goesOn")}` : null}
      {service.damaged && service.damageFound ? <><br />{t("damage.found", { found: service.damageFound })}</> : null}
      {service.maintenance && service.maintenanceError ? <><br />{t("schedule.failureReason", { reason: service.maintenanceError })}</> : null}
      {restoredAt ? <><br />{service.lastRestoreFailed
        ? t("serviceData.restoreFailed", { time: restoredAt, name: nameOf(service.lastRestoreSnapshot ?? "") })
        : <>{t("restore.restored", { time: restoredAt, name: nameOf(service.lastRestoreSnapshot ?? "") })} {t("serviceData.keptAside")}</>}</> : null}
      {restoredAt && service.lastRestoreFailed && service.lastRestoreError
        ? <><br />{service.lastRestoreCause === "held" ? t("restore.held") : t("schedule.failureReason", { reason: service.lastRestoreError })}</> : null}
      {without ? <><br />{t(without === "none" ? "serviceData.noBackup" : "serviceData.backupsUnread")}</> : null}
    </>
  );
}

// The backups holding the service's data, to pick one from.
function PickDialog({ title, snapshots, onClose, onChoose }: {
  title: string;
  snapshots: readonly Snapshot[];
  onClose: () => void;
  onChoose: (snapshot: Snapshot) => void;
}) {
  const { t } = useTranslation(["serverConsole", "common"]);
  const titleId = useId();
  const overlayRef = useRef<HTMLDivElement>(null);
  const dialogRef = useRef<HTMLElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialogRef, modalOwned: () => [overlayRef.current], onEscape: onClose,
    initialFocus: cancelRef });
  const dialog = (
    <div ref={overlayRef} className={dialogStyles.overlay} style={{ zIndex }}>
      <Backdrop className={dialogStyles.backdrop} onClick={onClose} />
      <section ref={dialogRef} className={dialogStyles.dialog} role="dialog" aria-modal="true" aria-labelledby={titleId} tabIndex={-1}
        data-service-data-pick>
        <header className={dialogStyles.header}><h2 id={titleId}>{title}</h2></header>
        <div className={dialogStyles.body}>
          <BackupSnapshotList snapshots={snapshots} locked={false} onChoose={onChoose} />
          <div className={dialogStyles.actions}>
            <button ref={cancelRef} type="button" className={dialogStyles.cancel} onClick={onClose}>{t("common:actions.cancel")}</button>
          </div>
        </div>
      </section>
    </div>
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}
