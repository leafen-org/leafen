import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

import { acted, sayAloud } from "./act";
import { ToldAloud } from "./SaidAloud";
import { callMethod } from "./api";
import { whyWords } from "./FailedLine";
import { focusBox } from "./focusPlaces";
import { Frame, type Conversation, type Person, type ShownMessage, type View } from "./Frame";
import { onLiveEvent } from "./events";
import { messageActions, type Change } from "./messageActions";
import type { LiveEvent } from "./live";
import { useAboutDrawn } from "./channelDrawn";
import { defaultChannelNote } from "./ChannelDialog";
import { useAdmin } from "./admin/useAdmin";
import { AppsHere } from "./kit/AppsHere";
import { useOffers } from "./kit/useOffers";
import { OwnEmoji } from "./OwnEmoji";
import { ConversationWindows } from "./ConversationWindows";
import { RecentMatches, useSearch } from "./useSearch";
import { useJump } from "./tabPlace";
import { adminWord, pageWord, useTabTitle } from "./useTabTitle";
import { PeopleHere, usePeople } from "./usePeople";
import { useProfile } from "./useProfile";
import { useCaughtUp } from "./useCaughtUp";
import { useLiveLine } from "./useLiveLine";
import { useNotifyPrefs } from "./useNotifyPrefs";
import { useTold, useToast } from "./useRail";
import { LinkGuard } from "./LinkGuard";
import { useRailTabs } from "./useRailTabs";
import { useGoing, useOpening } from "./useGoing";
import { goIn } from "./phone";
import { useReading } from "./useReading";
import { useReadStart } from "./useReadStart";
import { useAllRead } from "./AllRead";
import { Page, type PageState } from "./Pages";
import { placesOf, sidebarOf } from "./sidebar";
import { Start, Unmade } from "./Start";
import { useGivenFiles } from "./useGivenFiles";
import { useLeftSends } from "./leftSends";
import { useDrafts } from "./useDrafts";
import { readThread, useHistory } from "./useHistory";
import { useMessageChange } from "./useMessageChange";
import { Toast } from "./Todos";
import { useMarks } from "./useMarks";
import { useMembers } from "./useMembers";
import { useNamedPlaces } from "./useNamedPlaces";
import { useSending } from "./useSending";
import { useForward } from "./Forward";
import { useScheduledEdit } from "./useScheduledEdit";
import { ShortcutsPane } from "./ShortcutsPane";
import { useSteadyActions } from "./steadyActions";
import { useAppShortcuts } from "./useAppShortcuts";
import { usePaneAgain } from "./usePaneAgain";
import { useWarmPages } from "./warmPages";
import { useWorkspace } from "./useWorkspace";
import { ServerBand, useServerBand } from "./ServerBand";
import { firstChannel, useRecentPlaces } from "./opensAt";
import { QuickBox } from "./QuickBox";
import { quickGoer } from "./quickGoer";
import { useOpeners } from "./useOpeners";
import { useThreadOpen } from "./useThreadOpen";
import { useThreadsWait } from "./useThreadsWait";
import { useUnsend } from "./Unsend";
import { useUsergroupPane } from "./useUsergroupPane";
import { useSections } from "./useSections";
import type { Address } from "./address";
import { reminderWords, useTodos } from "./useTodos";
import { loadEmojiNames } from "./emoji";
import { shownOf, type RawMessage, type Thread } from "./raw";
import { words } from "./words";
import { useAccountLanguage } from "./useAccountLanguage";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { Invites } from "./InviteDialog";
import { orgShown, usePlaceView } from "./usePlaceView";
import { useSignedIn } from "./useSignedIn";
import { useSplit } from "./useSplit";
import { useSplitView } from "./splitView";
import { useSlash } from "./useSlash";
import { Runs } from "./workflow/Runs";
import { knowOutside } from "./askShare";
import { copiers } from "./copy";

// The messenger's screen: who is signed in (auth.test) and their workspace
// (team.info) — or, on a server with none yet, the screen that makes one —
// then the frame with the workspace's channels, people and messages, kept
// current by the live line.
export function App() {
  // The person's chosen language, followed as it changes (signing in as
  // another loads the page anew — main.tsx).
  const [userId] = useState(() => loadSession()?.user.id ?? "");
  const language = useAccountLanguage(userId);
  // The emoji's names in the screen's language, where it has them.
  useEffect(() => void loadEmojiNames(language), [language]);
  const t = useMemo(() => words(language), [language]);
  const [me, setMe] = useState<Person | null>(null);
  const opening = useOpening();
  const goRef = useRef<(address: Address) => void>(() => undefined);
  // A reply's thread to open once its conversation is at it (a message's link).
  const pendingThread = useRef("");
  // The workspace; once read, the rest is read and the screen opens where
  // the address says, else at the general channel.
  const ws = useWorkspace({
    onRead: (all, home) => {
      void loadSaved();
      void sends.run();
      void drafts.load();
      void todos.load();
      void loadScheduled();
      if (!opening.current) openFirst(all, home);
    },
  });
  const { phase, setPhase, workspace, teamID, channels, channelsRef, names, gone, unread, setUnread, mentioned, setMentioned, refresh } = ws;
  // The workspace the sidebar keeps to ("" for all), kept on this device across reloads as Slack's.
  const places = usePlaceView(ws.places);
  const owner = orgShown(workspace, ws.org, ws.places.length);
  const placeView = places.view;
  const loadWorkspace = ws.load;
  // The server's standing (moved, paused, a standby), followed from here.
  const serverBand = useServerBand();
  const [current, setCurrent] = useState<Conversation | null>(null);
  const [thread, setThread] = useState<Thread | null>(null);
  // What a list over the whole width opened beside it.
  const split = useSplit(current?.id);
  const [making, setMaking] = useState(false);
  const [view, setView] = useState<View>("messages");
  // A page in place of the conversation.
  const [page, showPage] = useState<PageState | null>(null);
  // What covers the whole client — the admin pages, a search's results —
  // gives way to anything else that is opened.
  const uncover = useRef(() => {});
  const setPage = useCallback((next: PageState | null) => {
    uncover.current();
    if (next) split.show();
    showPage(next);
  }, []);
  // What an earlier page left on its way, shown and sent from here.
  const sends = useLeftSends();
  const drafts = useDrafts(sends);
  // The reader's sidebar sections, read again when the server says so.
  const sections = useSections();
  const sectionsRef = useRef(sections.load);
  sectionsRef.current = sections.load;
  const activityRef = useRef<{ onEvent: (event: LiveEvent) => void; load: () => void } | null>(null);
  const prefsRef = useRef<(event: LiveEvent) => void>(() => undefined);
  const notify = useNotifyPrefs();
  const todos = useTodos();
  const { toast, say, sayFailed, clear: clearToast } = useToast();
  useTold(t, names, say, sayFailed);
  const reading = useReading({ setUnread, setMentioned, setRead: refresh.read });
  // A message to bring into view as its conversation opens (or now, when
  // it is open), numbered so going to it again goes again.
  const { jump, setJump, pendingJump } = useJump();
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  // ⌘K's box over the top bar.
  const [quick, setQuick] = useState(false);
  const [quickStart, setQuickStart] = useState("");
  const threadsWait = useThreadsWait();
  // ⌘Z: the reader's last message sent here unsent, its words back in the box.
  const unsender = useUnsend({
    t,
    language,
    open: () => currentRef.current?.id,
    failed: (why) => sayFailed(whyWords(t, why)),
    removed: (ts) => change(ts, () => null),
    putBack: (channel, text, blocks) => void drafts.save(channel, "", text, blocks, true),
  });
  useRecentPlaces(current, page);
  const [details, setDetails] = useState<"about" | "members" | "apps" | "automation" | "tabs" | "settings" | null>(null);
  const [namingGroup, setNamingGroup] = useState(false);
  useAboutDrawn(refresh.patch, setCurrent);
  const currentRef = useRef<Conversation | null>(null);
  currentRef.current = current;
  const threadRef = useRef<Thread | null>(null);
  threadRef.current = thread;

  const shown = useCallback((raw: RawMessage) => shownOf(raw, names), [names]);

  const openID = useCallback(() => currentRef.current?.id, []);
  const history = useHistory(shown, openID);
  useWarmPages({ ready: phase === "ready", channels, unread, shown, openID });
  const allRead = useAllRead(t, () => reading.all());
  const readStart = useReadStart({ history, raw: (id) => channels.find((one) => one.id === id), waiting: (id) => unread[id] ?? 0, openID, setJump, ...reading });
  const { setMessages } = history;
  const { change, putBack } = useMessageChange(setMessages, setThread);
  const marks = useMarks(shown, openID);
  const { pinned, saved, savedTotal, savedRead, scheduledAll, scheduledHere, loadPins, loadScheduled, loadSaved } = marks;

  // What the live line missed, before it was up and while it was down.
  const caughtUp = useCaughtUp({
    current: currentRef,
    thread: threadRef,
    // A thread gone is closed; one that couldn't be read stays as it was.
    readThread: (channel, { parent }) => void readThread(channel, parent.ts, shown).then((read) => currentRef.current?.id === channel && (read.thread || !read.why) && setThread(read.thread)),
    messages: history.catchUp, pins: loadPins, workspace: loadWorkspace, counts: ws.recount, saved: loadSaved, sections: sections.load, drafts: drafts.load, todos: todos.load,
    activity: () => activityRef.current?.load(),
  });

  useSignedIn({ setMe, setPhase, loadWorkspace });

  // The open conversation's messages, oldest first, read up to its newest —
  // asked for before anything else of it: a browser has six requests out at a
  // time, and what stands around the messages would take them all.
  useLayoutEffect(() => {
    if (!current) return;
    let alive = true;
    setThread(null);
    setView("messages");
    reading.opened(current.id);
    const at = pendingJump.current;
    pendingJump.current = "";
    if (at) void history.around(current.id, at).then(() => alive && openPendingThread());
    else void readStart.open(current.id);
    void loadPins(current.id);
    void loadScheduled(current.id);
    return () => {
      alive = false;
    };
    // Names arriving later must not reload the history.
  }, [current?.id]);

  const onEvent = useCallback(
    (event: LiveEvent) =>
      onLiveEvent(event, {
        current: () => currentRef.current,
        known: (channel) => channelsRef.current.some((known) => known.id === channel),
        me,
        shown,
        change,
        setCurrent,
        setThread,
        setMessages,
        append: history.append,
        setUnread,
        setMentioned,
        touchChannel: refresh.touch,
        patchChannel: refresh.patch,
        historyChanged: (id) => void history.changed(id),
        setRead: refresh.read,
        loadPins,
        loadSaved,
        drafts: drafts.onEvent,
        todos: todos.onEvent,
        sections: () => void sectionsRef.current(),
        reload: caughtUp.all,
        activity: (event) => activityRef.current?.onEvent(event),
        prefs: (event) => prefsRef.current(event),
      }),
    [shown, change, me, refresh.touch, refresh.patch],
  );
  const connecting = useLiveLine({ ready: phase === "ready", onEvent, onFirst: caughtUp.first, onBack: caughtUp.all });

  async function open(conversation: Conversation) {
    setPage(null);
    split.show();
    scheduledEdit.clear();
    // A bot's conversation is there since it wrote, or an app was opened.
    if (conversation.kind === "dm" && conversation.person.bot && conversation.person.conversation) return setCurrent({ ...conversation, id: conversation.person.conversation });
    if (conversation.kind === "dm") {
      // Known already, it opens at once; the server is told it is open after.
      const known = conversation.person.conversation;
      if (known) setCurrent({ ...conversation, id: known });
      const from = known ?? currentRef.current?.id;
      const answer = await acted("conversations.open", { users: conversation.person.id });
      const channel = answer.ok ? answer.channel : undefined;
      // The reader went on to another meanwhile.
      if (!channel?.id || channel.id === known || currentRef.current?.id !== from) return;
      setCurrent({ kind: "dm", id: channel.id, person: conversation.person });
      return;
    }
    if (conversation.kind === "group") {
      setCurrent(conversation);
      return;
    }
    const raw = channels.find((channel) => channel.id === conversation.id);
    const member = raw ? Boolean(raw.is_member) : conversation.member !== false;
    setCurrent({ ...conversation, members: raw?.num_members ?? conversation.members, member, topic: raw?.topic?.value, archived: raw?.is_archived, frozen: raw?.is_frozen });
  }

  // The conversation the messenger opens at, and the one behind a list its own address opened.
  function openFirst(...from: Parameters<typeof firstChannel>) {
    const first = currentRef.current ? undefined : firstChannel(...from);
    if (first?.name) setCurrent({ kind: "channel", id: first.id, name: first.name, members: first.num_members ?? 0 });
  }

  // After leaving the open channel, Slack shows the first of the sidebar's.
  function left() {
    setDetails(null);
    const first = sidebar.channels.find((channel) => channel.id !== currentRef.current?.id);
    if (first) void open({ kind: "channel", id: first.id, name: first.name, members: 0 });
    return first?.id;
  }

  const members = useMembers({
    current,
    currentRef,
    setCurrent,
    counted: channels.find((one) => one.id === current?.id)?.num_members,
    reload: loadWorkspace,
    draw: refresh.draw,
    onLeft: () => left(),
    failed: (why) => sayFailed(whyWords(t, why)),
  });
  const sending = useSending({ me, current, currentRef, thread, threadRef, setThread, history, shown, unsender, loadScheduled, sends, drafts });

  // The thread a message's link named, once its conversation is at the reply.
  function openPendingThread() {
    const thread = pendingThread.current;
    pendingThread.current = "";
    if (thread) void openThread(thread).then(() => split.threadFrom(""));
  }

  const openThread = useThreadOpen({
    currentRef, threadRef, setThread, shown,
    inList: (ts) => history.messages.find((one) => one.ts === ts),
    opened: () => (setShortcutsOpen(false), given.file.close()),
    failed: (why) => sayFailed(whyWords(t, why)),
  });

  const actionsOf = (open: () => Conversation | null, change: Change, putBack?: (message: ShownMessage) => void, thread?: (ts: string) => void) => messageActions({
    me,
    open,
    savedChannel: (ts) => (page?.kind === "saved" ? saved.find((item) => item.ts === ts)?.channel : undefined),
    change,
    putBack,
    openThread: thread ?? ((ts) => (split.threadFrom("conversation"), void openThread(ts), focusBox("thread"))),
    loadSaved,
    todos,
    onReminded: (due) => say(reminderWords(t, language, due), true),
    onTodo: (done) => say(t(done ? "todoMarkedDone" : "todoAdded"), true, true),
    told: (what) => sayAloud(t(what)),
    openTodos: () => showTodos(),
    forward: (message) => {
      const from = open();
      if (from) forwarder.start(message, from);
    },
    threadDraftAt: (ts) => Boolean(open() && drafts.listed[`${open()?.id}|${ts}`]),
    failed: (why) => sayFailed(whyWords(t, why)),
    unreadFrom: readStart.mark,
    copyLink: (channel, ts) => void copyMessageLink(channel, ts),
    left: { again: (client) => void drafts.sendAgain(client), drop: (client) => void drafts.remove(client) },
  });
  const actions = useSteadyActions(actionsOf(() => currentRef.current, change, putBack), todos.at, drafts.listed);
  // What can be done with a message of another conversation, as the threads show them.
  // There, its thread opening in its own place (the split view's).
  const actionsIn = (place: Conversation, changed: Change, there?: { openThread: (ts: string) => void; putBack: (message: ShownMessage) => void }) =>
    actionsOf(() => place, changed, there?.putBack, there?.openThread);

  const { copyAndSay, copyMessageLink } = copiers(t, say, sayFailed);

  async function channelMade(made: { id: string; name: string }, madeDefault: boolean) {
    setMaking(false);
    await loadWorkspace();
    const info = await callMethod("conversations.info", { channel: made.id, include_num_members: "true" });
    const members = (info.ok && info.channel.num_members) || 1;
    setCurrent({ kind: "channel", id: made.id, name: made.name, members });
    if (madeDefault) window.setTimeout(() => setMessages((now) => [...now, defaultChannelNote(t, workspace)]), 600);
  }

  const drafted = useMemo(
    () => new Set(Object.values(drafts.listed).filter((draft) => !draft.thread).map((draft) => draft.channel)),
    [drafts.listed],
  );
  // Sorted again only when what it shows changed.
  const sidebar = useMemo(
    () => sidebarOf({ channels, names, gone, unread, mentioned, me, language, current, drafted, marked: readStart.marked, places: places.shown, everyPlace: ws.places.length, view: placeView }),
    [channels, names, gone, unread, mentioned, me, language, current, drafted, readStart.marked, places.shown, ws.places.length, placeView],
  );
  const { shownCurrent, placeOf, placeName, everyone, writers } = useNamedPlaces({ current, me, channels, names, gone, groups: sidebar.groups, language });
  // A conversation opened at a message: its messages brought into view now
  // when it is open, whichever of its tabs shows, else as it opens.
  const goTo = (channel: string, ts: string) => {
    const place = placeOf(channel);
    if (!place) return;
    split.show();
    setJump((now) => ({ ts, n: (now?.n ?? 0) + 1 }));
    (setPage(null), setView("messages"));
    if (currentRef.current?.id === channel) void history.around(channel, ts).then(openPendingThread);
    else {
      pendingJump.current = ts;
      void open(place);
    }
  };
  const scheduledEdit = useScheduledEdit({
    t,
    language,
    open,
    placeOf,
    reload: (channel) => loadScheduled(channel),
    saveDraft: (channel, thread, text, blocks) => drafts.save(channel, thread, text, blocks, true),
  });
  const forwarder = useForward({
    t,
    language,
    me,
    names,
    channels: sidebar.picks,
    groups: sidebar.groups,
    people: sidebar.people,
    isPrivate: (id) => {
      const raw = channels.find((channel) => channel.id === id);
      return Boolean(raw && (raw.is_private || raw.is_im || raw.is_mpim));
    },
    goTo, placeOf,
    copyLink: (ts, channel) => void copyMessageLink(channel, ts),
    current: () => current,
    scheduled: (channel) => {
      const place = placeOf(channel);
      if (place) void open(place);
      void loadScheduled();
    },
  });
  const offers = useOffers(phase === "ready");
  // Opened from a list, a conversation takes the place of a pane beside it.
  const closePanes = () => (profile.close(), usergroup.close(), given.file.close(), setShortcutsOpen(false));
  // Closed, a canvas opened beside a list goes with that half, not to stand on Home later.
  const hide = () => (closePanes(), halved && showPage((now) => (now?.kind === "given" ? null : now)), split.hide());
  const aside = { ...split, beside: (run: () => void) => split.beside(() => (closePanes(), run())), hide };
  const tabs = useRailTabs({
    offers,
    t,
    language,
    me,
    names,
    everyone,
    sidebar,
    todos,
    shown: shownCurrent,
    current: () => currentRef.current,
    placeName, place: owner, team: teamID,
    open: (one) => void open(one),
    go: (address) => goRef.current(address),
    goTo,
    placeOf, page, setPage,
    uncover: () => uncover.current(),
    split: aside,
    forward: forwarder.from,
    mute: (channel) => void notify.toggleMuted(channel),
    loadSaved,
    say,
  });
  const { rail } = tabs;
  const { showTodos } = rail;
  activityRef.current = tabs.activity;
  prefsRef.current = (event) => (notify.onEvent(event), tabs.activity.onEvent(event));
  const searchShown = { t, language, names, placeName, goTo: (channel: string, ts: string, thread?: string) => goRef.current({ kind: "message", channel, ts, thread }) };
  const people = usePeople({ ready: phase === "ready", rename: ws.rename });
  useEffect(() => knowOutside(channels, people.users), [channels, people.users]);
  const profile = useProfile({
    t,
    language,
    me: me?.id ?? "",
    users: people.users,
    workspace,
    reload: () => void people.reload(),
    onMessage: (id) => goToPlace({ kind: "person", person: sidebar.people.find((one) => one.id === id) ?? { id, name: names[id] ?? id } }),
    onFiles: (id) => searchFor(`from:<@${id}>`, "files"),
    onCopy: copyAndSay,
    say,
  });
  const usergroup = useUsergroupPane({
    t,
    me: me?.id ?? "",
    names,
    channels: sidebar.channels,
    onOpen: profile.close,
    onOpenChannel: (id) => goRef.current({ kind: "conversation", id }),
    onCopy: copyAndSay,
    say,
  });
  const search = useSearch({
    ...searchShown,
    me: me?.id ?? "",
    writers,
    users: people.users,
    openPerson: (id) => (usergroup.close(), profile.open(id)),
    channels: sidebar.channels,
    org: ws.org,
    places: ws.places,
    split: aside,
    openMessage: searchShown.goTo,
    openChannel: (channel) => (goIn(), void open({ kind: "channel", ...channel })),
    onForward: forwarder.from,
    onChanged: () => void loadWorkspace(),
  });
  function searchFor(line: string, what?: "files") {
    uncover.current();
    search.submit(line, what);
  }
  const goToPlace = quickGoer({ open: (one) => void open(one), todos: () => showTodos(), search: (text) => searchFor(text), setPage });
  useOpeners({
    current: () => currentRef.current,
    history,
    placeOf,
    open: (conversation) => void open(conversation),
    setPage,
    newChannel: () => setMaking(true),
    shortcuts: () => setShortcutsOpen(true),
    search: (words) => (setQuickStart(words), setQuick(true)),
    goTo,
    go: (address) => goRef.current(address),
  });
  const admin = useAdmin({ t, language, workspace, owner, ws, me, admin: Boolean(people.users[me?.id ?? ""]?.is_admin), names, people: everyone, channels: sidebar.picks, say, go: goRef });
  uncover.current = () => void (split.keeping() || (admin.show(""), search.close()));
  useTabTitle({
    t, language,
    workspace: admin.heading,
    current: shownCurrent,
    page: search.on && !(split.on && !thread) ? t("quickSearch")
      : adminWord(t, admin.part) ?? (tabs.activity.on && !search.on ? t("activity") : tabs.todos.on ? t("todos") : tabs.files.on ? t("files") : tabs.tools.on ? t("agentsAndTools") : pageWord(t, page)),
    channels: sidebar.channels,
    people: sidebar.people,
    groups: sidebar.groups,
  });
  const go = useGoing({
    admin,
    ready: phase === "ready",
    team: teamID,
    opening,
    channels,
    tabs,
    page,
    setPage,
    current,
    now: () => currentRef.current,
    placeOf,
    open: (one) => void open(one),
    goTo,
    thread: (ts) => ((pendingThread.current = ts), split.threadFrom(ts ? "list" : "")),
    endSearch: () => void (split.keeping() || search.close()),
    searching: search.on,
    searchAgain: search.again,
    settle: () => openFirst(channels, teamID),
    go: goRef,
  });
  const slash = useSlash({
    offers,
    ready: phase === "ready",
    t,
    current,
    channels: sidebar.channels,
    open: (id) => go({ kind: "conversation", id }),
    openPerson: async (id) => {
      const answer = await callMethod("conversations.open", { users: id });
      if (!answer.ok || !answer.channel) return null;
      setCurrent({ kind: "dm", id: answer.channel.id, person: { id, name: names[id] ?? id } });
      return answer.channel.id;
    },
    left: () => void left(),
    reload: () => void loadWorkspace(),
    details: setDetails,
    search: searchFor,
    shortcuts: () => setShortcutsOpen(true),
    mute: notify.toggleMuted,
    star: () => void members.star(true),
    say,
    alone: onEvent,
  });

  const halved = search.on || rail.frame.tab === "activity";
  const paneAgain = usePaneAgain({ conversation: current?.id, thread: thread?.parent.ts, profile: profile.at, usergroup: usergroup.at, shortcuts: shortcutsOpen,
    openThread: (ts) => void openThread(ts), openProfile: profile.open, openUsergroup: usergroup.open, openShortcuts: () => setShortcutsOpen(true) });
  useAppShortcuts({ t, page: page?.kind, setPage, setThread, closePanes: hide, beside: () => halved && (split.on || Boolean(pane)),
    paneOpen: () => Boolean(thread && !page) || Boolean(pane) || shortcutsOpen, paneAgain, compose: () => rail.showDms(null, { kind: "compose" }),
    setQuick, setShortcutsOpen, sidebar, current, currentRef, placeOf, open, allRead, channels, history, reading, readStart });
  const given = useGivenFiles({
    t, language, team: teamID, workspace,
    onFileOpen: () => (profile.close(), usergroup.close()),
    me: me?.id ?? "",
    names,
    channels: sidebar.channels,
    go,
    channelName: (id) => channels.find((channel) => channel.id === id)?.name ?? (placeOf(id) ? placeName(id) : undefined),
    openPerson: (id) => profile.open(id),
    openChannel: (id, ts) => {
      if (ts) return goTo(id, ts);
      const place = placeOf(id);
      if (place) void open(place);
    },
    openCanvas: (id, section) => (rail.toGiven(), setPage({ kind: "given", view: `canvas:${id}`, part: section })),
    openList: (id, item) => (rail.toGiven(), setPage({ kind: "given", view: `list:${id}`, part: item })),
    say,
  });
  const pane = profile.pane ?? usergroup.pane ?? given.file.pane;
  // The split view beside what is open; what stood in its place gives way as it opens.
  const splitView = useSplitView(() => closePanes(), (id) => Boolean(placeOf(id)));
  const splitTools = splitView.view && { ...splitView, view: splitView.view, placeOf, shown, reading, given: given.pane, actionsIn,
    steady: { todoAt: todos.at, drafts: drafts.listed }, raw: (id: string) => channels.find((one) => one.id === id), waiting: (id: string) => unread[id] ?? 0 };
  const readTo = (id: string) => {
    const newest = channels.find((one) => one.id === id)?.latest_ts;
    if (newest) reading.toEnd(id, newest);
  };
  const pageView = page ? (
    <Page
      workspace={workspace}
      page={page}
      t={t}
      language={language}
      org={ws.org}
      places={ws.places}
      me={me}
      names={names}
      sidebar={sidebar}
      drafts={drafts}
      scheduled={scheduledAll}
      placeOf={placeOf}
      onPage={setPage}
      onOpen={(conversation) => void open(conversation)}
      onNewChannel={() => setMaking(true)}
      onChanged={() => void loadWorkspace()}
      onSent={(conversation) => (setPage(null), setCurrent(conversation), void loadWorkspace())}
      onSendIn={(conversation, text, blocks) => (setPage(null), setCurrent(conversation), void sending.sendIn(conversation.id, text, blocks).then(() => loadWorkspace()))}
      reloadScheduled={() => loadScheduled()}
      onEditScheduled={(item) => void scheduledEdit.start(item)}
      given={given.pane}
      actionsIn={actionsIn}
      lastRead={(id) => channels.find((one) => one.id === id)?.last_read ?? ""}
      onRead={readTo}
      onAllRead={() => reading.all()}
      marked={{ saved, channelName: (id) => channels.find((one) => one.id === id)?.name, actions, load: loadSaved, read: savedRead }}
    />
  ) : undefined;
  // Below every hook: which of them run must not change as a workspace is made.
  if (phase === "start") return <Start t={t} domain={ws.ownDomain} onMade={() => void loadWorkspace()} />;
  if (phase === "unmade") return <Unmade t={t} onLook={() => void loadWorkspace()} />;

  return (
    <PeopleHere users={people.users} photos={people.photos} icon={ws.icon} open={(id) => (usergroup.close(), profile.open(id))} hover={profile.hover}>
    <AppsHere t={t} language={language} names={names} me={me} people={everyone} channels={sidebar.channels} channel={current?.id} placeOf={placeOf}
      huddleThread={{ me, people: sidebar.people, drafts, actionsIn }} offers={offers} failed={(why) => sayFailed(whyWords(t, why))}>
    <ConversationWindows
      t={t}
      language={language}
      workspace={workspace}
      org={ws.org}
      places={ws.places}
      place={placeView || placesOf(channels.find((one) => one.id === current?.id) ?? {})[0]}
      me={me}
      current={shownCurrent}
      names={names}
      everyone={everyone}
      channels={sidebar.channels} rawOf={(id) => channels.find((one) => one.id === id)}
      details={details}
      onDetails={setDetails}
      head={{ lists: sidebar, onStar: (add) => void members.star(add), notify, sections }}
      namingGroup={namingGroup}
      onNamingGroup={setNamingGroup}
      making={making}
      onMaking={setMaking}
      onChanged={() => void loadWorkspace()}
      onLeft={() => (void loadWorkspace(), left())} onLeave={() => void members.leave()}
      onMade={(made, madeDefault) => void channelMade(made, madeDefault)}
    />
    <Frame
      t={t} language={language} workspace={workspace} org={ws.org} {...places.frame} me={me}
      band={serverBand && <ServerBand t={t} band={serverBand} />}
      channels={sidebar.channels} people={sidebar.people} groups={sidebar.groups}
      start={history.start} readFailure={history.failure}
      onRetryThread={() => thread && void openThread(thread.parent.ts)}
      onOlder={history.loadOlder}
      connecting={connecting}
      page={tabs.todos.on ? tabs.todos.detail : tabs.tools.page ?? (page?.kind === "given" ? pageView : tabs.files.page ?? pageView)}
      pageRow={tabs.todos.on || tabs.files.on || tabs.tools.on || page?.kind === "given" ? undefined : page?.kind}
      onDirectory={(tab) => setPage({ kind: "directory", tab })}
      onSearch={() => (setQuickStart(search.line ?? ""), setQuick(true))}
      whole={admin.page}
      searching={search.query ?? undefined}
      onEndSearch={search.close}
      onStar={(add) => void members.star(add)}
      onCopy={copyAndSay}
      onLeave={() => void members.leave()}
      onUndoSend={unsender.undo}
      onCompose={() => setPage({ kind: "compose" })}
      onOutbox={(tab) => setPage({ kind: "outbox", tab })}
      onThreads={() => setPage({ kind: "threads" })}
      onUnreads={() => setPage({ kind: "unreads" })}
      onHuddles={() => setPage({ kind: "huddles" })}
      threadsWait={threadsWait}
      {...rail.frame}
      {...(search.page && { list: search.page, tab: "search" })}
      split={halved ? split.frame(search.on ? undefined : tabs.activity.head, Boolean(pane || shortcutsOpen), () => setThread(null), hide) : undefined} splitTools={splitTools || undefined}
      notify={notify}
      muted={notify.muted}
      jump={jump}
      behind={history.behind}
      onNewer={history.loadNewer}
      onSeen={(ts) => current && !readStart.holds(current.id) && reading.seen(current.id, ts)}
      newLine={readStart.lineIn(current?.id)}
      onLineSeen={() => current && readStart.lineSeen(current.id)}
      onSeenThread={(thread, ts) => current && reading.seenThread(current.id, thread, ts)}
      outboxCounts={{ drafts: Object.keys(drafts.listed).length, scheduled: scheduledAll.length }}
      drafts={drafts.drafts}
      draftsKnown={drafts.known}
      onDraft={(channel, thread, text, blocks, files) => drafts.save(channel, thread, text, blocks, false, files)}
      onDetails={(tab) => setDetails(tab)}
      onNameGroup={() => setNamingGroup(true)}
      sections={sections}
      outsiders={members.outsiders}
      memberIDs={members.ids}
      onJoin={(until) => void members.join(until)}
      onKeep={() => void members.keep()}
      onUnarchive={() => void members.unarchive()}
      current={shownCurrent}
      slash={slash}
      messages={sending.messages}
      names={names}
      actions={actions}
      thread={sending.thread}
      status={phase === "loading" ? t("signingIn") : phase === "down" ? t("apiDown") : undefined}
      onOpen={(conversation) => (void open(conversation), focusBox())}
      onSend={sending.send}
      onReply={sending.reply}
      onCloseThread={() => setThread(null)}
      onNewChannel={() => setMaking(true)}
      scheduled={scheduledHere}
      editingScheduled={scheduledEdit.frame}
      shortcuts={
        pane ?? (shortcutsOpen ? (
          <ShortcutsPane
            t={t}
            onClose={() => setShortcutsOpen(false)}
            onRun={(what) =>
              what === "jump" ? setQuick(true) : setPage(what === "compose" ? { kind: "compose" } : { kind: "directory", tab: what === "browse" ? "channels" : "people" })
            }
          />
        ) : undefined)
      }
      onSchedule={sending.schedule}
      view={view}
      given={(view) => given.pane(view, () => setView("messages"))}
      pinned={pinned}
      savedCount={savedTotal}
      onSaved={() => setPage({ kind: "saved" })} onReadTo={readTo}
      onView={setView}
    />
    {forwarder.dialog}
    <LinkGuard t={t} />
    <Invites t={t} workspace={workspace} place={teamID} picks={sidebar.picks} every={channels}
      admin={Boolean(people.users[me?.id ?? ""]?.is_admin)} domain={people.users[me?.id ?? ""]?.profile?.email?.split("@")[1]} say={say} />
    <OwnEmoji t={t} ready={phase === "ready"} names={names} />
    <Runs t={t} ready={phase === "ready"} people={everyone} names={names} channels={sidebar.channels} current={current?.id} />
    {unsender.window}
    {allRead.window}
    {quick && (
      <QuickBox key={quickStart} t={t} language={language} names={names} writers={writers} placeName={placeName} sidebar={sidebar} apps={offers.apps} todos={todos.todos}
        current={current} start={quickStart}
        below={(typed) => <RecentMatches {...searchShown} typed={typed} onOpened={() => setQuick(false)} />}
        onClose={() => (setQuick(false), setQuickStart(""))}
        onOpen={(place) => (setQuick(false), setQuickStart(""), goToPlace(place))}
      />
    )}
    <ToldAloud />{toast && <Toast t={t} text={toast.text} done={toast.done} failed={toast.failed} onView={toast.view ? () => (clearToast(), showTodos()) : undefined} />}
    {profile.layer}
    {usergroup.layer}{given.file.layer}
    </AppsHere>
    </PeopleHere>
  );
}
