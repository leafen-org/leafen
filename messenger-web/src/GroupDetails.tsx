// A group direct message's details (opened from its header's name or members
// button, at its members): 정보 — its name (changed in the name window), its
// topic and its ID to copy; 멤버 — its people, found by name, and adding people
// (a new group of them all); 탭 — its tab manager; 설정 — its message history
// (as the workspace lets its people), copying its members' names and email
// addresses, and making it a private channel. Emailing the conversation is left
// out (no mail comes into the messenger).
import { type ReactNode, useContext, useEffect, useRef, useState } from "react";

import { drawAbout } from "./channelDrawn";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { useCopied } from "./copy";
import { ReadFailed, whyWords } from "./FailedLine";
import type { Person } from "./Frame";
import { MessageHistory } from "./MessageHistory";
import { SelectField } from "./SelectField";
import { TabsManager } from "./TabsManager";
import { CopyEmails, GroupToChannel } from "./GroupSettings";
import { sayWhy } from "./act";
import { DirectAddPeople } from "./DirectAddPeople";
import { broadcast } from "./liveBus";
import * as I from "./icons";
import { peopleNames } from "./sidebar";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import { useGuest } from "./guest";
import type { Words } from "./words";
import { calledBy } from "./peopleNames";
import { TabCount } from "./TabCount";
import { isOutsider } from "./outsiders";
import { useNameRules } from "./quick";
import { noted } from "./namesSaid";

type Tab = "about" | "members" | "tabs" | "settings";

export function GroupDetails(props: {
  t: Words;
  language: string;
  id: string;
  tab: Tab;
  me: Person;
  name?: string;
  people: Person[];
  // The star, notifications and huddle under its name.
  buttons?: ReactNode;
  // Everyone to add, and the group direct messages there are (to open the
  // one made by adding people: a new one of them all).
  everyone: { id: string; name: string }[];
  names: Record<string, string>;
  groups: string[];
  onClose: () => void;
  onRename: () => void;
}) {
  const { t } = props;
  const [tab, setTab] = useState<Tab>(props.tab);
  const [topic, setTopic] = useState<string | null>(null);
  const [readWhy, setReadWhy] = useState("");
  const [editing, setEditing] = useState(false);
  const [converting, setConverting] = useState(false);
  const [adding, setAdding] = useState(false);
  // A guest sets no topic, and a guest of one channel makes no group (guest.ts).
  const guestKind = useGuest();
  const [made, setMade] = useState("");
  useEffect(() => {
    if (made && props.groups.includes(made)) {
      broadcast({ type: "open_message", channel: made });
      props.onClose();
    }
  }, [made, props.groups]);
  const [query, setQuery] = useState("");
  // 전체 ▾: everyone, its members (not guests), its guests.
  const [kind, setKind] = useState<"everyone" | "members" | "guests">("everyone");
  const { users } = useContext(PeopleContext);
  const guest = (id: string) => Boolean(users[id]?.is_restricted || users[id]?.is_ultra_restricted);
  const copied = useCopied();
  const load = () => {
    setReadWhy("");
    void callMethod("conversations.info", { channel: props.id }).then((answer) => {
      if (answer.ok) setTopic(answer.channel.topic?.value ?? "");
      else setReadWhy(answer.error);
    });
  };
  useEffect(load, [props.id]);
  const everyone = [...props.people, props.me].sort((a, b) => a.name.localeCompare(b.name, props.language));
  const rules = useNameRules();
  const wanted = query.trim().toLowerCase();
  const title = props.name || peopleNames(props.people);
  return (
    <>
    <Over onClose={props.onClose}>
      <div className="m-modal m-details" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2 className="m-details-title">
            <span className="m-group-avatar">{props.people.length}</span>
            {title}
          </h2>
          <button type="button" className="m-icon-button" data-tab-last="" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        {props.buttons}
        <div className="m-tabs m-details-tabs" role="tablist">
          {(["about", "members", "tabs", "settings"] as const).map((one) => (
            <button key={one} type="button" role="tab" aria-selected={tab === one} className="m-tab" onClick={() => setTab(one)}>
              {one === "about" ? t("about") : one === "members" ? <TabCount t={t} word="membersTab" count={everyone.length} /> : one === "tabs" ? t("tabsTab") : t("settingsTab")}
            </button>
          ))}
        </div>
        <div className="m-details-body">
          {readWhy && <ReadFailed t={t} why={readWhy} words={t("detailsFailed")} onRetry={load} />}
          {tab === "about" ? (
            <>
              <div className="m-card">
                <div className="m-card-row">
                  <div>
                    <strong>{t("groupNameCard")}</strong>
                    <p className={props.name ? "" : "m-dim"}>{props.name || t("groupNameAdd")}</p>
                  </div>
                  <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("groupNameCard") })} onClick={props.onRename}>{t("edit")}</button>
                </div>
              </div>
              <div className="m-card">
                <div className="m-card-row">
                  <div>
                    <strong>{t("topic")}</strong>
                    <p className={topic ? "" : "m-dim"}>{topic || t("addTopic")}</p>
                  </div>
                  {!guestKind && <button type="button" className="m-link-button" aria-label={t("editOf", { what: t("topic") })} onClick={() => setEditing(true)}>{t("edit")}</button>}
                </div>
              </div>
              <p className="m-details-id">
                {t("channelId", { id: props.id })}
                <button
                  type="button"
                  className="m-icon-button"
                  aria-label={copied.said === "id" ? t("copied") : t("copyChannelId")}
                  title={copied.said === "id" ? t("copied") : t("copyChannelId")}
                  onClick={() => void copied.copy("id", props.id)}
                >
                  {copied.said === "id" ? <I.Check size={14} /> : <I.Files size={14} />}
                </button>
              </p>
            </>
          ) : tab === "tabs" ? (
            <TabsManager t={t} channel={props.id} names={props.names} where={title} ruled={false} onClose={props.onClose} />
          ) : tab === "members" ? (
            <>
              <div className="m-members-find">
                <label className="m-directory-field">
                  <I.Search size={16} />
                  <input autoFocus value={query} placeholder={t("findMembers")} onChange={(event) => setQuery(event.target.value)} />
                </label>
                <SelectField small listWidth={322} label={t("filterBy")} value={kind} onChange={(value) => setKind(value as typeof kind)} options={[
                  { value: "everyone", label: t("filterEveryone"), count: everyone.length },
                  { value: "members", label: t("filterMembers"), count: everyone.filter((person) => !guest(person.id)).length },
                  { value: "guests", label: t("filterGuests"), count: everyone.filter((person) => guest(person.id)).length },
                ]} />
              </div>
              {guestKind !== "one" && (
                <button type="button" className="m-member-row" onClick={() => setAdding(true)}>
                  <span className="m-add-person"><I.PersonPlus size={20} /></span>
                  <strong>{t("addPeople")}</strong>
                </button>
              )}
              {everyone
                .filter((person) => kind === "everyone" || (kind === "guests") === guest(person.id))
                .filter((person) => calledBy(person, wanted))
                .map((person) => (
                  <div key={person.id} className="m-member-row">
                    <Avatar name={person.name} size={36} id={person.id} />
                    <strong>
                      {person.name}
                      {person.id === props.me.id && noted("", t("you"))}
                    </strong>
                  </div>
                ))}
            </>
          ) : (
            <>
              <MessageHistory t={t} channel={props.id} />
              <div className="m-card m-settings-list m-settings-strong">
                <button type="button" className="m-settings-row" onClick={() => void copied.copy("names", everyone.map((person) => person.name).join(", "))}>
                  {t("copyMemberNames")}
                  {copied.said === "names" && <span className="m-copied-note">{t("copied")}</span>}
                </button>
                <CopyEmails t={t} ids={everyone.map((person) => person.id)} copied={copied} />
              </div>
              {/* One with people of other organizations, as the workspace lets it. */}
              {(rules.externalGroupsPrivate || !everyone.some((person) => isOutsider(person.id))) && (
                <div className="m-card m-settings-list m-settings-strong">
                  <button type="button" className="m-settings-row" onClick={() => setConverting(true)}>
                    <I.Lock size={18} />
                    {t("makePrivate")}
                  </button>
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </Over>
    {adding && (
      <DirectAddPeople t={t} language={props.language} id={props.id} members={everyone.map((person) => person.id)} people={props.everyone} names={props.names}
        me={props.me.id} onClose={() => setAdding(false)} onAdded={(group) => (setAdding(false), setMade(group))} />
    )}
    {converting && <GroupToChannel t={t} id={props.id} people={props.people} onClose={() => setConverting(false)} onDone={() => (setConverting(false), props.onClose())} />}
    {editing && (
      <TopicDialog t={t} id={props.id} topic={topic ?? ""} onClose={() => setEditing(false)} onDrawn={setTopic} />
    )}
    </>
  );
}

/** A group's topic edited, as a channel's is (ChannelEdit.tsx): saved, it is
 * out of the way at once and the topic drawn; refused, what was there is drawn
 * again and the dialog is back with what was written — or, its window closed
 * meanwhile, why is said over the screen. */
export function TopicDialog(props: { t: Words; id: string; topic: string; onClose: () => void; onDrawn: (topic: string) => void }) {
  const { t, id } = props;
  const [before] = useState(props.topic);
  const [value, setValue] = useState(before);
  const [refusal, setRefusal] = useState("");
  const [sent, setSent] = useState(false);
  const there = useRef(true);
  useEffect(() => {
    there.current = true;
    return () => void (there.current = false);
  }, []);
  const draw = (topic: string) => (drawAbout(id, "topic", topic), props.onDrawn(topic));
  async function save() {
    setSent(true);
    setRefusal("");
    draw(value);
    const answer = await callMethod("conversations.setTopic", { channel: id, topic: value });
    if (answer.ok) return props.onClose();
    draw(before);
    if (!there.current) return sayWhy(answer.error);
    setRefusal(whyWords(t, answer.error));
    setSent(false);
  }
  if (sent) return null;
  return (
    <Over onClose={props.onClose}>
      <form
        className="m-modal m-edit-dialog"
        role="dialog"
        aria-label={t("editTopic")}
        onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <div className="m-dialog-head">
          <h2>{t("editTopic")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
        <div className="m-name-field m-about-field">
          <input autoFocus value={value} maxLength={250} placeholder={t("addTopic")} onChange={(event) => setValue(event.target.value)} />
        </div>
        {refusal && <p className="m-start-error">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green">{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
