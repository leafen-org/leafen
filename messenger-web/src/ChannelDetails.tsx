// A channel's details, as Slack's window over the channel: its name, topic,
// description, managers and maker, each name, topic and description edited
// in a small dialog of its own; its members to find, and leaving it.
import { useContext, useEffect, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { ChannelSettings } from "./ChannelSettings";
import { SelectField } from "./SelectField";
import { TabsManager } from "./TabsManager";
import { ChannelApps, ChannelAutomation } from "./ChannelApps";
import { Catch } from "./Under";
import { PeopleContext } from "./usePeople";
import { useLive } from "./liveBus";
import { Confirm } from "./Confirm";
import { useCopied } from "./copy";
import { ReadFailed, whyWords } from "./FailedLine";
import * as I from "./icons";
import { SlackText } from "./mrkdwn";
import { Avatar } from "./ui";
import type { RawChannel } from "./raw";
import type { Words } from "./words";
import { AddPeople } from "./AddPeople";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import { ChannelPlaces, placedIn, type PlacedInfo, type Place } from "./ChannelPlaces";
import { EditDialog, type Editing, type Info } from "./ChannelEdit";
import { ManagersAdd } from "./ManagersAdd";

/** The names of the workspaces a channel is in, as its windows say them. */
const placeNames = (info: PlacedInfo, places: Place[]) => placedIn(info, places).map((id) => places.find((one) => one.id === id)?.name ?? id).join(", ");

type Filter = "everyone" | "managers" | "members" | "guests";

// A dialog over the details' window: a click outside closes it alone.


export function ChannelDetails(props: {
  t: Words;
  language: string;
  channel: string;
  // The channel as the sidebar knows it: the window opens with it, what only
  // reading it tells (its managers, who it is shared with) coming after.
  known?: RawChannel;
  tab: "about" | "members" | "apps" | "automation" | "tabs" | "settings";
  // Opened to add people at once (Slackbot's Invite people); or one of its
  // dialogs alone, the channel's beginning's buttons, closing as it closes.
  adding?: boolean;
  only?: "adding" | "purpose" | "topic" | "name";
  me: string;
  names: Record<string, string>;
  onClose: () => void;
  onChanged: () => void;
  onLeft: () => void;
  onLeave: () => void;
  onArchived: () => void;
  // The workspace's name, which making a channel private names.
  workspace?: string;
  org?: string; // the organization and the reader's workspaces of it (Slack's Grid)
  places?: Place[];
  people: { id: string; name: string }[];
  // The star, notifications and huddle under its name.
  buttons?: ReactNode;
}) {
  const { t, language, names, me } = props;
  const [info, setInfo] = useState<Info | null>(() => (props.known ? { ...props.known, name: props.known.name ?? "" } : null));
  // Everyone in it; its people, and its apps (their bots) apart.
  const [joined, setMembers] = useState<string[]>([]);
  const users = useContext(PeopleContext).users;
  const members = joined.filter((id) => !users[id]?.is_bot);
  const apps = joined.filter((id) => users[id]?.is_bot);
  const [tab, setTab] = useState<"about" | "members" | "apps" | "automation" | "tabs" | "settings">(props.tab);
  const [editing, setEditing] = useState<Editing>(props.only && props.only !== "adding" ? props.only : null);
  // Why the last thing done here was refused.
  const [why, setWhy] = useState("");
  // Copying the channel's ID, said for a moment when it copied.
  const copied = useCopied();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("everyone");
  const [adding, setAdding] = useState(Boolean(props.adding) || props.only === "adding");
  // Slack's window adding the channel's managers.
  const [naming, setNaming] = useState(false);
  // What a guest may change of a channel (guest.ts).
  const guestKind = useGuest();
  const frontline = useFrontline();
  const [admin, setAdmin] = useState(false);
  const [menu, setMenu] = useState("");
  const [asking, setAsking] = useState<{ id: string; what: "make" | "unmake" | "remove" } | null>(null);

  // A read that fails says so with trying again, never an empty channel.
  const [readWhy, setReadWhy] = useState("");
  function loadMembers() {
    void callMethod("conversations.members", { channel: props.channel }).then((answer) => {
      if (answer.ok) setMembers(answer.members);
      else if (!answer.ok) setReadWhy(answer.error);
    });
  }
  useEffect(() => {
    loadInfo();
    loadMembers();
    // quiet: an administrator's own actions are offered once known.
    void callMethod("users.info", { user: me }).then((answer) => answer.ok && setAdmin(Boolean((answer.user as { is_admin?: boolean }).is_admin)));
  }, [props.channel]);
  // Who comes and goes while it is open, as its header counts them — an
  // organization taken off it with its people too: read again.
  useLive((event) => {
    if (event.channel !== props.channel) return;
    if (event.type === "member_joined_channel" || event.type === "member_left_channel") loadMembers();
    else if (event.type === "channel_shared" || event.type === "channel_unshared") {
      loadInfo();
      loadMembers();
    }
  });
  function loadInfo() {
    setReadWhy("");
    void callMethod("conversations.info", { channel: props.channel }).then((answer) => {
      if (answer.ok) setInfo({ ...answer.channel, name: answer.channel.name ?? "" });
      else setReadWhy(answer.error);
    });
  }
  const retryRead = () => {
    loadInfo();
    loadMembers();
  };

  if (!info) {
    return readWhy ? (
      <div className="m-modal-back" role="presentation" onClick={props.onClose}>
        <div className="m-modal m-details" role="dialog" onClick={(event) => event.stopPropagation()}>
          <ReadFailed t={t} why={readWhy} words={t("detailsFailed")} onRetry={retryRead} />
        </div>
      </div>
    ) : null;
  }
  const managers = info.channel_managers ?? [];
  const nameOf = (id: string) => names[id] || id;
  const made = new Date(info.created * 1000);
  const madeOn = new Intl.DateTimeFormat(language, { year: "numeric", month: "long", day: "numeric" }).format(made);
  const wanted = query.trim().toLowerCase();
  // Slack's 멤버 are its people who aren't guests; 게스트 those who are.
  const guest = (id: string) => Boolean(users[id]?.is_restricted || users[id]?.is_ultra_restricted);
  const listed = members
    .filter((id) => (filter === "managers" ? managers.includes(id) : filter === "members" ? !guest(id) : filter === "guests" ? guest(id) : true))
    .filter((id) => !wanted || nameOf(id).toLowerCase().includes(wanted))
    .sort((a, b) => nameOf(a).localeCompare(nameOf(b), language));

  const mayManage = admin || managers.includes(me);
  // Anyone of a private channel but a guest takes people out of it, as Slack's account types have it; a frontline member no one.
  const mayRemove = !frontline && (mayManage || (Boolean(info.is_private) && !guestKind));
  async function act(id: string, what: "make" | "unmake" | "remove") {
    if (!info) return;
    setAsking(null);
    setWhy("");
    const answer =
      what === "remove"
        ? await callMethod("conversations.kick", { channel: info.id, user: id })
        : await callMethod(what === "make" ? "admin.roles.addAssignments" : "admin.roles.removeAssignments", { role_id: "Rl0A", entity_ids: info.id, user_ids: id });
    if (!answer.ok) setWhy(answer.error);
    loadInfo();
    loadMembers();
    props.onChanged();
  }

  const dialogs = (
    <>
      {adding && (
        <AddPeople
          t={t}
          channel={info}
          isPrivate={info.is_private}
          outside={!info.is_general}
          workspace={props.workspace}
          inviter={names[me]}
          people={props.people}
          members={joined}
          // Of several workspaces, the channel's own people alone (Slack's Grid).
          org={(props.places?.length ?? 0) < 2 ? undefined : info.is_org_shared ? props.org : placeNames(info, props.places ?? [])}
          teams={(props.places?.length ?? 0) > 1 && !info.is_org_shared ? placedIn(info, props.places ?? []) : undefined}
          onClose={() => (props.only ? props.onClose() : setAdding(false))}
          onAdded={() => {
            setAdding(false);
            loadMembers();
            props.onChanged();
            if (props.only) props.onClose();
          }}
        />
      )}
      {naming && (
        <ManagersAdd t={t} channel={info} members={members.map((id) => ({ id, name: nameOf(id) }))} managers={managers}
          onClose={() => setNaming(false)} onAdded={() => (setNaming(false), loadInfo(), props.onChanged())} />
      )}
      {editing && (
        <EditDialog
          key={editing}
          t={t}
          info={info}
          editing={editing}
          onDrawn={setInfo}
          onClose={() => (props.only ? props.onClose() : setEditing(null))}
          onSaved={(next) => {
            setEditing(null);
            setInfo({ ...info, ...next, channel_managers: info.channel_managers });
            props.onChanged();
            if (props.only) props.onClose();
          }}
        />
      )}
    </>
  );
  if (props.only) return dialogs;
  return (
    <div className="m-modal-back" role="presentation" onClick={props.onClose}>
      <div className="m-modal m-details" role="dialog" aria-label={`#${info.name}`} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2 className="m-details-title">
            {info.is_private ? <I.Lock size={20} /> : <I.Hash size={20} />}
            {info.name}
          </h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {/* An archived channel's, as Slack's: no buttons under its name, no members tab. */}
        {!info.is_archived && props.buttons}
        <div className="m-tabs m-details-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={tab === "about"} className="m-tab" onClick={() => setTab("about")}>
            {t("about")}
          </button>
          {!info.is_archived && (
            <button type="button" role="tab" aria-selected={tab === "members"} className="m-tab" onClick={() => setTab("members")}>
              {t("membersTab", { count: joined.length > 0 ? members.length : (info.num_members ?? 0) })}
            </button>
          )}
          <button type="button" role="tab" aria-selected={tab === "apps"} className="m-tab" onClick={() => setTab("apps")}>
            {apps.length > 0 ? t("appsTab", { count: apps.length }) : t("appsTabNone")}
          </button>
          <button type="button" role="tab" aria-selected={tab === "automation"} className="m-tab" onClick={() => setTab("automation")}>
            {t("automationTab")}
          </button>
          <button type="button" role="tab" aria-selected={tab === "tabs"} className="m-tab" onClick={() => setTab("tabs")}>
            {t("tabsTab")}
          </button>
          <button type="button" role="tab" aria-selected={tab === "settings"} className="m-tab" onClick={() => setTab("settings")}>
            {t("settingsTab")}
          </button>
        </div>
        <div className="m-details-body">
          {why && <p className="m-start-error" role="alert">{whyWords(t, why)}</p>}
          {readWhy && <ReadFailed t={t} why={readWhy} words={t("detailsFailed")} onRetry={retryRead} />}
          {tab === "apps" ? (
            <ChannelApps t={t} channel={info} apps={apps} nameOf={nameOf} joined={joined} onClose={props.onClose}
              workspaceApps={Object.values(users).filter((one) => one.is_bot && !one.deleted).map((one) => ({ id: one.id, name: nameOf(one.id) }))}
              onChanged={() => (loadMembers(), props.onChanged())} />
          ) : tab === "automation" ? (
            <ChannelAutomation t={t} channel={info.id} onClose={props.onClose} />
          ) : tab === "tabs" ? (
            <TabsManager t={t} channel={info.id} onNewTab={props.onClose} />
          ) : tab === "settings" ? (
            <ChannelSettings
              t={t}
              channel={info}
              workspace={(props.places?.length ?? 0) > 1 && !info.is_org_shared ? placeNames(info, props.places ?? []) : (props.workspace ?? "")}
              memberNames={members.map((id) => names[id] ?? id)}
              memberIds={members}
              people={members.map((id) => ({ id, name: names[id] ?? id }))}
              manages={mayManage}
              admin={admin}
              grid={(props.places?.length ?? 0) > 1}
              onRename={() => setEditing("name")}
              onAddPeople={() => setAdding(true)}
              onArchived={props.onArchived}
              onPrivate={() => {
                loadInfo();
                props.onChanged();
              }}
            />
          ) : tab === "about" ? (
            <>
              <div className="m-card">
                <div className="m-card-row">
                  <div>
                    <strong>{t("channelNameCard")}</strong>
                    <p># {info.name}</p>
                  </div>
                  {!guestKind && !frontline && <button type="button" className="m-link-button" onClick={() => setEditing("name")}>{t("edit")}</button>}
                </div>
              </div>
              <div className="m-card">
                <div className="m-card-row">
                  <div>
                    <strong>{t("topic")}</strong>
                    <p className={info.topic?.value ? "" : "m-dim"}>{info.topic?.value ? <SlackText text={info.topic.value} names={names} me={me} /> : t("addTopic")}</p>
                  </div>
                  {!guestKind && <button type="button" className="m-link-button" onClick={() => setEditing("topic")}>{t("edit")}</button>}
                </div>
                <div className="m-card-row">
                  <div>
                    <strong>{t("description")}</strong>
                    <p className={info.purpose?.value ? "" : "m-dim"}>{info.purpose?.value ? <SlackText text={info.purpose.value} names={names} me={me} /> : t("addDescription")}</p>
                  </div>
                  {!guestKind && <button type="button" className="m-link-button" onClick={() => setEditing("purpose")}>{t("edit")}</button>}
                </div>
                {(props.places?.length ?? 0) > 1 && !info.is_general && (
                  <ChannelPlaces t={t} info={info} places={props.places ?? []} org={props.org ?? ""} admin={admin} onSaved={() => (loadInfo(), props.onChanged())} />
                )}
                <div className="m-card-row">
                  <div>
                    <strong className="m-managers-head">{t("managers")} <I.Info size={14} /></strong>
                    <p>
                      {managers.length > 0 ? managers.map(nameOf).join(", ") : t("noManagers")}
                      {managers.length === 0 && mayManage && <button type="button" className="m-link-button m-plain-weight" onClick={() => setNaming(true)}>{t("managersAdd")}</button>}
                    </p>
                  </div>
                  {mayManage && <button type="button" className="m-link-button" onClick={() => setNaming(true)}>{t("edit")}</button>}
                </div>
                <div className="m-card-row">
                  <div>
                    <strong>{t("createdBy")}</strong>
                    <p>{t("createdLine", { name: nameOf(info.creator), date: madeOn })}</p>
                  </div>
                </div>
                {!info.is_general && !info.is_archived && mayAddAndLeave(guestKind, info, frontline) && (
                  <div className="m-card-row">
                    <button type="button" className="m-danger-link" onClick={props.onLeave}>{t("leaveChannel")}</button>
                  </div>
                )}
              </div>
              <p className="m-details-id">
                {t("channelId", { id: info.id })}
                <button
                  type="button"
                  className="m-icon-button"
                  aria-label={copied.said === "id" ? t("copied") : t("copyChannelId")}
                  title={copied.said === "id" ? t("copied") : t("copyChannelId")}
                  onClick={() => void copied.copy("id", info.id)}
                >
                  {copied.said === "id" ? <I.Check size={14} /> : <I.Files size={14} />}
                </button>
              </p>

            </>
          ) : (
            <>
              <div className="m-members-find">
                <label className="m-directory-field">
                  <I.Search size={16} />
                  <input autoFocus value={query} placeholder={t("findMembers")} onChange={(event) => setQuery(event.target.value)} />
                </label>
                {/* As Slack's: the field says which, its list how many each holds. */}
                <SelectField small listWidth={322} label={t("filterBy")} value={filter} onChange={(value) => setFilter(value as Filter)} options={[
                  { value: "everyone", label: t("filterEveryone"), count: members.length },
                  { value: "managers", label: t("filterManagers"), count: managers.length },
                  { value: "members", label: t("filterMembers"), count: members.filter((id) => !guest(id)).length },
                  { value: "guests", label: t("filterGuests"), count: members.filter(guest).length },
                ]} />
              </div>
              {mayAddAndLeave(guestKind, info, frontline) && (
                <button type="button" className="m-member-row" onClick={() => setAdding(true)}>
                  <span className="m-add-person"><I.PersonPlus size={20} /></span>
                  <strong>{t("addPeople")}</strong>
                </button>
              )}
              {listed.map((id) => (
                <div key={id} className="m-member-row">
                  <Avatar name={nameOf(id)} size={36} id={id} />
                  <strong>
                    {nameOf(id)}
                    {id === me && ` (${t("you")})`}
                  </strong>
                  <span className="m-member-end">
                    {managers.includes(id) && <span className="m-manager-chip">{t("channelManager")}</span>}
                    {mayRemove && id !== me && (
                      <span className="m-pick">
                        <button
                          type="button"
                          className="m-icon-button m-member-menu"
                          aria-label={t("moreActions")}
                          aria-expanded={menu === id}
                          onClick={() => setMenu(menu === id ? "" : id)}
                        >
                          <I.Kebab size={16} />
                        </button>
                        {menu === id && <Catch onClose={() => setMenu("")} />}
                        {menu === id && (
                          <div className="m-menu m-pick-menu m-pick-right" role="menu">
                            {mayManage && <button
                              type="button"
                              role="menuitem"
                              onClick={() => {
                                setMenu("");
                                setAsking({ id, what: managers.includes(id) ? "unmake" : "make" });
                              }}
                            >
                              <span>{managers.includes(id) ? t("unmakeManager") : t("makeManager")}</span>
                            </button>}
                            <button
                              type="button"
                              role="menuitem"
                              className="m-danger-item"
                              onClick={() => {
                                setMenu("");
                                setAsking({ id, what: "remove" });
                              }}
                            >
                              <span>{t("removeFromChannel")}</span>
                            </button>
                          </div>
                        )}
                      </span>
                    )}
                  </span>
                </div>
              ))}
            </>
          )}
        </div>
      </div>
      {asking && (
        <Confirm
          t={t}
          title={
            asking.what === "make"
              ? t("makeManagerAsk", { name: nameOf(asking.id), channel: `# ${info.name}` })
              : asking.what === "unmake"
                ? t("unmakeManagerAsk", { name: nameOf(asking.id), channel: `#${info.name}` })
                : t("removeAsk", { name: nameOf(asking.id), channel: `# ${info.name}` })
          }
          help={t(asking.what === "make" ? "makeManagerHelp" : asking.what === "unmake" ? "unmakeManagerHelp" : "removeHelp")}
          yes={t(asking.what === "make" ? "makeManager" : asking.what === "unmake" ? "unmakeManagerYes" : "remove")}
          danger={asking.what === "remove"}
          onClose={() => setAsking(null)}
          onYes={() => void act(asking.id, asking.what)}
        />
      )}
      {dialogs}
    </div>
  );
}
