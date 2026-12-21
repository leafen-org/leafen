// How the reader hears of each conversation, as Slack keeps it
// (all_notifications_prefs): every new post, mentions alone or muted (for
// good, or for a while), read once and kept as their windows hear it
// changed; and setting it (users.prefs.setNotifications).
import { useCallback, useLayoutEffect, useState } from "react";

import { acted } from "./act";
import { useMyPref, useMyPrefsUntilRead } from "./myPrefs";

export type NotifyPref = { desktop?: string; muted?: boolean; muted_until?: number };

/** Whether a conversation is muted now: a short mute ends by itself. */
export function mutedNow(pref: NotifyPref | undefined, now = Date.now()): boolean {
  return Boolean(pref?.muted && (!pref.muted_until || pref.muted_until * 1000 > now));
}

// The prefs as last drawn, for what asks outside a screen (a "/" line's words).
let drawn: Record<string, NotifyPref> = {};

/** Whether a conversation is muted now, as the prefs last drawn say. */
export function mutedHere(channel: string): boolean {
  return mutedNow(drawn[channel]);
}

export function useNotifyPrefs() {
  const [prefs, setPrefs] = useState<Record<string, NotifyPref>>({});
  drawn = prefs;
  // How a conversation left at its default is heard of (Slack's global_desktop).
  const [global, setGlobal] = useState("everything");
  const read = useCallback((value: unknown) => {
    try {
      const parsed = JSON.parse(String(value)) as { channels?: Record<string, NotifyPref>; global?: { global_desktop?: string } };
      setPrefs(parsed.channels ?? {});
      setGlobal(parsed.global?.global_desktop ?? "everything");
    } catch {
      // Not prefs; keep what we have.
    }
  }, []);
  // Read until they are known: a muted channel never shows as one that isn't.
  useMyPrefsUntilRead();
  const kept = useMyPref("all_notifications_prefs");
  useLayoutEffect(() => {
    if (kept) read(kept);
  }, [kept, read]);
  const onEvent = (event: { type: string; name?: unknown; value?: unknown }) => {
    if (event.type === "pref_change" && event.name === "notify_default") setGlobal(({ mentions: "mentions_dms", nothing: "nothing" } as Record<string, string>)[String(event.value)] ?? "everything");
  };
  /** Sets how a conversation is heard of: "desktop" everything or mention, or "muted" true (until, unix seconds) or false. */
  const set = (channel: string, name: "desktop" | "muted", value: string, until?: number) => {
    // So at once, and as it was again when refused.
    const had = prefs[channel];
    const put = (pref: NotifyPref | undefined) => setPrefs(({ [channel]: _, ...others }) => (pref ? { ...others, [channel]: pref } : others));
    put({ ...had, ...(name === "muted" ? { muted: value === "true", muted_until: until } : { desktop: value }) });
    return acted("users.prefs.setNotifications", { channel_id: channel, name, value, ...(until ? { until: String(until) } : {}) }, () => put(had));
  };
  const muted = new Set(Object.keys(prefs).filter((id) => mutedNow(prefs[id])));
  /** Mutes a conversation, or unmutes one that is: whether it is muted now, once that went (Slack's /mute). */
  const toggleMuted = async (channel: string): Promise<boolean | undefined> => {
    const on = !mutedNow(prefs[channel]);
    return (await set(channel, "muted", on ? "true" : "false")).ok ? on : undefined;
  };
  return { prefs, global, set, onEvent, muted, toggleMuted };
}
