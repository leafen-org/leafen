import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import type { AdministratorReplicaLacks, AdministratorReplicaReach } from "../../administratorWire.generated";
import { displayDateTime, displayReplicaMoment } from "@/lib/displayDate";
import { labelled, listed, noted } from "@/lib/sentenceGap";
import dataStyles from "./AdministratorDataManagement.module.css";
import { APP_SERVICE, serviceDataName } from "./serviceDataName";

/**
 * What a replica that isn't whole lacks (server: replica_restore_lacks.go):
 * its files by their names and pages, and until when each database goes that
 * doesn't go to its last change — before a restore goes on without it, before
 * a standby takes over without it, or, with went, after one did. A list of
 * files with a gap is said as well where no file is known to be lacking.
 */
export function ReplicaLacks({ lacks, went = false, standby = false }: { lacks: AdministratorReplicaLacks; went?: boolean; standby?: boolean }) {
  const { t } = useTranslation("serverConsole");
  const service = replicaServiceNamer(t);
  const more = lacks.files - lacks.named.length;
  // Known to have had changes on their way when their server was lost, though
  // only of its last seconds, which nothing stopped for.
  const unsent = (lacks.asOf ?? []).filter((database) => database.unsent && !lacks.databases?.some((lacking) => lacking.service === database.service));
  return (
    <div data-replica-lacks>
      {(lacks.databases ?? []).map((database) => (
        <p key={database.service} className={dataStyles.live}>
          {database.own ? t(went ? "restore.wentOwn" : database.until ? "standby.lacksOwn" : "standby.lacksOwnUntimed",
            { service: service(database.service), time: displayDateTime(database.until ?? "") || database.until })
            : !database.until ? t(noneOf(database, went, standby), { service: service(database.service) })
            : t(went ? "restore.wentUntil" : standby ? "standby.lacksUntil" : "restore.lacksUntil", { service: service(database.service), time: displayReplicaMoment(database.until) })}
        </p>
      ))}
      {went ? unsent.map((database) => (
        <p key={database.service} className={dataStyles.live} data-replica-unsent={database.service}>
          {t("restore.wentUntil", { service: service(database.service), time: displayReplicaMoment(database.until ?? "") })}
        </p>
      )) : null}
      {lacks.asOf?.length ? (
        <p className={dataStyles.live} data-replica-as-of>
          {labelled(t(went ? "restore.asOfWent" : "restore.asOf"), listed(lacks.asOf.map((database) => noted(service(database.service),
            database.until ? t("restore.asOfTime", { time: displayReplicaMoment(database.until) }) : t("restore.asOfUnknown")))))}
        </p>
      ) : null}
      {lacks.appsUntold ? (
        <p className={dataStyles.live}>
          {t("restore.appsUntold", { count: (lacks.asOf ?? []).filter((database) => database.service.startsWith(APP_SERVICE)).length })}
        </p>
      ) : null}
      {lacks.unsaid ? <p className={dataStyles.live}>{t("restore.unsaid")}</p> : null}
      {went && lacks.databases?.some((database) => database.until && !database.own && !database.unsent) ? <p className={dataStyles.live}>{t("restore.changesKept")}</p> : null}
      {lacks.listGap ? <p className={dataStyles.live}>{t("restore.listGap")}</p> : null}
      {lacks.files > 0 ? (
        <>
          <p className={dataStyles.live}>{t(went ? "restore.wentWithout" : standby ? "standby.lacksFiles" : "restore.lacksFiles", { count: lacks.files })}</p>
          <ul className={dataStyles.lacked} tabIndex={0} aria-label={t("restore.lackedList")}>
            {lacks.named.map((file) => (
              <li key={file.path}>{file.title ? t("restore.lackedOnPage", { name: file.name || file.path, page: file.title }) : file.name || file.path}</li>
            ))}
            {more > 0 ? <li>{t("restore.lacksMore", { count: more })}</li> : null}
          </ul>
        </>
      ) : null}
    </div>
  );
}

// A replica with nothing of the documents' restores nothing; one with nothing
// of a service's leaves the service empty, and one an earlier version sent
// doesn't say whether it was to have it.
function noneOf(database: AdministratorReplicaReach, went: boolean, standby: boolean) {
  if (database.service === "documents") return "restore.lacksAll" as const;
  if (went) return "restore.wentNoService" as const;
  if (standby) return database.unsaid ? "standby.lacksServiceUnsaid" as const : "standby.lacksService" as const;
  return database.unsaid ? "restore.lacksServiceUnsaid" as const : "restore.lacksService" as const;
}

/** What people call the service a replica's database is of. */
export function replicaServiceNamer(t: (key: string, options?: Record<string, unknown>) => string) {
  return (name: string) => (name === "documents" ? t("restore.lacksDocuments") : serviceDataName(name, t as unknown as TFunction));
}

/** The button that goes on without what the replica lacks. */
export function replicaWithoutLabel(lacks: AdministratorReplicaLacks): "restore.withoutChanges" | "restore.withoutFiles" | "restore.withoutServices" {
  if (lacks.databases?.some((database) => !database.until)) return "restore.withoutServices";
  return lacks.databases?.length ? "restore.withoutChanges" : "restore.withoutFiles";
}
