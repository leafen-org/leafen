// The messenger's frame: top bar, tab rail, sidebar and the view of one
// conversation, laid out and worded as Slack's. It draws what it is given
// and says what the person did; the App fetches and sends.
import { ChannelWelcome } from "./ChannelWelcome";
import { useContext, useEffect, useMemo, type CSSProperties, type ReactNode } from "react";

import * as I from "./icons";
import { broadcast } from "./liveBus";
import { HuddleBand } from "./huddle/HuddleBits";
import { AppAbout, AppHome, AppTabs, useAppPlace } from "./kit/AppHome";
import { useChannelRules } from "./channelRules";
import { Composer } from "./Composer";
import { Sidebar } from "./SidebarPane";
import { peopleNames, type Place } from "./sidebar";
import { Message, type MessageActions, type ShownMessage } from "./Message";
import { MessageList, type ReadFailure } from "./MessageList";
import { movePlaces } from "./SectionDialogs";
import { GroupWelcome } from "./GroupName";
import { JoinSplit, TemporaryBar } from "./JoinFor";
import { DesktopPushBand } from "./DesktopPushBand";
import { AgentIntro } from "./kit/AgentIntro";
import { cameTo } from "./placeTrail";
import { AgentViewPane } from "./AgentViews";
import { CodeChannelBar, useCodeChannel } from "./CodeChannel";
import { ConversationHeader, membersLabel } from "./ConversationHeader";
import { FilesPane } from "./FilesPane";
import { TalkHistory, useTalk } from "./kit/Talk";
import { PhoneBack } from "./PhoneBack";
import { goIn, useInside, useLayer } from "./phone";
import { SavedFiles } from "./SavedFiles";
import { ThreadPane } from "./ThreadPane";
import { PausedBanner } from "./PausedBanner";
import { ShareLinkBand } from "./ShareLink";
import { sendFiles } from "./sendFiles";
import type { WaitingFile } from "./useAttachments";
import { Rail, TopBar, type RailTab } from "./Rail";
import type { NotifyPref } from "./useNotifyPrefs";
import type { Sections } from "./useSections";
import { PresenceMark } from "./Presence";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { isGiven, type GivenView } from "./useGivenFiles";
import { orgOf } from "./usePlaceView";
import type { SlashBox } from "./slash";
import { ChannelWorkflows } from "./workflow/ChannelWorkflows";
import { ScreenBoundary } from "./ScreenBoundary";
import { Resizer, useSidebarWidth } from "./Resizer";

// latest is a conversation's newest message (unix seconds), for a section
// sorted by recent activity; a person's conversation is their direct message's ID.
export type Person = {
  id: string; name: string; me?: boolean; bot?: boolean; unread?: number; draft?: boolean; starred?: boolean; conversation?: string; latest?: number;
  // Their direct message closed (hidden) by the reader, nothing new said since.
  hidden?: boolean;
};
export type Channel = {
  id: string; name: string;
  unread?: number;
  mentions?: number;
  isPrivate?: boolean;
  draft?: boolean;
  archived?: boolean;
  starred?: boolean;
  temporary?: number;
  latest?: number;
  // The workspaces it is placed in, and the one named after it in the
  // sidebar when another channel shown goes by the same name (Slack's Grid).
  places?: string[];
  placeName?: string;
  // An agent's code channel.
  agent?: boolean;
  // Shared with another organization.
  shared?: boolean;
};
export type Group = { id: string; people: Person[]; name?: string; unread?: number; draft?: boolean; starred?: boolean; latest?: number; hidden?: boolean };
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
export type View = "messages" | "pins" | "saved" | "files" | "workflows" | GivenView | `agent:${string}`;

export type FrameProps = {
  t: Words;
  language: string;
  workspace: string;
  // The organization, the workspaces of it the reader is in, and the one
  // the sidebar keeps to ("" for all) — Slack's Grid, for more than one.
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
  people: Person[];
  current: Conversation | null;
  messages: ShownMessage[];
  names: Record<string, string>;
  actions: MessageActions;
  thread: { parent: ShownMessage; replies: ShownMessage[]; stopped?: string } | null;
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
  onNewChannel?: () => void;
  // The reader's sidebar sections and what changes them.
  sections?: Sections;
  onSchedule?: (text: string, at: Date, blocks?: string) => Promise<string | null>;
  scheduled: { at: Date } | null;
  // What the view shows: the conversation's messages, its pins, or the
  // reader's saved items.
  view: View;
  pinned: ShownMessage[];
  saved: (ShownMessage & { channelName: string })[];
  onView?: (view: View) => void;
  // What "/" in the box lists and runs.
  slash?: SlashBox;
  // A canvas or a list shown in its tab.
  given?: (view: GivenView) => ReactNode;
  groups: Group[];
  // A page in place of the conversation (the directory, a new message),
  // and which of the sidebar's rows it is.
  page?: ReactNode;
  pageRow?: "directory" | "compose" | "outbox" | "threads" | "huddles" | "unreads";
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
  onUndoSend?: () => void;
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
  tab?: RailTab;
  onHome?: () => void;
  onDms?: () => void;
  onActivity?: () => void;
  onFiles?: () => void;
  onTools?: () => void;
  badges?: { activity?: number; todos?: number };
  // How the reader hears of each conversation and setting it (the header's
  // bell); the muted ones, which the sidebar dims, sinks and hides.
  notify?: { prefs: Record<string, NotifyPref>; global: string; set: (channel: string, how: "desktop" | "muted", value: string, until?: number) => void };
  muted?: Set<string>;
  list?: ReactNode;
  listWidth?: number;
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
  newLine?: string;
  onLineSeen?: () => void;
  onSeenThread?: (thread: string, ts: string) => void;
  // A scheduled message of the open conversation being edited, as Slack's
  // "new message" view of it: when it was saved, its rich text in the box,
  // and what the box's buttons do.
  // The keyboard shortcuts pane, in the right pane's place.
  shortcuts?: ReactNode;
  editingScheduled?: {
    id: string;
    saved: string;
    blocks: unknown;
    editing: NonNullable<Parameters<typeof Composer>[0]["editing"]>;
  };
};

// A public channel seen from outside: in place of the box, who is in it and
// joining it, as Slack's card.
function JoinCard(props: { t: Words; name: string; outsiders: string[]; names: Record<string, string>; onJoin?: (until?: number) => void }) {
  const { t, names } = props;
  const who = props.outsiders.map((id) => names[id] || id);
  const listed = who.length > 1 ? `${who.slice(0, -1).join(", ")} ${t("andWord")} ${who[who.length - 1]}` : (who[0] ?? "");
  return (
    <div className="m-join-card">
      <div>
        <div className="m-join-faces">
          {who.slice(0, 2).map((name) => (
            <Avatar key={name} name={name} size={36} />
          ))}
        </div>
        <h3>
          <I.Hash size={16} />
          {t("joinTitle", { channel: props.name })}
        </h3>
        {who.length > 0 && <p>{t("hereNow", { names: listed })}</p>}
      </div>
      <JoinSplit t={t} label={t("joinChannel")} green onJoin={(until) => props.onJoin?.(until)} />
    </div>
  );
}

export function Frame(props: FrameProps) {
  const { t, language, workspace, me, current, messages, status, onSend, names, actions, thread } = props;
  const people = useContext(PeopleContext);
  // The open channel's apps (their bots), counted apart from its people.
  const appsHere = (props.memberIDs ?? []).filter((id) => people.users[id]?.is_bot);
  const channelName = current ? conversationName(current) : "";
  // A conversation with an app has the app's own tabs.
  const app = useAppPlace(current?.kind === "dm" && current.person.bot ? current.person.id : "");
  // Where the reader has been, for an agent opened next.
  useEffect(() => cameTo(current?.id ?? ""), [current?.id]);
  const inside = useInside();
  // What opens by itself, not from a row, is gone into on a phone too.
  const paged = !props.list && (Boolean(props.page) || props.view === "saved");
  useEffect(() => {
    if (paged) goIn();
  }, [paged]);
  useLayer(Boolean(thread) && !props.page, () => props.onCloseThread?.());
  // An app one talks with: its conversation stands in the messages' place.
  const talking = Boolean(app.info?.assistant) && app.tab === "messages";
  const talk = useTalk(app.info, talking, current?.id ?? "", props.thread?.parent.ts, props.actions.onThread);
  // Whom a message may name: the people, and the apps' bots.
  const mentionable = useMemo(
    () => [
      ...props.people.filter((one) => !one.bot),
      ...Object.values(people.users)
        .filter((one) => one.profile?.api_app_id)
        .map((one) => ({ id: one.id, name: one.profile?.display_name || one.real_name || one.id, bot: true })),
    ],
    [props.people, people.users],
  );
  // Whether a thread or a pane stands beside the conversation.
  const beside = Boolean((thread && !props.page && !talking) || props.shortcuts);
  const outside = current?.kind === "channel" && current.member === false;
  const rules = useChannelRules(current?.kind === "channel" ? current.id : undefined);
  // An agent's code channel: its header's state, its bar and commands.
  const coded = current?.kind === "channel" && props.channels.some((one) => one.id === current.id && one.agent) ? current.id : undefined;
  const code = useCodeChannel(coded);
  // Shared with another organization: marked.
  const sharedHere = current?.kind === "channel" && props.channels.some((one) => one.id === current.id && one.shared);
  // Joined for a while: when it ends (the bar above the box, no star).
  const temporaryUntil = (current?.kind === "channel" && props.channels.find((one) => one.id === current.id)?.temporary) || 0;
  const [sidebarWidth] = useSidebarWidth();
  return (
    <div className="m-client" data-inside={inside ? "" : undefined} data-tab={props.tab ?? "home"}>
      <TopBar t={t} workspace={workspace} org={orgOf(props)} onSearch={props.onSearch} searching={props.searching} onEndSearch={props.onEndSearch} />
      <Rail
        t={t}
        language={language}
        workspace={orgOf(props)}
        me={me}
        on={props.tab ?? "home"}
        onHome={() => (props.onHome ? props.onHome() : current && props.onOpen?.(current))}
        onTodos={props.onTodos}
        onDms={props.onDms}
        onActivity={props.onActivity}
        onFiles={props.onFiles}
        onTools={props.onTools}
        badges={props.badges}
        homeDot={props.channels.some((one) => (one.unread ?? 0) > 0 && !props.muted?.has(one.id)) || props.people.some((one) => (one.unread ?? 0) > 0) || props.groups.some((one) => (one.unread ?? 0) > 0)}
      />
      {props.whole ? <div className="m-panel m-whole">{props.whole}</div> : (
      <div
        className={`m-panel${beside ? " m-with-thread" : ""}${props.list ? " m-with-list" : ""}`}
        style={props.list ? { gridTemplateColumns: `${props.listWidth ?? 683}px minmax(0, 1fr)${beside ? " 400px" : ""}` } : ({ "--sidebar-width": `${sidebarWidth}px` } as CSSProperties)}
      >
        {props.list ? (
          <div className="m-list-pane">
            {props.list}
            <Resizer width={props.listWidth ?? 683} least={320} most={() => Math.max(320, window.innerWidth - 374)} onWidth={props.onListWidth} label={t("sidebarWidth")} />
          </div>
        ) : (
          <Sidebar {...props} />
        )}
        <main className="m-view">
          {/* A conversation's header has the way back itself. */}
          {(status || props.page || props.view === "saved" || props.editingScheduled || !current) && <div className="m-phone-head"><PhoneBack t={t} /></div>}
          {props.connecting && (
            <p className="m-connecting" role="status">
              {t("connecting")}
            </p>
          )}
          {status ? (
            <p className="m-status">{status}</p>
          ) : props.page ? (
            props.page
          ) : props.view === "saved" ? (
            <>
              <div className="m-header">
                <span className="m-title">{t("saved")}</span>
              </div>
              <div className="m-messages">
                <SavedFiles t={t} none={props.saved.length === 0} />
                {props.saved.map((item) => (
                  <div key={`${item.channelName}-${item.ts}`}>
                    <div className="m-list-where"># {item.channelName}</div>
                    <Message t={t} language={language} message={item} follows={false} actions={{ ...actions, onThread: undefined }} names={names} />
                  </div>
                ))}
              </div>
            </>
          ) : current ? (
            <>
              {props.editingScheduled ? (
                <>
                  <div className="m-header">
                    <span className="m-title">{t("newMessage")}</span>
                    <span className="m-saved-when">{t("savedWhen", { when: props.editingScheduled.saved })}</span>
                  </div>
                  <div className="m-to">
                    <span className="m-to-label">{t("to")}</span>
                    <strong className="m-to-place">{current.kind === "channel" ? `# ${channelName}` : channelName}</strong>
                  </div>
                </>
              ) : (
                <ConversationHeader
                  names={names}
                  t={t}
                  language={language}
                  current={current}
                  view={props.view}
                  pins={props.pinned.length}
                  onView={props.onView}
                  onDetails={props.onDetails}
                  onClose={props.onCloseView}
                  membersLabel={membersLabel(t, language, current, props.memberIDs ?? [], me, names, appsHere)}
                  apps={appsHere.length}
                  prStatus={code?.pr_status}
                  coded={Boolean(coded)}
                  shared={sharedHere}
                  starred={
                    current.kind === "channel"
                      ? Boolean(props.channels.find((one) => one.id === current.id)?.starred)
                      : current.kind === "dm"
                        ? Boolean(props.people.find((one) => one.id === current.person.id)?.starred)
                        : Boolean(props.groups.find((one) => one.id === current.id)?.starred)
                  }
                  onStar={props.onStar}
                  onCopy={props.onCopy}
                  onLeave={props.onLeave}
                  onNameGroup={props.onNameGroup}
                  temporary={temporaryUntil > 0}
                  notify={props.notify}
                  move={props.sections && movePlaces(t, props.sections, current.id, current.kind === "channel" ? `# ${channelName}` : channelName)}
                />
              )}
              {app.info && <AppTabs t={t} info={app.info} tab={app.tab} onTab={app.setTab} />}
              {app.info && app.tab === "home" ? (
                <AppHome t={t} info={app.info} />
              ) : app.info && app.tab === "about" ? (
                <AppAbout t={t} info={app.info} />
              ) : app.info && app.tab === "history" ? (
                <TalkHistory t={t} language={language} app={app.info} onOpen={(ts) => (actions.onThread?.(ts), app.setTab("messages"))} />
              ) : talking ? (
                thread ? <ThreadPane {...props} current={current} talk={{ onNew: () => void talk.begin() }} /> : <p className="m-kit-none m-dim" role="status">{t("kitLoading")}</p>
              ) : isGiven(props.view) ? (
                props.given?.(props.view)
              ) : props.view.startsWith("agent:") ? (
                <AgentViewPane t={t} channel={current.id} view={props.view.slice("agent:".length)} />
              ) : props.view === "workflows" ? (
                <ChannelWorkflows t={t} channel={current.id} changes={!outside && !(current.kind === "channel" && current.archived)} names={names} />
              ) : props.view === "files" ? (
                <FilesPane t={t} language={language} channel={current.id} names={names} me={me?.id ?? ""} />
              ) : props.view === "pins" ? (
                <div className="m-messages">
                  {props.pinned.length === 0 && <p className="m-empty">{t("noPins")}</p>}
                  {props.pinned.map((message) => (
                    <Message key={message.ts} t={t} language={language} message={message} follows={false} actions={actions} names={names} />
                  ))}
                </div>
              ) : (
              <MessageList
                t={t}
                language={language}
                channelName={channelName}
                welcome={
                  current.kind === "channel" ? (
                    <div className="m-welcome">
                      <ChannelWelcome t={t} language={language} id={current.id} name={channelName} archived={current.archived} me={me?.id} names={names} />
                    </div>
                  ) : current.kind === "dm" ? (
                    <div className="m-welcome m-dm-welcome">
                      <Avatar name={channelName} size={72} id={current.person.id} />
                      <h2>{channelName}{current.person.me && ` (${t("you")})`} {current.person.bot ? <span className="m-bot-word">
                        {t(app.info || people.users[current.person.id]?.is_workflow_bot === false ? "appWord" : "wfWorkflowWord")}</span> : <PresenceMark t={t} id={current.person.id} size={18} />}</h2>
                      {current.person.me ? (
                        <>
                          <p><strong>{t("ownSpace")}</strong> {t("ownSpaceIntro")}</p>
                          <span className="m-dm-own">
                            <button type="button" className="m-outline" onClick={() => broadcast({ type: "edit_profile" })}>{t("ownSpaceEdit")}</button>
                            <button type="button" className="m-outline" onClick={() => broadcast({ type: "choose_photo" })}>{t("ownSpacePhoto")}</button>
                          </span>
                        </>
                      ) : (
                        <>
                          <p>{t("dmIntro", { name: `@${channelName}` })}</p>
                          {!current.person.bot && <button type="button" className="m-outline" onClick={() => people.open?.(current.person.id)}>{t("viewProfile")}</button>}
                        </>
                      )}
                    </div>
                  ) : (
                    <GroupWelcome t={t} language={language} people={current.kind === "group" ? current.people : []} />
                  )
                }
                messages={messages}
                start={props.start}
                newLine={props.newLine}
                onLineSeen={props.onLineSeen}
                failure={props.readFailure}
                onOlder={props.onOlder}
                actions={actions}
                names={names}
                scrollKey={current.id}
                channel={current.id}
                highlight={thread?.parent.ts}
                jump={props.jump}
                behind={props.behind}
                onNewer={props.onNewer}
                onSeen={outside ? undefined : props.onSeen}
              />
              )}
              {talking || app.tab !== "messages" || isGiven(props.view) || props.view === "workflows" || props.view.startsWith("agent:") ? null : app.info && (!app.info.messages || app.info.messages_read_only) ? (
                <div className="m-archived-bar">{t("appTakesNoMessages")}</div>
              ) : current.kind === "channel" && current.archived ? (
                <div className="m-archived-bar">
                  {t(current.frozen ? "frozenBar" : "archivedBarBefore", { channel: `#${channelName}` })}
                  {!current.frozen && <button type="button" className="m-marker-link" onClick={props.onUnarchive}>{t("archivedBarLink")}</button>}
                  {!current.frozen && t("archivedBarAfter")}
                </div>
              ) : !outside && !rules.mayPost ? (
                <div className="m-archived-bar">{t(rules.mayThread ? "postBarThreads" : "postBar")}</div>
              ) : outside ? (
                <JoinCard t={t} name={channelName} outsiders={props.outsiders ?? []} names={names} onJoin={props.onJoin} />
              ) : (
                <>
                {temporaryUntil > 0 && <TemporaryBar t={t} language={language} until={temporaryUntil} onKeep={() => props.onKeep?.()} />}
                {current.kind === "dm" && !current.person.me && !current.person.bot && (
                  <PausedBanner t={t} user={current.person.id} name={current.person.name} channel={current.id}
                    lastMine={props.messages.at(-1)?.user === me?.id ? props.messages.at(-1)?.ts : undefined} />
                )}
                {coded && <CodeChannelBar t={t} channel={coded} info={code} />}{current.kind === "channel" && <ShareLinkBand t={t} channel={current.id} />}
                {app.info?.agent && <ScreenBoundary t={t} card><AgentIntro t={t} info={app.info} onAsk={(words) => void onSend?.(words)} /></ScreenBoundary>}
                <Composer
                  key={props.editingScheduled ? `scheduled-${props.editingScheduled.id}` : current.id}
                  t={t}
                  language={language}
                  current={current}
                  people={mentionable}
                  slash={props.slash}
                  draft={props.editingScheduled ? props.editingScheduled.blocks : props.drafts?.[`${current.id}|`]?.blocks}
                  draftFiles={props.editingScheduled ? undefined : props.drafts?.[`${current.id}|`]?.files}
                  draftsKnown={props.editingScheduled ? true : props.draftsKnown}
                  place={props.editingScheduled ? undefined : `${current.id}|`}
                  names={names}
                  editing={props.editingScheduled?.editing}
                  onDraft={props.editingScheduled ? undefined : (text, blocks, files) => props.onDraft?.(current.id, "", text, blocks, files)}
                  onSeeScheduled={() => props.onOutbox?.("scheduled")}
                  onUp={(edit) => {
                    const list = document.querySelectorAll<HTMLElement>(`.m-view .m-messages .m-message${edit ? "[data-mine]" : ""}`);
                    const last = list[list.length - 1];
                    if (!last) return;
                    last.focus();
                    if (edit) last.dispatchEvent(new KeyboardEvent("keydown", { key: "e", bubbles: true }));
                  }}
                  onSend={(text, _also, blocks) => onSend?.(text, blocks)}
                  onSendFiles={props.editingScheduled ? undefined : (text, blocks, files) => sendFiles(current.id, undefined, text, blocks, files)}
                  onUndoSend={props.editingScheduled || people.users[me?.id ?? ""]?.is_restricted ? undefined : props.onUndoSend}
                  onSchedule={props.onSchedule}
                  scheduled={props.scheduled}
                />
                </>
              )}
            </>
          ) : (
            <p className="m-empty">{t("noChannel")}</p>
          )}
        </main>
        {props.shortcuts ?? (current && !props.page && !talking && <ThreadPane {...props} current={current} />)}
      </div>
      )}
      <HuddleBand t={t} />
      {props.band}
      <DesktopPushBand t={t} />
    </div>
  );
}
