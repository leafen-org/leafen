// Gathering for a case: everything in the conversations of some people, and
// in some channels, with what was changed and deleted as far as it is kept.
import { useState } from "react";

import { callMethod, cursorOf, list } from "./adminCalls";
import { AT, channelChoice, channelTextOf } from "../channelMark";
import { whyWords } from "../FailedLine";
import { PeoplePicker } from "../PeoplePicker";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { AdminShared } from "./AdminPage";
import { listed } from "../namesSaid";
import "./bridges.css";

type Gathered = { id: string; users: string[]; channels: { id: string; name: string }[]; from: number; to: number; date_created: number; requested_by?: string; download_url: string };
const at = (day: string, end: boolean) => (day ? Math.round(new Date(`${day}T${end ? "23:59:59" : "00:00:00"}`).getTime() / 1000) : 0);

export function Discovery(props: AdminShared) {
  const { t, names } = props;
  const [users, setUsers] = useState<string[]>([]);
  const [channels, setChannels] = useState<string[]>([]);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [why, setWhy] = useState("");
  const read = useRead<Gathered>("discovery", async (cursor) => {
    const answer = await callMethod("admin.discovery.list", cursor ? { cursor } : {});
    return answer.ok ? { items: list<Gathered>(answer, "exports") ?? [], next: cursorOf(answer) } : { why: answer.error };
  });
  const day = (when: number) => new Intl.DateTimeFormat(props.language, { dateStyle: "medium" }).format(new Date(when * 1000));
  const make = async () => {
    const answer = await callMethod("admin.discovery.create", { users: users.join(","), channels: channels.join(","), from: String(at(from, false)), to: String(at(to, true)) });
    if (!answer.ok) return setWhy(answer.error);
    (setWhy(""), setUsers([]), setChannels([]), read.reload());
    window.location.assign((answer.export as Gathered).download_url);
  };
  return (
    <section className="m-admin-chosen">
      <h2>{t("discoveryTitle")}</h2>
      <p className="m-dim">{t("discoveryHelp")}</p>
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      <div className="m-admin-form">
        <div className="m-wf-field"><span>{t("holdPeople")}</span><PeoplePicker t={t} label={t("holdPeople")} placeholder={t("wfPickPeople")} choices={props.people} picked={users} onPick={setUsers} /></div>
        <div className="m-wf-field">
          <span>{t("holdChannels")} <small>{t("optionalWord")}</small></span>
          <PeoplePicker t={t} label={t("holdChannels")} placeholder={t("searchChannels")} choices={props.channels.map(channelChoice)} picked={channels} onPick={setChannels} />
        </div>
        <div className="m-hold-span">
          <label className="m-app-field"><span>{t("holdFrom")} <small>{t("optionalWord")}</small></span><input type="date" value={from} max={to || undefined} onChange={(event) => setFrom(event.target.value)} /></label>
          <label className="m-app-field"><span>{t("holdUntil")} <small>{t("optionalWord")}</small></span><input type="date" value={to} min={from || undefined} onChange={(event) => setTo(event.target.value)} /></label>
        </div>
        <button type="button" className="m-green" disabled={users.length + channels.length === 0} onClick={() => void make()}>{t("discoveryMake")}</button>
      </div>
      {read.items.map((one) => (
        <div key={one.id} className="m-admin-bridge">
          <span>{listed([...one.users.map((id) => names[id] ?? id), ...one.channels.map((channel) => channelTextOf(channel.id, `#${AT}`, channel.name))])}</span>
          <small className="m-dim">{one.requested_by ? names[one.requested_by] : ""}</small>
          <span className="m-dim">{day(one.date_created)}</span>
          <a className="m-link-button" href={one.download_url}>{t("download")}</a>
        </div>
      ))}
      <ReadEnd t={t} read={read} words={t("exportsFailed")} />
    </section>
  );
}
