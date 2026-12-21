// The messenger's sidebar, as Slack's: its own rows (threads, huddles,
// drafts and sent, saved, directories), then the reader's sections —
// starred, temporary, their own, channels, direct messages — each row with
// what waits there, each section arranged and folded as the reader set it.
import { useIncomingInvites } from "./ConnectWindows";
import { Fragment, useCallback, useContext, useMemo, useRef, useState, type ReactNode } from "react";

import { EmojiFace } from "./EmojiFace";
import type { Channel, Conversation, FrameProps, Group, Person } from "./Frame";
import { isDirect, SectionDialogs } from "./SectionDialogs";
import { SectionHead, type SectionDoes, type SectionLine } from "./SectionHead";
import { arrange, folded, SectionNoticeBar, type Pickable, type SectionItem } from "./Sections";
import { SidebarGear } from "./SidebarGear";
import { BulkBar } from "./BulkManage";
import { broadcast, useLive } from "./liveBus";
import { useNamed } from "./hidePeople";
import { nameOrder } from "./nameOrder";
import { useNameRules } from "./quick";
import { HuddleFaces } from "./huddle/HuddleBits";
import * as I from "./icons";
import { Catch } from "./Under";
import { useVips } from "./vips";
import type { Section, SectionFilter, SectionSort } from "./useSections";
import { ChannelRow, GroupRow, PersonRow } from "./SidebarRows";
import { useRowMenu } from "./SidebarMenu";
import { SidebarResizer } from "./Resizer";
import { SetupCard } from "./SetupCard";
import { IconButton } from "./ui";
import { PeopleContext } from "./usePeople";
import { useChannelMaking, useFrontline, useGuest } from "./guest";
import { leaveConversation } from "./channelDrawn";
import { PlaceBanner, WorkspaceMenu } from "./WorkspaceMenu";
import { setMyPref, useMyPref } from "./myPrefs";
import { useSavedFileCount } from "./SavedFiles";
import { useActiveIds } from "./usePresence";

// What a section's window lists first, as Slack's: groups, then channels, then apps and people.
const PICKED_AFTER = { group: 0, channel: 1, person: 2 } as const;

export function Sidebar(props: FrameProps) {
  const { users } = useContext(PeopleContext);
  // A guest browses and joins no channel and invites nobody, and makes a
  // private one at most; a frontline member makes, browses and joins none
  // and adds no app (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const making = useChannelMaking();
  const rules = useNameRules();
  const { t, workspace, channels, people, current } = props;
  // The way to open a row, the same one however often the app around is
  // drawn, so a row isn't for that.
  const opener = useRef(props.onOpen);
  opener.current = props.onOpen;
  const onOpen = useCallback((place: Conversation) => opener.current?.(place), []);
  // A row's own menu (a right-click on it).
  const rowMenu = useRowMenu(props);
  const onMenu = rowMenu.onMenu;
  const [temporaryOpen, setTemporaryOpen] = useState(true);
  const [externalOpen, setExternalOpen] = useState(true);
  // "대화 찾기...": while it holds words, only the rows whose names hold them.
  const [find, setFind] = useState("");
  const wanted = find.trim().toLowerCase();
  const shows = (name: string) => !wanted || name.toLowerCase().includes(wanted);
  const [adding, setAdding] = useState(false);
  // Channel invitations other organizations sent the reader by name.
  const invitations = useIncomingInvites(Boolean(workspace));
  // The gear's "대화 일괄 관리": the rows ticked while it lasts (null: not on).
  const [bulk, setBulk] = useState<string[] | null>(null);
  const onPick = useCallback((id: string) => setBulk((now) => now && (now.includes(id) ? now.filter((one) => one !== id) : [...now, id])), []);
  // "모든 섹션 편집", in a row's own menu: the same managing.
  useLive((event) => void (event.type === "manage_sidebar" && setBulk([])));
  const pick = (id: string | undefined) => (bulk && id ? { picked: bulk.includes(id), onPick } : {});
  // A row of each kind, the same in the Starred section and in its own.
  const movable = Boolean(props.sections);
  const channelRow = (channel: Channel) => (
    <ChannelRow key={channel.id} t={t} channel={channel} open={!props.pageRow && current?.kind === "channel" && current.id === channel.id}
      muted={Boolean(props.muted?.has(channel.id))} movable={movable} onOpen={onOpen} onMenu={onMenu} {...pick(channel.temporary ? undefined : channel.id)} />
  );
  const groupRow = (group: Group) => (
    <GroupRow key={group.id} t={t} language={props.language} group={group} open={!props.pageRow && current?.id === group.id} movable={movable} onOpen={onOpen} onMenu={onMenu} {...pick(group.id)} />
  );
  const personRow = (person: Person) => (
    <PersonRow key={person.id} t={t} language={props.language} person={person} open={!props.pageRow && current?.kind === "dm" && current.person.id === person.id}
      photos={dmPhotos} movable={movable} onOpen={onOpen} onMenu={onMenu} {...pick(person.conversation ?? person.id)} />
  );
  // 환경설정 › 홈: the rows at the top hidden, muted channels hidden, private
  // channels apart, people online first in the direct messages.
  const hidden = new Set(useMyPref("sidebar_hide").split(",").filter(Boolean));
  // Saved messages and files, as Slack's 저장됨 counts them.
  const saved = props.savedCount + useSavedFileCount();
  const hideMuted = useMyPref("sidebar_hide_muted") === "true";
  const externalApart = useMyPref("sidebar_external_section") !== "false";
  const hiddenPeople = new Set(useMyPref("hidden_users").split(",").filter(Boolean));
  // A group's names, as its row says them: one the reader hid unnamed (hidePeople.tsx).
  const named = useNamed(t, props.language);
  const groups = props.groups.filter((one) => !one.hidden);
  // Slack's Unreads row is off until the reader shows it (Preferences › Home),
  // and there, picked, while its page is open (⇧⌘A opens it either way).
  const showUnreads = useMyPref("sidebar_unreads") === "true" || props.pageRow === "unreads";
  const splitPrivate = useMyPref("sidebar_split_private") === "true";
  // 환경설정 › 홈: what calls on the reader first in each section (on unless
  // turned off), and a section's direct messages and apps after its channels.
  const mentionsTop = useMyPref("sidebar_mentions_top") !== "false";
  const splitDirect = useMyPref("sidebar_split_direct") === "true";
  const calling = (item: SectionItem) => item.mentions > 0 || (item.direct && item.unread > 0);
  const firsts = (rows: SectionItem[]) => (mentionsTop ? [...rows].sort((a, b) => Number(calling(b)) - Number(calling(a))) : rows);
  const onlineFirst = useMyPref("sidebar_online_first") === "true";
  const dmPhotos = useMyPref("sidebar_dm_photos") !== "false";
  const active = useActiveIds(onlineFirst);
  // Slack's "읽지 않은 VIP 메시지": the reader's VIPs whose direct messages wait unread.
  const vips = useVips();
  const vipUnread = vips.section ? people.filter((one) => vips.ids.includes(one.id) && (one.unread ?? 0) > 0 && shows(one.name)) : [];
  // The reader's sections: their own, and how the built-in ones arrange
  // and fold (as they come before the reader changes them).
  const sx = props.sections;
  const list = sx?.sections ?? [];
  const own = list.filter((one) => one.type === "standard");
  const builtIn = (type: "channels" | "direct_messages" | "stars" | "recent_apps"): Section =>
    list.find((one) => one.type === type) ?? { id: type, type, name: "", emoji: "", sort: type === "direct_messages" ? "recent" : "alphabetical", filter: "active", collapsed: false, ids: [] };
  const inOwn = new Set(own.flatMap((one) => one.ids));
  const isOpen = (id: string) => !props.pageRow && current?.id === id;
  const openWith = (person: string) => !props.pageRow && current?.kind === "dm" && current.person.id === person;
  const channelItem = (channel: Channel): SectionItem => ({
    key: channel.id, name: channel.name, unread: channel.unread ?? 0, mentions: channel.mentions ?? 0, latest: channel.latest ?? 0,
    open: isOpen(channel.id), draft: Boolean(channel.draft), direct: false, muted: Boolean(props.muted?.has(channel.id)), isPrivate: channel.isPrivate, node: channelRow(channel),
  });
  const groupItem = (group: Group): SectionItem => ({
    key: group.id, name: group.name || named.group(group.people), unread: group.unread ?? 0, mentions: 0, latest: group.latest ?? 0,
    open: isOpen(group.id), draft: Boolean(group.draft), direct: true, node: groupRow(group),
  });
  const personItem = (person: Person): SectionItem => ({
    key: person.conversation ?? person.id, name: named.name(person), unread: person.unread ?? 0, mentions: 0, latest: person.latest ?? 0,
    open: !props.pageRow && current?.kind === "dm" && current.person.id === person.id, draft: Boolean(person.draft), direct: true, online: active.has(person.id), node: personRow(person),
  });
  // The rows of the reader's own sections, by conversation.
  const ownItems = [
    ...channels.filter((one) => inOwn.has(one.id)).map(channelItem), ...groups.filter((one) => inOwn.has(one.id)).map(groupItem),
    ...people.filter((one) => one.conversation && inOwn.has(one.conversation)).map(personItem),
  ];
  const pickables = useMemo(
    (): Pickable[] => [
      ...channels.filter((one) => !one.temporary).map((one) => ({ id: one.id, kind: "channel" as const, name: one.name, isPrivate: one.isPrivate })),
      ...props.groups.filter((one) => !one.hidden).map((one) => ({ id: one.id, kind: "group" as const, name: one.name || named.group(one.people), count: one.people.length })),
      // Every person and app the sidebar shows, a direct message or not yet.
      ...people.filter((one) => !one.hidden && !hiddenPeople.has(one.id))
        .map((one) => ({ id: one.conversation ?? one.id, kind: "person" as const, name: one.me ? `${one.name} (${t("you")})` : one.name })),
    ].sort((a, b) => PICKED_AFTER[a.kind] - PICKED_AFTER[b.kind] || nameOrder(props.language)(a.name, b.name)),
    [channels, props.groups, people, props.language, [...hiddenPeople].join()],
  );
  const channelsSection = builtIn("channels");
  const directSection = builtIn("direct_messages");
  const found = (items: SectionItem[]) => items.filter((item) => shows(item.name));
  const channelRows = found(
    arrange(
      channels.filter((one) => !one.starred && !one.temporary && !(externalApart && one.shared) && !inOwn.has(one.id) && !(hideMuted && props.muted?.has(one.id) && !isOpen(one.id))).map(channelItem),
      channelsSection.sort, channelsSection.filter, props.language,
    ),
  );
  // 환경설정 › 홈: private channels after the public ones, when the reader keeps them apart.
  if (splitPrivate) channelRows.sort((a, b) => Number(Boolean(a.isPrivate)) - Number(Boolean(b.isPrivate)));
  if (mentionsTop) channelRows.sort((a, b) => Number(calling(b)) - Number(calling(a)));
  // Direct messages by recent activity as Slack's (or alphabetically, the
  // groups first), every person shown while "active" — a guess: Slack's
  // list of people has its own rule — and the reader always last.
  const directItems = [
    ...groups.filter((one) => !one.starred && !inOwn.has(one.id)).map(groupItem),
    // One the reader hid stays only while their conversation is open, as Slack's.
    ...people.filter((one) => !one.bot && !one.starred && !one.hidden && (!hiddenPeople.has(one.id) || openWith(one.id)) && !inOwn.has(one.conversation ?? ""))
      .map(personItem),
  ];
  // The bots' conversations ("앱"), by name.
  // Both show every row of theirs until the reader filters them, as the direct messages do.
  const starsSection = builtIn("stars");
  const appsSection = builtIn("recent_apps");
  const kept = (items: SectionItem[], one: Section) => arrange(items, one.sort, one.filter === "active" ? "all" : one.filter, props.language);
  const apps = kept(people.filter((one) => one.bot && !one.starred && !inOwn.has(one.conversation ?? "") && shows(one.name)).map(personItem), appsSection);
  const self = people.find((one) => one.me);
  const selfKey = self?.conversation ?? self?.id;
  const directRows = found(
    directSection.sort === "alphabetical" && (directSection.filter === "active" || directSection.filter === "all")
      ? directItems
      : arrange(directItems, directSection.sort, directSection.filter === "active" ? "all" : directSection.filter, props.language),
  ).sort((a, b) => Number(a.key === selfKey) - Number(b.key === selfKey) || (mentionsTop ? Number(calling(b)) - Number(calling(a)) : 0) ||
    Number(Boolean(b.online)) - Number(Boolean(a.online)));
  const ownRows = (section: Section) => {
    const rows = found(arrange(ownItems.filter((item) => section.ids.includes(item.key)), section.sort, section.filter, props.language));
    return firsts(splitDirect ? [...rows].sort((a, b) => Number(a.direct) - Number(b.direct)) : rows);
  };
  // The temporary channels, arranged as the reader set their section (kept with their preferences).
  const temporary = { sort: (useMyPref("temporary_section_sort") || "alphabetical") as SectionSort, filter: (useMyPref("temporary_section_filter") || "active") as SectionFilter };
  const temporaryOnes = arrange(channels.filter((one) => one.temporary && shows(one.name)).map(channelItem), temporary.sort, temporary.filter, props.language);
  // 환경설정 › 홈 "외부 대화를 외부 연결 섹션으로 구성하세요.": those shared with other organizations, apart.
  const externalOnes = externalApart ? channels.filter((one) => one.shared && !one.starred && !one.temporary && !inOwn.has(one.id) && shows(one.name)).map(channelItem) : [];
  const starredItems = kept([
    ...channels.filter((one) => one.starred && shows(one.name)).map(channelItem),
    ...groups.filter((one) => one.starred && shows(one.name || named.group(one.people))).map(groupItem),
    ...people.filter((one) => one.starred && shows(one.name)).map(personItem),
  ], starsSection);
  const nothing = wanted !== "" && starredItems.length + temporaryOnes.length + channelRows.length + directRows.length + apps.length === 0 && own.every((one) => ownRows(one).length === 0);
  // A folded section shows only the conversation open in it, as Slack's;
  // what it hides is said on its head.
  const shown = (rows: SectionItem[], collapsed: boolean) => (!collapsed || wanted ? rows : rows.filter((item) => item.open));
  const waitingIn = (rows: SectionItem[], collapsed: boolean) => folded(collapsed && !wanted ? rows.filter((item) => !item.open) : []);
  // ⌥ and a head pressed: every section folded, or every one unfolded, as that one goes.
  const foldAll = (collapsed: boolean) => {
    for (const one of [...own, starsSection, channelsSection, directSection, appsSection]) if (one.collapsed !== collapsed) void sx?.update(one, { collapsed });
    for (const set of [setExternalOpen, setTemporaryOpen]) set(!collapsed);
  };
  const fold = (all: boolean, collapsed: boolean, one: () => void) => (all ? foldAll(!collapsed) : one());
  // One of the sidebar's own sections (external, temporary), folded here.
  const plainHead = (label: string, mark: ReactNode, open: boolean, set: (open: boolean) => void, rows: SectionItem[], does?: SectionDoes) => (
    <SectionHead t={t} collapsed={!open} label={label} mark={mark} waiting={waitingIn(rows, !open)} onFold={(all) => fold(all, !open, () => set(!open))} does={does} />
  );
  // The temporary channels' menu, as Slack's: a new section, how it is
  // arranged, all of them muted, or all of them left.
  const temporaryIds = channels.filter((one) => one.temporary).map((one) => one.id);
  const temporaryMuted = temporaryIds.length > 0 && temporaryIds.every((id) => props.muted?.has(id));
  const temporaryDoes: SectionDoes | undefined = sx && {
    section: temporary,
    lines: [],
    onNewSection: () => sx.setDialog({ kind: "new" }),
    muted: temporaryMuted,
    onMute: props.notify && (() => temporaryIds.forEach((id) => props.notify?.set(id, "muted", String(!temporaryMuted)))),
    onChange: (change) => {
      if (change.sort) void setMyPref("temporary_section_sort", change.sort === "alphabetical" ? "" : change.sort);
      if (change.filter) void setMyPref("temporary_section_filter", change.filter === "active" ? "" : change.filter);
    },
    // At once, as Slack's, saying so in its notice.
    onLeaveAll: () => {
      temporaryIds.forEach((id) => (isOpen(id) ? props.onLeave?.() : void leaveConversation(id)));
      const count = temporaryIds.length;
      sx.say({ title: t("leftTemporaryTitle"), text: count === 1 ? t("leftTemporaryOne") : t("leftTemporary", { count }) });
    },
  };
  const head = (section: Section, label: string, mark: ReactNode, lines: SectionLine[], rows: SectionItem[]) => {
    const mine = section.type === "standard";
    const muted = section.ids.length > 0 && section.ids.every((id) => props.muted?.has(id));
    return sx && (
      <SectionHead
        t={t}
        collapsed={section.collapsed}
        label={label}
        mark={mark}
        waiting={waitingIn(rows, section.collapsed)}
        onFold={(all) => fold(all, section.collapsed, () => void sx.update(section, { collapsed: !section.collapsed }))}
        onDrop={section.type === "recent_apps" ? undefined : (id) => {
          if (section.ids.includes(id)) return;
          const name = pickables.find((one) => one.id === id);
          const said = mine ? t("sectionMovedOne", { name: name ? (name.kind === "channel" ? `# ${name.name}` : name.name) : id, section: section.name }) : undefined;
          void sx.move(section.id, [id], isDirect, said);
        }}
        does={{
          section,
          lines,
          onNewSection: () => sx.setDialog({ kind: "new" }),
          onRename: mine ? () => sx.setDialog({ kind: "rename", section }) : undefined,
          onManage: mine ? () => sx.setDialog({ kind: "pick", section, step: false }) : undefined,
          muted,
          onMute: mine && props.notify ? () => section.ids.forEach((id) => props.notify?.set(id, "muted", String(!muted))) : undefined,
          onChange: (change) => void sx.update(section, change),
          // One holding nothing goes at once, as Slack's, its notice with the undo.
          onDelete: !mine ? undefined : () => (section.ids.length === 0 ? void sx.remove(section, t("sectionDeleted", { name: section.name }))
            : sx.setDialog({ kind: "delete", section })),
        }}
      />
    );
  };
  const newChannel: SectionLine[] = making ? [{ word: "createChannel", icon: I.Hash, run: props.onNewChannel }] : [];
  const appsUnread = people.filter((one) => one.bot && one.conversation && (one.unread ?? 0) > 0).map((one) => one.conversation!);
  const menuItem = (label: string, close: () => void, run?: () => void) => (
    <button type="button" role="menuitem" onClick={() => (close(), run?.())}>
      <span>{label}</span>
    </button>
  );
  return (
    <aside className="m-sidebar">
      <div className="m-sidebar-head">
        <WorkspaceMenu
          t={t}
          workspace={workspace}
          admin={Boolean(users[props.me?.id ?? ""]?.is_admin)}
          guest={Boolean(guest)}
          analytics={Boolean(users[props.me?.id ?? ""]?.is_admin) || (!rules.statsAdminsOnly && !users[props.me?.id ?? ""]?.is_restricted)}
          org={props.org}
          places={props.places}
          view={props.placeView}
          onView={props.onPlaceView}
          allPlaces={props.allPlaces}
          onShown={props.onPlacesShown}
        />
        <div className="m-sidebar-tools">
          {sx && <SidebarGear t={t} sections={sx} onBulk={() => setBulk([])} />}
          <IconButton label={t("newMessage")} onClick={props.onCompose}><I.Compose size={18} /></IconButton>
        </div>
      </div>
      {props.placeView && <PlaceBanner t={t} onAll={() => props.onPlaceView?.("")} />}
      <label className="m-sidebar-find">
        <I.Search size={16} />
        <input value={find} placeholder={t("findConversations")} onChange={(event) => setFind(event.target.value)} onKeyDown={(event) => event.key === "Escape" && setFind("")} />
        {find && (
          <button type="button" aria-label={t("clearFind")} onClick={() => setFind("")}>
            <I.Close size={14} />
          </button>
        )}
      </label>
      <div className="m-sidebar-list" role="tree">
        {nothing && (
          <div className="m-sidebar-nothing">
            <p>{t("noConversationsToShow")}</p>
            <button type="button" className="m-outline" onClick={props.onSearch}>{t("searchWorkspace", { workspace })}</button>
          </div>
        )}
        {!wanted && (
        <div className={bulk ? "m-bulk-off" : "m-sidebar-rows"} inert={Boolean(bulk)}>
        {showUnreads && <button type="button" className="m-row" data-leads aria-current={props.pageRow === "unreads"} onClick={props.onUnreads}>
          <span className="m-row-icon"><I.Unreads size={16} /></span>
          <span className="m-row-name">{t("unreads")}</span>
        </button>}
        {(!hidden.has("threads") || props.threadsWait) && <button type="button" className={`m-row${props.threadsWait ? " m-unread" : ""}`} data-leads aria-current={props.pageRow === "threads"} onClick={props.onThreads}>
          <span className="m-row-icon"><I.Thread size={16} /></span>
          <span className="m-row-name">{t("threads")}</span>
        </button>}
        {!hidden.has("huddles") && <button type="button" className="m-row" data-leads aria-current={props.pageRow === "huddles"} onClick={props.onHuddles}>
          <span className="m-row-icon"><I.Headphones size={16} /></span>
          <span className="m-row-name">{t("huddles")}</span>
          <HuddleFaces names={props.names} />
        </button>}
        {!hidden.has("drafts") && <button type="button" className="m-row" data-leads aria-current={props.pageRow === "outbox"} onClick={() => props.onOutbox?.()}>
          <span className="m-row-icon"><I.Send size={16} /></span>
          <span className="m-row-name">{t("draftsSent")}</span>
          {(props.outboxCounts?.drafts ?? 0) > 0 && (
            <span className="m-row-mark"><I.Compose size={12} />{props.outboxCounts?.drafts}</span>
          )}
          {(props.outboxCounts?.scheduled ?? 0) > 0 && (
            <span className="m-row-mark"><I.Clock size={12} />{props.outboxCounts?.scheduled}</span>
          )}
        </button>}
        {saved > 0 && !hidden.has("saved") && (
          <button type="button" className="m-row" data-leads aria-current={props.pageRow === "saved"} onClick={props.onSaved}>
            <span className="m-row-icon"><I.Bookmark size={16} /></span>
            <span className="m-row-name">{t("saved")}</span>
            <span className="m-row-count">{saved}</span>
          </button>
        )}
        {!hidden.has("directory") && <button type="button" className="m-row" data-leads aria-current={props.pageRow === "directory"} onClick={() => props.onDirectory?.("people")}>
          <span className="m-row-icon"><I.Directory size={16} /></span>
          <span className="m-row-name">{t("directories")}</span>
        </button>}
        <div className="m-sidebar-divider" />
        </div>
        )}
        {vipUnread.length > 0 && (
          <>
            <div className="m-section">
              <span className="m-section-icon"><I.Vip size={14} /></span>
              <span>{t("vipUnread")}</span>
            </div>
            {vipUnread.map(personRow)}
          </>
        )}
        {starredItems.length > 0 && (
          <>
            {head(starsSection, t("starredSection"), <I.Star size={14} />, newChannel, starredItems)}
            {shown(starredItems, starsSection.collapsed).map((item) => item.node)}
          </>
        )}
        {externalOnes.length > 0 && (
          <>
            {plainHead(t("externalSection"), <I.External size={14} />, externalOpen, setExternalOpen, externalOnes)}
            {shown(externalOnes, !externalOpen).map((item) => item.node)}
          </>
        )}
        {temporaryOnes.length > 0 && (
          <>
            {plainHead(t("temporarySection"), <I.Hourglass size={14} />, temporaryOpen, setTemporaryOpen, temporaryOnes, temporaryDoes)}
            {shown(temporaryOnes, !temporaryOpen).map((item) => item.node)}
          </>
        )}
        {own
          .filter((section) => !wanted || ownRows(section).length > 0)
          .map((section) => (
            <Fragment key={section.id}>
              {head(section, section.name, section.emoji ? <EmojiFace name={section.emoji} /> : <I.BulletList size={14} />, newChannel, ownRows(section))}
              {shown(ownRows(section), section.collapsed).map((item) => item.node)}
            </Fragment>
          ))}
        {(!wanted || channelRows.length > 0) &&
          head(channelsSection, t("channels"), <I.Hash size={14} />,
            [...newChannel, ...(making && !guest ? [{ word: "browseChannels", icon: I.Search, run: () => props.onDirectory?.("channels") } as const] : [])], channelRows)}
        {shown(channelRows, channelsSection.collapsed).map((item) => item.node)}
        {!channelsSection.collapsed && !wanted && making && !bulk && (
          <div className="m-row-menu-holder">
            <button type="button" className="m-row" aria-expanded={adding} onClick={() => setAdding(!adding)}>
              <span className="m-row-icon"><I.Plus size={15} /></span>
              <span className="m-row-name">{t("addChannels")}</span>
            </button>
            {invitations > 0 && (
              <button type="button" className="m-row" onClick={() => broadcast({ type: "open_connect_invites" })}>
                <span className="m-row-icon"><I.Send size={15} /></span>
                <span className="m-row-name">{t("connectIncomingRow", { count: invitations })}</span>
              </button>
            )}
            {adding && <Catch onClose={() => setAdding(false)} />}
            {adding && (
              <div className="m-menu m-row-menu" role="menu">
                {menuItem(t("newChannel"), () => setAdding(false), props.onNewChannel)}
                {!guest && menuItem(t("browseChannels"), () => setAdding(false), () => props.onDirectory?.("channels"))}
                {!guest && menuItem(t("connectTakeTitle"), () => setAdding(false), () => broadcast({ type: "open_connect_accept" }))}
              </div>
            )}
          </div>
        )}
        {(!wanted || directRows.length > 0) &&
          head(directSection, t("directMessages"), <I.Bubbles size={14} />, [
            { word: "startDirectMessage", icon: I.Bubbles, run: props.onCompose },
            { word: "recentDms", icon: I.Clock, run: () => broadcast({ type: "open_rail", tab: "dms" }), dots: true },
          ], directRows)}
        {shown(directRows, directSection.collapsed).map((item) => item.node)}
        {!directSection.collapsed && !wanted && !guest && !bulk && (
          <button type="button" className="m-row" onClick={() => broadcast({ type: "open_invite" })}>
            <span className="m-row-icon"><I.Plus size={15} /></span>
            <span className="m-row-name">{t("invitePeople")}</span>
          </button>
        )}
        {apps.length > 0 && (
          <>
            {head(appsSection, t("appsWord"), <I.Apps size={14} />, [
              ...(appsUnread.length > 0 ? [{ word: "sectionMarkRead", icon: I.CheckBox, run: () => appsUnread.forEach((id) => props.onReadTo?.(id)) } as const] : []),
              { word: "slashBrowseApps", icon: I.Apps, run: () => broadcast({ type: "open_tools", open: "apps" }) },
            ], apps)}
            {shown(apps, appsSection.collapsed).map((item) => item.node)}
            {!appsSection.collapsed && !wanted && !guest && !frontline && !bulk && (
              <button type="button" className="m-row" onClick={() => broadcast({ type: "open_tools", open: "apps" })}>
                <span className="m-row-icon"><I.Plus size={15} /></span>
                <span className="m-row-name">{t("sectionAddApps")}</span>
              </button>
            )}
          </>
        )}
        <SetupCard t={t} me={props.me?.id} workspace={workspace} />
      </div>
      {sx && bulk && (
        <BulkBar t={t} sections={sx} chosen={bulk} kept={(id) => Boolean(channels.find((one) => one.id === id)?.archived)} onClear={() => setBulk([])} onDone={() => setBulk(null)} />
      )}
      {sx && <SectionDialogs t={t} sections={sx} pickables={pickables} />}
      {sx?.notice && <SectionNoticeBar t={t} notice={sx.notice} />}
      {rowMenu.menu}
      <SidebarResizer label={t("sidebarWidth")} />
    </aside>
  );
}

