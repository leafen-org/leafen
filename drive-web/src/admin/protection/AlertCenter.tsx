// The console's alert center: what the data protection rules raised alerts
// of, the newest first, each with how far it is looked into; and those
// deleted lately, each to be recovered until its thirty days are up.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useState } from "react";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import { stamp } from "../LogPage";
import { ConsoleLink, Crumbs } from "../parts";
import { failed, usePages, type ScreenProps } from "../useAdmin";
import { protectionApi, type Alert, type AlertStatus } from "./protectionApi";
import { severities } from "./protectionWords";
import "./protection.css";

const statuses: Record<AlertStatus, MessageKey> = { NOT_STARTED: "dlp.alert.new", IN_PROGRESS: "dlp.alert.going", CLOSED: "dlp.alert.closed" };

export function AlertCenter({ notify }: ScreenProps) {
  const [status, setStatus] = useState("");
  const pages = usePages<Alert>(status, (pageToken) => protectionApi.alerts(status, pageToken).then((answer) => ({ rows: answer.alerts, nextPageToken: answer.nextPageToken })), notify);
  const run = (work: Promise<unknown>) => void work.then(pages.again, failed(notify));
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.security") }, { name: t("dlp.alertCenter") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("dlp.alertCenter")}</h2>
            <select value={status} aria-label={t("dlp.alert.status")} onChange={(event) => setStatus(event.target.value)}>
              <option value="">{t("dlp.alert.every")}</option>
              {Object.entries(statuses).map(([value, name]) => <option key={value} value={value}>{t(name)}</option>)}
              <option value="DELETED">{t("dlp.alert.deleted")}</option>
            </select>
          </header>
          <div className="ac-wide">
            <table className="ac-table">
              <thead><tr><th>{t("dlp.alert.what")}</th><th>{t("dlp.severityName")}</th><th>{t("dlp.alert.status")}</th><th>{t("admin.log.date")}</th><th>{t("admin.driveLog.owner")}</th><th>{t("admin.log.actor")}</th><th /></tr></thead>
              <tbody>
                {pages.rows?.length === 0 && <tr><td colSpan={7} className="muted">{t("dlp.alert.none")}</td></tr>}
                {pages.rows?.map((alert) => (
                  <tr key={alert.alertId} className={alert.status === "CLOSED" ? "muted" : ""}>
                    <td><ConsoleLink path={`dataprotection/rules/${encodeURIComponent(alert.ruleId)}`}>{alert.ruleName}</ConsoleLink><div className="muted small">{t(alert.event === "action_complete" ? "dlp.alert.acted" : "dlp.alert.found", { title: fileNameInLine(alert.title) })}</div></td>
                    <td><span className={`dlp-mark ${alert.severity}`}>{t(severities[alert.severity])}</span></td>
                    <td>
                      <select value={alert.status} disabled={alert.deleted} aria-label={t("dlp.alert.status")} onChange={(event) => run(protectionApi.setAlert(alert.alertId, event.target.value as AlertStatus))}>
                        {Object.entries(statuses).map(([value, name]) => <option key={value} value={value}>{t(name)}</option>)}
                      </select>
                    </td>
                    <td>{stamp(alert.createTime)}</td>
                    <td>{alert.owner}</td>
                    <td>{alert.actor}</td>
                    <td className="ac-row-acts">
                      {alert.deleted
                        ? <button className="text-button primary" onClick={() => run(protectionApi.recoverAlert(alert.alertId))}>{t("dlp.alert.recover")}</button>
                        : <button className="icon-button small" aria-label={t("dlp.alert.remove")} onClick={() => run(protectionApi.removeAlert(alert.alertId))}><Icon name="trash" size={18} /></button>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="ac-foot">
            <span>{t("admin.page", { page: pages.page })}</span>
            <button className="icon-button small" aria-label={t("admin.page.previous")} disabled={!pages.previous} onClick={pages.previous}><Icon name="left" size={18} /></button>
            <button className="icon-button small" aria-label={t("admin.page.next")} disabled={!pages.next} onClick={pages.next}><Icon name="right" size={18} /></button>
          </div>
        </section>
      </div>
    </>
  );
}
