// The console's reported files: what people who opened a file reported it
// for, the newest first — by its link with no sign-in too —, with their words
// and who sent each; an administrator looks into the file and lets the report
// go. Leafen's own page: the original sends such reports to Google
// (internal/drive/v3/report_admins.go).
import { t, type MessageKey } from "../i18n";
import { Icon } from "../icons";
import type { DriveUser } from "../driveTypes";
import { stamp } from "./LogPage";
import { call } from "./adminApi";
import { Crumbs } from "./parts";
import { failed, usePages, type ScreenProps } from "./useAdmin";
import "./protection/protection.css";

type Report = { reportId: string; createTime: string; fileId: string; title: string; reason: string; words: string; owner?: DriveUser; reporter?: DriveUser };

const root = "/drive/admin/leafen/v1/reports";

const named = (user?: DriveUser) => user?.displayName || user?.emailAddress || "";

export function Reports({ notify }: ScreenProps) {
  const pages = usePages<Report>("", (pageToken) => call<{ reports: Report[]; nextPageToken?: string }>(`${root}?${new URLSearchParams({ pageToken })}`)
    .then((answer) => ({ rows: answer.reports, nextPageToken: answer.nextPageToken })), notify);
  const remove = (report: Report) => void call(`${root}/${encodeURIComponent(report.reportId)}`, { method: "DELETE" }).then(pages.again, failed(notify));
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.security") }, { name: t("admin.reports.title") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("admin.reports.title")}</h2>
          </header>
          <p className="muted small ac-reports-lead">{t("admin.reports.lead")}</p>
          <div className="ac-wide">
            <table className="ac-table">
              <thead>
                <tr>
                  <th>{t("admin.reports.file")}</th><th>{t("admin.reports.reason")}</th><th>{t("admin.reports.words")}</th><th>{t("admin.reports.reporter")}</th>
                  <th>{t("admin.driveLog.owner")}</th><th>{t("admin.log.date")}</th><th />
                </tr>
              </thead>
              <tbody>
                {pages.rows?.length === 0 && <tr><td colSpan={7} className="muted">{t("admin.reports.none")}</td></tr>}
                {pages.rows?.map((report) => (
                  <tr key={report.reportId}>
                    <td><a href={`/drive/file/d/${encodeURIComponent(report.fileId)}/view`} target="_blank" rel="noreferrer">{report.title}</a></td>
                    <td>{t(`block.reason.${report.reason}` as MessageKey)}</td>
                    <td className="ac-words">{report.words}</td>
                    <td>{report.reporter ? named(report.reporter) : <span className="muted">{t("admin.reports.anonymous")}</span>}</td>
                    <td>{named(report.owner)}</td>
                    <td>{stamp(report.createTime)}</td>
                    <td className="ac-row-acts">
                      <button className="icon-button small" aria-label={t("admin.reports.remove")} title={t("admin.reports.remove")} onClick={() => remove(report)}>
                        <Icon name="trash" size={18} />
                      </button>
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
