import { useEffect, useState, useSyncExternalStore } from "react";
import { request } from "@/apiTransport";
import type { Session } from "@/types";
import { deviceTimeZone, setAccountTimeZone } from "./dateReminders";
import { setNumberSeparatorChoice } from "./numberSeparators";
import { serverReadsNoField } from "./earlierServer";
import { parseStored, personValue, storePersonValue } from "./browserStorage";
import { onUncertainWritesSettled } from "./uncertainWrites";
import { onAccountPreferencesChanged } from "./accountPreferencesEvents";
import { reloadWhenAtRest } from "./reloadAtRest";
import { primaryModifier } from "@/lib/keyboardShortcuts";
import { fieldEnter } from "./fieldKeyBoundary";

/**
 * The account's display preferences other than its language, kept by the
 * server so they follow the person to every device. This device keeps a copy per person so the first screen
 * already shows them.
 */
export type AccountDisplayPreferences = {
  /** Calendars and date pickers start their weeks on Monday, not Sunday. */
  weekStartsOnMonday: boolean;
  /** Enter breaks the line in comment boxes, and Cmd/Ctrl+Enter sends. */
  enterAddsNewLine: boolean;
  /** The developer bar and page menu group are shown (developerMode.ts). */
  developerMode: boolean;
  /** The format new @date mentions take (DATE_MENTION_FORMATS). */
  dateMentionFormat: string;
  /** The separators numbers show: the language's, "1,000,000.00" or "1.000.000,00". */
  numberFormat: "default" | "comma_period" | "period_comma";
  /** The time zone follows the device; the server keeps the device's. */
  timeZoneAuto: boolean;
  /** The person's time zone, an IANA name; reminders without one fire in it. */
  timeZone: string;
  /** The block menu offers text direction whatever the language (textDirection.ts). */
  alwaysShowTextDirection: boolean;
  /** The person pressed either half of the start screen's praise card, which is a small pill for them since (PraiseCard.tsx). */
  praiseCardPressed: boolean;
  /** The search window searches every workspace the person reaches, not the one open alone (searchScope.ts). */
  searchAllWorkspaces: boolean;
  /** The landing pages whose bar the person closed, one a workspace (LandingPageBanner.tsx). */
  landingBandsClosed: readonly ClosedLandingBand[];
  /** The app list shows the apps in English too, beside those in the person's language (appMarketLanguages.ts). */
  englishAppsShown: boolean;
};

export type ClosedLandingBand = { workspaceId: string; pageId: string };

const PATH = "/account/display-preferences";
const DATE_MENTION_FORMATS = new Set(["full", "short", "month_day_year", "day_month_year", "year_month_day", "relative"]);
const DEFAULTS: AccountDisplayPreferences = Object.freeze({
  weekStartsOnMonday: false, enterAddsNewLine: false, developerMode: false, dateMentionFormat: "relative",
  numberFormat: "default", timeZoneAuto: true, timeZone: "", alwaysShowTextDirection: false, praiseCardPressed: false,
  searchAllWorkspaces: true, landingBandsClosed: [], englishAppsShown: false,
});

let owner = "";
let current: AccountDisplayPreferences = DEFAULTS;
const listeners = new Set<() => void>();

// The person's display settings as last read from the server, on this browser.
const DISPLAY_KEY = "leafen:display-preferences";

function normalize(value: unknown): AccountDisplayPreferences {
  const record = value && typeof value === "object" ? value as Record<string, unknown> : {};
  return {
    weekStartsOnMonday: record.weekStartsOnMonday === true,
    enterAddsNewLine: record.enterAddsNewLine === true,
    developerMode: record.developerMode === true,
    dateMentionFormat: typeof record.dateMentionFormat === "string" && DATE_MENTION_FORMATS.has(record.dateMentionFormat)
      ? record.dateMentionFormat
      : "relative",
    numberFormat: record.numberFormat === "comma_period" || record.numberFormat === "period_comma"
      ? record.numberFormat
      : "default",
    timeZoneAuto: record.timeZoneAuto !== false,
    timeZone: typeof record.timeZone === "string" ? record.timeZone : "",
    alwaysShowTextDirection: record.alwaysShowTextDirection === true,
    praiseCardPressed: record.praiseCardPressed === true,
    searchAllWorkspaces: record.searchAllWorkspaces !== false,
    landingBandsClosed: (Array.isArray(record.landingBandsClosed) ? record.landingBandsClosed as Partial<ClosedLandingBand>[] : [])
      .flatMap((band) => typeof band?.workspaceId === "string" && typeof band.pageId === "string" ? [{ workspaceId: band.workspaceId, pageId: band.pageId }] : []),
    englishAppsShown: record.englishAppsShown === true,
  };
}

// The server's answer: one of an earlier release says nothing of the bars
// closed, nor of the apps in English, nor of the praise card pressed, which
// this device keeps then (closeLandingBand, saveEnglishAppsShown,
// markPraiseCardPressed).
function answered(userId: string, saved: Partial<AccountDisplayPreferences> | null): AccountDisplayPreferences {
  const kept = owner === userId ? current : cached(userId);
  return normalize({ ...saved, ...(saved?.landingBandsClosed ? {} : { landingBandsClosed: kept.landingBandsClosed }),
    ...(saved && "englishAppsShown" in saved ? {} : { englishAppsShown: kept.englishAppsShown }),
    ...(saved && "praiseCardPressed" in saved ? {} : { praiseCardPressed: kept.praiseCardPressed }) });
}

function cached(userId: string): AccountDisplayPreferences {
  return normalize(parseStored(personValue(DISPLAY_KEY, {
    userId, previous: [`${DISPLAY_KEY}:${encodeURIComponent(userId.trim())}`],
  })));
}

function replace(userId: string, next: AccountDisplayPreferences, notify: boolean) {
  const changed = next.weekStartsOnMonday !== current.weekStartsOnMonday
    || next.enterAddsNewLine !== current.enterAddsNewLine
    || next.developerMode !== current.developerMode
    || next.dateMentionFormat !== current.dateMentionFormat
    || next.numberFormat !== current.numberFormat
    || next.timeZoneAuto !== current.timeZoneAuto
    || next.timeZone !== current.timeZone
    || next.alwaysShowTextDirection !== current.alwaysShowTextDirection
    || next.praiseCardPressed !== current.praiseCardPressed
    || next.searchAllWorkspaces !== current.searchAllWorkspaces
    || next.englishAppsShown !== current.englishAppsShown
    || JSON.stringify(next.landingBandsClosed) !== JSON.stringify(current.landingBandsClosed);
  owner = userId;
  current = next;
  setNumberSeparatorChoice(next.numberFormat);
  setAccountTimeZone(next.timeZoneAuto ? "" : next.timeZone);
  if (changed && notify) for (const listener of listeners) listener();
}

function publish(userId: string, next: AccountDisplayPreferences) {
  // Without storage the server keeps them; this browser reads them again next time.
  storePersonValue(DISPLAY_KEY, JSON.stringify(next), { userId });
  replace(userId, next, true);
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function displayPreferences(): AccountDisplayPreferences {
  return current;
}

export function useDisplayPreferences(): AccountDisplayPreferences {
  return useSyncExternalStore(subscribe, displayPreferences, displayPreferences);
}

/** The day a week starts on, as `Date.getDay()` counts: 0 Sunday, 1 Monday. */
export function useWeekStartDay(): 0 | 1 {
  return useDisplayPreferences().weekStartsOnMonday ? 1 : 0;
}

/** The same day, read outside a component: a query's "this week" (query.ts). */
export function weekStartDay(): 0 | 1 {
  return current.weekStartsOnMonday ? 1 : 0;
}

/** A Sunday-first list of the week's days, in the order the week starts. */
export function weekOrder<T>(sundayFirst: readonly T[], weekStart: 0 | 1): T[] {
  return weekStart === 1 ? [...sundayFirst.slice(1), ...sundayFirst.slice(0, 1)] : [...sundayFirst];
}

/** How many days `date` is past the start of its week. */
export function daysIntoWeek(date: Date, weekStart: 0 | 1): number {
  return (date.getDay() - weekStart + 7) % 7;
}

/**
 * Shows this person's copy of their preferences before the first screen
 * draws, then the server's.
 */
export function useAccountDisplayPreferenceSync(session: Session) {
  useState(() => {
    if (owner !== session.user.id) replace(session.user.id, cached(session.user.id), false);
    return null;
  });
  // A change sent without the server's answer may have been taken after all:
  // once the server answers again, the preferences are read again.
  const [readAgain, setReadAgain] = useState(0);
  useEffect(() => onUncertainWritesSettled(() => setReadAgain((count) => count + 1)), []);
  // Changed elsewhere — by the person's agent, on another device — they are read again too.
  useEffect(() => onAccountPreferencesChanged(() => setReadAgain((count) => count + 1)), []);
  useEffect(() => {
    if (owner !== session.user.id) replace(session.user.id, cached(session.user.id), true);
    const controller = new AbortController();
    request<AccountDisplayPreferences>(PATH, { signal: controller.signal }, session)
      .then((saved) => {
        if (controller.signal.aborted) return;
        const preferences = answered(session.user.id, saved);
        const numbersBefore = current.numberFormat;
        publish(session.user.id, preferences);
        // Numbers drawn already keep the separators and digits they were
        // drawn with: a "숫자 형식" changed elsewhere while this window is
        // open — another window or device, the person's agent — starts this
        // one again once that takes nothing from the person, as the window it
        // was changed in does at once and as a language changed elsewhere
        // does (2026-12-02: an app window kept "€ ١٦٥٫٠٠" after the browser
        // chose 1,234.56). The first read, as the window starts, only sets it.
        if (readAgain > 0 && preferences.numberFormat !== numbersBefore) {
          reloadWhenAtRest({ shown: true, why: "number-format" });
        }
        // While automatic, the server keeps this device's time zone for the
        // reminders it sends.
        const device = deviceTimeZone();
        if (preferences.timeZoneAuto && device && preferences.timeZone !== device) {
          void saveDisplayPreferences(session, { timeZone: device }).catch(() => undefined);
        }
      })
      .catch(() => undefined);
    return () => controller.abort();
  }, [readAgain, session]);
}

export async function saveDisplayPreferences(
  session: Session,
  change: Partial<AccountDisplayPreferences>,
): Promise<AccountDisplayPreferences> {
  const saved = answered(session.user.id, await request<AccountDisplayPreferences>(
    PATH,
    { method: "PATCH", body: JSON.stringify(change) },
    session,
  ));
  publish(session.user.id, saved);
  return saved;
}

/**
 * Either half of the start screen's praise card pressed: it is the small pill
 * in this window at once, and the server keeps it, so it is in the person's
 * other windows and devices once they read their preferences (as they start).
 * A save the server refused brings the card back here; one of an earlier
 * release, which keeps no such press, leaves the pill on this device alone.
 */
export function markPraiseCardPressed(session: Session) {
  const before = owner === session.user.id ? current : cached(session.user.id);
  if (before.praiseCardPressed) return;
  publish(session.user.id, { ...before, praiseCardPressed: true });
  void saveDisplayPreferences(session, { praiseCardPressed: true }).catch((error: unknown) => {
    if (serverReadsNoField(error, "praiseCardPressed")) return;
    if (owner === session.user.id && current.praiseCardPressed) publish(session.user.id, { ...current, praiseCardPressed: false });
  });
}

/**
 * The "×" of the bar over a workspace's landing page: it goes from this window
 * at once, and the account keeps it closed for that page
 * (internal/app/account_landing_bands.go), so it goes from the person's other
 * windows and devices too; another page chosen shows its bar again. A save
 * the server refused brings it back here.
 */
export function closeLandingBand(session: Session, band: ClosedLandingBand) {
  const others = (preferences: AccountDisplayPreferences) => preferences.landingBandsClosed.filter(({ workspaceId }) => workspaceId !== band.workspaceId);
  const before = owner === session.user.id ? current : cached(session.user.id);
  publish(session.user.id, { ...before, landingBandsClosed: [...others(before), band] });
  void request<AccountDisplayPreferences>(PATH, { method: "PATCH", body: JSON.stringify({ landingBandClosed: band }) }, session)
    .then((saved) => publish(session.user.id, answered(session.user.id, saved)))
    .catch((error: unknown) => {
      // A server of an earlier release can't keep it: it stays closed on this device.
      if (serverReadsNoField(error, "landingBandClosed")) return;
      if (owner === session.user.id) publish(session.user.id, { ...current, landingBandsClosed: others(current) });
    });
}

/**
 * Server admin → Updates shown on a newer version: the account keeps that
 * version seen (internal/app/account_update_seen.go), so the lines to Updates
 * mark it no more on any of the person's devices; a newer one marks them again.
 */
export async function saveUpdateSeen(session: Session, version: string) {
  const saved = answered(session.user.id, await request<AccountDisplayPreferences>(
    PATH,
    { method: "PATCH", body: JSON.stringify({ updateSeenVersion: version }) },
    session,
  ));
  publish(session.user.id, saved);
}

/**
 * Whether the search window searches every workspace the person reaches: the
 * window's chip and the switch in the preferences change it, shown here at
 * once, the server keeping it for the person's other windows and devices; a
 * save the server refused puts it back here, and the refusal is thrown.
 */
export async function saveSearchAllWorkspaces(session: Session, on: boolean) {
  const before = owner === session.user.id ? current : cached(session.user.id);
  if (before.searchAllWorkspaces === on) return;
  publish(session.user.id, { ...before, searchAllWorkspaces: on });
  try {
    await saveDisplayPreferences(session, { searchAllWorkspaces: on });
  } catch (error) {
    if (owner === session.user.id && current.searchAllWorkspaces === on) publish(session.user.id, { ...current, searchAllWorkspaces: !on });
    throw error;
  }
}

/**
 * "영어 앱도 보기" in the app list: the list takes it at once, and the server
 * keeps it for the person's other windows and devices; a save the server
 * refused puts it back here — one of an earlier release, which keeps no such
 * choice, leaves it on this device alone.
 */
export function saveEnglishAppsShown(session: Session, on: boolean) {
  const before = owner === session.user.id ? current : cached(session.user.id);
  if (before.englishAppsShown === on) return;
  publish(session.user.id, { ...before, englishAppsShown: on });
  void saveDisplayPreferences(session, { englishAppsShown: on }).catch((error: unknown) => {
    if (serverReadsNoField(error, "englishAppsShown")) return;
    if (owner === session.user.id && current.englishAppsShown === on) publish(session.user.id, { ...current, englishAppsShown: !on });
  });
}

/**
 * Whether a key sends a comment box: Enter unless the account makes Enter
 * break the line, then Cmd/Ctrl+Enter; Shift+Enter always breaks the line.
 */
export function commentBoxSends(
  event: { key: string; shiftKey: boolean; metaKey: boolean; ctrlKey: boolean },
  enterAddsNewLine: boolean,
): boolean {
  if (!fieldEnter(event) || event.shiftKey) return false;
  return enterAddsNewLine ? primaryModifier(event) : true;
}
