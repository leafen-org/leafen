// A channel's details, a window over the channel: its name, topic, description,
// managers and maker, each name, topic and description edited in a small dialog
// of its own; its members to find, and leaving it.
import { useContext, useEffect, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { ChannelSettings } from "./ChannelSettings";
import { SelectField } from "./SelectField";
import { TabCount } from "./TabCount";
import { TabsManager } from "./TabsManager";
import { ChannelApps, ChannelAutomation } from "./ChannelApps";
import { Catch } from "./Under";
import { PeopleContext } from "./usePeople";
import { inviteesGone, withWhoCame } from "./invitees";
import { useLive } from "./liveBus";
import { Confirm } from "./Confirm";
import { AT, ChannelWords, channelText } from "./channelMark";
import { acts, useChannelRules } from "./channelRules";
import { useCopied } from "./copy";
import { ReadFailed, whyWords } from "./FailedLine";
import * as I from "./icons";
import { partsOf } from "./MenuParts";
import { ABOUT } from "./menuOrder";
import { SlackText } from "./mrkdwn";
import { Avatar } from "./ui";
import type { RawChannel } from "./raw";
import type { Words } from "./words";
import { AddPeople } from "./AddPeople";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import { ChannelPlaces, placedIn, type PlacedInfo, type Place } from "./ChannelPlaces";
import { EditDialog, type Editing, type Info } from "./ChannelEdit";
import { ManagersAdd } from "./ManagersAdd";
import { ManagerNames } from "./ManagerNames";
import { listed as inList, noted } from "./namesSaid";

/** The names of the workspaces a channel is in, as its windows say them. */
const placeNames = (info: PlacedInfo, places: Place[]) => inList(placedIn(info, places).map((id) => places.find((one) => one.id === id)?.name ?? id));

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
  // Opened to add people at once (the bot's Invite people); or one of its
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
  org?: string; // the organization and the reader's workspaces of it
  places?: Place[];
  people: { id: string; name: string }[];
  // The star, notifications and huddle under its name.
  buttons?: ReactNode;
}) {
  const { t, language, names, me } = props;
  const [info, setInfo] = useState<Info | null>(() => (props.known ? { ...props.known, name: props.known.name ?? "" } : null));
  // Everyone in it; its people, and its apps (their bots) apart.
  const [joined, setMembers] = useState<string[]>([]);
  const { users, open: openPerson } = useContext(PeopleContext);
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
  // The window adding the channel's managers.
  const [naming, setNaming] = useState(false);
  // What a guest may change of a channel (guest.ts).
  const guestKind = useGuest();
  const rules = useChannelRules(props.channel);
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
    void callMethod("users.info", { user: me }).then((answer) => answer.ok && setAdmin(Boolean(answer.user.is_admin)));
  }, [props.channel]);
  // Who comes and goes while it is open, as its header counts them — an
  // organization taken off it with its people too: read again; made private
  // or public by someone else, what its Settings offer is read again too.
  useLive((event) => {
    const gone = inviteesGone(event);
    if (gone) setMembers((now) => withWhoCame(now, gone));
    if (event.channel !== props.channel) return;
    if (/^(member_(joined|left)_channel|channel_members_changed)$/.test(event.type)) loadMembers();
    else if (/^channel_converted_to_p(rivate|ublic)$/.test(event.type)) loadInfo();
    else if (/^channel_(un)?shared$/.test(event.type)) {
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
  // What a window asks of someone in it, the channel named at AT.
  const asked = ({ id, what }: { id: string; what: string }) =>
    t(what === "make" ? "makeManagerAsk" : what === "unmake" ? "unmakeManagerAsk" : "removeAsk", { name: nameOf(id), channel: `${what === "unmake" ? "#" : "# "}${AT}` });
  const made = new Date(info.created * 1000);
  const madeOn = new Intl.DateTimeFormat(language, { year: "numeric", month: "long", day: "numeric" }).format(made);
  const wanted = query.trim().toLowerCase();
  // 멤버 are its people who aren't guests; 게스트 those who are.
  const guest = (id: string) => Boolean(users[id]?.is_restricted || users[id]?.is_ultra_restricted);
  const listed = members
    .filter((id) => (filter === "managers" ? managers.includes(id) : filter === "members" ? !guest(id) : filter === "guests" ? guest(id) : true))
    .filter((id) => !wanted || nameOf(id).toLowerCase().includes(wanted))
    .sort((a, b) => nameOf(a).localeCompare(nameOf(b), language));

  const mayManage = admin || managers.includes(me);
  // Anyone of a private channel but a guest takes people out of it, by the account types; a frontline member no one.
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

  // Everyone of the workspace who isn't in it yet, but whoever can't be.
  const addEveryone = async () => {
    const others = props.people.filter((person) => !joined.includes(person.id)).map((person) => person.id);
    const answer = others.length > 0 ? await callMethod("conversations.invite", { channel: info.id, users: others.join(","), force: "true" }) : { ok: true as const };
    if (!answer.ok) return answer.error;
    added();
    return "";
  };
  const added = () => {
    setAdding(false);
    loadMembers();
    props.onChanged();
    if (props.only) props.onClose();
  };
  const dialogs = (
    <>
      {adding && (
        <AddPeople
          t={t}
          channel={info}
          isPrivate={info.is_private}
          outside={!info.is_general && acts(rules, "can_invite_external")}
          workspace={props.workspace}
          inviter={names[me]}
          people={props.people}
          members={joined}
          // Of several workspaces, the channel's own people alone.
          org={(props.places?.length ?? 0) < 2 ? undefined : info.is_org_shared ? props.org : placeNames(info, props.places ?? [])}
          teams={(props.places?.length ?? 0) > 1 && !info.is_org_shared ? placedIn(info, props.places ?? []) : undefined}
          // With no one left out of it there is no everyone to add.
          everyone={info.is_private || (props.places?.length ?? 0) > 1 || props.people.every((one) => joined.includes(one.id)) ? undefined : { count: props.people.length, add: addEveryone }}
          onClose={() => (props.only ? props.onClose() : setAdding(false))}
          onAdded={added}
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
      <div className="m-modal m-details" role="dialog" aria-label={channelText(`#${AT}`, info.name, info.is_private)} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2 className="m-details-title">
            {info.is_private ? <I.Lock size={20} /> : <I.Hash size={20} />}
            {info.name}
          </h2>
          <button type="button" className="m-icon-button" data-tab-last="" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {/* An archived channel's: its star and notifications to its people alone (no huddle), no
            members tab. */}
        {(!info.is_archived || info.is_member) && props.buttons}
        <div className="m-tabs m-details-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={tab === "about"} className="m-tab" onClick={() => setTab("about")}>
            {t("about")}
          </button>
          {!info.is_archived && (
            <button type="button" role="tab" aria-selected={tab === "members"} className="m-tab" onClick={() => setTab("members")}>
              <TabCount t={t} word="membersTab" count={joined.length > 0 ? members.length : (info.num_members ?? 0)} />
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
            <TabsManager t={t} channel={info.id} names={names} where={info.is_private ? info.name : `#${info.name}`} ruled onClose={props.onClose} />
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
            partsOf(ABOUT, {
              name: (
                <div className="m-card-row">
                  <div>
                    <strong>{t("channelNameCard")}</strong>
                    <p><ChannelWords said={`# ${AT}`} name={info.name} locked={info.is_private} size={15} /></p>
                  </div>
                  {!guestKind && !frontline && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("channelNameCard") })} onClick={() => setEditing("name")}>{t("edit")}</button>}
                </div>
              ),
              description: (
                <div className="m-card-row">
                  <div>
                    <strong>{t("description")}</strong>
                    <p className={info.purpose?.value ? "" : "m-dim"}>{info.purpose?.value ? <bdi><SlackText text={info.purpose.value} names={names} me={me} /></bdi> : t("addDescription")}</p>
                  </div>
                  {!guestKind && !info.is_archived && acts(rules, "can_set_purpose") && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("description") })} onClick={() => setEditing("purpose")}>{t("edit")}</button>}
                </div>
              ),
              topic: (
                <div className="m-card-row">
                  <div>
                    <strong>{t("topic")}</strong>
                    <p className={info.topic?.value ? "" : "m-dim"}>{info.topic?.value ? <bdi><SlackText text={info.topic.value} names={names} me={me} /></bdi> : t("addTopic")}</p>
                  </div>
                  {!guestKind && !info.is_archived && acts(rules, "can_set_topic") && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("topic") })} onClick={() => setEditing("topic")}>{t("edit")}</button>}
                </div>
              ),
              managers: (
                <div className="m-card-row">
                  <div>
                    <strong className="m-managers-head">{t("managers")} <I.Info size={14} /></strong>
                    <p>
                      {managers.length > 0 ? <ManagerNames language={language} managers={managers} nameOf={nameOf} onOpen={(id) => (props.onClose(), openPerson?.(id))} /> : t("noManagers")}
                      {managers.length === 0 && mayManage && <button type="button" className="m-link-button m-plain-weight" onClick={() => setNaming(true)}>{t("managersAdd")}</button>}
                    </p>
                  </div>
                  {mayManage && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("managers") })} onClick={() => setNaming(true)}>{t("edit")}</button>}
                </div>
              ),
              places: (props.places?.length ?? 0) > 1 && !info.is_general && (
                <ChannelPlaces t={t} info={info} places={props.places ?? []} org={props.org ?? ""} admin={admin} onSaved={() => (loadInfo(), props.onChanged())} />
              ),
              slack: info.slack_channel && (
                <div className="m-card-row">
                  <div>
                    <strong>{t("slackChannelHere")}</strong>
                    <p>{t(info.slack_stopped ? "slackChannelHereStopped" : "slackChannelHereJoined", { channel: info.slack_channel })}</p>
                  </div>
                </div>
              ),
              creator: (
                <div className="m-card-row">
                  <div>
                    <strong>{t("createdBy")}</strong>
                    <p>{t("createdLine", { name: nameOf(info.creator), date: madeOn })}</p>
                  </div>
                </div>
              ),
              id: (
                <div className="m-card-row">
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
                </div>
              ),
              leave: !info.is_general && (!info.is_archived || info.is_member) && mayAddAndLeave(guestKind, info, frontline) && (
                <div className="m-card-row">
                  <button type="button" className="m-danger-link" onClick={() => (props.onClose(), props.onLeave())}>{t("leaveChannel")}</button>
                </div>
              ),
            }).map((part) => <div key={part.key} className="m-card">{part.rows}</div>)
          ) : (
            <>
              <div className="m-members-find">
                <label className="m-directory-field">
                  <I.Search size={16} />
                  <input autoFocus value={query} placeholder={t("findMembers")} onChange={(event) => setQuery(event.target.value)} />
                </label>
                {/* The field says which, its list how many each holds. */}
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
                    {id === me && noted("", t("you"))}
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
          // The channel named with its mark, a private one's lock.
          title={channelText(asked(asking), info.name, info.is_private)}
          head={<ChannelWords said={asked(asking)} name={info.name} locked={info.is_private} size={18} />}
          help={t(asking.what === "make" ? "makeManagerHelp" : asking.what === "unmake" ? "unmakeManagerHelp" : info.is_private ? "removeHelpPrivate" : "removeHelp")}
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
