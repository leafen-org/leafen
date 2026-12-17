// A direct message's details, as Slack's (its header's name): the person's
// photo and name, the buttons under them, and 정보 — its topic, their local
// time and email, their full profile, adding people (a group direct message
// of them all) and its ID to copy; 설정 — its message history, when the
// workspace lets its people set it. Emailing the conversation is left out
// (no mail comes into the messenger).
import { useContext, useEffect, useState, type ReactNode } from "react";

import { acted } from "./act";
import { AddPeople } from "./AddPeople";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { useCopied } from "./copy";
import type { Person } from "./Frame";
import { TopicDialog } from "./GroupDetails";
import { useGuest } from "./guest";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { MessageHistory } from "./MessageHistory";
import { TabsManager } from "./TabsManager";
import { useNameRules } from "./quick";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";
import { ReadFailed } from "./FailedLine";

type Tab = "about" | "tabs" | "settings";

export function DmDetails(props: {
  t: Words;
  language: string;
  id: string;
  person: Person;
  everyone: { id: string; name: string }[];
  // The group direct messages the reader has, to open the one made by adding people.
  groups: string[];
  buttons?: ReactNode;
  // Where it opens: its tabs from the tab row's "탭 편집".
  tab?: Tab;
  onClose: () => void;
}) {
  const { t, person } = props;
  const user = useContext(PeopleContext).users[person.id];
  const rules = useNameRules();
  const [tab, setTab] = useState<Tab>(props.tab ?? "about");
  const [topic, setTopic] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [adding, setAdding] = useState(false);
  // A guest sets no topic, and a guest of one channel makes no group of it (guest.ts).
  const guest = useGuest();
  const [settable, setSettable] = useState(false);
  // A group direct message just made, opened once the sidebar has it.
  const [made, setMade] = useState("");
  const copied = useCopied();
  const [readWhy, setReadWhy] = useState("");
  const load = () =>
    void callMethod("conversations.info", { channel: props.id }).then((answer) => {
      setReadWhy(answer.ok ? "" : answer.error);
      if (answer.ok) setTopic(answer.channel.topic?.value ?? "");
    });
  useEffect(() => {
    load();
    void callMethod("conversations.retention.info", { channel: props.id }).then((answer) => setSettable(answer.ok && answer.can_edit === true));
  }, [props.id]);
  useEffect(() => {
    if (made && props.groups.includes(made)) {
      broadcast({ type: "open_message", channel: made });
      props.onClose();
    }
  }, [made, props.groups]);
  let time = "";
  try {
    time = new Intl.DateTimeFormat(props.language, { ...clockShape(), timeZone: user?.tz || undefined }).format(new Date());
  } catch {
    time = new Intl.DateTimeFormat(props.language, clockShape()).format(new Date());
  }
  const email = user?.profile?.email && rules.emails !== "none" ? user.profile.email : "";
  return (
    <>
      <Over onClose={props.onClose}>
        <div className="m-modal m-details" role="dialog" aria-label={person.name} onClick={(event) => event.stopPropagation()}>
          <div className="m-dialog-head m-dm-details-head">
            <div className="m-dm-details-who">
              <Avatar name={person.name} size={72} id={person.id} />
              <h2>{person.name}</h2>
            </div>
            <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}>
              <I.Close size={18} />
            </button>
          </div>
          {props.buttons}
          <div className="m-tabs m-details-tabs" role="tablist">
            <button type="button" role="tab" aria-selected={tab === "about"} className="m-tab" onClick={() => setTab("about")}>{t("about")}</button>
            <button type="button" role="tab" aria-selected={tab === "tabs"} className="m-tab" onClick={() => setTab("tabs")}>{t("tabsTab")}</button>
            {settable && <button type="button" role="tab" aria-selected={tab === "settings"} className="m-tab" onClick={() => setTab("settings")}>{t("settingsTab")}</button>}
          </div>
          <div className="m-details-body">
            {tab === "tabs" ? (
              <TabsManager t={t} channel={props.id} onNewTab={props.onClose} />
            ) : tab === "settings" ? (
              <MessageHistory t={t} channel={props.id} />
            ) : (
              <>
                <div className="m-card">
                  <div className="m-card-row">
                    <div>
                      <strong>{t("topic")}</strong>
                      {readWhy ? <ReadFailed t={t} why={readWhy} words={t("detailsFailed")} onRetry={load} /> : <p className={topic ? "" : "m-dim"}>{topic === null ? "…" : topic || t("addTopic")}</p>}
                    </div>
                    {topic !== null && !guest && <button type="button" className="m-link-button" onClick={() => setEditing(true)}>{t("edit")}</button>}
                  </div>
                </div>
                <div className="m-card m-dm-details-contact">
                  <p><I.Clock size={18} /> {t("dmLocalTime", { time })}</p>
                  {email && <p><I.Envelope size={18} /> <a href={`mailto:${email}`}>{email}</a></p>}
                  <button type="button" className="m-link-button" onClick={() => (props.onClose(), broadcast({ type: "open_profile", user: person.id }))}>
                    {t("viewFullProfile")}
                  </button>
                </div>
                {guest !== "one" && !person.me && (
                  <button type="button" className="m-card m-dm-details-add" onClick={() => setAdding(true)}>
                    <I.PersonPlus size={18} />
                    {t("dmAddPeople")}
                  </button>
                )}
                <p className="m-details-id">
                  {t("channelId", { id: props.id })}
                  <button type="button" className="m-icon-button" aria-label={copied.said === "id" ? t("copied") : t("copyChannelId")}
                    title={copied.said === "id" ? t("copied") : t("copyChannelId")} onClick={() => void copied.copy("id", props.id)}>
                    {copied.said === "id" ? <I.Check size={14} /> : <I.Files size={14} />}
                  </button>
                </p>
              </>
            )}
          </div>
        </div>
      </Over>
      {editing && (
        <Over onClose={() => setEditing(false)}>
          <TopicDialog t={t} id={props.id} topic={topic ?? ""} onClose={() => setEditing(false)} onSaved={(value) => (setTopic(value), setEditing(false))} />
        </Over>
      )}
      {adding && (
        <AddPeople t={t} channel={{ id: props.id, name: person.name }} people={props.everyone} members={[person.id]} title={t("dmAddPeople")}
          add={async (ids) => {
            const answer = await acted("conversations.open", { users: [person.id, ...ids].join(",") });
            if (answer.ok) setMade(answer.channel?.id ?? "");
            return answer;
          }}
          onClose={() => setAdding(false)} onAdded={() => setAdding(false)} />
      )}
    </>
  );
}
