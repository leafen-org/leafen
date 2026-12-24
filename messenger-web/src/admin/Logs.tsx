// What administrators did, the latest first: narrowed to what was done to
// things of some kinds, by someone, between two days, and saved as a file.
import { useState } from "react";

import { dayField, fromDayField } from "../Calendar";
import { PeoplePicker } from "../PeoplePicker";
import { ReadEnd } from "../ReadEnd";
import { saveAsCsv } from "../saveAsFile";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { callMethod, list, nextCursor, sayWhy } from "./adminCalls";
import { AdminHead, type AdminShared } from "./AdminPage";
import { whatWasDone, whoDid, type Entry } from "./logWords";
import { FilterGroup, TableFilter } from "./TableTools";

// What things are done to, as the server groups them.
const KINDS: [string, Word][] = [["user", "logOfPeople"], ["workspace", "logOfWorkspace"], ["channel", "logOfChannels"], ["app", "logOfApps"], ["workflow", "logOfWorkflows"], ["invite", "logOfInvites"],
  ["usergroup", "logOfGroups"], ["file", "logOfFiles"], ["message", "logOfFound"], ["dlp_rule", "logOfRules"], ["legal_hold", "logOfHolds"], ["barrier", "logOfBarriers"]];
// The most the server gives at once.
const MOST_AT_ONCE = "1000";

export default function Logs({ t, language, people }: AdminShared) {
  const [kinds, setKinds] = useState(new Set<string>());
  const [by, setBy] = useState<string[]>([]);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [saving, setSaving] = useState(false);
  const asked = {
    ...(kinds.size ? { kinds: [...kinds].join(",") } : {}), ...(by[0] ? { actor: by[0] } : {}),
    ...(from ? { oldest: String(fromDayField(from)) } : {}), ...(to ? { latest: String(fromDayField(to, true)) } : {}),
  };
  const page = async (cursor = "", limit = "50") => {
    const answer = await callMethod("admin.logs.list", { ...asked, limit, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: list<Entry>(answer, "entries") ?? [], next: nextCursor(answer) } : { why: answer.error };
  };
  const read = useRead<Entry>(`logs ${JSON.stringify(asked)}`, page);
  const save = async () => {
    setSaving(true);
    const all: Entry[] = [];
    for (let cursor = "", more = true; more; more = Boolean(cursor)) {
      const got = await page(cursor, MOST_AT_ONCE);
      if ("why" in got) return setSaving(false), sayWhy(got.why ?? "");
      all.push(...got.items);
      cursor = got.next;
    }
    setSaving(false);
    saveAsCsv("audit-log.csv", [["date", "actor", "action", "entity_type", "entity", "details"], ...all.map((one) => {
      const entity = Object.values(one.entity).find((value) => value && typeof value === "object");
      return [new Date(one.date_create * 1000).toISOString(), whoDid(t, one), one.action, String(one.entity.type ?? ""), entity?.name || entity?.id || "", JSON.stringify(one.details)];
    })]);
  };
  const today = dayField(Date.now() / 1000);
  return (
    <>
      <AdminHead title={t("adminLogs")} help={t("adminLogsHelp")} />
      <div className="m-admin-bar">
        <button type="button" className="m-marker-link" disabled={!read.known || saving} aria-busy={saving || undefined} onClick={() => void save()}>{t("adminChSave")}</button>
        <span className="m-admin-bar-gap" />
        <TableFilter t={t} count={kinds.size + by.length + (from ? 1 : 0) + (to ? 1 : 0)} onReset={() => (setKinds(new Set()), setBy([]), setFrom(""), setTo(""))}>
          <div className="m-table-filter-group">
            <strong>{t("logWho")}</strong>
            <PeoplePicker t={t} label={t("logWho")} placeholder={t("findMembers")} choices={people} picked={by} opens onPick={(ids) => setBy(ids.slice(-1))} />
          </div>
          <div className="m-table-filter-group">
            <strong>{t("logWhen")}</strong>
            <span className="m-log-days">
              <input type="date" aria-label={t("logFrom")} value={from} max={to || today} onChange={(event) => setFrom(event.target.value)} /> –
              <input type="date" aria-label={t("logTo")} value={to} min={from} max={today} onChange={(event) => setTo(event.target.value)} />
            </span>
          </div>
          <FilterGroup title={t("logOf")} chosen={kinds} onChange={setKinds} choices={KINDS.map(([id, word]) => [id, t(word)])} />
        </TableFilter>
      </div>
      <div className="m-admin-table">
        <table>
          <thead><tr><th>{t("logWhen")}</th><th>{t("logWho")}</th><th>{t("logWhat")}</th></tr></thead>
          <tbody>
            {read.items.map((one) => (
              <tr key={one.id}>
                <td>{new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(one.date_create * 1000))}</td>
                <td>{whoDid(t, one)}</td>
                <td>{whatWasDone(t, one)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("logsFailed")} />
        {read.known && read.items.length === 0 && <p className="m-empty">{t(Object.keys(asked).length ? "kitNone" : "logNone")}</p>}
      </div>
    </>
  );
}
