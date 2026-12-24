// The organization's agents — the apps people talk with —: how many are
// installed, how many people write to one, and the messages each wrote, by
// the kind of conversation; then a table of them.
import { useState } from "react";

import { listed } from "../namesSaid";
import { saveAsCsv } from "../saveAsFile";
import { formatNumber } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { Chart, DataLine, NumberCard, useAnalytics } from "./Analytics";
import { PeriodField, usePeriod } from "./Period";

type Agent = { app_id: string; name: string; workspaces: string[]; public: number; private: number; dm: number; messages: number };
type Agents = {
  date: string; updated: number; installed: number; weekly_people: number; messages: number;
  days: { date: string; public: number; private: number; dm: number }[]; agents: Agent[]; workspaces: { id: string; name: string }[];
};

export default function OrgAgents(props: AdminShared) {
  const { t, language } = props;
  const [period, setPeriod] = usePeriod();
  const [tab, setTab] = useState<"overview" | "each">("overview");
  const { read, why } = useAnalytics<Agents>(t, "analytics.organization.agents", period);
  const most = [...(read?.agents ?? [])].sort((a, b) => b.messages - a.messages);
  const places = (one: Agent) => listed(one.workspaces.map((id) => read?.workspaces.find((place) => place.id === id)?.name ?? id));
  const save = () => saveAsCsv(`org-agents-${read?.date ?? ""}.csv`, [
    [t("anColAgent"), t("anPublic"), t("anPrivate"), t("anColPlaces")],
    ...most.map((one) => [one.name, String(one.public), String(one.private), places(one)]),
  ]);
  return (
    <div className="m-analytics">
      <AdminHead title={t("anAgentsTitle")} help={t("anAgentsHelp")}>
        <span className="m-analytics-tools"><PeriodField t={t} language={language} days={28} value={period} onChange={setPeriod} /></span>
      </AdminHead>
      {why && <p className="m-field-error" role="alert">{why}</p>}
      {!read && !why && <div aria-busy="true" />}
      {read && !why && (
        <>
          <DataLine t={t} language={language} date={read.date} updated={read.updated} />
          <div className="m-tabs m-analytics-tabs" role="tablist">
            {([["overview", "anOverview"], ["each", "anAgentsEach"]] as const).map(([id, word]) => (
              <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>
            ))}
          </div>
          {read.installed === 0 && <p className="m-empty" role="status">{t("anNoAgents")}</p>}
          {tab === "overview" ? (
            <>
              <div className="m-analytics-cards">
                <NumberCard value={formatNumber(read.installed)} name={t("anAgentsInstalled")} about={t("anAgentsInstalledAbout")} />
                <NumberCard value={formatNumber(read.weekly_people)} name={t("anAgentsWeekly")} about={t("anAgentsWeeklyAbout")} />
                <NumberCard value={formatNumber(read.messages)} name={t("anAgentsMessages")} about={t("anAgentsMessagesAbout")} />
              </div>
              <h2>{t("anAgentsUse")}</h2>
              <p className="m-dim">{t("anAgentsUseHelp")}</p>
              <Chart language={language} days={read.days.map((one) => one.date)} series={[
                { name: t("anPublic"), color: "var(--m-kit-good)", values: read.days.map((one) => one.public) },
                { name: t("anPrivate"), color: "var(--m-chart-warm)", values: read.days.map((one) => one.private) },
                { name: t("anDms"), color: "var(--m-link)", values: read.days.map((one) => one.dm) },
              ]} />
              {read.messages > 0 && (
                <>
                  <h2>{t("anAgentsMost")}</h2>
                  <ul className="m-analytics-shares">
                    {most.filter((one) => one.messages).slice(0, 10).map((one) => (
                      <li key={one.app_id}>
                        <span>{one.name}</span>
                        <span className="m-analytics-share"><i style={{ width: `${(100 * one.messages) / most[0]!.messages}%` }} /></span>
                        <span>{formatNumber(one.messages)}</span>
                      </li>
                    ))}
                  </ul>
                </>
              )}
            </>
          ) : read.installed > 0 && (
            <>
              <div className="m-admin-bar m-analytics-band">
                <span>{t("anAgentCount", { count: read.agents.length })}</span>
                <button type="button" className="m-marker-link" onClick={save}>{t("anCsv")}</button>
              </div>
              <div className="m-admin-table m-analytics-table">
                <table>
                  <thead><tr><th>{t("anColAgent")}</th><th className="m-analytics-number">{t("anPublic")}</th><th className="m-analytics-number">{t("anPrivate")}</th><th>{t("anColPlaces")}</th></tr></thead>
                  <tbody>
                    {most.map((one) => (
                      <tr key={one.app_id}>
                        <td>{one.name}</td><td className="m-analytics-number">{formatNumber(one.public)}</td><td className="m-analytics-number">{formatNumber(one.private)}</td><td>{places(one)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </>
      )}
    </div>
  );
}
