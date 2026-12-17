// The workspace's analytics overview, as Slack's: the members, the active
// and writing people of each day over a day, a week or 28 days, where
// messages are written and read, and the files added — the days up to
// yesterday, read once a day.
import { useEffect, useState } from "react";

import { callMethod } from "../api";
import { whyWords } from "../FailedLine";
import type { Word, Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

type Day = { date: string; daily: number; weekly: number; monthly: number; posters_daily: number; posters_weekly: number; posters_monthly: number; messages: number; files: number };
type Overview = { date: string; updated: number; members: { total: number; claimed: number; active: number }; days: Day[]; sent: Record<string, number>; read: Record<string, number> };

/** The line under a page's title: whose day the data is, and how long ago it was gathered. */
export function DataLine({ t, language, date, updated }: { t: Words; language: string; date: string; updated: number }) {
  const hours = Math.max(0, Math.round((Date.now() / 1000 - updated) / 3600));
  const ago = new Intl.RelativeTimeFormat(language, { numeric: "always" }).format(hours >= 24 ? -Math.round(hours / 24) : -hours, hours >= 24 ? "day" : "hour");
  return <p className="m-dim m-analytics-date">{t("anDataLine", { date: date.replace(/-/g, "/"), ago })}</p>;
}

/** Days drawn as dots joined by lines, a series each, on lines of round numbers. */
export function Chart({ language, days, series }: { language: string; days: string[]; series: { name: string; color: string; values: number[] }[] }) {
  const top = Math.max(1, ...series.flatMap((one) => one.values));
  const step = top <= 5 ? 1 : Math.ceil(top / 5 / 5) * 5;
  const ceiling = Math.ceil(top / step) * step;
  const width = 1000, height = 200, left = 40, bottom = 24;
  const x = (at: number) => left + (days.length === 1 ? (width - left) / 2 : (at * (width - left - 20)) / (days.length - 1) + 10);
  const y = (value: number) => height - bottom - (value / ceiling) * (height - bottom - 10);
  const label = (date: string) => new Intl.DateTimeFormat(language, { month: "short", day: "numeric", timeZone: "UTC" }).format(new Date(`${date}T00:00:00Z`));
  const ticks = Array.from({ length: ceiling / step + 1 }, (_, at) => at * step);
  const shown = days.map((date, at) => ({ date, at })).filter(({ at }) => days.length <= 7 || at % Math.ceil(days.length / 7) === 0 || at === days.length - 1);
  return (
    <figure className="m-analytics-chart">
      <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={series.map((one) => one.name).join(", ")}>
        {ticks.map((tick) => (
          <g key={tick}>
            <line x1={left} x2={width} y1={y(tick)} y2={y(tick)} className="m-analytics-grid" />
            <text x={left - 8} y={y(tick) + 4} textAnchor="end">{tick}</text>
          </g>
        ))}
        {shown.map(({ date, at }) => <text key={date} x={x(at)} y={height - 4} textAnchor="middle">{label(date)}</text>)}
        {series.map((one) => (
          <g key={one.name} style={{ color: one.color }}>
            <polyline fill="none" stroke="currentColor" strokeWidth={2} points={one.values.map((value, at) => `${x(at)},${y(value)}`).join(" ")} />
            {one.values.map((value, at) => <circle key={at} cx={x(at)} cy={y(value)} r={4} fill="currentColor"><title>{`${label(days[at]!)} · ${value}`}</title></circle>)}
          </g>
        ))}
      </svg>
      <figcaption>
        {series.map((one) => <span key={one.name}><i style={{ color: one.color }} />{one.name}</span>)}
      </figcaption>
    </figure>
  );
}

const WINDOWS = [["daily", "anDaily", "anDailyActive"], ["weekly", "anWeekly", "anWeeklyActive"], ["monthly", "anMonthly", "anMonthlyActiveUsers"]] as const;
const PLACES: [string, Word][] = [["public", "anPublic"], ["private", "anPrivate"], ["dm", "anDms"]];

export default function AnalyticsOverview(props: AdminShared) {
  const { t, language } = props;
  const [read, setRead] = useState<Overview | null>(null);
  const [why, setWhy] = useState("");
  const [span, setSpan] = useState<(typeof WINDOWS)[number][0]>("monthly");
  const [tab, setTab] = useState<"when" | "read" | "sent">("when");
  useEffect(() => {
    void callMethod("analytics.overview").then((answer) => (answer.ok ? setRead(answer as unknown as Overview) : setWhy(whyWords(t, answer.error))));
  }, []);
  if (why) return <p className="m-field-error" role="alert">{why}</p>;
  if (!read) return <div aria-busy="true" />;
  const dates = read.days.map((one) => one.date);
  const chosen = WINDOWS.find(([id]) => id === span)!;
  const sum = (values: number[]) => values.reduce((all, one) => all + one, 0);
  const save = () => {
    const rows = [["date", "daily", "weekly", "monthly", "messages", "files"], ...read.days.map((one) => [one.date, one.daily, one.weekly, one.monthly, one.messages, one.files].map(String))];
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([`﻿${rows.map((row) => row.join(",")).join("\r\n")}`], { type: "text/csv" }));
    link.download = `overview-${read.date}.csv`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 10_000);
  };
  const shares = (counts: Record<string, number>) => {
    const all = Math.max(1, sum(Object.values(counts)));
    return (
      <ul className="m-analytics-shares">
        {PLACES.map(([id, word]) => (
          <li key={id}>
            <span>{t(word)}</span>
            <span className="m-analytics-share"><i style={{ width: `${(100 * (counts[id] ?? 0)) / all}%` }} /></span>
            <span>{Math.round((100 * (counts[id] ?? 0)) / all)}%</span>
          </li>
        ))}
      </ul>
    );
  };
  return (
    <div className="m-analytics">
      <AdminHead title={t("anOverview")}>
        <span className="m-analytics-tools">
          <span className="m-analytics-period">{t("anLast28")}</span>
          <button type="button" className="m-outline" onClick={save}>{t("anExport")}</button>
        </span>
      </AdminHead>
      <DataLine t={t} language={language} date={read.date} updated={read.updated} />
      <h2>{t("anMembership")}</h2>
      <div className="m-analytics-cards">
        <div><strong>{read.members.total}</strong><span>{t("anTotal")}</span></div>
        <div><strong>{read.members.claimed}</strong><span>{t("anClaimed")}</span></div>
        <div><strong>{read.members.active}</strong><span>{t("anMonthlyActive")}</span></div>
      </div>
      <h2>{t("anActiveTitle")}</h2>
      <p className="m-dim">{t("anActiveHelp")}</p>
      <select aria-label={t("anActiveTitle")} value={span} onChange={(event) => setSpan(event.target.value as typeof span)}>
        {WINDOWS.map(([id, word]) => <option key={id} value={id}>{t(word)}</option>)}
      </select>
      <Chart language={language} days={dates} series={[
        { name: t(chosen[2]), color: "var(--m-kit-good)", values: read.days.map((one) => one[span]) },
        { name: t("anPosters"), color: "var(--m-link)", values: read.days.map((one) => one[`posters_${span}`]) },
      ]} />
      <h2>{t("anWhereTitle")}</h2>
      <p className="m-dim">{t("anWhereHelp")}</p>
      <div className="m-tabs m-analytics-tabs" role="tablist">
        {([["when", "anWhen"], ["read", "anReadWhere"], ["sent", "anSentWhere"]] as const).map(([id, word]) => (
          <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>
        ))}
      </div>
      {tab === "when" ? (
        <>
          <div className="m-analytics-cards"><div><strong>{sum(read.days.map((one) => one.messages))}</strong><span>{t("anMemberMessages")}</span></div></div>
          <Chart language={language} days={dates} series={[{ name: t("anMemberMessages"), color: "var(--m-choice-purple)", values: read.days.map((one) => one.messages) }]} />
        </>
      ) : shares(tab === "read" ? read.read : read.sent)}
      <h2>{t("anFilesTitle")}</h2>
      <p className="m-dim">{t("anFilesHelp")}</p>
      <div className="m-analytics-cards"><div><strong>{sum(read.days.map((one) => one.files))}</strong><span>{t("anFiles")}</span></div></div>
      <Chart language={language} days={dates} series={[{ name: t("anFiles"), color: "var(--m-choice-cyan)", values: read.days.map((one) => one.files) }]} />
      <footer className="m-analytics-note">
        <strong>{t("anNoteTitle")}</strong>
        <p>{t("anNote")}</p>
      </footer>
    </div>
  );
}
