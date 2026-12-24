// The messenger's frame: top bar, tab rail, sidebar and the view of one
// conversation, laid out. It draws what it is given and says what the person
// did; the App fetches and sends.
import { useContext, useEffect, useRef, type ReactNode } from "react";

import * as I from "./icons";
import { KeysTip } from "./KeysTip";
import { HuddleBand } from "./huddle/HuddleBits";
import { useAppPlace } from "./kit/AppHome";
import { isGiven } from "./useGivenFiles";
import { Composer } from "./Composer";
import { SectionSharing } from "./SectionSharing";
import { Sidebar } from "./SidebarPane";
import { peopleNames, type Place } from "./sidebar";
import type { MessageActions, ShownMessage } from "./Message";
import type { ReadFailure, NewFrom } from "./MessageList";
import { DesktopPushBand } from "./DesktopPushBand";
import { cameTo } from "./placeTrail";
import { PhoneBack } from "./PhoneBack";
import { goIn, useInside, useLayer, useNarrow } from "./phone";
import { ThreadPane } from "./ThreadPane";
import { SplitPane, type SplitTools } from "./SplitPane";
import { ConversationView } from "./ConversationView";
import type { Said, To, WaitingAt } from "./scheduled";
import type { WaitingFile } from "./useAttachments";
import { Rail, TopBar, type RailTab } from "./Rail";
import { placeWords } from "./SimpleLayout";
import { useSimpleScreen } from "./oneAtATime";
import type { NotifyPref, NotifySetting } from "./useNotifyPrefs";
import type { Sections } from "./useSections";
import { IconButton } from "./ui";
import type { Words } from "./words";
import type { GivenView } from "./useGivenFiles";
import { orgOf } from "./usePlaceView";
import { PeopleContext } from "./usePeople";
import type { SlashBox } from "./slash";
import { PaneOverHere, usePaneRoom, useViewHead } from "./paneRoom";
import { Resizer, SidebarResizer } from "./Resizer";
import { useSplitWidth, type Split } from "./useSplit";

// latest is a conversation's newest message (unix seconds), for a section
// sorted by recent activity; a person's conversation is their direct message's ID.
export type Person = {
  id: string; name: string; me?: boolean; bot?: boolean; unread?: number; marked?: boolean; draft?: boolean; starred?: boolean; conversation?: string; latest?: number;
  // Their direct message closed (hidden) by the reader, nothing new said since.
  hidden?: boolean;
  // Their account is out of use: what was said with them is read, and they are chosen nowhere.
  left?: boolean;
};
export type Channel = {
  id: string; name: string;
  unread?: number; marked?: boolean;
  mentions?: number;
  // What its row's badge counts: its mentions, or every unread message where the reader set that.
  badge?: number;
  isPrivate?: boolean;
  draft?: boolean;
  archived?: boolean;
  starred?: boolean;
  temporary?: number;
  latest?: number;
  // The workspaces it is placed in, and the one named after it in the
  // sidebar when another channel shown goes by the same name.
  places?: string[];
  placeName?: string;
  // An agent's code channel; one the reader took off their list (hidden).
  agent?: boolean;
  hidden?: boolean;
  // Shared with another organization.
  shared?: boolean;
};
export type Group = { id: string; people: Person[]; name?: string; unread?: number; marked?: boolean; draft?: boolean; starred?: boolean; latest?: number; hidden?: boolean };
export type Conversation =
  | { kind: "channel"; id: string; name: string; members: number; member?: boolean; topic?: string; archived?: boolean; frozen?: boolean }
  | { kind: "dm"; id: string; person: Person }
  | { kind: "group"; id: string; people: Person[]; name?: string };

/** What a conversation is called: a channel's name, a person's, a group's
 * people's names one after another. */
export function conversationName(current: Conversation): string {
  if (current.kind === "channel") return current.name;
  if (current.kind === "dm") return current.person.name;
  return current.name || peopleNames(current.people);
}

export type { ShownMessage } from "./Message";
/** What a conversation's view shows; a canvas or a list by its ID. */
export type View = "messages" | "pins" | "files" | "workflows" | GivenView | `agent:${string}` | `folder:${string}` | `file:${string}`;

export type FrameProps = {
  t: Words;
  language: string;
  workspace: string;
  // The organization, the workspaces of it the reader is in, and the one
  // the sidebar keeps to ("" for all) — for more than one.
  org?: string;
  places?: Place[];
  placeView?: string;
  onPlaceView?: (place: string) => void;
  // Every workspace the reader is in, and choosing which show and in what
  // order (places are those shown).
  allPlaces?: Place[];
  onPlacesShown?: (ids: string[]) => void;
  me: Person | null;
  channels: Channel[];
  // Whom one can write to and choose, and whom the reader's direct messages are with (sidebar.ts).
  people: Person[];
  talks: Person[];
  current: Conversation | null;
  messages: ShownMessage[];
  names: Record<string, string>;
  actions: MessageActions;
  thread: { parent: ShownMessage; replies: ShownMessage[]; reading?: boolean; stopped?: string } | null;
  // Reading the open thread again, when its later replies couldn't be.
  onRetryThread?: () => void;
  status?: string;
  // The server's standing, said along the panel's bottom when it has any.
  band?: ReactNode;
  // Whether the open conversation's first message is shown, and reading the
  // page before the oldest shown; whether the live line is coming back.
  start?: boolean;
  // A read of the open conversation that failed, never shown as no messages.
  readFailure?: ReadFailure | null;
  onOlder?: () => Promise<void>;
  connecting?: boolean;
  onOpen?: (conversation: Conversation) => void;
  onSend?: (text: string, blocks?: string) => Promise<string | null>;
  onReply?: (text: string, alsoChannel: boolean, blocks?: string) => Promise<string | null>;
  onCloseThread?: () => void;
  // From a thread, back to what a search of its conversation found.
  onBack?: () => void;
  onNewChannel?: () => void;
  // The reader's sidebar sections and what changes them.
  sections?: Sections;
  onSchedule?: (to: To, said: Said, at: Date) => Promise<string | null>;
  scheduled?: WaitingAt;
  // What the view shows: the conversation's messages, its pins, its files.
  view: View;
  pinned: ShownMessage[];
  // How many messages the reader saved, and the page of them.
  savedCount: number;
  onSaved?: () => void;
  // One conversation read to its newest message.
  onReadTo?: (id: string) => void;
  onView?: (view: View) => void;
  // What "/" in the box lists and runs.
  slash?: SlashBox;
  // A canvas or a list shown in its tab.
  given?: (view: GivenView) => ReactNode;
  groups: Group[];
  // A page in place of the conversation (the directory, a new message),
  // and which of the sidebar's rows it is.
  page?: ReactNode;
  pageRow?: "directory" | "saved" | "compose" | "outbox" | "threads" | "huddles" | "unreads" | "sessions";
  onTodos?: () => void;
  onOutbox?: (tab?: "drafts" | "scheduled") => void;
  // The threads the reader follows, and whether any has what is unread.
  onThreads?: () => void;
  onUnreads?: () => void;
  onHuddles?: () => void;
  threadsWait?: boolean;
  outboxCounts?: { drafts: number; scheduled: number };
  // The reader's drafts by place, and where what they write is kept.
  drafts?: Record<string, { blocks: unknown; files?: WaitingFile[] }>;
  draftsKnown?: boolean;
  onDraft?: (channel: string, thread: string, text: string, blocks: string, files: WaitingFile[]) => Promise<boolean>;
  onDirectory?: (tab: "people" | "channels") => void;
  onCompose?: () => void;
  // Who is in the open channel (its header names some), when read.
  memberIDs?: string[];
  // The top bar's search box opened (⌘K's places), and ⌘Z's unsending.
  onSearch?: () => void;
  // The search's results, over the whole client (the sidebar gone), and
  // what was searched, in the top box.
  whole?: ReactNode;
  searching?: string;
  onEndSearch?: () => void;
  // ⌘Z in an empty box: in the open conversation, or the one named (the split view's pane).
  onUndoSend?: (channel?: string) => void;
  onDetails?: (tab: "about" | "members" | "apps" | "automation" | "tabs" | "settings") => void;
  // The open conversation starred or not, its name or link copied, left.
  onStar?: (add: boolean) => void;
  onCopy?: (text: string, said: string) => void;
  onLeave?: () => void;
  // A group direct message named, its name changed or taken away.
  onNameGroup?: () => void;
  // A public channel looked at from outside: who is in it, and joining it
  // (for good, or until a time); a temporary membership kept.
  outsiders?: string[];
  onJoin?: (until?: number) => void;
  onKeep?: () => void;
  // An archived channel brought back.
  onUnarchive?: () => void;
  // The tab on: Home (the sidebar), DMs, Activity or To-dos, whose list
  // stands in the sidebar's place at its own width (dragged between 320 and
  // the room left), the view beside it showing the picked to-do (closed by
  // ✕); the rail's badges.
  tab?: RailTab | "search";
  onHome?: () => void;
  onDms?: () => void;
  onActivity?: () => void;
  onFiles?: () => void;
  onTools?: () => void;
  badges?: { activity?: number; todos?: number }; peek?: Parameters<typeof Rail>[0]["peek"];
  // How the reader hears of each conversation and setting it (the header's
  // bell); the muted ones, which the sidebar dims, sinks and hides.
  notify?: { prefs: Record<string, NotifyPref>; global: string; set: (channel: string, how: NotifySetting, value: string, until?: number, quiet?: boolean) => void };
  muted?: Set<string>;
  list?: ReactNode;
  // The home sidebar's own width, or the list's.
  listWidth?: number | "sidebar";
  // A list over the whole width (useSplit.ts): its head over both halves,
  // whether it stands alone now, and closing what is beside it.
  split?: ReturnType<Split["frame"]>;
  onListWidth?: (width: number) => void;
  onCloseView?: () => void;
  // A message to bring into view in the conversation, whether newer
  // messages are left below, and reading them.
  jump?: { ts: string; n: number; top?: boolean };
  behind?: boolean;
  onNewer?: () => Promise<void>;
  // The newest message of the open conversation, or the newest reply of its
  // thread, seen: before the reader, at the list's end.
  onSeen?: (ts: string) => void;
  // The read message the "새 항목" line comes after, and the line seen.
  newLine?: NewFrom;
  onLineSeen?: () => void;
  // How far the open conversation had been read as it was opened.
  openedAt?: string;
  onSeenThread?: (thread: string, ts: string) => void;
  // A scheduled message of the open conversation being edited, in the "new
  // message" view: when it was saved, its rich text in the box, and what the
  // box's buttons do. A pane in the right pane's place (a profile, a group's,
  // the keyboard shortcuts); keysPane says it is the shortcuts', which stays
  // beside the conversation at any width.
  shortcuts?: ReactNode;
  keysPane?: boolean;
  // What the split view holds and needs (SplitPane.tsx): its pane stands in
  // the thread's place after any pane above, and while it stands the
  // conversation's own thread opens over the conversation, a way back to it at its head.
  splitTools?: SplitTools;
  // A scheduled message being edited, in its conversation's box or its thread's.
  editingScheduled?: {
    id: string;
    thread?: string;
    broadcast?: boolean;
    saved: string;
    blocks: unknown;
    files: WaitingFile[];
    editing: NonNullable<Parameters<typeof Composer>[0]["editing"]>;
  };
};

// The keyboard shortcuts pane's least width, in a narrow window.
const KEYS_LEAST = 344;

export function Frame(drawn: FrameProps) {
  // A conversation's thread stands beside its messages: a canvas's or a list's tab has its own end, the thread there again with the messages.
  const props = drawn.thread && !drawn.page && isGiven(drawn.view) ? { ...drawn, thread: null } : drawn;
  const { t, language, workspace, me, current, status, thread } = props;
  const channelName = current ? conversationName(current) : "";
  // A conversation with an app has the app's own tabs.
  const bot = current?.kind === "dm" && current.person.bot ? current.person.id : "";
  const app = useAppPlace(bot, Boolean(bot) && (props.talks.find((one) => one.id === bot)?.unread ?? 0) > 0);
  // Where the reader has been, for an agent opened next.
  useEffect(() => cameTo(current?.id ?? ""), [current?.id]);
  const inside = useInside(), layout = useSimpleScreen();
  // Search results shown whole are gone into from the workspace's own page too, which is there again as the search ends.
  const simple = layout && (props.whole || props.searching) && layout["data-simple"] === "landing" ? { ...layout, "data-simple": "" } : layout;
  // What opens by itself, not from a row, is gone into on a phone too.
  const paged = !props.list && Boolean(props.page);
  useEffect(() => {
    if (paged) goIn();
  }, [paged]);
  useLayer(Boolean(thread) && !props.page, () => props.onCloseThread?.());
  // Whether a thread or a pane stands beside the conversation: an AI app's talk never does, on any of its tabs.
  const split = props.split;
  const splitShown = Boolean(props.splitTools && !split);
  const beside = Boolean((thread && !props.page && !app.info?.assistant) || props.shortcuts || splitShown);
  const room = usePaneRoom({ list: props.list && props.listWidth !== "sidebar" ? (props.listWidth ?? 683) : undefined, pane: beside && !split, staying: props.keysPane ? KEYS_LEAST : undefined });
  const splitPane = splitShown && props.splitTools && <SplitPane {...props} tools={props.splitTools} edge={!room.over} />;
  const threadOver = Boolean(splitPane && !props.shortcuts && thread && current && !props.page && !app.info?.assistant);
  // A profile or a group opened while the split view stands covers the conversation too, the box staying beside it.
  const paneOver = Boolean(splitPane && props.shortcuts && !props.page);
  const [splitWidth, setSplitWidth] = useSplitWidth();
  const halves = splitWidth > 0 ? `min(${splitWidth}px, calc(100% - 320px)) minmax(0, 1fr)` : "minmax(0, 1fr) minmax(0, 1fr)";
  // A thread, a profile or a file's pane beside the conversation stands under the view's head; the split
  // view's box, a thread over the conversation and the simplified layout's one at a time don't.
  const phone = useNarrow(), panel = useRef<HTMLDivElement>(null);
  const below = beside && !split && !room.over && !threadOver && !paneOver && !simple && !phone && Boolean(props.shortcuts || !splitShown);
  useViewHead(panel, below && !props.whole);
  // Beside a list, one thing at a time: a pane, a thread, or the conversation.
  const threadBeside = Boolean(split) && !props.shortcuts && !props.page && Boolean(thread || split?.thread === "list");
  const gone = inside && !split?.alone;
  const { users } = useContext(PeopleContext);
  return (
    <div className="m-client" data-inside={gone ? "" : undefined} data-tab={props.tab ?? "home"} {...simple}>
      <TopBar t={t} workspace={workspace} org={orgOf(props)} onSearch={props.onSearch} searching={props.searching} onEndSearch={props.onEndSearch} simple={simple && { language, me, sidebar: props }} />
      <Rail
        t={t}
        language={language}
        workspace={orgOf(props)}
        me={me} sidebar={props}
        on={props.tab ?? "home"}
        simple={simple && {
          inside: gone || Boolean(props.whole), thread: beside || threadBeside, onCloseThread: () => props.onCloseThread?.(),
          place: props.whole ? t("quickSearch") : placeWords(t, props, channelName),
        }}
        onHome={() => (props.onHome ? props.onHome() : current && props.onOpen?.(current))}
        onTodos={props.onTodos}
        onDms={props.onDms}
        onActivity={props.onActivity}
        onFiles={props.onFiles}
        onTools={props.onTools}
        badges={props.badges} peek={props.peek}
        admin={Boolean(users[props.me?.id ?? ""]?.is_admin) && (props.allPlaces?.length ?? props.places?.length ?? 0) <= 1}
        homeDot={props.channels.some((one) => (one.unread ?? 0) > 0 && !props.muted?.has(one.id)) || props.talks.some((one) => (one.unread ?? 0) > 0) || props.groups.some((one) => (one.unread ?? 0) > 0)}
      />
      {props.whole ? <div className="m-panel m-whole">{props.whole}</div> : (
      <div
        ref={panel}
        className={`m-panel${room.over ? " m-pane-over" : threadOver || paneOver ? " m-thread-over" : ""}${below ? " m-pane-below" : ""}${props.list ? " m-with-list" : ""}${split?.head ? " m-headed" : ""}`}
        style={split ? { gridTemplateColumns: split.alone ? "minmax(0, 1fr)" : halves } : room.style}
      >
        {split?.head && <div className="m-list-top">{split.head}</div>}
        {props.list ? (
          <div className="m-list-pane">
            {props.list}
            {!split && props.listWidth === "sidebar" ? <SidebarResizer label={t("sidebarWidth")} />
              : !split ? <Resizer width={Number(props.listWidth ?? 683)} least={320} most={() => Math.max(320, window.innerWidth - 374)} onWidth={props.onListWidth} label={t("sidebarWidth")} />
              : !split.alone && <Resizer width={splitWidth || Math.round((window.innerWidth - 74) / 2)} least={320} most={() => Math.max(320, window.innerWidth - 394)} onWidth={setSplitWidth} label={t("sidebarWidth")} />}
          </div>
        ) : (
          <Sidebar {...props} />
        )}
        {!split?.alone && !threadBeside && !(split && props.shortcuts) && <main className="m-view">
          {/* A conversation's header has the way back itself. */}
          {(status || props.page || props.editingScheduled || !current) && <div className="m-phone-head"><PhoneBack t={t} /></div>}
          {props.connecting && (
            <p className="m-connecting" role="status">
              {t("connecting")}
            </p>
          )}
          {status ? (
            <p className="m-status">{status}</p>
          ) : props.page ? (
            <>{props.page}{split && <span className="m-split-close"><IconButton label={t("close")} onClick={split.onClose}><I.Close size={18} /></IconButton></span>}</>
          ) : current ? (
            <ConversationView {...props} current={current} app={app} />
          ) : (
            <p className="m-empty">{t("noChannel")}</p>
          )}
        </main>}
        {!split ? (threadOver && current ? <><ThreadPane {...props} current={current} over />{!room.over && splitPane}</>
          : props.shortcuts ? <><PaneOverHere value={room.over || paneOver}>{props.shortcuts}</PaneOverHere>{paneOver && !room.over && splitPane}</>
          : (splitPane || null) ?? (current && !props.page && !app.info?.assistant && <ThreadPane {...props} current={current} over={room.over} edge={!room.over} />))
          : !split.alone && (props.shortcuts ?? (threadBeside && current && (thread
            ? <ThreadPane {...props} current={current} onCloseThread={split.onClose} onBack={split.thread === "conversation" ? split.onBack : undefined} />
            : <aside className="m-thread" aria-busy="true" />)))}
      </div>
      )}
      <HuddleBand t={t} />
      {props.band}
      <DesktopPushBand t={t} />
      <KeysTip t={t} />
      {props.sections && (
        <SectionSharing t={t} language={language} people={props.people} groups={props.groups} channels={props.channels} names={props.names} sections={props.sections}
          onCopy={props.onCopy} />
      )}
    </div>
  );
}
