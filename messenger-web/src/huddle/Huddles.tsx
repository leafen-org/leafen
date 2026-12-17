// Huddles over the whole screen: which go on in the reader's conversations,
// the one they are in, the window before joining, the ring of one they are
// wanted in. What shows a huddle anywhere reads it from here, and the keys
// that begin, leave and mute one (⌘⌥⇧H, ⇧⌘Space) work from anywhere.
import { createContext, lazy, Suspense, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { callMethod, list } from "../api";
import { whyWords } from "../FailedLine";
import { Confirm } from "../Confirm";
import { useLive } from "../liveBus";
import { prefNow } from "../myPrefs";
import type { Words } from "../words";
import type { Call, Room } from "./call";
import type { ThreadTools } from "./HuddleThread";
import { isHuddleKey, isMuteKey, type HuddlePlace } from "./place";
import type { Place } from "./relayed";

// How many in a channel make starting a huddle there asked first.
const LARGE_HUDDLE = 150;
const Lobby = lazy(() => import("./Lobby").then((module) => ({ default: module.Lobby })));
const HuddleWindow = lazy(() => import("./HuddleWindow").then((module) => ({ default: module.HuddleWindow })));
const Ring = lazy(() => import("./Ring").then((module) => ({ default: module.Ring })));

export type Huddles = {
  // Those going on, by their conversation.
  rooms: Record<string, Room>;
  // The one the reader is in, and its conversation.
  call: Call | null;
  // Opens the window before joining (or beginning) one.
  open: (channel: string) => void;
  leave: () => void;
  // Whether the huddle's own window stands over the screen.
  shown: boolean;
  show: (shown: boolean) => void;
  // A conversation as a huddle's words name it.
  placeOf: (channel: string) => HuddlePlace | null;
};

export const HuddleContext = createContext<Huddles>({ rooms: {}, call: null, open: () => undefined, leave: () => undefined, shown: false, show: () => undefined, placeOf: () => null });
export const useHuddles = () => useContext(HuddleContext);

/** Whether someone is in a huddle now. */
export const inHuddle = (rooms: Record<string, Room>, user: string) => Object.values(rooms).some((room) => room.participants.includes(user));

export function HuddlesHere(props: {
  t: Words;
  language: string;
  me: string;
  names: Record<string, string>;
  placeOf: (channel: string) => HuddlePlace | null;
  // The conversation open now: where ⌘⌥⇧H begins one.
  current?: string;
  // What the huddle's thread in its window needs.
  thread?: ThreadTools;
  failed: (why: string) => void;
  children: ReactNode;
}) {
  const { t, me, names } = props;
  const [rooms, setRooms] = useState<Record<string, Room>>({});
  const [call, setCall] = useState<Call | null>(null);
  const [lobby, setLobby] = useState("");
  const [shown, setShown] = useState(true);
  const [ring, setRing] = useState<{ channel: string; room: Room; by: string } | null>(null);
  const callRef = useRef<Call | null>(null);
  callRef.current = call;
  const load = useCallback(async () => {
    const answer = await callMethod("huddles.list");
    if (answer.ok) setRooms(Object.fromEntries((list<Room>(answer, "active") ?? []).map((room) => [room.channels[0], room])));
    // Not read: what was known stays, and it is read again shortly — never
    // "no huddles" for one that couldn't be read.
    else window.setTimeout(() => void load(), 5000);
  }, []);
  useEffect(() => void (me && load()), [me, load]);
  useLive((event) => {
    if (event.type === "hello") void load();
    if (event.type === "open_huddle") open(String(event.channel));
    if (event.type === "huddle_changed") {
      const room = event.room as Room;
      const channel = String(event.channel);
      setRooms(({ [channel]: _before, ...rest }) => (room.has_ended ? rest : { ...rest, [channel]: room }));
      setRing((now) => (now && (room.has_ended || room.participants.includes(me)) && now.room.id === room.id ? null : now));
      if (callRef.current?.room.id === room.id) {
        callRef.current.room = room;
        if (room.has_ended) callRef.current.end();
      }
    }
    if (event.type === "huddle_invite" && callRef.current?.channel !== event.channel) setRing({ channel: String(event.channel), room: event.room as Room, by: String(event.user) });
  });
  // Asked first where 150 or more are (환경설정 › 오디오 및 비디오).
  const [crowd, setCrowd] = useState<{ channel: string; count: number } | null>(null);
  // Straight in when the reader turned the preview off.
  const enter = (channel: string) => {
    if (prefNow("huddle_preview") === "false") void join(channel, { muted: prefNow("huddle_join_muted") === "true", video: false });
    else setLobby(channel);
  };
  const open = (channel: string) => {
    if (callRef.current?.channel === channel) return setShown(true);
    setRing(null);
    if (rooms[channel] || prefNow("huddle_large_warn") === "false" || !channel.startsWith("C")) return enter(channel);
    void callMethod("conversations.info", { channel, include_num_members: "true" }).then((answer) => {
      const count = (answer.ok && answer.channel.num_members) || 0;
      if (count >= LARGE_HUDDLE) setCrowd({ channel, count });
      else enter(channel);
    });
  };
  const join = async (channel: string, as: { muted: boolean; video: boolean }) => {
    callRef.current?.leave();
    const [answer, { Call }] = await Promise.all([callMethod("huddles.join", { channel }), import("./call")]);
    setLobby("");
    if (!answer.ok) return props.failed(answer.error);
    const made = new Call(me, channel, answer.room as Room, String(answer.ticket), answer.media as Place | undefined, () => setCall((now) => (now === made ? null : now)));
    setCall(made);
    setShown(true);
    await made.wake().catch(() => undefined);
    if (!as.muted) await made.mute(false);
    if (as.video) await made.video(true);
  };
  // A page going away takes its person out at once.
  useEffect(() => {
    if (!call) return;
    const bye = () => call.leave();
    window.addEventListener("pagehide", bye);
    return () => window.removeEventListener("pagehide", bye);
  }, [call]);
  const { placeOf } = props;
  // ⌘⌥⇧H: out of the huddle the reader is in, else the window before one
  // in the open conversation (or that window closed again); ⇧⌘Space: muted
  // or not. Like Slack's, they work in a field being written in too.
  const keyed = useRef({ open, lobby, current: props.current, placeOf });
  keyed.current = { open, lobby, current: props.current, placeOf };
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const now = callRef.current;
      if (isMuteKey(event) && now) {
        event.preventDefault();
        void now.mute(!now.state.muted);
      } else if (isHuddleKey(event)) {
        event.preventDefault();
        const { open: begin, lobby: waiting, current, placeOf: where } = keyed.current;
        if (now) now.leave();
        else if (waiting) setLobby("");
        else if (current && where(current)?.able) begin(current);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);
  const value = useMemo<Huddles>(() => ({ rooms, call, open, leave: () => call?.leave(), shown, show: setShown, placeOf }), [rooms, call, shown, placeOf]);
  return (
    <HuddleContext.Provider value={value}>
      {props.children}
      <Suspense fallback={null}>
        {crowd && (
          <Confirm t={t} title={t("huddleCrowdTitle", { count: crowd.count })} help={t("huddleCrowdBody")} yes={t("huddleCrowdGo")}
            onClose={() => setCrowd(null)} onYes={() => (enter(crowd.channel), setCrowd(null))} />
        )}
        {lobby && <Lobby t={t} me={me} names={names} place={placeOf(lobby)} room={rooms[lobby]} onClose={() => setLobby("")} onJoin={(as) => join(lobby, as)} />}
        {call && (
          <HuddleWindow key={call.room.id} t={t} language={props.language} call={call} names={names} place={placeOf(call.channel)} thread={props.thread} shown={shown}
            onHide={() => setShown(false)} failed={(why) => props.failed(whyWords(t, why))} />
        )}
        {ring && !lobby && (
          <Ring t={t} who={names[ring.by] ?? ""} place={placeOf(ring.channel)?.channel ? placeOf(ring.channel)!.name : ""} user={ring.by}
            onClose={() => setRing(null)} onJoin={() => open(ring.channel)} />
        )}
      </Suspense>
    </HuddleContext.Provider>
  );
}
