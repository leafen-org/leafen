// A sidebar row's own menu, as Slack's: a right-click on a channel, a group,
// a person or an app — or the menu key or ⇧F10 on the row with the focus —
// opens it at the pointer, above it where there is no room below, kept 10px
// inside the window. Its lines act on that row's conversation, not the open
// one: its details and searching it, copying its name and links, starring it
// and moving it to a section, how the reader hears of it, a person on the
// VIP list or hidden, and leaving or closing it. Slack's summaries are its AI
// and its split view a second pane the messenger doesn't have: neither is here.
import { useCallback, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act } from "./act";
import { callMethod } from "./api";
import type { Channel, Conversation, FrameProps, Group, Person } from "./Frame";
import { MoveLines } from "./HeaderMenus";
import { HidePerson } from "./hidePeople";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { NotifyLines, NotifyMore, notifyChosen } from "./NotifyMenu";
import { movePlaces } from "./SectionDialogs";
import { peopleNames } from "./sidebar";
import { Submenu, SubmenuRow } from "./Submenu";
import { Catch } from "./Under";
import { mutedNow } from "./useNotifyPrefs";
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

// How far from the window's edges the menu stays (Slack's: 10px).
const EDGE = 10;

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

/** The rows' menu: what a row calls as its menu is asked for, and the menu
 * (with the windows its lines open) to draw. */
export function useRowMenu(props: FrameProps) {
  const [open, setOpen] = useState<{ x: number; y: number; target: RowTarget } | null>(null);
  const [hiding, setHiding] = useState<Person | null>(null);
  const onMenu = useCallback<OnRowMenu>((event, target) => {
    event.preventDefault();
    const row = event.currentTarget.getBoundingClientRect();
    // From a key the event stands at no pointer on the row: the menu opens under it.
    const at = "clientX" in event ? { x: event.clientX, y: event.clientY } : null;
    const pointed = at && at.x >= row.left && at.x <= row.right && at.y >= row.top && at.y <= row.bottom;
    setOpen({ x: pointed ? at.x : row.left + 16, y: pointed ? at.y : row.bottom, target });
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
        />
      )}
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
}) {
  const { props, target, close } = o;
  const { t } = props;
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ left: o.at.x, top: o.at.y, right: "auto", visibility: "hidden" });
  // At the pointer; where the room below is short, above it, and where that
  // is short too, as low as the window takes it whole.
  useLayoutEffect(() => {
    const box = own.current?.getBoundingClientRect();
    if (!box) return;
    const bottom = window.innerHeight - EDGE;
    const top = o.at.y + box.height <= bottom ? o.at.y : o.at.y - box.height >= EDGE ? o.at.y - box.height : Math.max(EDGE, bottom - box.height);
    setPlace({ left: Math.max(EDGE, Math.min(o.at.x, window.innerWidth - EDGE - box.width)), top, right: "auto" });
  }, []);
  const [sub, setSub] = useState("");
  const vips = useVips().ids;
  const person = target.kind === "person" ? target.person : null;
  const app = Boolean(person?.bot);
  const me = Boolean(person?.me);
  const channel = target.kind === "channel" ? target.channel : null;
  const name = nameOf(target);
  const label = channel ? `# ${name}` : name;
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
  const holder = (key: string, word: string, inner: ReactNode) => (
    <SubmenuRow open={sub === key} onOpen={() => setSub(key)} onClose={() => setSub("")} row={<><span>{word}</span><I.CaretRight size={14} /></>}>
      <Submenu>{inner}</Submenu>
    </SubmenuRow>
  );
  const line = <div className="m-menu-line" role="separator" />;
  const kindWord = (forChannel: Word, forConversation: Word, forApp: Word = forConversation) => t(channel ? forChannel : app ? forApp : forConversation);

  const sx = props.sections;
  const ownSections = (sx?.sections ?? []).some((one) => one.type === "standard");
  const movable = Boolean(sx) && !channel?.temporary;
  const star = (add: boolean) => withId((id) => void act(add ? "stars.add" : "stars.remove", { channel: id }))();
  const notify = props.notify;
  const pref = known ? notify?.prefs[known] : undefined;
  const setNotify = (how: "desktop" | "muted", value: string, until?: number) => withId((id) => notify?.set(id, how, value, until))();
  const search = channel ? `in:#${name} ` : person ? `in:<@${person.id}> ` : "";
  // Its details, or a group's name, over the open conversation — the open one's own, as from its header.
  const over = (kind: "open_details" | "name_group") => {
    if (isOpen(target, props.current)) return kind === "open_details" ? props.onDetails?.("about") : props.onNameGroup?.();
    withId((id) => broadcast({ type: kind, conversation: { ...conversationOf(target), id } }))();
  };
  const leave = () => {
    if (isOpen(target, props.current)) return props.onLeave?.();
    void act("conversations.leave", { channel: conversationOf(target).id });
  };

  return (
    <>
      <Catch onClose={close} />
      <div ref={own} className="m-menu m-conversation-menu" role="menu" aria-label={label} style={place}>
        {holder("details", kindWord("detailsMenu", "dmDetailsMenu", "appDetailsMenu"), (
          <>
            {item(kindWord("viewChannelDetails", "viewConversationDetails", "viewAppDetails"), () =>
              app && person ? broadcast({ type: "open_profile", user: person.id }) : over("open_details"))}
            {item(t(channel ? "searchInChannel" : "searchInConversation"), () => broadcast({ type: "open_search", words: search }))}
          </>
        ))}
        {holder("copy", t("copyMenu"), (
          <>
            {item(t("copyName"), () => props.onCopy?.(name, t("nameCopied")))}
            {item(t("copyLink"), withId((id) => props.onCopy?.(`${linkOrigin()}/messenger/archives/${id}`, t("linkCopied"))))}
            {!app && !me && item(t("huddleCopyLink"), withId((id) => props.onCopy?.(`${linkOrigin()}/messenger/huddle/${id}`, t("linkCopied"))))}
          </>
        ))}
        {movable && sx && (ownSections && known ? (
          holder("move", kindWord("starChannel", "dmMove"), (
            <MoveLines t={t} starred={starred} onStar={star} onDone={close} move={movePlaces(t, sx, known, label)} newWord={t("sectionCreateNew")}
              removeFrom={() => movePlaces(t, sx, known, label).onMove(null)} />
          ))
        ) : (
          <>
            {item(starred ? kindWord("removeFromStarred", "dmRemoveFromStarred") : kindWord("starChannelMenu", "starConversationMenu"), () => star(!starred))}
            {item(t("moveToNewSection"), withId((id) => sx.setDialog({ kind: "new", moving: id })))}
          </>
        ))}
        {target.kind === "group" && item(t("groupNameTitle"), () => over("name_group"))}
        {notify && !person && (
          <>
            {line}
            <NotifyLines t={t} chosen={notifyChosen(pref, notify.global)} onSet={setNotify} close={close} plain />
            <NotifyMore t={t} open={sub === "more"} onOpen={() => setSub("more")} onClose={() => setSub("")} onSet={setNotify} close={close} />
          </>
        )}
        {person && !me && (
          <>
            {line}
            {item(t(vips.includes(person.id) ? "vipRemove" : "vipAdd"), () => void setVip(person.id, !vips.includes(person.id)))}
            {app
              ? notify && item(t(mutedNow(pref) ? "unmuteConversation" : "muteConversation"), () => setNotify("muted", mutedNow(pref) ? "false" : "true"))
              : item(t("hidePersonNamed", { name }), () => o.onHide(person), true)}
          </>
        )}
        {line}
        {channel
          ? !channel.archived && item(t("leaveChannel"), leave, true)
          : known && item(t("closeConversation"), () => void act("conversations.close", { channel: known }), true)}
      </div>
    </>
  );
}
