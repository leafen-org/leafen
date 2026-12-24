// The windows over a conversation, opened from its header, the sidebar or a
// page: a direct message's, a group direct message's (and its name) and a
// channel's details, and making a channel. A sidebar row's menu opens a
// conversation's details or a group's name over the one open, without opening
// it.
import { CodeChannelNewWindow } from "./CodeChannelNew";
import { ConnectWindows } from "./ConnectWindows";
import { useEffect, useState } from "react";

import { act } from "./act";
import { leaveConversation, starConversation } from "./channelDrawn";
import { useAloneNote } from "./AloneNote";
import { useOutsideNote } from "./OutsideNote";
import { ChannelDetails } from "./ChannelDetails";
import { ChannelDialog } from "./ChannelDialog";
import { DetailsButtons, type HeadSource } from "./DetailsHead";
import { DmDetails } from "./DmDetails";
import { EntityPane } from "./EntityPane";
import { Dialogs } from "./kit/Dialog";
import type { Conversation, Person } from "./Frame";
import { GroupDetails } from "./GroupDetails";
import { GroupNameDialog } from "./GroupName";
import { LeaveAsk } from "./LeaveAsk";
import { NotifyApart } from "./NotifyApart";
import { useLive } from "./liveBus";
import type { RawChannel } from "./raw";
import { peopleNames, type Place } from "./sidebar";
import { useOwnPeople } from "./usePeople";
import { SnippetWindows } from "./SnippetCreate";
import type { Words } from "./words";

type Tab = "about" | "members" | "apps" | "automation" | "tabs" | "settings";

export function ConversationWindows(props: {
  t: Words;
  language: string;
  workspace: string;
  // The workspaces the reader is in and the one a new channel is offered
  // in first (for more than one).
  org?: string;
  places?: Place[];
  place?: string;
  me: Person | null;
  // The open conversation as shown (a group by its name).
  current: Conversation | null;
  names: Record<string, string>;
  everyone: { id: string; name: string }[];
  // The reader's channels, a dialog's choices of them.
  channels: { id: string; name: string }[];
  // A channel as the sidebar knows it.
  rawOf: (id: string) => RawChannel | undefined;
  details: Tab | null;
  onDetails: (tab: Tab | null) => void;
  // The star, notifications and sections the details windows' buttons set.
  head?: HeadSource;
  namingGroup: boolean;
  onNamingGroup: (on: boolean) => void;
  making: boolean;
  onMaking: (on: boolean) => void;
  onChanged: () => void;
  onLeft: () => void;
  onLeave: () => void;
  onMade: (made: { id: string; name: string; isPrivate: boolean }) => void;
  onAdded: (madeDefault: boolean) => void;
}) {
  const { t, language, me } = props;
  useAloneNote(t, props.current, me);
  useOutsideNote(t, props.current, Boolean(props.current && props.rawOf(props.current.id)?.is_private), me);
  // Another conversation's details (a tab) or a group's name, asked for from its sidebar row or its split view.
  const [other, setOther] = useState<{ conversation: Conversation; tab: Tab | null } | null>(null);
  useLive((event) => {
    if (event.type === "open_details" || event.type === "name_group")
      setOther({ conversation: event.conversation as Conversation, tab: event.type === "open_details" ? ((event.tab as Tab | undefined) ?? "about") : null });
  });
  // The open conversation's own windows, opened, take the place of another's.
  useEffect(() => {
    if (props.details || props.namingGroup) setOther(null);
  }, [props.details, props.namingGroup]);
  const current = other?.conversation ?? props.current;
  const details = other ? other.tab : props.details;
  const naming = other ? other.tab === null : props.namingGroup;
  const close = () => (other ? setOther(null) : props.onDetails(null));
  // Its star is that conversation's, not the open one's.
  const head = other && props.head ? { ...props.head, onStar: (add: boolean) => void starConversation(other.conversation.id, add),
    onJoin: (until?: number) => void act("conversations.join", { channel: other.conversation.id, ...(until ? { until: String(until) } : {}) }) } : props.head;
  // Whom a channel offers to add: the workspace's own people.
  const own = useOwnPeople(props.everyone);
  // The bot's Invite people: the channel's members, adding at once. The
  // channel's beginning's buttons: adding people, or its description, alone.
  const [adding, setAdding] = useState(false);
  const [only, setOnly] = useState<"adding" | "purpose" | "topic" | "name" | null>(null);
  useEffect(() => {
    if (!props.details) setOnly(null);
  }, [props.details]);
  useLive((event) => {
    if (props.current?.kind !== "channel" || event.channel !== props.current.id) return;
    if (event.type === "open_add_people" && event.alone) (setOther(null), setOnly("adding"), props.onDetails("members"));
    else if (event.type === "open_add_people") (setOther(null), setAdding(true), props.onDetails("members"));
    else if (event.type === "edit_about") (setOther(null), setOnly(event.what as "purpose" | "topic" | "name"), props.onDetails("about"));
  });
  return (
    <>
      <EntityPane t={t} names={props.names} />
      <Dialogs t={t} channels={props.channels} />
      <ConnectWindows t={t} />
      <LeaveAsk t={t} />
      <NotifyApart t={t} language={language} notify={props.head?.notify} />
      <CodeChannelNewWindow t={t} language={language} me={me?.id ?? ""} names={props.names} workspace={props.workspace} places={props.places} />
      <SnippetWindows t={t} language={language} me={me?.id ?? ""} channels={props.channels} names={props.names} />
      {details && current?.kind === "group" && me && (
        <GroupDetails
          t={t}
          language={language}
          id={current.id}
          tab={details === "apps" || details === "automation" ? "about" : details}
          me={me}
          name={current.name}
          people={current.people}
          everyone={props.everyone.filter((one) => one.id !== me.id)}
          names={props.names}
          groups={head?.lists.groups.map((one) => one.id) ?? []}
          buttons={<DetailsButtons t={t} current={current} head={head} />}
          onClose={close}
          onRename={() => (other ? setOther({ ...other, tab: null }) : props.onNamingGroup(true))}
        />
      )}
      {details && current?.kind === "dm" && !current.person.bot && (
        <DmDetails
          t={t}
          language={language}
          id={current.id}
          person={current.person}
          everyone={props.everyone.filter((one) => one.id !== me?.id)}
          names={props.names}
          me={me?.id ?? ""}
          groups={head?.lists.groups.map((one) => one.id) ?? []}
          buttons={<DetailsButtons t={t} current={current} head={head} onHidden={() => (close(), props.onChanged())} />}
          tab={details === "tabs" ? "tabs" : "about"}
          onClose={close}
        />
      )}
      {naming && current?.kind === "group" && (
        <GroupNameDialog t={t} id={current.id} name={current.name ?? ""} people={peopleNames(current.people)} onClose={() => (other ? setOther(null) : props.onNamingGroup(false))} />
      )}
      {details && current?.kind === "channel" && me && (
        <ChannelDetails
          t={t}
          language={language}
          key={current.id}
          channel={current.id}
          known={props.rawOf(current.id)}
          workspace={props.workspace}
          org={props.org}
          places={props.places}
          tab={details}
          adding={adding}
          only={other ? undefined : (only ?? undefined)}
          me={me.id}
          names={props.names}
          people={own}
          buttons={<DetailsButtons t={t} current={current} head={head} />}
          onClose={() => (setAdding(false), setOnly(null), close())}
          onChanged={props.onChanged}
          onLeft={other ? close : props.onLeft}
          onLeave={other ? () => (close(), void leaveConversation(other.conversation.id)) : props.onLeave}
          onArchived={other ? close : props.onLeft}
        />
      )}
      {props.making && me && (
        <ChannelDialog
          t={t}
          workspace={props.workspace}
          places={props.places}
          place={props.place}
          org={props.org}
          people={own}
          me={me.id}
          onClose={() => props.onMaking(false)}
          onMade={props.onMade}
          onAdded={props.onAdded}
        />
      )}
    </>
  );
}
