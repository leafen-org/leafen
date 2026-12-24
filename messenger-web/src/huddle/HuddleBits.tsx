// Where huddles show beside their window: the line of one in its
// conversation — one begun in a thread, its reply there and its line in the
// conversation —, the button in its header, the band along the foot of the
// screen while the reader is in one, and the marks in the sidebar.
import { useState } from "react";
import { withoutStop } from "@leafen/shared-web/sentenceGap";
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { PlaceTitle } from "./PlaceTitle";
import { bandClearOfCard } from "../earlyCard";
import { AlsoSent } from "../Broadcast";
import { useFrontline } from "../guest";
import { useCovered } from "../hidePeople";
import * as I from "../icons";
import type { ShownMessage } from "../Message";
import { MrkdwnText } from "../MessageText";
import { Avatar } from "../ui";
import type { Words } from "../words";
import { CallMenu } from "./CallMenu";
import type { Room } from "./picks";
import { useHuddles } from "./Huddles";
import { huddleKeyWords, huddleStartWords, huddleTitle } from "./place";
import { lengthOf, namesTogether } from "../namesSaid";

/** How long a huddle went on, in minutes, one at least. */
export const minutesOf = (room: Room) => Math.max(1, Math.round((room.date_end - room.date_start) / 60));

/** How long, in words: "16분", "1시간 5분". */
export function lasted(t: Words, room: Room) {
  const minutes = minutesOf(room);
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return lengthOf([hours ? t("huddleForHours", { count: hours }) : "", rest ? t("huddleForMinutes", { count: rest }) : ""]);
}

/** Who was in an ended huddle and for how long, as its line says it: the reader first as "you", two
 * others by name, the rest counted. */
function whoWas(t: Words, room: Room, me: string, names: Record<string, string>) {
  const others = room.participant_history.filter((id) => id !== me).map((id) => names[id] ?? "").filter(Boolean);
  const [first = "", second = ""] = others;
  const fill = { first, second, count: others.length - 2, duration: lasted(t, room) };
  if (room.participant_history.includes(me)) {
    if (others.length === 0) return t("huddleWasAlone", fill);
    if (others.length <= 2) return t(others.length === 1 ? "huddleWasYou1" : "huddleWasYou2", fill);
    return t("huddleWasYouMore", fill);
  }
  if (others.length <= 2) return t(others.length === 2 ? "huddleWasThey2" : "huddleWasThey1", fill);
  return t("huddleWasTheyMore", fill);
}

/** A huddle's line in its conversation: who is in it and a way in, or, after, who was and for how
 * long. As its reply in a thread (reply): its head — marked "라이브" while it goes on — and time on
 * a line of their own, who is or was in it under them, and the way in under that. */
export function HuddleLine(props: { t: Words; room: Room; channel: string; me: string; names: Record<string, string>; when: string; reply?: boolean }) {
  const { t, room, me, names } = props;
  const { call, open } = useHuddles();
  const here = call?.room.id === room.id;
  const named = (ids: string[]) => ids.map((id) => names[id] ?? "").filter(Boolean);
  const others = named(room.participants.filter((id) => id !== me)), inside = named(room.participants);
  const head = t(room.has_ended ? "huddleHappened" : here ? "huddleJoined" : "huddleHappening");
  const said = room.has_ended ? whoWas(t, room, me, names) : here ? (others.length ? t("huddleOthersToo", { count: others.length, names: namesTogether(others) }) : t("huddleAlone"))
    : t("huddleAlready", { count: inside.length, names: namesTogether(inside) });
  const join = !room.has_ended && !here && <button type="button" className="m-green m-small" onClick={() => open(props.channel)}>{t("huddleJoinThis")}</button>;
  const topic = room.name && <small className="m-dim"> · {room.name}</small>;
  if (props.reply)
    return (
      <div className={`m-huddle-reply-line${room.has_ended ? "" : " m-huddle-on"}`}>
        <span className="m-huddle-reply-icon"><I.Headphones size={16} /></span>
        <span className="m-huddle-reply-head">
          {/* "허들이 진행됨", "허들이 진행 중" — a sentence ("허들에 참여했습니다.") keeps its stop. */}
          <strong>{here && !room.has_ended ? head : withoutStop(head)}</strong>
          {!room.has_ended && <span className="m-huddle-live">{t("huddleLiveBadge")}</span>}
          <span className="m-time">{props.when}</span>
        </span>
        <span className="m-huddle-reply-said">{said}{topic}</span>
        {join}
      </div>
    );
  return (
    <div className={`m-huddle-line${room.has_ended ? "" : " m-huddle-on"}`}>
      <span className="m-system-icon"><I.Headphones size={18} /></span>
      <span>
        <strong>{head}</strong>{" "}
        {said}
        {topic} <span className="m-time">{props.when}</span>
      </span>
      {join}
    </div>
  );
}

/** A huddle begun in a thread, as its reply there shows it: where it stands
 * in the conversation too, above its line. */
export function HuddleReply(props: { t: Words; room: Room; me: string; names: Record<string, string>; when: string; ts: string; also?: { channel: string; kind: "channel" | "dm" | "group" } }) {
  return (
    <div className="m-huddle-message m-huddle-reply" role="listitem" data-ts={props.ts}>
      {props.also && <AlsoSent t={props.t} {...props.also} ts={props.ts} />}
      <HuddleLine t={props.t} room={props.room} channel={props.room.channels[0] ?? ""} me={props.me} names={props.names} when={props.when} reply />
    </div>
  );
}

/** A call begun in a thread, as its conversation shows it: a line naming the
 * thread by its first words — the thread's, pressed. */
export function HuddleInThreadLine(props: { t: Words; room: Room; root?: ShownMessage; names: Record<string, string>; me: string; when: string; ts: string; onOpen?: () => void }) {
  const { t, room, root } = props;
  const covered = useCovered(props.me);
  // A past huddle's thread is named as its line is (one goes on at a time);
  // one a person the reader hid began, by none of its words.
  const said = root && root.subtype !== "tombstone" && !root.hidden && !covered(root.user);
  const words = !said ? "" : root.subtype === "huddle_thread" ? withoutStop(t("huddleHappened")) : (root.text.trim().split("\n")[0] ?? "");
  return (
    <div className={`m-system m-huddle-thread-line${room.has_ended ? "" : " m-huddle-on"}`} role="listitem" data-ts={props.ts}>
      <span className="m-system-icon"><I.Headphones size={16} /></span>
      <span>
        {sentencePlaces({
          thread: <button type="button" className="m-broadcast-link" onClick={props.onOpen}>
            {words ? <MrkdwnText text={words} names={props.names} me={props.me} cut /> : t("repliedToShortLink")}
          </button>,
        }, (at) => t(room.has_ended ? "huddleWasInThread" : "huddleInThread", at))}
        <span className="m-time">{props.when}</span>
      </span>
    </div>
  );
}

// What a conversation's call button does, and says: begins one, or joins the
// one going on — "Start huddle in plans" or "Huddle with Ada", and over it the
// key (⌘⌥⇧H). Null where there is none to begin (begins) or join.
function useCallThere(t: Words, channel: string, begins: boolean) {
  const { rooms, call, open, placeOf } = useHuddles();
  const room = rooms[channel];
  const here = call?.channel === channel;
  const place = placeOf(channel);
  // A frontline member joins a huddle and begins none (guest.ts); with who has no account in use
  // there is none.
  const frontline = useFrontline();
  if ((frontline || !begins || place?.able === false) && !room && !here) return null;
  const words = here
    ? t("huddleOpen")
    : room
      ? huddleStartWords(t, place, true)
      : place && !place.channel
        ? t("huddleWith", { names: place.name })
        : t("startHuddle", { channel: place?.name ?? "" });
  const tip = [words, ...(room && !here ? [t("huddlePeopleIn", { count: room.participants.length })] : []), huddleKeyWords].join("\n");
  return { room, here, button: { type: "button" as const, "aria-label": words, title: tip, "aria-keyshortcuts": huddleKeyWords.replaceAll(" ", "+"), onClick: () => open(channel) } };
}

/** A details window's button for a call, named. */
export function HuddleButton({ t, channel }: { t: Words; channel: string }) {
  const there = useCallThere(t, channel, true);
  if (!there) return null;
  return (
    <button {...there.button} className={`m-huddle-start${there.room ? " m-huddle-on" : ""}`}>
      <I.Headphones size={16} />
      <span>{t("huddle")}</span>
      {there.room && <b>{there.room.participants.length}</b>}
    </button>
  );
}

/** A header's: its mark, how many are in it while one goes on, and beside it a ▾ with its link. */
export function HuddleHead({ t, channel, begins, onCopy }: { t: Words; channel: string; begins: boolean; onCopy?: (text: string, said: string) => void }) {
  const there = useCallThere(t, channel, begins);
  const [open, setOpen] = useState(false);
  if (!there) return null;
  const { room, here, button } = there;
  return (
    <span className={`m-huddle${room ? " m-huddle-on" : ""}`}>
      <button {...button}>
        <I.Headphones size={18} />
        {room && <b>{room.participants.length}</b>}
      </button>
      <span className="m-menu-holder">
        <button type="button" className="m-huddle-options" aria-label={t("huddleMoreOptions")} title={t("huddleMoreOptions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
          <I.Caret size={12} />
        </button>
        {open && (
          <CallMenu t={t} word={here ? "huddleOpen" : room ? "huddleJoinThis" : "huddleStart"} onClose={() => setOpen(false)} onCall={button.onClick}
            onCopy={() => onCopy?.(`${linkOrigin()}/messenger/huddle/${channel}`, t("linkCopied"))} />
        )}
      </span>
    </span>
  );
}

/** A header's that has no button to begin one: the same, only while one goes on. */
export function CallNow({ t, channel, onCopy }: { t: Words; channel: string; onCopy?: (text: string, said: string) => void }) {
  const { rooms, call } = useHuddles();
  return rooms[channel] || call?.channel === channel ? <HuddleHead t={t} channel={channel} begins onCopy={onCopy} /> : null;
}

/** Along the foot of the screen while the reader is in one. */
export function HuddleBand({ t }: { t: Words }) {
  const { call, shown, show, leave, placeOf } = useHuddles();
  if (!call) return null;
  return (
    <div className="m-huddle-band" role="status" ref={bandClearOfCard}>
      <I.Headphones size={16} />
      <button type="button" onClick={() => show(!shown)}><PlaceTitle place={placeOf(call.channel)} words={(place) => huddleTitle(t, place)} /></button>
      <button type="button" className="m-plain m-small" onClick={() => show(!shown)}>{t(shown ? "huddleHide" : "huddleShow")}</button>
      <button type="button" className="m-huddle-leave" onClick={leave}>{t("leave")}</button>
    </div>
  );
}

/** The mark of a huddle on a row of the sidebar: how many are in it. */
export function HuddleMark({ channel, user }: { channel?: string; user?: string }) {
  const { rooms } = useHuddles();
  const room = channel ? rooms[channel] : undefined;
  if (room) return <span className="m-huddle-mark"><I.Headphones size={13} />{room.participants.length}</span>;
  if (user && Object.values(rooms).some((one) => one.participants.includes(user))) return <span className="m-huddle-mark"><I.Headphones size={13} /></span>;
  return null;
}

/** Who is in the huddles going on, on the sidebar's own row. */
export function HuddleFaces({ names }: { names: Record<string, string> }) {
  const { rooms } = useHuddles();
  const who = [...new Set(Object.values(rooms).flatMap((room) => room.participants))];
  if (who.length === 0) return null;
  return <span className="m-huddle-faces">{who.slice(0, 3).map((id) => <Avatar key={id} name={names[id] ?? ""} size={18} id={id} />)}</span>;
}
