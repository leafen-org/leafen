// The analytics tables, as Slack's: the members' and the public channels'
// use over the last 30 days, last month or chosen days, the columns picked
// in a window of their own (kept on this browser), sorted by any of them,
// found by name and saved as CSV. Slack sends the CSV once it is made; here
// it is saved at once, as the messenger has no Slackbot to send it.
import { useEffect, useMemo, useState } from "react";

import { callMethod } from "../api";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { DataLine } from "./Analytics";

type Row = Record<string, string | number | undefined>;
type Column = { id: string; word: Word; kind: "text" | "number" | "date" | "day" | "role"; group: "basics" | "activity" };

const ROLES: Record<string, Word> = {
  primary_owner: "rolePrimaryOwner", owner: "roleOwner", admin: "roleAdmin", member: "roleMember",
  multi_channel_guest: "roleGuest", single_channel_guest: "roleSingleGuest",
};

const MEMBER_COLUMNS: Column[] = [
  { id: "user_id", word: "anColUserId", kind: "text", group: "basics" },
  { id: "name", word: "anColUsername", kind: "text", group: "basics" },
  { id: "display_name", word: "anColDisplay", kind: "text", group: "basics" },
  { id: "email", word: "anColEmail", kind: "text", group: "basics" },
  { id: "account_type", word: "anColType", kind: "role", group: "basics" },
  { id: "created", word: "anColCreated", kind: "date", group: "basics" },
  { id: "claimed", word: "anColClaimed", kind: "date", group: "basics" },
  { id: "deactivated", word: "anColDeactivated", kind: "date", group: "basics" },
  { id: "active_days", word: "anColActiveDays", kind: "number", group: "activity" },
  { id: "active_days_desktop", word: "anColActiveDesktop", kind: "number", group: "activity" },
  { id: "active_days_android", word: "anColActiveAndroid", kind: "number", group: "activity" },
  { id: "active_days_ios", word: "anColActiveIOS", kind: "number", group: "activity" },
  { id: "messages_posted", word: "anColPosted", kind: "number", group: "activity" },
  { id: "channel_messages_posted", word: "anColChannelPosted", kind: "number", group: "activity" },
  { id: "reactions_added", word: "anColReactions", kind: "number", group: "activity" },
  { id: "last_active", word: "anColLast", kind: "day", group: "activity" },
  { id: "last_active_desktop", word: "anColLastDesktop", kind: "day", group: "activity" },
  { id: "last_active_android", word: "anColLastAndroid", kind: "day", group: "activity" },
  { id: "last_active_ios", word: "anColLastIOS", kind: "day", group: "activity" },
];
const MEMBER_FIRST = ["account_type", "created", "active_days", "messages_posted"];

const CHANNEL_COLUMNS: Column[] = [
  { id: "created", word: "anColChCreated", kind: "date", group: "basics" },
  { id: "external_orgs", word: "anColExternal", kind: "number", group: "basics" },
  { id: "last_active", word: "anColLast", kind: "day", group: "basics" },
  { id: "total_members", word: "anColTotal", kind: "number", group: "basics" },
  { id: "full_members", word: "anColFull", kind: "number", group: "basics" },
  { id: "guests", word: "anColGuests", kind: "number", group: "basics" },
  { id: "messages_posted", word: "anColPosted", kind: "number", group: "activity" },
  { id: "messages_posted_by_members", word: "anColByMembers", kind: "number", group: "activity" },
  { id: "members_who_posted", word: "anColPosters", kind: "number", group: "activity" },
  { id: "members_who_posted_change", word: "anColPostersChange", kind: "number", group: "activity" },
  { id: "members_who_viewed", word: "anColViewers", kind: "number", group: "activity" },
  { id: "reactions_added", word: "anColReactions", kind: "number", group: "activity" },
  { id: "members_who_reacted", word: "anColReactors", kind: "number", group: "activity" },
];
const CHANNEL_FIRST = ["created", "total_members", "messages_posted", "members_who_posted", "members_who_viewed"];

/** The period a table reads: the last 30 days, last month, or days chosen. */
function periodArgs(period: string, from: string, to: string): Record<string, string> {
  if (period === "month") {
    const now = new Date();
    const first = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1));
    const last = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), 0));
    return { from: first.toISOString().slice(0, 10), to: last.toISOString().slice(0, 10) };
  }
  return period === "range" && from && to ? { from, to } : {};
}

/** The columns window: every column by its group, found by name, picked or not. */
function ColumnEditor({ t, columns, chosen, first, onDone }: { t: Words; columns: Column[]; chosen: string[]; first: string[]; onDone: (chosen: string[]) => void }) {
  const [picked, setPicked] = useState(chosen);
  const [find, setFind] = useState("");
  const shown = columns.filter((one) => t(one.word).toLowerCase().includes(find.trim().toLowerCase()));
  return (
    <div className="m-modal-back" role="presentation" onClick={() => onDone(picked)}>
      <div className="m-modal m-analytics-columns" role="dialog" aria-label={t("anColumns")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("anColumns")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => onDone(picked)}><I.Close size={18} /></button>
        </div>
        <div className="m-analytics-columns-bar">
          <button type="button" className="m-marker-link" onClick={() => setPicked(columns.map((one) => one.id))}>{t("anSelectAll")}</button>
          <span aria-hidden="true">|</span>
          <button type="button" className="m-marker-link" onClick={() => setPicked(first)}>{t("anResetColumns")}</button>
          <input value={find} placeholder={t("anFilterColumns")} aria-label={t("anFilterColumns")} onChange={(event) => setFind(event.target.value)} />
        </div>
        <div className="m-analytics-columns-list">
          {(["basics", "activity"] as const).map((group) => (
            <fieldset key={group}>
              <legend>{t(group === "basics" ? "anBasics" : "anActivity")}</legend>
              {shown.filter((one) => one.group === group).map((one) => (
                <label key={one.id}>
                  <input type="checkbox" checked={picked.includes(one.id)}
                    onChange={(event) => setPicked((now) => (event.target.checked ? [...now, one.id] : now.filter((id) => id !== one.id)))} />
                  {t(one.word)}
                </label>
              ))}
            </fieldset>
          ))}
        </div>
        <div className="m-dialog-foot">
          <span className="m-dim">{t("anColumnsChosen", { count: picked.length })}</span>
          <button type="button" className="m-outline" onClick={() => onDone(picked)}>{t("anDone")}</button>
        </div>
      </div>
    </div>
  );
}

function AnalyticsTable(props: AdminShared & { kind: "members" | "channels" }) {
  const { t, language, kind } = props;
  const columns = kind === "members" ? MEMBER_COLUMNS : CHANNEL_COLUMNS;
  const first = kind === "members" ? MEMBER_FIRST : CHANNEL_FIRST;
  const keyName = `messenger.analytics.${kind}`;
  const [chosen, setChosen] = useState<string[]>(() => JSON.parse(localStorage.getItem(keyName) ?? "null") ?? first);
  const [editing, setEditing] = useState(false);
  const [period, setPeriod] = useState("30");
  const [range, setRange] = useState({ from: "", to: "" });
  const [find, setFind] = useState("");
  const [sort, setSort] = useState<{ by: string; down: boolean }>({ by: "name", down: false });
  const [read, setRead] = useState<{ date: string; updated: number; rows: Row[] } | null>(null);
  const [why, setWhy] = useState("");
  useEffect(() => {
    setRead(null);
    void callMethod(`analytics.${kind}`, periodArgs(period, range.from, range.to)).then((answer) => {
      if (!answer.ok) return setWhy(whyWords(t, answer.error));
      setWhy("");
      setRead({ date: String(answer.date), updated: Number(answer.updated), rows: (answer[kind] as Row[]) ?? [] });
    });
  }, [period, range.from, range.to]);
  const dateOf = (seconds: number) => new Intl.DateTimeFormat("sv-SE", { timeZone: "UTC" }).format(new Date(seconds * 1000));
  const cell = (row: Row, column: Column): string => {
    const value = row[column.id];
    if (value === undefined || value === "" || value === 0 && (column.kind === "date" || column.kind === "day")) return "";
    if (column.kind === "role") return ROLES[String(value)] ? t(ROLES[String(value)]!) : String(value);
    if (column.kind === "date" || column.kind === "day") return dateOf(Number(value));
    return String(value);
  };
  const rows = useMemo(() => {
    const wanted = find.trim().toLowerCase();
    const found = (read?.rows ?? []).filter((row) => String(row.name ?? "").toLowerCase().includes(wanted) || String(row.display_name ?? "").toLowerCase().includes(wanted));
    const value = (row: Row) => row[sort.by] ?? "";
    return [...found].sort((a, b) => {
      const left = value(a), right = value(b);
      const order = typeof left === "number" && typeof right === "number" ? left - right : String(left).localeCompare(String(right), language);
      return sort.down ? -order : order;
    });
  }, [read, find, sort, language]);
  const picked = columns.filter((one) => chosen.includes(one.id));
  const nameOf = (row: Row) => String(kind === "members" ? row.display_name || row.real_name || row.name : row.name);
  const save = () => {
    const quote = (word: string) => `"${word.replace(/"/g, '""').replace(/^([=+\-@])/, "'$1")}"`;
    const lines = [[t("anColName"), ...picked.map((one) => t(one.word))], ...rows.map((row) => [nameOf(row), ...picked.map((one) => cell(row, one))])];
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([`﻿${lines.map((line) => line.map(quote).join(",")).join("\r\n")}`], { type: "text/csv" }));
    link.download = `${kind}-${read?.date ?? ""}.csv`;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 10_000);
  };
  const lastMonth = new Intl.DateTimeFormat(language, { month: "long", timeZone: "UTC" }).format(new Date(Date.UTC(new Date().getUTCFullYear(), new Date().getUTCMonth() - 1, 1)));
  const header = (id: string, label: string, number = false) => (
    <th key={id} className={number ? "m-analytics-number" : undefined} aria-sort={sort.by === id ? (sort.down ? "descending" : "ascending") : undefined}>
      <button type="button" className="m-analytics-sort" onClick={() => setSort((now) => ({ by: id, down: now.by === id ? !now.down : id !== "name" }))}>
        {label} <I.Sort size={12} />
      </button>
    </th>
  );
  return (
    <div className="m-analytics">
      <AdminHead title={t(kind === "members" ? "anMembersTitle" : "anChannelsTitle")} />
      {read && <DataLine t={t} language={language} date={read.date} updated={read.updated} />}
      <div className="m-admin-bar m-analytics-band">
        <span>{t(kind === "members" ? "anMemberCount" : "anChannelCount", { count: rows.length })}</span>
        <button type="button" className="m-marker-link" disabled={!read} onClick={save}>{t("anCsv")}</button>
        <button type="button" className="m-marker-link" onClick={() => setEditing(true)}>{t("anColumns")}</button>
        <span className="m-analytics-band-right">
          {kind === "channels" && <span className="m-dim" title={t("anPublicOnlyHelp")}>{t("anPublicOnly")} <I.Info size={12} /></span>}
          <select aria-label={t("anPeriod")} value={period} onChange={(event) => setPeriod(event.target.value)}>
            <option value="30">{t("anLast30")}</option>
            <option value="month">{t("anLastMonth", { month: lastMonth })}</option>
            <option value="range">{t("anRange")}</option>
          </select>
          {period === "range" && (
            <>
              <input type="date" aria-label={t("anFrom")} value={range.from} onChange={(event) => setRange((now) => ({ ...now, from: event.target.value }))} />
              <input type="date" aria-label={t("anTo")} value={range.to} onChange={(event) => setRange((now) => ({ ...now, to: event.target.value }))} />
            </>
          )}
          <input value={find} placeholder={t(kind === "members" ? "anFilterMembers" : "anFilterChannels")} aria-label={t(kind === "members" ? "anFilterMembers" : "anFilterChannels")}
            onChange={(event) => setFind(event.target.value)} />
        </span>
      </div>
      {why && <p className="m-field-error" role="alert">{why}</p>}
      {!read && !why && <div aria-busy="true" />}
      {read && (
        <div className="m-admin-table m-analytics-table">
          <table>
            <thead><tr>{header("name", t("anColName"))}{picked.map((one) => header(one.id, t(one.word), one.kind === "number"))}</tr></thead>
            <tbody>
              {rows.map((row) => (
                <tr key={String(row.user_id ?? row.channel_id)}>
                  <td>{kind === "channels" ? `# ${row.name}` : nameOf(row)}</td>
                  {picked.map((one) => <td key={one.id} className={one.kind === "number" ? "m-analytics-number" : undefined}>{cell(row, one)}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {editing && (
        <ColumnEditor t={t} columns={columns} chosen={chosen} first={first}
          onDone={(next) => (setEditing(false), setChosen(next), localStorage.setItem(keyName, JSON.stringify(next)))} />
      )}
    </div>
  );
}

export function AnalyticsMembers(props: AdminShared) {
  return <AnalyticsTable {...props} kind="members" />;
}

export function AnalyticsChannels(props: AdminShared) {
  return <AnalyticsTable {...props} kind="channels" />;
}
