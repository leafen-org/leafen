// The windows of one of the company's groups (GroupDetail.tsx):
// connecting it to workspaces — which, then whether its people must be in
// each —, to channels, and whether it may be mentioned and by what handle.
import { useState, type ReactNode } from "react";

import { callMethod, list } from "./adminCalls";
import { Over } from "../Confirm";
import { refusalWords, whyWords } from "../FailedLine";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import { useRead, type Read } from "../useRead";
import type { Words } from "../words";
import type { Team } from "./GroupDetail";
import type { CompanyGroup } from "./Groups";
import { listed } from "../namesSaid";

// The most channels one group is connected to.
const CHANNELS = 100;

function Window(props: { t: Words; title: string; sub?: string; onClose: () => void; children: ReactNode }) {
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-ig-window" role="dialog" aria-label={props.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <div>
            <h2>{props.title}</h2>
            {props.sub && <p className="m-dialog-sub">{props.sub}</p>}
          </div>
          <button type="button" className="m-icon-button" aria-label={props.t("close")} onClick={props.onClose}><I.Close size={20} /></button>
        </div>
        {props.children}
      </div>
    </Over>
  );
}

/** Connecting the group to workspaces: picked first, then which of them its
 * people must be in. Until the organization's workspaces are read nothing is
 * said of them: a failed read says why, never that all are connected. */
export function ConnectWorkspaces(props: { t: Words; group: CompanyGroup; teams: Read<Team>; onClose: () => void; onDone: (said: string) => void }) {
  const { t, group } = props;
  const [find, setFind] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const [required, setRequired] = useState<string[]>([]);
  const [step, setStep] = useState<"pick" | "required">("pick");
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState("");
  const left = props.teams.items.filter((one) => !group.teams.some((team) => team.id === one.id));
  const read = props.teams.known && !props.teams.why;
  const shown = left.filter((one) => one.name.toLowerCase().includes(find.trim().toLowerCase()));
  const flip = (now: string[], id: string) => (now.includes(id) ? now.filter((one) => one !== id) : [...now, id]);
  const connect = async () => {
    setBusy(true);
    setRefusal("");
    // The required ones and the others, each in a call of its own.
    for (const must of [true, false]) {
      const ids = picked.filter((id) => required.includes(id) === must);
      if (!ids.length) continue;
      const answer = await callMethod("admin.usergroups.addTeams", { usergroup_id: group.id, team_ids: ids.join(","), auto_provision: String(must) });
      if (!answer.ok) {
        setBusy(false);
        return setRefusal(whyWords(t, answer.error));
      }
    }
    props.onDone(t("igConnectedSays", { group: group.name }));
  };
  if (step === "required") {
    return (
      <Window t={t} title={t("igConnectWorkspaces")} sub={group.name} onClose={props.onClose}>
        <p className="m-dialog-sub">{t("igRequiredHelp")}</p>
        {picked.length > 1 && (
          <label className="m-switch m-ig-switch">
            <span>{t("igAllRequired")}</span>
            <input type="checkbox" role="switch" checked={required.length === picked.length} onChange={(event) => setRequired(event.target.checked ? picked : [])} />
          </label>
        )}
        <div className="m-ig-list">
          {props.teams.items.filter((one) => picked.includes(one.id)).map((one) => (
            <label key={one.id} className="m-switch m-ig-switch">
              <span>{one.name}<small>{t(required.includes(one.id) ? "igRequired" : "igOptional")}</small></span>
              <input type="checkbox" role="switch" aria-label={t("igRequireIn", { team: one.name })} checked={required.includes(one.id)} onChange={() => setRequired(flip(required, one.id))} />
            </label>
          ))}
        </div>
        {refusal && <p className="m-start-error" role="alert">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" disabled={busy} onClick={() => setStep("pick")}>{t("accessPrevious")}</button>
          <button type="button" className="m-green" aria-busy={busy} disabled={busy} onClick={() => void connect()}>{t("igConnectWorkspaces")}</button>
        </div>
      </Window>
    );
  }
  return (
    <Window t={t} title={t("igConnectWorkspaces")} sub={group.name} onClose={props.onClose}>
      <p className="m-dialog-sub">{t("igConnectHelp")}</p>
      <input className="m-ig-find" autoFocus value={find} placeholder={t("igFindWorkspaces")} aria-label={t("igFindWorkspaces")} onChange={(event) => setFind(event.target.value)} />
      <div className="m-ig-list">
        {shown.map((one) => (
          <label key={one.id} className="m-choice">
            <input type="checkbox" checked={picked.includes(one.id)} onChange={() => setPicked(flip(picked, one.id))} />
            <span>{one.name}</span>
          </label>
        ))}
        <ReadEnd t={t} read={props.teams} words={t("workspacesFailed")} />
        {read && shown.length === 0 && <p className="m-empty">{t(left.length ? "kitNone" : "igAllConnected")}</p>}
      </div>
      <div className="m-modal-buttons">
        <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
        <button type="button" className="m-green" disabled={!picked.length} onClick={() => setStep("required")}>{t("next")}</button>
      </div>
    </Window>
  );
}

type Found = { id: string; name: string; is_private: boolean; is_general: boolean; is_org_wide?: boolean; internal_team_ids?: string[] | null };

/** Connecting the group to channels: of the workspaces its people must be
 * in, or shared with the whole organization. */
export function ConnectChannels(props: { t: Words; group: CompanyGroup; teams: Read<Team>; connected: string[]; onClose: () => void; onDone: (said: string) => void }) {
  const { t, group, connected } = props;
  const [find, setFind] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState("");
  const must = group.teams.filter((one) => one.auto_provision).map((one) => one.id);
  const read = useRead<Found>(`channels|${find.trim()}`, async (cursor) => {
    const answer = await callMethod("admin.conversations.search", { query: find.trim(), limit: "100", sort: "name", search_channel_types: "exclude_archived", ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: list<Found>(answer, "conversations") ?? [], next: String(answer.next_cursor ?? "") } : { why: answer.error };
  });
  const shown = read.items.filter((one) => !connected.includes(one.id) && (one.is_org_wide ? !one.is_general : (one.internal_team_ids ?? []).some((id) => must.includes(id))));
  const place = (one: Found) => (one.is_org_wide ? t("igWholeOrg") : listed((one.internal_team_ids ?? []).map((id) => props.teams.items.find((team) => team.id === id)?.name).filter(Boolean)));
  const full = connected.length + picked.length >= CHANNELS;
  const connect = async () => {
    setBusy(true);
    setRefusal("");
    const answer = await callMethod("admin.usergroups.addChannels", { usergroup_id: group.id, channel_ids: picked.join(",") });
    setBusy(false);
    if (!answer.ok) return setRefusal(whyWords(t, answer.error));
    props.onDone(t("igConnectedSays", { group: group.name }));
  };
  return (
    <Window t={t} title={t("igConnectChannels")} sub={group.name} onClose={props.onClose}>
      <p className="m-dialog-sub">{t("igConnectChannelsHelp")}</p>
      <input className="m-ig-find" autoFocus value={find} placeholder={t("searchChannels")} aria-label={t("searchChannels")} onChange={(event) => setFind(event.target.value)} />
      <div className="m-ig-list">
        {shown.map((one) => (
          <label key={one.id} className="m-choice">
            <input type="checkbox" checked={picked.includes(one.id)} disabled={full && !picked.includes(one.id)}
              onChange={() => setPicked(picked.includes(one.id) ? picked.filter((id) => id !== one.id) : [...picked, one.id])} />
            <span>{one.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />} {one.name}<small>{place(one)}</small></span>
          </label>
        ))}
        <ReadEnd t={t} read={read} words={t("channelsFailed")} />
        {props.teams.why && <ReadEnd t={t} read={props.teams} words={t("workspacesFailed")} />}
        {read.known && !read.left && shown.length === 0 && <p className="m-empty">{t(must.length ? "kitNone" : "igNeedsRequired")}</p>}
      </div>
      {full && <p className="m-field-help" role="status">{t("igChannelsFull")}</p>}
      {refusal && <p className="m-start-error" role="alert">{refusal}</p>}
      <div className="m-modal-buttons">
        <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
        <button type="button" className="m-green" aria-busy={busy} disabled={busy || !picked.length} onClick={() => void connect()}>{t("igConnectChannels")}</button>
      </div>
    </Window>
  );
}

/** Whether messages may mention the group, and by what handle. */
export function MentionWindow(props: { t: Words; group: CompanyGroup; onClose: () => void; onDone: () => void }) {
  const { t, group } = props;
  const [on, setOn] = useState(group.is_visible);
  const [handle, setHandle] = useState(group.handle);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState("");
  const save = async () => {
    setBusy(true);
    setRefusal("");
    const answer = await callMethod("admin.usergroups.update", { id: group.id, ...(handle.trim() ? { handle: handle.trim() } : {}), is_visible: String(on) });
    setBusy(false);
    if (answer.ok) return props.onDone();
    setRefusal(refusalWords(t, answer.error) || (answer.error === "handle_already_exists" ? t("handleTaken") : answer.error === "bad_handle" ? t("handleForm") : whyWords(t, answer.error)));
  };
  return (
    <Window t={t} title={t("igMentionEdit")} sub={group.name} onClose={props.onClose}>
      <form onSubmit={(event) => (event.preventDefault(), void save())}>
        <label className="m-choice">
          <input type="checkbox" checked={on} onChange={(event) => setOn(event.target.checked)} />
          <span>{t("igMentionOn")}<small>{t("igMentionHelp")}</small></span>
        </label>
        {on && (
          <label className="m-profile-field">
            <span className="m-field-label">{t("handleWord")}</span>
            <span className="m-handle-field">
              <span aria-hidden="true">@</span>
              <input autoFocus value={handle} maxLength={80} onChange={(event) => setHandle(event.target.value.replace(/^@/, "").replace(/\s/g, "").toLowerCase())} />
            </span>
            <span className="m-field-help">{t("handleHelp")}</span>
          </label>
        )}
        {refusal && <p className="m-field-error" role="alert">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" aria-busy={busy} disabled={busy || (on && !handle.trim())}>{t("save")}</button>
        </div>
      </form>
    </Window>
  );
}
