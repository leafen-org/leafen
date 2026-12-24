// A user group: the pane in the thread's place — its name and handle, editing
// its members and channels, its ⋮ (its details edited, its ID copied, turned
// off and on again), its members and channels in tabs — and the windows that
// make one in two steps or edit one. A guest, who may neither join nor mention
// a group, changes none (guest.ts): its pane offers them its ID to copy and its
// people's profiles alone.
import { useContext, useState, type ReactNode } from "react";

import { sayCant } from "./act";
import { callMethod } from "./api";
import { Confirm, Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import type { Channel } from "./Frame";
import * as I from "./icons";
import { usePaneHead } from "./sidePane";
import { PeoplePicker, type Choice } from "./PeoplePicker";
import { useGuest } from "./guest";
import { PresenceMark } from "./Presence";
import { TabCount } from "./TabCount";
import { Avatar } from "./ui";
import { keepUsergroup, useUsergroups, type Usergroup } from "./usergroups";
import { PeopleContext } from "./usePeople";
import type { Word, Words } from "./words";
import { noted } from "./namesSaid";

type Names = { names: Record<string, string>; channels: Channel[] };

/** What a call about a group refused, in words. */
function refusalWords(t: Words, why: string): string {
  const said: Record<string, Word> = { handle_already_exists: "handleTaken", invalid_handle: "handleForm", no_name: "groupNeedsName", no_users_provided: "groupNeedsPeople" };
  return said[why] ? t(said[why]) : whyWords(t, why);
}

function usePeopleChoices(names: Record<string, string>): Choice[] {
  const { users } = useContext(PeopleContext);
  return Object.entries(names)
    .filter(([id]) => !users[id]?.deleted)
    .map(([id, name]) => ({ id, name, icon: <Avatar name={name} size={20} id={id} />, note: users[id]?.profile?.title }));
}

const channelChoices = (channels: Channel[]): Choice[] =>
  channels.map((channel) => ({ id: channel.id, name: channel.name, icon: channel.isPrivate ? <I.Lock size={15} /> : <I.Hash size={15} /> }));

function Dialog(props: { t: Words; title: string; sub?: string; onClose: () => void; children: ReactNode }) {
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-group-dialog" role="dialog" aria-label={props.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <div>
            <h2>{props.title}</h2>
            {props.sub && <p className="m-dialog-sub">{props.sub}</p>}
          </div>
          <button type="button" className="m-icon-button" aria-label={props.t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {props.children}
      </div>
    </Over>
  );
}

/** Making a group (its details, then its people), or editing one's details. */
export function UsergroupDialog(props: Names & { t: Words; me: string; group?: Usergroup; onClose: () => void; onMade?: (group: Usergroup) => void }) {
  const { t, group } = props;
  const [step, setStep] = useState(1);
  const [name, setName] = useState(group?.name ?? "");
  const [handle, setHandle] = useState(group?.handle ?? "");
  const [purpose, setPurpose] = useState(group?.description ?? "");
  const [channels, setChannels] = useState<string[]>(group?.prefs?.channels ?? []);
  const [people, setPeople] = useState<string[]>([props.me]);
  const [refusal, setRefusal] = useState("");
  const [busy, setBusy] = useState(false);
  const choices = usePeopleChoices(props.names);
  const save = async () => {
    setBusy(true);
    const fields = { name: name.trim(), handle: handle.trim(), description: purpose.trim(), channels: channels.join(",") };
    const answer = group ? await callMethod("usergroups.update", { ...fields, usergroup: group.id }) : await callMethod("usergroups.create", { ...fields, users: people.join(",") });
    setBusy(false);
    if (!answer.ok) {
      setRefusal(refusalWords(t, answer.error));
      if (answer.error !== "no_users_provided") setStep(1);
      return;
    }
    const kept = answer.usergroup;
    keepUsergroup(kept);
    props.onMade?.(kept);
    props.onClose();
  };
  if (step === 2) {
    return (
      <Dialog t={t} title={t("addMembers")} sub={name} onClose={props.onClose}>
        <PeoplePicker t={t} autoFocus label={t("addMembers")} placeholder={t("searchByName")} choices={choices} picked={people} onPick={setPeople} />
        {refusal && <p className="m-field-error" role="alert">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={() => setStep(1)}>{t("stepBack")}</button>
          <button type="button" className="m-green" disabled={busy || people.length === 0} onClick={() => void save()}>{t("createGroup")}</button>
        </div>
      </Dialog>
    );
  }
  return (
    <Dialog t={t} title={t(group ? "editUsergroup" : "createUsergroup")} onClose={props.onClose}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          setRefusal("");
          if (group) void save();
          else setStep(2);
        }}
      >
        <label className="m-profile-field">
          <span className="m-field-label">{t("nameWord")}</span>
          <input autoFocus={!group?.is_idp_group} value={name} maxLength={100} readOnly={group?.is_idp_group} placeholder={t("groupExample")} onChange={(event) => setName(event.target.value)} />
          {group?.is_idp_group && <span className="m-field-help">{t("groupFromServer")}</span>}
        </label>
        <label className="m-profile-field">
          <span className="m-field-label">{t("handleWord")}</span>
          <span className="m-handle-field">
            <span aria-hidden="true">@</span>
            <input value={handle} maxLength={80} onChange={(event) => setHandle(event.target.value.replace(/^@/, "").replace(/\s/g, "").toLowerCase())} />
          </span>
          <span className="m-field-help">{t("handleHelp")}</span>
        </label>
        <label className="m-profile-field">
          <span className="m-field-label">{t("purposeOptional")}</span>
          <input value={purpose} maxLength={140} onChange={(event) => setPurpose(event.target.value)} />
        </label>
        <div className="m-profile-field">
          <span className="m-field-label">{t("channels")}</span>
          <PeoplePicker t={t} label={t("channels")} placeholder={t("findChannels")} choices={channelChoices(props.channels)} picked={channels} onPick={setChannels} />
          <span className="m-field-help">{t("groupChannelsHelp")}</span>
        </div>
        {refusal && <p className="m-field-error" role="alert">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={busy || !name.trim() || !handle.trim()}>{t(group ? "save" : "next")}</button>
        </div>
      </form>
    </Dialog>
  );
}

/** Editing who is in a group, or its channels. */
function MembersDialog(props: Names & { t: Words; group: Usergroup; what: "users" | "channels"; onClose: () => void }) {
  const { t, group, what } = props;
  const [picked, setPicked] = useState<string[]>((what === "users" ? group.users : group.prefs?.channels) ?? []);
  const [refusal, setRefusal] = useState("");
  const people = usePeopleChoices(props.names);
  const save = async () => {
    const answer =
      what === "users"
        ? await callMethod("usergroups.users.update", { usergroup: group.id, users: picked.join(",") })
        : await callMethod("usergroups.update", { usergroup: group.id, channels: picked.join(",") });
    if (!answer.ok) return setRefusal(refusalWords(t, answer.error));
    keepUsergroup(answer.usergroup);
    props.onClose();
  };
  return (
    <Dialog t={t} title={t(what === "users" ? "editMembers" : "editChannels")} sub={group.name} onClose={props.onClose}>
      <PeoplePicker
        t={t}
        autoFocus
        label={t(what === "users" ? "editMembers" : "editChannels")}
        placeholder={t(what === "users" ? "searchByName" : "findChannels")}
        choices={what === "users" ? people : channelChoices(props.channels)}
        picked={picked}
        onPick={setPicked}
      />
      {what === "channels" && <p className="m-field-help">{t("groupChannelsHelp")}</p>}
      {refusal && <p className="m-field-error" role="alert">{refusal}</p>}
      <div className="m-modal-buttons">
        <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
        <button type="button" className="m-green" onClick={() => void save()}>{t("save")}</button>
      </div>
    </Dialog>
  );
}

export function UsergroupPane(props: Names & {
  t: Words;
  me: string;
  id: string;
  onClose: () => void;
  onOpenChannel: (id: string) => void;
  onCopy: (text: string, said: string) => void;
}) {
  const { t } = props;
  const people = useContext(PeopleContext);
  const group = useUsergroups()[props.id];
  const [tab, setTab] = useState<"members" | "channels">("members");
  const [more, setMore] = useState<string | null>(null);
  const [editing, setEditing] = useState<"details" | "users" | "channels" | null>(null);
  const [asking, setAsking] = useState<"off" | string | null>(null);
  const guest = useGuest();
  const head = usePaneHead(props.onClose);
  if (!group) return null;
  // A company group's handle and channels are the administrators' to change
  // (the server refuses anyone else), and its people the server's.
  const changes = !guest && (!group.is_idp_group || Boolean(people.users[props.me]?.is_admin));
  const peopled = changes && !group.is_idp_group;
  const users = group.users ?? [];
  const channels = group.prefs?.channels ?? [];
  const off = Boolean(group.date_delete);
  const run = async (method: string, args: Record<string, string>) => {
    const answer = await callMethod(method, { usergroup: group.id, ...args });
    if (answer.ok) keepUsergroup(answer.usergroup as Usergroup);
    else sayCant(refusalWords(t, answer.error));
  };
  const menu = (id: string, items: [string, () => void, boolean?][]) => (
    <span className="m-activity-filterholder">
      <button type="button" className="m-outline m-profile-dots" aria-label={t("moreActions")} onClick={() => setMore(more === id ? null : id)}><I.Kebab size={20} /></button>
      {more === id && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setMore(null)} />
          <div className="m-menu m-profile-more" role="menu">
            {items.map(([label, act, danger]) => (
              <button key={label} type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (setMore(null), act())}>{label}</button>
            ))}
          </div>
        </>
      )}
    </span>
  );
  return (
    <aside className="m-thread m-profile m-group-pane" aria-label={t("usergroup")}>
      <div className="m-thread-head">
        <div>
          {head.back && <button type="button" className="m-icon-button" aria-label={t("back")} title={t("back")} onClick={head.back}><I.CaretLeft size={18} /></button>}
          <span className="m-shortcuts-title">{t("usergroup")}</span>
        </div>
        {head.close && <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={head.close}><I.Close size={18} /></button>}
      </div>
      <div className="m-profile-body">
        <div className="m-profile-name"><h2>{group.name}</h2></div>
        <p className="m-profile-quiet"><bdi>@{group.handle}</bdi>{off && ` · ${t("kindDeactivated")}`}</p>
        {group.description && <p className="m-profile-line">{group.description}</p>}
        {group.is_idp_group && <p className="m-profile-quiet">{t("groupFromServer")}</p>}
        <div className="m-profile-buttons">
          {peopled && <button type="button" className="m-outline" disabled={off} onClick={() => setEditing("users")}>{t("editMembers")}</button>}
          {changes && <button type="button" className="m-outline" disabled={off} onClick={() => setEditing("channels")}>{t("editChannels")}</button>}
          {menu("group", changes ? [
            [t("copyGroupID"), () => props.onCopy(group.id, t("copied"))],
            [t("editUsergroupDots"), () => setEditing("details")],
            off ? [t("enableGroup"), () => void run("usergroups.enable", {})] : [t("disableGroup"), () => setAsking("off"), true],
          ] : [[t("copyGroupID"), () => props.onCopy(group.id, t("copied"))]])}
        </div>
      </div>
      <div className="m-tabs m-group-tabs" role="tablist">
        <button type="button" role="tab" className="m-tab" aria-selected={tab === "members"} onClick={() => setTab("members")}><TabCount t={t} word="membersTab" count={users.length} /></button>
        <button type="button" role="tab" className="m-tab" aria-selected={tab === "channels"} onClick={() => setTab("channels")}><TabCount t={t} word="channelsTab" count={channels.length} /></button>
      </div>
      {tab === "members"
        ? users.map((id) => (
            <div key={id} className="m-member-row">
              {/* The row opens the person's profile, their picture and their full name too. */}
              <button type="button" className="m-group-person" onClick={() => people.open?.(id)}>
                <Avatar name={props.names[id] ?? id} size={36} id={id} />
                <strong>{id === props.me ? noted(props.names[id] ?? id, t("meWord")) : props.names[id] ?? id}</strong>
                <PresenceMark t={t} id={id} size={15} />
                {id !== props.me && people.users[id]?.profile?.display_name && <span>{people.users[id]?.profile?.real_name}</span>}
              </button>
              {menu(id, peopled ? [
                [t("viewProfile"), () => people.open?.(id)],
                [t("removeFromGroup"), () => setAsking(id), true],
              ] : [[t("viewProfile"), () => people.open?.(id)]])}
            </div>
          ))
        : channels.length === 0
        ? (
          <div className="m-group-none">
            <strong>{t("groupNoChannels")}</strong>
            <p>{t("groupChannelsHelp")}</p>
            {changes && <button type="button" className="m-outline" disabled={off} onClick={() => setEditing("channels")}>{t("editChannels")}</button>}
          </div>
        )
        : channels.map((id) => {
            const channel = props.channels.find((one) => one.id === id);
            return (
              <button key={id} type="button" className="m-member-row m-group-channel" disabled={!channel} onClick={() => props.onOpenChannel(id)}>
                {channel?.isPrivate || !channel ? <I.Lock size={16} /> : <I.Hash size={16} />} <strong>{channel?.name ?? t("typePrivate")}</strong>
              </button>
            );
          })}
      {editing === "details" && <UsergroupDialog t={t} me={props.me} names={props.names} channels={props.channels} group={group} onClose={() => setEditing(null)} />}
      {(editing === "users" || editing === "channels") && (
        <MembersDialog t={t} names={props.names} channels={props.channels} group={group} what={editing} onClose={() => setEditing(null)} />
      )}
      {asking && (
        <Confirm
          t={t}
          title={t(asking === "off" ? "disableGroupAsk" : "removeFromGroupAsk", { name: asking === "off" ? group.name : (props.names[asking] ?? asking) })}
          help={asking === "off" ? t("disableGroupHelp") : undefined}
          yes={t(asking === "off" ? "disableGroup" : "removeWord")}
          danger
          onClose={() => setAsking(null)}
          onYes={() => {
            const who = asking;
            setAsking(null);
            if (who === "off") void run("usergroups.disable", {});
            else void run("usergroups.users.update", { users: users.filter((id) => id !== who).join(",") });
          }}
        />
      )}
    </aside>
  );
}
