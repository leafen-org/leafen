// Huddles over the whole screen: which go on in the reader's conversations,
// the one they are in, the window before joining, the ring of one they are
// wanted in. What shows a huddle anywhere reads it from here, and the keys
// that begin, leave and mute one (⌘⌥⇧H, ⇧⌘Space) work from anywhere. One may
// begin in a thread (a thread's ⋮, a past huddle's ⋮ — 스레드에서 허들 시작):
// where one goes on in its conversation already, that one is joined; the
// reader's first in a channel's thread is begun from its own window (ThreadIntro.tsx).
import { createContext, lazy, Suspense, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { tellTab } from "@leafen/shared-web/tabState";

import { callMethod, list } from "../api";
import { whyWords } from "../FailedLine";
import { Confirm } from "../Confirm";
import { useLive } from "../liveBus";
import { prefNow } from "../myPrefs";
import { ScreenBoundary } from "../ScreenBoundary";
import { unheard } from "../unheard";
import type { Words } from "../words";
import type { Call } from "./call";
import type { Room } from "./picks";
import type { ThreadTools } from "./HuddleThread";
import { isHuddleKey, isMuteKey, type HuddlePlace } from "./place";
import { firstInThread, ThreadIntro } from "./ThreadIntro";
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
  // Opens the window before joining (or beginning) one — beginning, in a thread if one is named.
  open: (channel: string, thread?: string) => void;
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
  // The thread one begun from the window before it begins in.
  const lobbyThread = useRef("");
  const [shown, setShown] = useState(true);
  const [ring, setRing] = useState<{ channel: string; room: Room; by: string } | null>(null);
  const callRef = useRef<Call | null>(null);
  callRef.current = call;
  const again = useRef(0);
  const load = useCallback(async () => {
    window.clearTimeout(again.current);
    // quiet: not read, what was known stays, and it is read again shortly —
    // never "no huddles" for one that couldn't be read. Someone in no
    // workspace has none: they are read as they come into one.
    const answer = await callMethod("huddles.list");
    if (answer.ok) setRooms(Object.fromEntries((list<Room>(answer, "active") ?? []).map((room) => [room.channels[0], room])));
    else if (answer.error !== "team_not_found") again.current = window.setTimeout(() => void load(), 5000);
  }, []);
  useEffect(() => {
    if (me) void load();
    return () => window.clearTimeout(again.current);
  }, [me, load]);
  useLive((event) => {
    if (unheard(event, /^huddle_/)) void load();
    if (event.type === "open_huddle") open(String(event.channel), event.thread ? String(event.thread) : undefined);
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
  const [crowd, setCrowd] = useState<{ channel: string; count: number; thread: string } | null>(null);
  // Straight in when the reader turned the preview off.
  const enter = (channel: string, thread = "") => {
    lobbyThread.current = thread;
    if (prefNow("huddle_preview") === "false") void join(channel, { muted: prefNow("huddle_join_muted") === "true", video: false });
    else setLobby(channel);
  };
  // The reader's first huddle in a channel's thread: its own window first, how many may join in it.
  const [intro, setIntro] = useState<{ channel: string; thread: string; count: number } | null>(null);
  const open = (channel: string, thread = "") => {
    if (callRef.current?.channel === channel) return setShown(true);
    setRing(null);
    const first = Boolean(thread) && !rooms[channel] && channel.startsWith("C") && firstInThread();
    if (!first && (rooms[channel] || prefNow("huddle_large_warn") === "false" || !channel.startsWith("C"))) return enter(channel, rooms[channel] ? "" : thread);
    void callMethod("conversations.info", { channel, include_num_members: "true" }).then((answer) => {
      const count = (answer.ok && answer.channel.num_members) || 0;
      if (first) setIntro({ channel, thread, count });
      else if (count >= LARGE_HUDDLE) setCrowd({ channel, count, thread });
      else enter(channel, thread);
    });
  };
  const join = async (channel: string, as: { muted: boolean; video: boolean }) => {
    callRef.current?.leave();
    const thread = lobbyThread.current;
    lobbyThread.current = "";
    const ask = () => callMethod("huddles.join", { channel, ...(thread ? { thread_ts: thread } : {}) });
    const [first, { Call }] = await Promise.all([ask(), import("./call")]);
    // One of a channel seen from outside: the reader comes into the channel with it.
    const outside = !first.ok && first.error === "not_in_channel" && (await callMethod("conversations.join", { channel })).ok;
    const answer = outside ? await ask() : first;
    setLobby("");
    if (!answer.ok) return props.failed(answer.error);
    const made = new Call(me, channel, answer.room as Room, String(answer.ticket), answer.media as Place | undefined, () => setCall((now) => (now === made ? null : now)));
    setCall(made);
    setShown(true);
    await made.wake().catch(() => undefined);
    if (!as.muted) await made.mute(false);
    if (as.video) await made.video(true);
  };
  // A page going away takes its person out at once; the tab it is in says how long they have been in it.
  useEffect(() => {
    if (!call) return;
    const bye = () => call.leave();
    window.addEventListener("pagehide", bye);
    tellTab({ callSince: Date.now() });
    return () => {
      window.removeEventListener("pagehide", bye);
      tellTab({ callSince: 0 });
    };
  }, [call]);
  const { placeOf } = props;
  // ⌘⌥⇧H: out of the huddle the reader is in, else the window before one
  // in the open conversation (or that window closed again); ⇧⌘Space: muted
  // or not. They work in a field being written in too.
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
            onClose={() => setCrowd(null)} onYes={() => (enter(crowd.channel, crowd.thread), setCrowd(null))} />
        )}
        {intro && (
          <ThreadIntro t={t} channel={props.placeOf(intro.channel)?.name ?? ""} count={intro.count} onClose={() => setIntro(null)}
            onStart={() => ((lobbyThread.current = intro.thread), setIntro(null), void join(intro.channel, { muted: prefNow("huddle_join_muted") === "true", video: false }))} />
        )}
        {/* Each its own: one that can't be drawn says so over the screen, the conversation as it was. */}
        {lobby && (
          <ScreenBoundary key={`lobby ${lobby}`} t={t} over onClose={() => (setLobby(""), (lobbyThread.current = ""))}>
            <Lobby t={t} me={me} names={names} place={placeOf(lobby)} room={rooms[lobby]} onClose={() => (setLobby(""), (lobbyThread.current = ""))} onJoin={(as) => join(lobby, as)} />
          </ScreenBoundary>
        )}
        {call && (
          <ScreenBoundary key={call.room.id} t={t} over shut={!shown} onClose={() => setShown(false)}>
            <HuddleWindow t={t} language={props.language} call={call} names={names} place={placeOf(call.channel)} thread={props.thread} shown={shown}
              onHide={() => setShown(false)} failed={(why) => props.failed(whyWords(t, why))} />
          </ScreenBoundary>
        )}
        {ring && !lobby && (
          <ScreenBoundary key={`ring ${ring.room.id}`} t={t} over onClose={() => setRing(null)}>
            <Ring t={t} who={names[ring.by] ?? ""} channel={ring.channel} place={placeOf(ring.channel)?.channel ? placeOf(ring.channel)!.name : ""} user={ring.by}
              onClose={() => setRing(null)} onJoin={() => open(ring.channel)} />
          </ScreenBoundary>
        )}
      </Suspense>
    </HuddleContext.Provider>
  );
}
