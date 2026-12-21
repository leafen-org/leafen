// The posting and huddle cards of a channel's settings, as Slack's: what
// anyone may do there said in a line each, and the windows that change it.
import { useState } from "react";

import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act } from "./act";
import { useCopied } from "./copy";
import { broadcast } from "./liveBus";
import { Over } from "./Confirm";
import { useFrontline } from "./guest";
import { GuestAccess } from "./GuestAccess";
import type { ChannelRules, Prefs } from "./channelRules";
import * as I from "./icons";
import { PeoplePicker, type Choice } from "./PeoplePicker";
import type { Word, Words } from "./words";

type Kind = "everyone" | "members" | "admins" | "some";
const KINDS: [Kind, Word][] = [["everyone", "postEveryone"], ["members", "postMembers"], ["admins", "postAdmins"], ["some", "postSome"]];

const kindOf = ({ who_can_post: who }: Prefs): Kind => (!who ? "everyone" : who.user?.length || who.subteam?.length ? "some" : who.type?.includes("ra") ? "members" : "admins");

export function ChannelPermissions(props: {
  t: Words; channel: string; rules: ChannelRules; manages: boolean; people: Choice[]; archived?: boolean;
  // The channel's name, where it says whether guests come in.
  guests?: string;
}) {
  const { t, rules } = props;
  const { prefs } = rules;
  const [editing, setEditing] = useState<"" | "post" | "huddle">("");
  const copied = useCopied();
  // A frontline member begins no huddle (guest.ts).
  const frontline = useFrontline();
  const kind = kindOf(prefs);
  const everyone = prefs.enable_at_channel?.enabled !== false;
  const huddles = prefs.can_huddle?.enabled !== false;
  const edit = (what: "post" | "huddle") => props.manages && <button type="button" className="m-link-button" onClick={() => setEditing(what)}>{t("edit")}</button>;
  return (
    <div className="m-card">
      <div className="m-card-row">
        <div>
          <strong>{t("postRules")}</strong>
          <ul className="m-card-list">
            <li>{t(({ everyone: "postSaysEveryone", members: "postSaysMembers", admins: "postSaysAdmins", some: "postSaysSome" } as const)[kind])}</li>
            <li>{t(prefs.can_thread ? "postSaysNoThreads" : "postSaysThreads")}</li>
            <li>{t(everyone ? "postSaysAt" : "postSaysNoAt")}</li>
          </ul>
        </div>
        {edit("post")}
      </div>
      {props.guests && <GuestAccess t={t} channel={{ id: props.channel, name: props.guests }} allowed={prefs.guest_access?.enabled !== false} manages={props.manages} />}
      <div className="m-card-row">
        <div>
          <strong>{t("huddle")}</strong>
          <p>{t(huddles ? "huddleAllowed" : "huddleNotAllowed")}</p>
          {huddles && !props.archived && (
            <div className="m-card-buttons">
              {!frontline && (
                <button type="button" className="m-plain m-small" onClick={() => broadcast({ type: "open_huddle", channel: props.channel })}>
                  <I.Headphones size={14} /> {t("huddleStartPlain")}
                </button>
              )}
              <button type="button" className="m-plain m-small" onClick={() => void copied.copy("huddle", `${linkOrigin()}/messenger/huddle/${props.channel}`)}>
                <I.LinkIcon size={14} /> {t(copied.said === "huddle" ? "copied" : "huddleCopyLink")}
              </button>
            </div>
          )}
        </div>
        {edit("huddle")}
      </div>
      {editing === "post" && <PostWindow {...props} kind={kind} everyone={everyone} onClose={() => setEditing("")} />}
      {editing === "huddle" && <HuddleRule {...props} on={huddles} onClose={() => setEditing("")} />}
    </div>
  );
}

const keep = (channel: string, prefs: Record<string, unknown>) => act("admin.conversations.setConversationPrefs", { channel_id: channel, prefs: JSON.stringify(prefs) });

function Window(props: { t: Words; title: string; ready?: boolean; onClose: () => void; onSave: () => Promise<unknown>; children: React.ReactNode }) {
  const { t } = props;
  const [going, setGoing] = useState(false);
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-channel-rules" role="dialog" aria-label={props.title} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), setGoing(true), void props.onSave().then((went) => (setGoing(false), went && props.onClose())))}>
        <div className="m-dialog-head">
          <h2>{props.title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {props.children}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={going || props.ready === false}>{t("saveChanges")}</button>
        </div>
      </form>
    </Over>
  );
}

/** The posting window alone, as the admin pages' channel list opens it from a channel's ⋯. */
export function PostingWindow(props: { t: Words; channel: string; rules: ChannelRules; people: Choice[]; onClose: () => void }) {
  return <PostWindow {...props} kind={kindOf(props.rules.prefs)} everyone={props.rules.prefs.enable_at_channel?.enabled !== false} />;
}

function PostWindow(props: { t: Words; channel: string; rules: ChannelRules; people: Choice[]; kind: Kind; everyone: boolean; onClose: () => void }) {
  const { t } = props;
  const [kind, setKind] = useState(props.kind);
  const [people, setPeople] = useState(props.rules.prefs.who_can_post?.user ?? []);
  const [threads, setThreads] = useState(!props.rules.prefs.can_thread);
  const [everyone, setEveryone] = useState(props.everyone);
  const save = () => {
    const who = kind === "everyone" ? null : { type: [kind === "members" ? "ra" : "admin"], ...(kind === "some" ? { user: people } : {}) };
    return keep(props.channel, { who_can_post: who, can_thread: kind === "everyone" || threads ? null : who, enable_at_here: { enabled: everyone }, enable_at_channel: { enabled: everyone } });
  };
  return (
    <Window t={t} title={t("channelRules")} ready={kind !== "some" || people.length > 0} onClose={props.onClose} onSave={save}>
      <fieldset className="m-kit-options">
        <legend>{t("postWho")}</legend>
        {KINDS.map(([id, word]) => <label key={id}><input type="radio" name="who" checked={kind === id} onChange={() => setKind(id)} /><span>{t(word)}</span></label>)}
      </fieldset>
      {kind === "some" && <PeoplePicker t={t} label={t("postSome")} placeholder={t("wfPickPeople")} choices={props.people} picked={people} onPick={setPeople} />}
      <hr />
      <div className="m-kit-options">
        {kind !== "everyone" && <label><input type="checkbox" checked={threads} onChange={(event) => setThreads(event.target.checked)} /><span>{t("postThreads")}<small>{t("postThreadsHelp")}</small></span></label>}
        <label><input type="checkbox" checked={everyone} onChange={(event) => setEveryone(event.target.checked)} /><span>{t("postAt")}<small>{t("postAtHelp")}</small></span></label>
      </div>
    </Window>
  );
}

function HuddleRule(props: { t: Words; channel: string; on: boolean; onClose: () => void }) {
  const { t } = props;
  const [on, setOn] = useState(props.on);
  return (
    <Window t={t} title={t("huddleAllowAsk")} onClose={props.onClose} onSave={() => keep(props.channel, { can_huddle: { enabled: on } })}>
      <div className="m-kit-options" role="radiogroup" aria-label={t("huddleAllowAsk")}>
        {([[true, "huddleAllowYes"], [false, "huddleAllowNo"]] as [boolean, Word][]).map(([value, word]) => (
          <label key={word}><input type="radio" name="huddle" checked={on === value} onChange={() => setOn(value)} /><span>{t(word)}</span></label>
        ))}
      </div>
    </Window>
  );
}

/** Asks before a channel is deleted for good, as Slack does. */
export function DeleteChannel(props: { t: Words; onClose: () => void; onArchive: () => void; onYes: () => void }) {
  const { t } = props;
  const [sure, setSure] = useState(false);
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-channel-rules" role="dialog" aria-label={t("deleteChannelAsk")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("deleteChannelAsk")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("deleteChannelHelp")} <strong>{t("cannotUndo")}</strong></p>
        <p>{t("deleteChannelNote")}</p>
        <ul>
          <li>{t("deleteChannelFiles")}</li>
          <li>{t("deleteChannelArchiveBefore")}<button type="button" className="m-marker-link" onClick={props.onArchive}>{t("deleteChannelArchive")}</button>{t("deleteChannelArchiveAfter")}</li>
        </ul>
        <div className="m-modal-buttons">
          <label className="m-kit-sure"><input type="checkbox" checked={sure} onChange={(event) => setSure(event.target.checked)} /> {t("deleteChannelSure")}</label>
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-red" disabled={!sure} onClick={props.onYes}>{t("deleteChannelYes")}</button>
        </div>
      </div>
    </Over>
  );
}
