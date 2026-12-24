// A sidebar row's own menu: a right-click on a channel, a group, a person or an
// app — or the menu key or ⇧F10 on the row with the focus — opens it at the
// pointer, above it where there is no room below, kept 10px inside the window.
// Its lines act on that row's conversation, not the open one: marking it read
// (when it has what is unread), its details and searching it, copying its name
// and links, starring it and moving it to a section, how the reader hears of it
// (muting a channel said in the sidebar's notice, with its undo), a person on
// the VIP list or hidden, opening it in the split view (splitView.ts), and
// leaving or closing it — an agent's code channel renamed and archived too.
import { useCallback, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { AT, channelText } from "./channelMark";
import { ArchiveAsk } from "./ArchiveAsk";
import { callMethod } from "./api";
import { closeConversation, leaveConversation, starConversation } from "./channelDrawn";
import { CodeRename } from "./CodeRename";
import type { Channel, Conversation, FrameProps, Group, Person } from "./Frame";
import { MoveLines } from "./HeaderMenus";
import { HidePerson } from "./hidePeople";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { NotifyLines, NotifyMore, notifyChosen } from "./NotifyMenu";
import { movePlaces } from "./SectionDialogs";
import { conversationInWords } from "./SectionNotice";
import { peopleNames } from "./sidebar";
import { MenuParts } from "./MenuParts";
import { Submenu, SubmenuRow } from "./Submenu";
import { AtPointer } from "./Under";
import { mutedNow } from "./useNotifyPrefs";
import { openInSplit, splitKeys, useSplitOffered } from "./splitView";
import { setVip, useVips } from "./vips";
import type { Word } from "./words";

/** The row a menu was asked for: its channel, group or person. */
export type RowTarget = { kind: "channel"; channel: Channel } | { kind: "group"; group: Group } | { kind: "person"; person: Person };
/** A row asking for its menu, from the pointer or a key. */
export type OnRowMenu = (event: MouseEvent<HTMLElement> | KeyboardEvent<HTMLElement>, target: RowTarget) => void;

/** What a row listens to for its menu: a right-click, the menu key, ⇧F10. */
export function menuOpeners(onMenu: OnRowMenu | undefined, target: RowTarget) {
  if (!onMenu) return {};
  return {
    onContextMenu: (event: MouseEvent<HTMLElement>) => onMenu(event, target),
    onKeyDown: (event: KeyboardEvent<HTMLElement>) => (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10")) && onMenu(event, target),
  };
}

const nameOf = (target: RowTarget) =>
  target.kind === "channel" ? target.channel.name : target.kind === "group" ? target.group.name || peopleNames(target.group.people) : target.person.name;
const conversationOf = (target: RowTarget): Conversation =>
  target.kind === "channel"
    ? { kind: "channel", id: target.channel.id, name: target.channel.name, members: 0 }
    : target.kind === "group"
      ? { kind: "group", id: target.group.id, people: target.group.people, name: target.group.name }
      : { kind: "dm", id: target.person.id, person: target.person };
// Whether the open conversation is the row's.
const isOpen = (target: RowTarget, current: Conversation | null) =>
  Boolean(current) && (target.kind === "person" ? current?.kind === "dm" && current.person.id === target.person.id : current?.id === conversationOf(target).id);

/** The open conversation as its row: its header's title has the same menu. */
export function rowOf({ current, channels, groups, talks }: Pick<FrameProps, "current" | "channels" | "groups" | "talks">): RowTarget | null {
  const channel = current?.kind === "channel" && current.member !== false && channels.find((one) => one.id === current.id);
  const group = current?.kind === "group" && groups.find((one) => one.id === current.id);
  const person = current?.kind === "dm" && talks.find((one) => one.id === current.person.id);
  return channel ? { kind: "channel", channel } : group ? { kind: "group", group } : person ? { kind: "person", person } : null;
}

/** The rows' menu: what a row calls as its menu is asked for, and the menu
 * (with the windows its lines open) to draw. */
export function useRowMenu(props: FrameProps) {
  const [open, setOpen] = useState<{ x: number; y: number; target: RowTarget } | null>(null);
  const [hiding, setHiding] = useState<Person | null>(null);
  // A code channel being renamed, or asked about before it is archived.
  const [coding, setCoding] = useState<{ channel: Channel; what: "rename" | "archive" } | null>(null);
  const onMenu = useCallback<OnRowMenu>((event, target) => {
    event.preventDefault();
    const row = event.currentTarget.getBoundingClientRect();
    // From a key the event stands at no pointer on the row: the menu opens under it.
    const at = "clientX" in event ? { x: event.clientX, y: event.clientY } : null;
    const pointed = at && at.x >= row.left && at.x <= row.right && at.y >= row.top && at.y <= row.bottom;
    setOpen({ x: pointed ? at.x : fromStart(sidesOf(row).start + 16), y: pointed ? at.y : row.bottom, target });
  }, []);
  const close = () => setOpen(null);
  const menu = (
    <>
      {open && (
        <RowMenu
          key={`${open.x},${open.y}`}
          props={props}
          at={open}
          target={open.target}
          close={close}
          onHide={setHiding}
          onCode={(channel, what) => setCoding({ channel, what })}
        />
      )}
      {coding?.what === "rename" && <CodeRename t={props.t} channel={coding.channel} onClose={() => setCoding(null)} />}
      {coding?.what === "archive" && <ArchiveAsk t={props.t} channel={coding.channel.id} onClose={() => setCoding(null)} />}
      {hiding && <HidePerson t={props.t} id={hiding.id} name={hiding.name} onClose={() => setHiding(null)} />}
    </>
  );
  return { onMenu, menu };
}

function RowMenu(o: {
  props: FrameProps;
  at: { x: number; y: number };
  target: RowTarget;
  close: () => void;
  onHide: (person: Person) => void;
  onCode: (channel: Channel, what: "rename" | "archive") => void;
}) {
  const { props, target, close } = o;
  const { t } = props;
  const [sub, setSub] = useState("");
  const vips = useVips().ids;
  const offered = useSplitOffered();
  const person = target.kind === "person" ? target.person : null;
  const app = Boolean(person?.bot);
  const me = Boolean(person?.me);
  const channel = target.kind === "channel" ? target.channel : null;
  const code = channel?.agent && !channel.archived ? channel : null;
  const name = nameOf(target);
  const label = channel ? channelText(`# ${AT}`, name, channel.isPrivate) : name;
  // Its name as the sidebar's notice says it.
  const said = conversationInWords(name, channel ? "channel" : undefined, Boolean(channel?.isPrivate));
  const unread = (channel?.unread ?? (target.kind === "group" ? target.group.unread : person?.unread) ?? 0) > 0;
  const starred = Boolean(channel?.starred ?? (target.kind === "group" ? target.group.starred : person?.starred));
  // The conversation's ID: a person's direct message is opened for it when there isn't one yet.
  const known = target.kind === "person" ? target.person.conversation : conversationOf(target).id;
  const conversation = async (): Promise<string | undefined> => {
    if (known || !person) return known;
    const answer = await callMethod("conversations.open", { users: person.id });
    return answer.ok ? answer.channel?.id : undefined;
  };
  const withId = (run: (id: string) => void) => () => void conversation().then((id) => id && run(id));
  const item = (word: string, run: () => void, danger = false): ReactNode => (
    <button type="button" role="menuitem" className={danger ? "m-danger-item" : undefined} onClick={() => (close(), run())}>
      <span>{word}</span>
    </button>
  );
  const holder = (key: string, word: string, inner: ReactNode, className?: string) => (
    <SubmenuRow open={sub === key} onOpen={() => setSub(key)} onClose={() => setSub("")} row={<><span>{word}</span><I.CaretRight size={14} /></>}>
      <Submenu className={className}>{inner}</Submenu>
    </SubmenuRow>
  );
  const kindWord = (forChannel: Word, forConversation: Word, forApp: Word = forConversation) => t(channel ? forChannel : app ? forApp : forConversation);

  const sx = props.sections;
  const ownSections = (sx?.sections ?? []).some((one) => one.type === "standard");
  const movable = Boolean(sx) && !channel?.temporary;
  const among = movable && ownSections && Boolean(known);
  const star = (add: boolean) => withId((id) => void starConversation(id, add))();
  const notify = props.notify;
  const pref = known ? notify?.prefs[known] : undefined;
  // A channel muted and hidden for good is said by the sidebar (SidebarPane), as from every menu.
  const setNotify = (how: "desktop" | "muted", value: string, until?: number) => withId((id) => void notify?.set(id, how, value, until))();
  const search = channel ? `in:#${name} ` : person ? `in:<@${person.id}> ` : "";
  // Its details, or a group's name, over the open conversation — the open one's own, as from its header.
  const over = (kind: "open_details" | "name_group") => {
    if (isOpen(target, props.current)) return kind === "open_details" ? props.onDetails?.("about") : props.onNameGroup?.();
    withId((id) => broadcast({ type: kind, conversation: { ...conversationOf(target), id } }))();
  };
  const leave = () => {
    if (isOpen(target, props.current)) return props.onLeave?.();
    void leaveConversation(conversationOf(target).id);
  };

  return (
    <>
      <AtPointer at={o.at} label={label} onClose={close}>
        <MenuParts t={t} menu="row" rows={{
          mark: unread && known && props.onReadTo && item(t("markAsRead"), () => props.onReadTo?.(known)),
          details: holder("details", kindWord("detailsMenu", "dmDetailsMenu", "appDetailsMenu"), (
            <>
              {item(kindWord("viewChannelDetails", "viewConversationDetails", "viewAppDetails"), () =>
                app && person ? broadcast({ type: "open_profile", user: person.id }) : over("open_details"))}
              {item(t(channel ? "searchInChannel" : "searchInConversation"), () => broadcast({ type: "open_search", words: search }))}
            </>
          )),
          copy: holder("copy", t("copyMenu"), (
            <>
              {item(t("copyName"), () => props.onCopy?.(name, t("nameCopied")))}
              {item(t("copyLink"), withId((id) => props.onCopy?.(`${linkOrigin()}/messenger/archives/${id}`, t("linkCopied"))))}
              {!app && !me && !person?.left && item(t("huddleCopyLink"), withId((id) => props.onCopy?.(`${linkOrigin()}/messenger/huddle/${id}`, t("linkCopied"))))}
            </>
          ), "m-submenu-short"),
          split: offered && (
            <button type="button" role="menuitem" onClick={() => (close(), openInSplit({ kind: "place", place: conversationOf(target) }))}>
              <I.SidePane size={16} />
              <span>{t("openInSplit")}</span>
              <kbd>{`${splitKeys} ${t("clickWord")}`}</kbd>
            </button>
          ),
          rename: target.kind === "group" ? item(t("groupNameTitle"), () => over("name_group")) : code && item(t("codeRename"), () => o.onCode(code, "rename")),
          // With sections of the reader's own, moving it among them all; without, starring it or the first one.
          star: movable && !among && item(starred ? kindWord("removeFromStarred", "dmRemoveFromStarred") : kindWord("starChannelMenu", "starConversationMenu"), () => star(!starred)),
          move: among && sx && known && holder("move", kindWord("starChannel", "dmMove"), (
            <MoveLines t={t} starred={starred} onStar={star} onDone={close} move={movePlaces(t, sx, known, said)} removable
              onEditAll={() => broadcast({ type: "manage_sidebar" })} />
          ), "m-move-menu"),
          "move-new": movable && !among && item(t("moveToNewSection"), withId((id) => sx?.setDialog({ kind: "new", moving: id }))),
          vip: person && !me && !person.left && item(t(vips.includes(person.id) ? "vipRemove" : "vipAdd"), () => void setVip(person.id, !vips.includes(person.id))),
          notify: notify && !person && <NotifyLines t={t} chosen={notifyChosen(pref, notify.global)} onSet={setNotify} close={close} plain />,
          "notify-more": notify && !person && <NotifyMore t={t} of={known ? { ...conversationOf(target), id: known } : undefined}
            open={sub === "more"} onOpen={() => setSub("more")} onClose={() => setSub("")} onSet={setNotify} close={close} />,
          mute: notify && app && item(t(mutedNow(pref) ? "unmuteConversation" : "muteConversation"), () => setNotify("muted", mutedNow(pref) ? "false" : "true")),
          hide: person && !me && !app && !person.left && item(t("hidePersonNamed", { name }), () => o.onHide(person), true),
          close: !channel && known && item(t("closeConversation"), () => void closeConversation(known), true),
          archive: code && item(t("sessionArchive"), () => o.onCode(code, "archive"), true),
          leave: channel && !channel.archived && item(t("leaveChannel"), leave, true),
        }} />
      </AtPointer>
    </>
  );
}
