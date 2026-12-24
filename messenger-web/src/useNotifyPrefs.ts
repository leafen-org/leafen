// How the reader hears of each conversation, kept as the Web API has it
// (all_notifications_prefs): every new post, mentions alone or muted (for good,
// or for a while), read once and kept as their windows hear it changed; and
// setting it (users.prefs.setNotifications).
import { useCallback, useLayoutEffect, useMemo, useState } from "react";

import { acted } from "./act";
import { broadcast } from "./liveBus";
import { useMyPref, useMyPrefsUntilRead } from "./myPrefs";
import type { ChannelNotifications, NotificationPrefs } from "./prefsWire.generated";

/** One conversation's, of what is known of it (contracts/messenger-prefs-wire.json). */
export type NotifyPref = Partial<Omit<ChannelNotifications, "desktop">> & { desktop?: string };

/** What of a conversation's is set, by the API's names: what is heard of there, muting it, or what is set for it apart
 * from the reader's own settings (NotifyApart.tsx). */
export type NotifySetting = "desktop" | "muted" | "desktop_push" | "mobile_push" | "mobile" | "badge_all" | "broadcasts" | "follow_threads";

/** What is heard of: every new post, mentions alone, or nothing. */
export type NotifyLevel = "everything" | "mention" | "nothing";

/** A level by any of its names: a conversation's (mention), the default's (mentions_dms), a setting's (mentions). */
export const levelOf = (name: string | undefined): NotifyLevel => (name?.startsWith("mention") ? "mention" : name === "nothing" ? "nothing" : "everything");

/** What the reader hears of in a conversation, muted or not: what it is set to, else their default. */
export const levelHere = (pref: NotifyPref | undefined, global?: string) => levelOf(!pref?.desktop || pref.desktop === "default" ? global : pref.desktop);

// A conversation's as it is once one thing of it is set, as the server keeps it (store/notify.go).
function once(had: NotifyPref | undefined, name: NotifySetting, value: string, until?: number): NotifyPref {
  const flag = value === "default" ? undefined : value === "true";
  switch (name) {
    case "muted": return { ...had, muted: flag, muted_until: until };
    // Choosing what is heard of unmutes it and starts over what goes with it, but not which devices hear.
    case "desktop": return { desktop: value, muted: false, desktop_push: had?.desktop_push, mobile_push: had?.mobile_push };
    case "broadcasts": return { ...had, no_broadcasts: !flag };
    case "mobile": return { ...had, mobile: value === "default" ? undefined : (value as NotifyPref["mobile"]) };
    default: return { ...had, [name]: flag };
  }
}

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

/** Whether what calls on everyone (@channel, @here) calls on the reader in a conversation, as the prefs last drawn say. */
export const broadcastsHere = (channel: string) => !drawn[channel]?.no_broadcasts;

export function useNotifyPrefs() {
  const [prefs, setPrefs] = useState<Record<string, NotifyPref>>({});
  drawn = prefs;
  // How a conversation left at its default is heard of (global_desktop).
  const [global, setGlobal] = useState("everything");
  const read = useCallback((value: unknown) => {
    try {
      const parsed = JSON.parse(String(value)) as Partial<NotificationPrefs>;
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
  /** Sets how a conversation is heard of: "desktop" everything or mention, "muted" true (until, unix seconds) or false, or what is set for it alone.
   * Muted and hidden for good, it is said (the sidebar's notice, with its undo) — but for many at once (quiet). */
  const set = (channel: string, name: NotifySetting, value: string, until?: number, quiet = false) => {
    // So at once, and as it was again when refused.
    const had = prefs[channel];
    const put = (pref: NotifyPref | undefined) => setPrefs(({ [channel]: _, ...others }) => (pref ? { ...others, [channel]: pref } : others));
    put(once(had, name, value, until));
    if (name === "muted" && value === "true" && !until && !quiet) broadcast({ type: "conversation_muted", channel });
    return acted("users.prefs.setNotifications", { channel_id: channel, name, value, ...(until ? { until: String(until) } : {}) }, () => put(had));
  };
  // Those whose badge counts every new message; none muted.
  const badges = Object.keys(prefs).filter((id) => prefs[id].badge_all && !mutedNow(prefs[id])).join();
  const badged = useMemo(() => new Set(badges.split(",")), [badges]);
  const muted = new Set(Object.keys(prefs).filter((id) => mutedNow(prefs[id])));
  /** Mutes a conversation, or unmutes one that is: whether it is muted now, once that went (/mute). */
  const toggleMuted = async (channel: string): Promise<boolean | undefined> => {
    const on = !mutedNow(prefs[channel]);
    return (await set(channel, "muted", on ? "true" : "false", undefined, true)).ok ? on : undefined;
  };
  return { prefs, global, set, onEvent, muted, badged, toggleMuted };
}
