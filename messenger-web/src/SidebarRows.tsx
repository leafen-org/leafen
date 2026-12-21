// The sidebar's rows: a channel, a group direct message, a person — each
// with what waits there. Each is drawn again only as what it shows changes,
// however many the sidebar holds and however its sections turn about.
import { memo, type DragEvent, type MouseEvent } from "react";

import type { Channel, Conversation, FrameProps, Group, Person } from "./Frame";
import { HiddenFace, useNamed } from "./hidePeople";
import { HuddleMark } from "./huddle/HuddleBits";
import * as I from "./icons";
import { Face, PresenceMark, StatusEmoji } from "./Presence";
import { DRAGGED } from "./Sections";
import { menuOpeners, type OnRowMenu } from "./SidebarMenu";
import { openInSplit, splitAsked } from "./splitView";
import type { Words } from "./words";

// The sidebar's rows are written anew as anything in it changes: one that
// says the same as before is the same row.
function same(a: unknown, b: unknown): boolean {
  if (Object.is(a, b)) return true;
  if (typeof a !== "object" || typeof b !== "object" || !a || !b) return false;
  const [one, other] = [a as Record<string, unknown>, b as Record<string, unknown>];
  const names = Object.keys(one);
  return names.length === Object.keys(other).length && names.every((name) => name in other && same(one[name], other[name]));
}

// onMenu: the row's own menu asked for (a right-click, the menu key, ⇧F10).
// picked: while the sidebar's conversations are managed in bulk (its
// gear's "대화 일괄 관리"), whether the row is ticked — a press ticks it or
// not (onPick, with its ID) instead of opening it.
type Shared = { open: boolean; movable: boolean; onOpen: FrameProps["onOpen"]; onMenu?: OnRowMenu; picked?: boolean; onPick?: (id: string) => void };

// A row dragged to another section moves there, as Slack's (its
// conversation's ID carried by the drag).
const drag = (movable: boolean, id?: string) => (movable && id ? { draggable: true, onDragStart: (event: DragEvent) => event.dataTransfer.setData(DRAGGED, id) } : {});

// What a row is while managed in bulk: a box ticked or not before it, its
// press ticking it, never dragged. Else a press opens its conversation, ⌘⌥
// and a press in the split view (Ctrl Alt elsewhere).
function picking(picked: boolean | undefined, onPick: Shared["onPick"], id: string | undefined, place: Conversation, onOpen: Shared["onOpen"]) {
  const open = (event: MouseEvent) => (splitAsked(event) ? openInSplit({ kind: "place", place }) : onOpen?.(place));
  if (picked === undefined || !id) return { onClick: open, box: null };
  return {
    onClick: () => onPick?.(id),
    box: <span className="m-row-tick" role="checkbox" aria-checked={picked}>{picked && <I.Check size={12} />}</span>,
  };
}

export const ChannelRow = memo(function ChannelRow({ t, channel, open, muted, movable, onOpen, onMenu, picked, onPick }: Shared & { t: Words; channel: Channel; muted: boolean }) {
  const unread = (!open || channel.marked) && !muted && (channel.unread ?? 0) > 0;
  const pick = picking(picked, onPick, channel.id, { kind: "channel", id: channel.id, name: channel.name, members: 0 }, onOpen);
  return (
    <button
      type="button"
      data-leads={picked === undefined || undefined} className={`m-row${unread ? " m-unread" : ""}${muted ? " m-muted" : ""}`}
      aria-current={picked ?? open}
      {...drag(movable && picked === undefined, channel.temporary ? undefined : channel.id)}
      onClick={pick.onClick}
      {...menuOpeners(onMenu, { kind: "channel", channel })}
    >
      {pick.box}
      <span className="m-row-icon">{channel.archived ? <I.Archive size={15} /> : channel.shared ? <I.External size={15} /> : channel.isPrivate ? <I.Lock size={15} /> : <I.Hash size={15} />}</span>
      <span className="m-row-name">
        {channel.name}
        {channel.placeName && <span className="m-row-place">{channel.placeName}</span>}
      </span>
      <HuddleMark channel={channel.id} />
      {muted && <span className="m-row-muted" aria-label={t("muted")}><I.BellOff size={14} /></span>}
      {!open && channel.draft && <span className="m-row-draft"><I.Compose size={14} /></span>}
      {!open && (channel.mentions ?? 0) > 0 && <span className="m-badge">{channel.mentions}</span>}
    </button>
  );
}, same);

export const GroupRow = memo(function GroupRow({ t, language, group, open, movable, onOpen, onMenu, picked, onPick }: Shared & { t: Words; language: string; group: Group }) {
  const named = useNamed(t, language);
  const waiting = (!open || group.marked) && (group.unread ?? 0) > 0;
  const pick = picking(picked, onPick, group.id, { kind: "group", id: group.id, people: group.people, name: group.name }, onOpen);
  return (
    <button
      type="button"
      data-leads={picked === undefined || undefined} className={`m-row${waiting ? " m-unread" : ""}`}
      aria-current={picked ?? open}
      {...drag(movable && picked === undefined, group.id)}
      onClick={pick.onClick}
      {...menuOpeners(onMenu, { kind: "group", group })}
    >
      {pick.box}
      <span className="m-group-avatar">{group.people.length}</span>
      <span className="m-row-name">
        {group.name || named.group(group.people)}
        {group.name && <span className="m-row-after"> {named.group(group.people)}</span>}
      </span>
      {!open && group.draft && <span className="m-row-draft"><I.Compose size={14} /></span>}
      {waiting && <span className="m-badge">{group.unread}</span>}
    </button>
  );
}, same);

export const PersonRow = memo(function PersonRow(props: Shared & { t: Words; language: string; person: Person; photos: boolean }) {
  const { t, language, person, open, photos, movable, onOpen, onMenu, picked, onPick } = props;
  // One the reader hid is listed only while their conversation is open, unnamed.
  const hidden = useNamed(t, language).covered(person.id) && !person.me;
  const waiting = (!open || person.marked) && (person.unread ?? 0) > 0;
  const pick = picking(picked, onPick, person.conversation ?? person.id, { kind: "dm", id: person.id, person }, onOpen);
  return (
    <button
      type="button"
      data-leads={picked === undefined || undefined} className={`m-row${waiting ? " m-unread" : ""}`}
      aria-current={picked ?? open}
      {...drag(movable && picked === undefined, person.conversation)}
      onClick={pick.onClick}
      {...menuOpeners(onMenu, { kind: "person", person })}
    >
      {pick.box}
      {hidden ? <HiddenFace size={20} /> : photos ? <Face t={t} name={person.name} size={20} id={person.id} /> : <span className="m-row-icon"><PresenceMark t={t} id={person.id} size={12} /></span>}
      <span className="m-row-name">
        {hidden ? t("hiddenPerson") : person.name}
        {person.me && <span style={{ opacity: 0.6 }}> {t("you")}</span>}
        <StatusEmoji t={t} language={language} id={person.id} />
      </span>
      {!person.me && <HuddleMark user={person.id} />}
      {!open && person.draft && <span className="m-row-draft"><I.Compose size={14} /></span>}
      {waiting && <span className={person.bot ? "m-badge m-badge-app" : "m-badge"}>{person.unread}</span>}
    </button>
  );
}, same);
