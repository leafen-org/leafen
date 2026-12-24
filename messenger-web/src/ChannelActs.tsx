// What a channel's members do there themselves, lines of its settings in an
// organization of several workspaces: whether the workspace's automated
// messages are said in it, and — each turned off for them, left to those who
// manage the channel — archiving it, inviting people of other organizations,
// its workflows, its description and its topic. Guests have none of their own.
import { useState } from "react";

import { AT, ChannelWords } from "./channelMark";
import { keep, Window } from "./ChannelPermissions";
import type { ChannelRules, MemberAct } from "./channelRules";
import { Confirm } from "./Confirm";
import * as I from "./icons";
import type { Word, Words } from "./words";

const ACTS: [MemberAct, Word][] = [
  ["can_archive", "actArchive"],
  ["can_invite_external", "actInvite"],
  ["can_manage_workflows", "actWorkflows"],
  ["can_set_purpose", "actPurpose"],
  ["can_set_topic", "actTopic"],
];

type Line = { t: Words; channel: { id: string; name: string; is_private?: boolean }; rules: ChannelRules; manages: boolean };

/** Whether the workspace's automated messages are said there. */
export function AutomatedRow({ t, channel, rules, manages }: Line) {
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const on = rules.prefs.automated_messages?.enabled !== false;
  const turn = async () => {
    setBusy(true);
    const went = await keep(channel.id, { automated_messages: { enabled: !on } });
    setBusy(false);
    if (went) setAsking(false);
  };
  return (
    <div className="m-card-row">
      <div>
        <strong>{t("autoReplies")}</strong>
        <p className="m-card-state">
          {on ? <I.Check size={16} className="m-state-on" /> : <I.Close size={16} className="m-state-off" />}
          {t(on ? "autoHereOn" : "autoHereOff")}
        </p>
      </div>
      {manages && <button type="button" className="m-link-button" onClick={() => setAsking(true)}>{t(on ? "turnOff" : "turnOn")}</button>}
      {asking && (
        <Confirm t={t} title={t(on ? "autoHereOffTitle" : "autoHereOnTitle")} yes={t(on ? "turnOff" : "turnOn")} off={busy} onClose={() => setAsking(false)} onYes={() => void turn()}>
          <p><ChannelWords said={t(on ? "autoHereOffHelp" : "autoHereOnHelp", { channel: AT })} name={channel.name} locked={channel.is_private} size={15} /></p>
        </Confirm>
      )}
    </div>
  );
}

/** What its members do themselves, and its window. */
export function MemberActsRow({ t, channel, rules, manages }: Line) {
  const [editing, setEditing] = useState(false);
  const may = ACTS.filter(([act]) => rules.prefs[act]?.enabled !== false);
  return (
    <div className="m-card-row">
      <div>
        <strong>{t("memberActs")}</strong>
        {may.length === 0 && <p>{t("memberActsNone")}</p>}
        {may.map(([act, word]) => <p key={act} className="m-card-state"><I.Check size={16} className="m-state-on" />{t(word)}</p>)}
      </div>
      {manages && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("memberActs") })} onClick={() => setEditing(true)}>{t("edit")}</button>}
      {editing && <MemberActsWindow t={t} channel={channel.id} may={may.map(([act]) => act)} onClose={() => setEditing(false)} />}
    </div>
  );
}

function MemberActsWindow({ t, channel, may, onClose }: { t: Words; channel: string; may: MemberAct[]; onClose: () => void }) {
  const [on, setOn] = useState(may);
  const [before] = useState(may);
  const changed = ACTS.filter(([act]) => on.includes(act) !== before.includes(act));
  return (
    <Window t={t} title={t("memberActsTitle")} ready={changed.length > 0} onClose={onClose}
      onSave={() => keep(channel, Object.fromEntries(changed.map(([act]) => [act, { enabled: on.includes(act) }])))}>
      <fieldset className="m-kit-options">
        <legend>{t("memberActsCan")}</legend>
        {ACTS.map(([act, word]) => (
          <label key={act}>
            <input type="checkbox" checked={on.includes(act)} onChange={(event) => setOn(event.target.checked ? [...on, act] : on.filter((one) => one !== act))} />
            <span>{t(word)}</span>
          </label>
        ))}
      </fieldset>
    </Window>
  );
}

/** What its guests may there besides: nothing, whatever its members may. */
export const GuestActsRow = ({ t }: { t: Words }) => (
  <div className="m-card-row">
    <div>
      <strong>{t("guestActs")}</strong>
      <p>{t("guestActsNone")}</p>
    </div>
  </div>
);
