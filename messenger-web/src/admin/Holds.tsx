// Legal holds: what some people wrote and what was said where they are, kept as
// it was until the hold is released.
import { useState } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod, list } from "./adminCalls";
import { AT, channelChoice, channelText } from "../channelMark";
import { dayField, fromDayField } from "../Calendar";
import { Confirm, Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { PeoplePicker } from "../PeoplePicker";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import { AdminHead, type AdminShared } from "./AdminPage";
import { listed } from "../namesSaid";

type Hold = {
  id: string;
  name: string;
  description: string;
  start_date: number;
  end_date: number;
  users: string[];
  channels: { id: string; name: string; is_private: boolean }[];
  date_created: number;
  date_released: number;
};


export default function Holds(props: AdminShared) {
  const { t, names } = props;
  const [editing, setEditing] = useState<Hold | "new" | null>(null);
  const [releasing, setReleasing] = useState<Hold | null>(null);
  const read = useRead<Hold>("holds", async () => {
    const answer = await callMethod("admin.legalHolds.list");
    return answer.ok ? { items: list<Hold>(answer, "holds") ?? [], next: "" } : { why: answer.error };
  });
  const day = (at: number) => new Intl.DateTimeFormat(props.language, { dateStyle: "medium" }).format(new Date(at * 1000));
  const release = async (hold: Hold) => {
    setReleasing(null);
    const answer = await callMethod("admin.legalHolds.release", { hold_id: hold.id });
    if (!answer.ok) return sayWhy(answer.error);
    props.say(t("holdReleasedSaid"));
    read.reload();
  };
  return (
    <>
      <AdminHead title={t("adminHolds")} help={t("adminHoldsHelp")}><button type="button" className="m-green" onClick={() => setEditing("new")}>{t("holdNew")}</button></AdminHead>
      <div className="m-admin-table">
        <table>
          <thead><tr><th>{t("holdName")}</th><th>{t("holdOver")}</th><th>{t("holdSpan")}</th><th>{t("adminCreated")}</th><th /></tr></thead>
          <tbody>
            {read.items.map((one) => (
              <tr key={one.id} className={one.date_released ? "m-admin-gone" : undefined}>
                <td>{one.name}{one.description && <small className="m-dim"><br />{one.description}</small>}</td>
                <td>{listed([...one.users.map((id) => names[id] ?? id), ...one.channels.map((channel) => channelText(`#${AT}`, channel.name, channel.is_private))])}</td>
                <td>{one.start_date || one.end_date ? `${one.start_date ? day(one.start_date) : ""} – ${one.end_date ? day(one.end_date) : ""}` : t("holdAlways")}</td>
                <td>{day(one.date_created)}</td>
                <td>
                  {one.date_released ? t("holdReleased", { date: day(one.date_released) }) : (
                    <span className="m-app-buttons">
                      <button type="button" className="m-plain m-small" onClick={() => setEditing(one)}>{t("edit")}</button>
                      <button type="button" className="m-plain m-small" onClick={() => setReleasing(one)}>{t("holdRelease")}</button>
                    </span>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <ReadEnd t={t} read={read} words={t("holdsFailed")} />
        {read.known && read.items.length === 0 && <p className="m-empty">{t("holdNone")}</p>}
      </div>
      {editing && <HoldWindow {...props} hold={editing === "new" ? undefined : editing} onClose={() => setEditing(null)} onSaved={() => (setEditing(null), read.reload())} />}
      {releasing && <Confirm t={t} danger title={t("holdReleaseAsk", { name: releasing.name })} help={t("holdReleaseHelp")} yes={t("holdRelease")} onClose={() => setReleasing(null)} onYes={() => void release(releasing)} />}
    </>
  );
}

function HoldWindow(props: AdminShared & { hold?: Hold; onClose: () => void; onSaved: () => void }) {
  const { t, hold } = props;
  const [name, setName] = useState(hold?.name ?? "");
  const [about, setAbout] = useState(hold?.description ?? "");
  const [users, setUsers] = useState(hold?.users ?? []);
  const [channels, setChannels] = useState((hold?.channels ?? []).map((one) => one.id));
  const [from, setFrom] = useState(dayField(hold?.start_date ?? 0));
  const [until, setUntil] = useState(dayField(hold?.end_date ?? 0));
  const [why, setWhy] = useState("");
  const gone = (hold?.channels ?? []).filter((one) => !props.channels.some((known) => known.id === one.id));
  const places = [...props.channels, ...gone].map(channelChoice);
  const save = async () => {
    const answer = await callMethod(hold ? "admin.legalHolds.update" : "admin.legalHolds.create", {
      ...(hold ? { hold_id: hold.id } : {}), name: name.trim(), description: about.trim(), users: users.join(","), channels: channels.join(","),
      // A date is sent once it was changed: one only read stays as it was.
      ...(!hold || from !== dayField(hold.start_date) ? { start_date: String(fromDayField(from)) } : {}),
      ...(!hold || until !== dayField(hold.end_date) ? { end_date: String(fromDayField(until, true)) } : {}),
    });
    if (answer.ok) props.onSaved();
    else setWhy(answer.error);
  };
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-channel-rules" role="dialog" aria-label={t(hold ? "edit" : "holdNew")} onClick={(event) => event.stopPropagation()} onSubmit={(event) => (event.preventDefault(), void save())}>
        <div className="m-dialog-head">
          <h2>{hold ? hold.name : t("holdNew")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        <label className="m-app-field"><span>{t("holdName")}</span><input autoFocus maxLength={100} value={name} onChange={(event) => setName(event.target.value)} /></label>
        <label className="m-app-field"><span>{t("description")} <small>{t("optionalWord")}</small></span><input maxLength={1000} value={about} onChange={(event) => setAbout(event.target.value)} /></label>
        <div className="m-wf-field"><span>{t("holdPeople")}</span><PeoplePicker t={t} label={t("holdPeople")} placeholder={t("wfPickPeople")} choices={props.people} picked={users} onPick={setUsers} /></div>
        <div className="m-wf-field"><span>{t("holdChannels")} <small>{t("optionalWord")}</small></span><PeoplePicker t={t} label={t("holdChannels")} placeholder={t("searchChannels")} choices={places} picked={channels} onPick={setChannels} /></div>
        <div className="m-hold-span">
          <label className="m-app-field"><span>{t("holdFrom")} <small>{t("optionalWord")}</small></span><input type="date" value={from} max={until || undefined} onChange={(event) => setFrom(event.target.value)} /></label>
          <label className="m-app-field"><span>{t("holdUntil")} <small>{t("optionalWord")}</small></span><input type="date" value={until} min={from || undefined} onChange={(event) => setUntil(event.target.value)} /></label>
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!name.trim() || users.length + channels.length === 0}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
