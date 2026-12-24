// The reader's preferences as every screen reads them (the rail's tabs, the
// sidebar's VIP section, which conversations are muted, the preferences
// window): read here alone, once as the messenger opens and again with the
// workspace once the live line was down, followed as they change on any of
// their screens, and set at once where they show. Each part reading them for
// itself had the messenger ask nine times as it opened, in a browser that has
// six requests out at a time to a server over HTTP/1.1.
import { useEffect, useSyncExternalStore } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { broadcast, listen } from "./liveBus";
import type { PrefsAnswer } from "./prefsWire.generated";

let prefs: Record<string, string> = {};
// Whether the server's answer came: before it, "" is no one's choice.
let got = false;
// Why the last reading didn't come, "" when it did.
let why = "";
// The reading on its way, which whoever asks meanwhile takes; and what was
// changed while it was: the answer may have been written before.
let reading: Promise<boolean> | null = null;
let meanwhile: Record<string, string> = {};
let following = false;
const heard = new Set<() => void>();
const tell = () => heard.forEach((one) => one());
const hear = (change: () => void) => (heard.add(change), () => void heard.delete(change));

/** Reads the preferences from the server, or takes the reading on its way;
 * whether they came. `opened` takes those read as the page opened too. */
export function readMyPrefs(opened = false): Promise<boolean> {
  if (reading) return reading;
  if (opened && got) return Promise.resolve(true);
  follow();
  meanwhile = {};
  reading = callMethod("users.prefs.get").then((answer) => {
    reading = null;
    why = answer.ok ? "" : answer.error;
    if (answer.ok) took(answer.prefs);
    else tell();
    return answer.ok;
  });
  return reading;
}

function took(kept: PrefsAnswer["prefs"]) {
  prefs = { ...(Object.fromEntries(Object.entries(kept).filter(([, value]) => typeof value === "string")) as Record<string, string>), ...meanwhile };
  got = true;
  tell();
  // The time zone set by itself (환경설정 › 언어 및 지역): this device's; and where none was ever kept.
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (zone && (prefs.tz_auto === "false" ? !prefs.tz : prefs.tz !== zone)) void setMyPref("tz", zone).then((went) => went && broadcast({ type: "own_zone_kept" }));
}

function put(name: string, value: string) {
  prefs = { ...prefs, [name]: value };
  if (reading) meanwhile[name] = value;
  tell();
}

function begin() {
  if (!got && !reading && !why) void readMyPrefs();
}

function follow() {
  if (following) return;
  following = true;
  listen((event) => {
    if (event.type === "pref_change") put(String(event.name), String(event.value ?? ""));
  });
}

/** One of the reader's preferences, "" until read or when unset. */
export function useMyPref(name: string): string {
  begin();
  return useSyncExternalStore(hear, () => prefs[name] ?? "");
}

/** All of them as they now are, none until read. */
export function useMyPrefs(): Record<string, string> {
  begin();
  return useSyncExternalStore(hear, () => prefs);
}

/** Whether the reader's preferences were read yet. */
export function useMyPrefsRead(): boolean {
  begin();
  return useSyncExternalStore(hear, () => got);
}

/** Why they couldn't be read, "" while they are known or on their way for the first time. */
export function useMyPrefsWhy(): string {
  return useSyncExternalStore(hear, () => (got ? "" : why));
}

/** Has them asked for again in a while, for as long as the screen that calls
 * it is there, until they are known. */
export function useMyPrefsUntilRead() {
  // Someone in no workspace has none: they are read with the one they come into.
  const failed = !["", "team_not_found"].includes(useMyPrefsWhy());
  useEffect(() => {
    if (!failed) return;
    const again = window.setInterval(() => void readMyPrefs(), 3000);
    return () => window.clearInterval(again);
  }, [failed]);
}

/** Sets one, shown at once; put back and said when refused. */
export function setMyPref(name: string, value: string) {
  const before = prefs[name] ?? "";
  put(name, value);
  return act("users.prefs.set", { name, value }, () => put(name, before));
}

/** Puts an ID in one of the reader's lists (VIPs, hidden people, channels left
 * out of searches), or takes it out; whether it went. */
export function setListed(name: string, id: string, on: boolean): Promise<boolean> {
  const before = prefs[name] ?? "";
  const others = before.split(",").filter((one) => one && one !== id);
  put(name, (on ? [...others, id] : others).join(","));
  return act("users.prefs.set", { name, [on ? "add" : "remove"]: id }, () => put(name, before));
}

// The preferences words and times are drawn by where no hook runs (clockShape,
// mrkdwn.tsx).
const DRAWN_BY = ["clock_24", "emoji_plain", "color_swatches"];

/** Has what calls it — the whole screen — drawn again as one of those
 * changes. */
export function useDrawnBy() {
  useSyncExternalStore(hear, () => DRAWN_BY.map((name) => prefs[name] ?? "").join());
}

/** A time's hours and minutes as the reader reads them: on a 24-hour clock
 * when they chose (환경설정 › 메시지 및 미디어), else as their language says. */
export function clockShape(): Intl.DateTimeFormatOptions {
  return { hour: "numeric", minute: "2-digit", ...(prefs.clock_24 === "true" ? { hourCycle: "h23" as const } : {}) };
}

/** One of the reader's preferences now, outside a component (what draws
 * text where no hook may run). */
export const prefNow = (name: string): string => prefs[name] ?? "";

/** Whether the server keeps a choice of it, "" too. */
export const prefKept = (name: string): boolean => prefs[name] !== undefined;

/** The hour and minute a reminder set for a day alone comes at (환경설정 ›
 * 알림 › 리마인더): 9 in the morning as it comes. */
export function reminderClock(): [number, number] {
  const [hour, minute] = (prefs.reminder_time || "09:00").split(":").map(Number);
  return [hour ?? 9, minute ?? 0];
}

/** Hears every change of the reader's preferences, until let go. */
export function onPrefs(change: () => void): () => void {
  return hear(change);
}
