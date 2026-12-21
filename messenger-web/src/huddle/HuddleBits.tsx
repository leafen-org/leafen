// Where huddles show beside their window: the line of one in its
// conversation — one begun in a thread, its reply there and its line in the
// conversation —, the button in its header, the band along the foot of the
// screen while the reader is in one, and the marks in the sidebar.
import { AlsoSent } from "../Broadcast";
import { useFrontline } from "../guest";
import { useCovered } from "../hidePeople";
import * as I from "../icons";
import type { ShownMessage } from "../Message";
import { MrkdwnText } from "../MessageText";
import { Avatar } from "../ui";
import type { Words } from "../words";
import type { Room } from "./call";
import { useHuddles } from "./Huddles";
import { huddleKeyWords, huddleStartWords, huddleTitle } from "./place";

/** How long a huddle went on, in minutes, one at least. */
export const minutesOf = (room: Room) => Math.max(1, Math.round((room.date_end - room.date_start) / 60));

/** How long, as Slack says it: "16분", "1시간 5분". */
export function lasted(t: Words, room: Room) {
  const minutes = minutesOf(room);
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return [hours && t(hours === 1 ? "huddleForHour" : "huddleForHours", { count: hours }), rest && t(rest === 1 ? "huddleForMinute" : "huddleForMinutes", { count: rest })]
    .filter(Boolean)
    .join(" ");
}

/** Who was in an ended huddle and for how long, as Slack's line says it:
 * the reader first as "you", two others by name, the rest counted. */
function whoWas(t: Words, room: Room, me: string, names: Record<string, string>) {
  const others = room.participant_history.filter((id) => id !== me).map((id) => names[id] ?? "").filter(Boolean);
  const [first = "", second = ""] = others;
  const fill = { first, second, count: others.length - 2, duration: lasted(t, room) };
  if (room.participant_history.includes(me)) {
    if (others.length === 0) return t("huddleWasAlone", fill);
    if (others.length <= 2) return t(others.length === 1 ? "huddleWasYou1" : "huddleWasYou2", fill);
    return t(others.length === 3 ? "huddleWasYouMoreOne" : "huddleWasYouMore", fill);
  }
  if (others.length <= 2) return t(others.length === 2 ? "huddleWasThey2" : "huddleWasThey1", fill);
  return t(others.length === 3 ? "huddleWasTheyMoreOne" : "huddleWasTheyMore", fill);
}

/** A huddle's line in its conversation, as Slack's: who is in it and a way
 * in, or, after, who was and for how long. As its reply in a thread (reply):
 * its head — marked "라이브" while it goes on — and time on a line of their
 * own, who is or was in it under them, and the way in under that. */
export function HuddleLine(props: { t: Words; room: Room; channel: string; me: string; names: Record<string, string>; when: string; reply?: boolean }) {
  const { t, room, me, names } = props;
  const { call, open } = useHuddles();
  const here = call?.room.id === room.id;
  const named = (ids: string[]) => ids.map((id) => names[id] ?? "").filter(Boolean).join(", ");
  const others = named(room.participants.filter((id) => id !== me));
  const head = t(room.has_ended ? "huddleHappened" : here ? "huddleJoined" : "huddleHappening");
  const said = room.has_ended ? whoWas(t, room, me, names) : here ? (others ? t("huddleOthersToo", { names: others }) : t("huddleAlone")) : t("huddleAlready", { names: named(room.participants) });
  const join = !room.has_ended && !here && <button type="button" className="m-green m-small" onClick={() => open(props.channel)}>{t("huddleJoinThis")}</button>;
  const topic = room.name && <small className="m-dim"> · {room.name}</small>;
  if (props.reply)
    return (
      <div className={`m-huddle-reply-line${room.has_ended ? "" : " m-huddle-on"}`}>
        <span className="m-huddle-reply-icon"><I.Headphones size={16} /></span>
        <span className="m-huddle-reply-head">
          {/* "허들이 진행됨", "허들이 진행 중" — a sentence ("허들에 참여했습니다.") keeps its stop. */}
          <strong>{here && !room.has_ended ? head : head.replace(/\.$/, "")}</strong>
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

/** A huddle begun in a thread, as its conversation shows it: Slack's line, in
 * English on every screen, naming the thread by its first words — the
 * thread's, pressed. */
export function HuddleInThreadLine(props: { t: Words; room: Room; root?: ShownMessage; names: Record<string, string>; me: string; when: string; ts: string; onOpen?: () => void }) {
  const { t, room, root } = props;
  const covered = useCovered(props.me);
  // A past huddle's thread is named as its line is (one goes on at a time);
  // one a person the reader hid began, by none of its words.
  const said = root && root.subtype !== "tombstone" && !root.hidden && !covered(root.user);
  const words = !said ? "" : root.subtype === "huddle_thread" ? t("huddleHappened").replace(/\.$/, "") : (root.text.trim().split("\n")[0] ?? "");
  return (
    <div className={`m-system m-huddle-thread-line${room.has_ended ? "" : " m-huddle-on"}`} role="listitem" data-ts={props.ts}>
      <span className="m-system-icon"><I.Headphones size={16} /></span>
      <span>
        {room.has_ended ? "A huddle happened in a thread: " : "A huddle is happening in a thread: "}
        <button type="button" className="m-broadcast-link" onClick={props.onOpen}>
          {words ? <MrkdwnText text={words} names={props.names} me={props.me} /> : t("repliedToShortLink")}
        </button>
        <span className="m-time">{props.when}</span>
      </span>
    </div>
  );
}

/** The header's button: begins one, or joins the one going on — "Start
 * huddle in plans" or "Huddle with Ada", and over it the key (⌘⌥⇧H). */
export function HuddleButton({ t, channel }: { t: Words; channel: string }) {
  const { rooms, call, open, placeOf } = useHuddles();
  const room = rooms[channel];
  const here = call?.channel === channel;
  const place = placeOf(channel);
  // A frontline member joins a huddle and begins none (guest.ts).
  const frontline = useFrontline();
  if (frontline && !room && !here) return null;
  const words = here
    ? t("huddleOpen")
    : room
      ? huddleStartWords(t, place, true)
      : place && !place.channel
        ? t("huddleWith", { names: place.name })
        : t("startHuddle", { channel: place?.name ?? "" });
  const tip = [words, ...(room && !here ? [t("huddlePeopleIn", { count: room.participants.length })] : []), huddleKeyWords].join("\n");
  return (
    <button type="button" className={`m-huddle-start${room ? " m-huddle-on" : ""}`} aria-label={words} title={tip} aria-keyshortcuts={huddleKeyWords.replaceAll(" ", "+")}
      onClick={() => open(channel)}>
      <I.Headphones size={16} />
      <span>{t("huddle")}</span>
      {room && <b>{room.participants.length}</b>}
    </button>
  );
}

/** Along the foot of the screen while the reader is in one. */
export function HuddleBand({ t }: { t: Words }) {
  const { call, shown, show, leave, placeOf } = useHuddles();
  if (!call) return null;
  return (
    <div className="m-huddle-band" role="status">
      <I.Headphones size={16} />
      <button type="button" onClick={() => show(!shown)}>{huddleTitle(t, placeOf(call.channel))}</button>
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
