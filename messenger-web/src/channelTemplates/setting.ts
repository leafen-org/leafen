// A bundle being added to a channel, as the channel shows it meanwhile
// ("#채널 설정"), then for a moment that it is ready: until then, or until the
// reader says "확인" and goes on while it is made.
import { useSyncExternalStore } from "react";

export type Setting = "" | "running" | "done";

const states = new Map<string, Setting>();
const looks = new Set<() => void>();
const tell = () => looks.forEach((look) => look());

/** What a channel shows of its bundle being made: running, done (a moment, then
 * nothing), or nothing. */
export function settingUp(channel: string, state: Setting) {
  if (state === "") states.delete(channel);
  else if (state === "running" || states.has(channel)) states.set(channel, state);
  tell();
  // That it is ready stands a moment, then the messages come back.
  if (state === "done") setTimeout(() => states.get(channel) === "done" && settingUp(channel, ""), 1500);
}

export const useSettingUp = (channel: string): Setting =>
  useSyncExternalStore((look) => (looks.add(look), () => void looks.delete(look)), () => states.get(channel) ?? "");
