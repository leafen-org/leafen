// The pages that stand in place of a conversation: the directory, a new
// message, drafts and sent.
import type { ReactNode } from "react";
import type { Place } from "./sidebar";

import type { Conversation, Group, Person, Channel } from "./Frame";
import { Directory, type DirectoryTab } from "./Directory";
import { NewMessage } from "./NewMessage";
import { HuddlesPage } from "./huddle/HuddlesPage";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { Outbox } from "./Outbox";
import { useNarrow } from "./phone";
import { waitingAt, type Scheduled } from "./scheduled";
import { SavedPage } from "./SavedPage";
import { SessionsPage } from "./SessionsPage";
import { ThreadsPage } from "./ThreadsPage";
import { UnreadsPage } from "./UnreadsPage";
import type { useDrafts } from "./useDrafts";
import type { GivenView } from "./useGivenFiles";
import type { Words } from "./words";
import { listed } from "./namesSaid";

export type PageState =
  | { kind: "directory"; tab: DirectoryTab }
  | { kind: "threads" | "unreads" | "huddles" | "saved" }
  // A new message; closed beside the direct messages' list, nothing is open there.
  | { kind: "compose"; closed?: boolean }
  | { kind: "sessions"; tab?: "mine" | "browse"; only?: "code" | "thread" }
  | { kind: "outbox"; tab?: "drafts" | "scheduled" }
  | { kind: "given"; view: GivenView; part?: string };

// Those the reader last wrote with, the latest first.
function recentPeople(people: Person[]): string[] {
  return people
    .filter((person) => person.latest)
    .sort((a, b) => Number(b.latest) - Number(a.latest))
    .map((person) => person.id);
}

/** The page kept with the address it is open at (address.ts): one with an address of its own is not. */
export const keptPage = (page: PageState | null) => (page && page.kind !== "given" ? page : undefined);

export function Page(props: {
  page: PageState;
  t: Words;
  language: string;
  // The workspace's name; the organization and the reader's workspaces of
  // it.
  workspace: string;
  org?: string;
  places?: Place[];
  me: Person | null;
  names: Record<string, string>;
  sidebar: { channels: Channel[]; people: Person[]; talks: Person[]; groups: Group[] };
  // The conversations the reader muted: Unreads leaves them out.
  muted?: Set<string>;
  drafts: ReturnType<typeof useDrafts>;
  scheduled: Scheduled[];
  placeOf: (id: string) => Conversation | null;
  onPage: (page: PageState | null) => void;
  onOpen: (conversation: Conversation) => void;
  onNewChannel: () => void;
  onChanged: () => void;
  onSent: (conversation: Conversation) => void;
  onSendIn: (conversation: Conversation, text: string, blocks?: string) => void;
  reloadScheduled: () => Promise<void>;
  onEditScheduled: (item: Scheduled) => void;
  given: (view: GivenView, onGone: () => void, part?: string, alone?: boolean) => ReactNode;
  // Whether it stands beside the direct messages' list.
  dms: boolean;
  actionsIn: Parameters<typeof ThreadsPage>[0]["actionsIn"];
  lastRead: (id: string) => string;
  onRead: (id: string, upTo?: string) => void;
  onAllRead: () => () => void;
  // What 저장됨 shows, and reading it again.
  marked: Pick<Parameters<typeof SavedPage>[0], "saved" | "channelName" | "actions" | "load" | "read">;
}) {
  const { page, t, language, me, names, sidebar, drafts } = props;
  const phone = useNarrow();
  // Gone (deleted), the rail goes back to where it was made from, if it was made elsewhere (useRail.ts).
  if (page.kind === "given") return <div className="m-page m-canvas-alone" data-view-page="">{props.given(page.view, () => (props.onPage(null), broadcast({ type: "given_gone" })), page.part, true)}</div>;
  if (page.kind === "directory") {
    return (
      <Directory
        t={t}
        language={language}
        tab={page.tab}
        org={props.org}
        places={props.places}
        me={me?.id ?? ""}
        recent={recentPeople(sidebar.people)}
        onTab={(tab) => props.onPage({ kind: "directory", tab })}
        onOpenChannel={(channel) => props.onOpen({ kind: "channel", ...channel })}
        onNewChannel={props.onNewChannel}
        onChanged={props.onChanged}
        workspace={props.workspace}
        onCompose={() => props.onPage({ kind: "compose" })}
      />
    );
  }
  if (page.kind === "saved") return <SavedPage t={t} language={language} names={names} {...props.marked} />;
  if (page.kind === "huddles") return <HuddlesPage t={t} language={language} me={me?.id ?? ""} names={names} placeOf={props.placeOf} sidebar={sidebar} />;
  if (page.kind === "sessions") {
    return (
      <SessionsPage t={t} language={language} me={me?.id ?? ""} names={names} tab={page.tab ?? "mine"} only={page.only} sidebar={sidebar} placeOf={props.placeOf} onOpen={props.onOpen}
        onTab={(tab) => props.onPage({ kind: "sessions", tab })} />
    );
  }
  if (page.kind === "unreads") {
    const reading = { lastRead: props.lastRead, onRead: props.onRead, onAllRead: props.onAllRead, onOpen: props.onOpen, actionsIn: props.actionsIn };
    return <UnreadsPage t={t} language={language} workspace={props.workspace} names={names} sidebar={sidebar} muted={props.muted} placeOf={props.placeOf} {...reading} />;
  }
  // What waits to be sent at each place, reading that again, and the page of all of it.
  const later = { scheduled: waitingAt(props.scheduled), onScheduled: props.reloadScheduled, onSeeScheduled: () => props.onPage({ kind: "outbox", tab: "scheduled" }) };
  if (page.kind === "threads") {
    const shared = { t, language, names, drafts, people: sidebar.people, placeOf: props.placeOf, onOpen: props.onOpen, actionsIn: props.actionsIn };
    return me && <ThreadsPage {...shared} me={me} later={later} />;
  }
  if (page.kind === "outbox") {
    const nameOf = (id: string) => {
      const place = props.placeOf(id);
      if (!place) return { name: id, isChannel: false };
      if (place.kind === "channel") return { name: place.name, isChannel: true };
      if (place.kind === "dm") return { name: place.person.name, isChannel: false, person: place.person };
      return { name: listed(place.people.map((person) => person.name)), isChannel: false, count: place.people.length };
    };
    return (
      <Outbox
        t={t}
        language={language}
        tab={page.tab}
        names={names}
        drafts={Object.values(drafts.listed).sort((a, b) => b.updated - a.updated)}
        scheduled={props.scheduled}
        placeName={nameOf}
        onOpen={(id) => {
          const place = props.placeOf(id);
          if (place) props.onOpen(place);
        }}
        removeDraft={drafts.remove}
        onSendAgain={(id) => void drafts.sendAgain(id)}
        saveDraft={(channel, thread, text, blocks, files) => drafts.save(channel, thread, text, blocks, true, files)}
        reloadScheduled={props.reloadScheduled}
        onEditScheduled={props.onEditScheduled}
        onCompose={() => props.onPage({ kind: "compose" })}
      />
    );
  }
  if (!me) return null;
  if (page.kind === "compose" && page.closed) return <div className="m-nothing-open" aria-hidden="true"><I.Bubbles size={96} filled /></div>;
  return (
    <NewMessage
      asked={page}
        saveDraft={(channel, thread, text, blocks, files) => drafts.save(channel, thread, text, blocks, true, files)}
      t={t}
      language={language}
      workspace={props.workspace}
      me={me}
      people={sidebar.people}
      channels={sidebar.channels}
      groups={sidebar.groups}
      names={names}
      onOpen={props.onOpen}
      onClose={props.dms && !phone ? () => props.onPage({ kind: "compose", closed: true }) : undefined}
      onSent={props.onSent}
      onSendIn={props.onSendIn}
      later={later}
    />
  );
}
