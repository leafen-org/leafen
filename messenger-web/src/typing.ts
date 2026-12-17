// Typing, as Slack's: the box says on the live line that the reader types
// (at most once in three seconds for one place), and under a box the names
// of those typing in its conversation (or thread) show for a few seconds —
// unless the reader turned that off (환경설정 › 메시지 및 미디어).
import { useSyncExternalStore } from "react";

import { listen, sendLive } from "./liveBus";
import { useMyPref } from "./myPrefs";

const said = new Map<string, number>();

/** Tells the line the reader types where a box writes ("channel|thread"). */
export function sayTyping(place?: string) {
  if (!place) return;
  const [channel, thread] = place.split("|");
  if (!channel || channel.startsWith("U")) return;
  const now = Date.now();
  if (now - (said.get(place) ?? 0) < 3000) return;
  said.set(place, now);
  sendLive({ type: "typing", channel, ...(thread ? { thread_ts: thread } : {}) });
}

// Who types where, until when.
let typing = new Map<string, Map<string, number>>();
let version = 0;
let started = false;
const heard = new Set<() => void>();
const tell = () => ((version += 1), heard.forEach((one) => one()));

function begin() {
  if (started) return;
  started = true;
  listen((event) => {
    const channel = String(event.channel ?? "");
    if (event.type === "user_typing") {
      const place = `${channel}|${String(event.thread_ts ?? "")}`;
      const now = new Map(typing.get(place));
      now.set(String(event.user), Date.now() + 5000);
      typing = new Map(typing).set(place, now);
      tell();
      window.setTimeout(tell, 5100);
    } else if (event.type === "message" && event.user) {
      // What they typed is sent: they type no more there.
      let changed = false;
      for (const [place, who] of typing) {
        if (place.startsWith(`${channel}|`) && who.has(String(event.user))) {
          const now = new Map(who);
          now.delete(String(event.user));
          typing = new Map(typing).set(place, now);
          changed = true;
        }
      }
      if (changed) tell();
    }
  });
}

/** Those typing where a box writes, by ID, now. */
export function useTyping(place?: string): string[] {
  begin();
  useSyncExternalStore((change) => (heard.add(change), () => heard.delete(change)), () => version);
  const shown = useMyPref("display_typing") !== "false";
  if (!place || !shown) return [];
  const now = Date.now();
  return [...(typing.get(place) ?? new Map<string, number>())].filter(([, until]) => until > now).map(([id]) => id);
}
