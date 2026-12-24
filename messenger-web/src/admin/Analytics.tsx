// A workspace's analytics overview, or its organization's (org): the members, the active and writing
// people of each day over a day, a week or 28 days, where messages are written
// and read, and the files added — the days up to yesterday, read once a day.
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { callMethod } from "./adminCalls";
import { whyWords } from "../FailedLine";
import { saveAsCsv } from "../saveAsFile";
import { SelectField } from "../SelectField";
import * as I from "../icons";
import { formatNumber, type Word, type Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { listed } from "../namesSaid";
import { PeriodField, periodArgs, usePeriod, type PeriodState } from "./Period";

type Day = { date: string; daily: number; weekly: number; monthly: number; posters_daily: number; posters_weekly: number; posters_monthly: number; messages: number; files: number; clips?: number };
type Overview = { date: string; updated: number; members: { total: number; claimed: number; active: number }; days: Day[]; sent: Record<string, number>; read: Record<string, number> };

/** The line under a page's title: whose day the data is, and how long ago it was gathered. */
export function DataLine({ t, language, date, updated }: { t: Words; language: string; date: string; updated: number }) {
  const hours = Math.max(0, Math.round((Date.now() / 1000 - updated) / 3600));
  const ago = new Intl.RelativeTimeFormat(language, { numeric: "always" }).format(hours >= 24 ? -Math.round(hours / 24) : -hours, hours >= 24 ? "day" : "hour");
  return <p className="m-dim m-analytics-date">{t("anDataLine", { date: new Date(`${date}T00:00:00`).toLocaleDateString(language, { dateStyle: "medium" }), ago })}</p>;
}

/** Days drawn as dots joined by lines, a series each, on lines of round numbers. */
export function Chart({ language, days, series }: { language: string; days: string[]; series: { name: string; color: string; values: number[] }[] }) {
  const top = Math.max(1, ...series.flatMap((one) => one.values));
  const step = top <= 5 ? 1 : Math.ceil(top / 5 / 5) * 5;
  const ceiling = Math.ceil(top / step) * step;
  // Drawn at the width it has, so its words keep their size on a phone too.
  const own = useRef<HTMLElement>(null);
  const [width, setWidth] = useState(1000);
  useLayoutEffect(() => {
    if (!own.current) return;
    const seen = new ResizeObserver(([entry]) => entry && entry.contentRect.width > 0 && setWidth(Math.round(entry.contentRect.width)));
    seen.observe(own.current);
    return () => seen.disconnect();
  }, []);
  const height = 200, left = 40, bottom = 24;
  const x = (at: number) => left + (days.length === 1 ? (width - left) / 2 : (at * (width - left - 20)) / (days.length - 1) + 10);
  const y = (value: number) => height - bottom - (value / ceiling) * (height - bottom - 10);
  const label = (date: string) => new Intl.DateTimeFormat(language, { month: "short", day: "numeric", timeZone: "UTC" }).format(new Date(`${date}T00:00:00Z`));
  const ticks = Array.from({ length: ceiling / step + 1 }, (_, at) => at * step);
  // As many days named as there is room for, seven at most, the last always.
  const each = Math.ceil(days.length / Math.max(2, Math.min(7, Math.floor(width / 90))));
  const shown = days.map((date, at) => ({ date, at })).filter(({ at }) => at === days.length - 1 || (at % each === 0 && days.length - 1 - at >= each / 2));
  return (
    <figure ref={own} className="m-analytics-chart">
      <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label={listed(series.map((one) => one.name))}>
        {ticks.map((tick) => (
          <g key={tick}>
            <line x1={left} x2={width} y1={y(tick)} y2={y(tick)} className="m-analytics-grid" />
            <text x={left - 8} y={y(tick) + 4} textAnchor="end">{formatNumber(tick)}</text>
          </g>
        ))}
        {shown.map(({ date, at }) => <text key={date} x={at === days.length - 1 && at ? width : x(at)} y={height - 4} textAnchor={at === days.length - 1 && at ? "end" : "middle"}>{label(date)}</text>)}
        {series.map((one) => (
          <g key={one.name} style={{ color: one.color }}>
            <polyline fill="none" stroke="currentColor" strokeWidth={2} points={one.values.map((value, at) => `${x(at)},${y(value)}`).join(" ")} />
            {one.values.map((value, at) => <circle key={at} cx={x(at)} cy={y(value)} r={4} fill="currentColor"><title>{`${label(days[at]!)} · ${formatNumber(value)}`}</title></circle>)}
          </g>
        ))}
      </svg>
      <figcaption>
        {series.map((one) => <span key={one.name}><i style={{ color: one.color }} />{one.name}</span>)}
      </figcaption>
    </figure>
  );
}

/** Numbers in groups, a bar each, its height the group's among them. */
export function Bars({ groups }: { groups: { name: string; value: number }[] }) {
  const top = Math.max(1, ...groups.map((one) => one.value));
  return (
    <ul className="m-analytics-bars">
      {groups.map((one) => (
        <li key={one.name}>
          <span>{formatNumber(one.value)}</span>
          <i style={{ height: `${(100 * one.value) / top}%` }} />
          <span>{one.name}</span>
        </li>
      ))}
    </ul>
  );
}

/** A card of one number, with what it counts opened under it. */
export function NumberCard({ value, name, about }: { value: string; name: string; about?: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <strong>{value}</strong>
      {about ? (
        <button type="button" className="m-analytics-about" aria-expanded={open} onClick={() => setOpen(!open)}>{name} {open ? <I.CaretUp size={12} /> : <I.Caret size={12} />}</button>
      ) : <span>{name}</span>}
      {open && <p className="m-dim">{about}</p>}
    </div>
  );
}

/** What an analytics page reads of its days, and why where it couldn't. */
export function useAnalytics<T>(t: Words, method: string, period: PeriodState): { read: T | null; why: string } {
  const [read, setRead] = useState<T | null>(null);
  const [why, setWhy] = useState("");
  const asked = periodArgs(period);
  useEffect(() => {
    let stale = false;
    void callMethod(method, asked).then((answer) => {
      if (stale) return;
      if (!answer.ok) return setWhy(whyWords(t, answer.error));
      setWhy("");
      setRead(answer as unknown as T);
    });
    return () => void (stale = true);
  }, [method, asked.from, asked.to]);
  return { read, why };
}

const WINDOWS = [["daily", "anDaily", "anDailyActive"], ["weekly", "anWeekly", "anWeeklyActive"], ["monthly", "anMonthly", "anMonthlyActiveUsers"]] as const;
const PLACES: [string, Word][] = [["public", "anPublic"], ["private", "anPrivate"], ["dm", "anDms"]];

export default function AnalyticsOverview(props: AdminShared & { org?: boolean }) {
  const { t, language, org } = props;
  const [period, setPeriod] = usePeriod();
  const { read, why } = useAnalytics<Overview>(t, org ? "analytics.organization.overview" : "analytics.overview", period);
  const [span, setSpan] = useState<(typeof WINDOWS)[number][0]>("monthly");
  const [tab, setTab] = useState<"when" | "read" | "sent">("when");
  const chosen = WINDOWS.find(([id]) => id === span)!;
  const sum = (values: number[]) => values.reduce((all, one) => all + one, 0);
  const save = () => {
    if (!read) return;
    const rows = [["date", "daily", "weekly", "monthly", "messages", "files"], ...read.days.map((one) => [one.date, one.daily, one.weekly, one.monthly, one.messages, one.files].map(String))];
    saveAsCsv(`${org ? "organization" : "overview"}-${read.date}.csv`, rows);
  };
  const head = (
    <AdminHead title={t(org ? "anOrgOverview" : "anOverview")}>
      <span className="m-analytics-tools">
        <PeriodField t={t} language={language} days={28} value={period} onChange={setPeriod} />
        <button type="button" className="m-outline" disabled={!read} onClick={save}>{t("anExport")}</button>
      </span>
    </AdminHead>
  );
  if (why || !read) return <div className="m-analytics">{head}{why ? <p className="m-field-error" role="alert">{why}</p> : <div aria-busy="true" />}</div>;
  const dates = read.days.map((one) => one.date);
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
      {head}
      <DataLine t={t} language={language} date={read.date} updated={read.updated} />
      <h2>{t("anMembership")}</h2>
      <div className="m-analytics-cards">
        <NumberCard value={formatNumber(read.members.total)} name={t("anTotal")} about={t("anTotalAbout")} />
        <NumberCard value={formatNumber(read.members.claimed)} name={t("anClaimed")} about={t("anClaimedAbout")} />
        <NumberCard value={formatNumber(read.members.active)} name={t("anMonthlyActive")} about={t("anMonthlyActiveAbout")} />
      </div>
      <h2>{t(org ? "anOrgActiveTitle" : "anActiveTitle")}</h2>
      <p className="m-dim">{t("anActiveHelp")}</p>
      {/* The chart's select: 136 wide, 28 high in 13px words. */}
      <div className="m-analytics-span">
        <SelectField small label={t(org ? "anOrgActiveTitle" : "anActiveTitle")} value={span} onChange={(value) => setSpan(value as typeof span)}
          options={WINDOWS.map(([id, word]) => ({ value: id, label: t(word) }))} />
      </div>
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
          <div className="m-analytics-cards"><div><strong>{formatNumber(sum(read.days.map((one) => one.messages)))}</strong><span>{t("anMemberMessages")}</span></div></div>
          <Chart language={language} days={dates} series={[{ name: t("anMemberMessages"), color: "var(--m-chart-warm)", values: read.days.map((one) => one.messages) }]} />
        </>
      ) : shares(tab === "read" ? read.read : read.sent)}
      <h2>{t("anFilesTitle")}</h2>
      <p className="m-dim">{t("anFilesHelp")}</p>
      <div className="m-analytics-cards">
        <div><strong>{formatNumber(sum(read.days.map((one) => one.files)))}</strong><span>{t("anFiles")}</span></div>
        {org && <div><strong>{formatNumber(sum(read.days.map((one) => one.clips ?? 0)))}</strong><span>{t("anClips")}</span></div>}
      </div>
      <Chart language={language} days={dates} series={[
        { name: t("anFiles"), color: "var(--m-link)", values: read.days.map((one) => one.files) },
        ...(org ? [{ name: t("anClips"), color: "var(--m-chart-warm)", values: read.days.map((one) => one.clips ?? 0) }] : []),
      ]} />
      <footer className="m-analytics-note">
        <strong>{t("anNoteTitle")}</strong>
        <p>{t("anNote")}</p>
      </footer>
    </div>
  );
}
