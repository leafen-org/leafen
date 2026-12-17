// The reader's preferences as every screen reads them (the rail's tabs, the
// sidebar's VIP section, a direct message's VIP button): read once, followed
// as they change on any of their screens, and set at once where they show.
import { useSyncExternalStore } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { listen } from "./liveBus";

let prefs: Record<string, string> = {};
let read = false;
// Whether the server's answer came: before it, "" is no one's choice.
let got = false;
const heard = new Set<() => void>();
const tell = () => heard.forEach((one) => one());

/** The reader's preferences as the workspace's read brought them (names are
 * drawn by them): kept, and followed from then on. */
export function takeMyPrefs(kept: Record<string, unknown>) {
  if (!read) {
    read = true;
    follow();
  }
  took(kept);
}

function took(kept: Record<string, unknown>) {
  prefs = Object.fromEntries(Object.entries(kept).filter(([, value]) => typeof value === "string")) as Record<string, string>;
  got = true;
  tell();
  // The time zone set by itself (환경설정 › 언어 및 지역): this device's.
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (prefs.tz_auto !== "false" && zone && prefs.tz !== zone) void setMyPref("tz", zone);
}

function begin() {
  if (read) return;
  read = true;
  void callMethod("users.prefs.get").then((answer) => {
    if (!answer.ok) return void (read = false);
    took(answer.prefs as Record<string, unknown>);
  });
  follow();
}

function follow() {
  listen((event) => {
    if (event.type !== "pref_change") return;
    prefs = { ...prefs, [String(event.name)]: String(event.value ?? "") };
    tell();
  });
}

/** One of the reader's preferences, "" until read or when unset. */
export function useMyPref(name: string): string {
  begin();
  return useSyncExternalStore((change) => (heard.add(change), () => heard.delete(change)), () => prefs[name] ?? "");
}

/** Whether the reader's preferences were read yet. */
export function useMyPrefsRead(): boolean {
  begin();
  return useSyncExternalStore((change) => (heard.add(change), () => heard.delete(change)), () => got);
}

/** Sets one, shown at once; put back and said when refused. */
export function setMyPref(name: string, value: string) {
  const before = prefs[name] ?? "";
  prefs = { ...prefs, [name]: value };
  tell();
  return act("users.prefs.set", { name, value }, () => ((prefs = { ...prefs, [name]: before }), tell()));
}

/** Puts an ID in one of the reader's lists (VIPs, hidden people, channels left
 * out of searches), or takes it out; whether it went. */
export function setListed(name: string, id: string, on: boolean): Promise<boolean> {
  const before = prefs[name] ?? "";
  const others = before.split(",").filter((one) => one && one !== id);
  prefs = { ...prefs, [name]: (on ? [...others, id] : others).join(",") };
  tell();
  return act("users.prefs.set", { name, [on ? "add" : "remove"]: id }, () => ((prefs = { ...prefs, [name]: before }), tell()));
}

// The preferences words and times are drawn by where no hook runs (clockShape,
// mrkdwn.tsx).
const DRAWN_BY = ["clock_24", "emoji_plain", "color_swatches"];

/** Has what calls it — the whole screen — drawn again as one of those
 * changes. */
export function useDrawnBy() {
  useSyncExternalStore((change) => (heard.add(change), () => heard.delete(change)), () => DRAWN_BY.map((name) => prefs[name] ?? "").join());
}

/** A time's hours and minutes as the reader reads them: on a 24-hour clock
 * when they chose (환경설정 › 메시지 및 미디어), else as their language says. */
export function clockShape(): Intl.DateTimeFormatOptions {
  return { hour: "numeric", minute: "2-digit", ...(prefs.clock_24 === "true" ? { hourCycle: "h23" as const } : {}) };
}

/** One of the reader's preferences now, outside a component (what draws
 * text where no hook may run). */
export const prefNow = (name: string): string => prefs[name] ?? "";

/** The hour and minute a reminder set for a day alone comes at (환경설정 ›
 * 알림 › 리마인더): 9 in the morning as it comes. */
export function reminderClock(): [number, number] {
  const [hour, minute] = (prefs.reminder_time || "09:00").split(":").map(Number);
  return [hour ?? 9, minute ?? 0];
}

/** Hears every change of the reader's preferences, until let go. */
export function onPrefs(change: () => void): () => void {
  heard.add(change);
  return () => void heard.delete(change);
}
