import { useEffect, useState } from "react";
import { appText } from "@/components/admin/administratorAppsApi";
import { requestAddPlugin } from "@/components/settings/addPluginRequest";
import { requestSettingsWindow } from "@/components/settings/settingsWindowRequest";
import { useTranslation } from "react-i18next";
import { request } from "@/apiTransport";
import { appPlatformOperations, type AppAvailability } from "@/appPlatformWire.generated";
import { useAppPlatformKnown, useAppPlatformMissing } from "@/lib/appPlatformAvailability";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { displayDate } from "@/lib/displayDate";
import { useOrganizationAdministered, useOrganizationAppsManaged } from "@/lib/organizationAdministration";
import { useProductPages } from "@/components/product/productPagesContext";
import type { Session } from "@/types";
import { AppPlatformMissingNotice } from "./AppPlatformMissing";
import { type PagesApps, readPlatformAvailability } from "./platformPageApps";
import styles from "./AppUnavailable.module.css";

/**
 * Why the person can't use an app here, with platform set where the app
 * platform says it of one of its apps: its server administrator manages it
 * in Server admin › Apps with the page plugins, and no organization gives it
 * to people. An organization turns such an app off in its pages, for all its
 * people at once: there the state is "turnedOffInPages", the server's
 * answer never.
 */
export type PlacedAvailability = Omit<AppAvailability, "state"> & { state: AppAvailability["state"] | "turnedOffInPages"; platform?: boolean };

// The reason last read for a place, shared for a few seconds: a frame that
// found its app stopped says why, and the place that takes over from it a
// moment later starts from the same answer instead of asking from nothing.
const SHARED_MS = 10_000;
const recentAnswers = new Map<string, { answer: AppAvailability; at: number }>();

// A place that names no organization (a page outside one) is answered for
// wherever the person may use the app, as the frame's own place was.
function recentAnswer(key: string, exact: boolean): AppAvailability | undefined {
  const now = Date.now();
  for (const [kept, { answer, at }] of recentAnswers) {
    if (now - at < SHARED_MS && (kept === key || (!exact && kept.startsWith(key)))) return answer;
  }
  return undefined;
}

/**
 * Why the person can't use an app here — not on the server, in its trash,
 * stopped, not given to them, or in another organization — with what to do next: an
 * administrator opens Server › Apps, a member browses the apps to ask for it
 * or asks an administrator (2026-10-16: one sentence named all three reasons
 * for everyone and offered nothing).
 */
export function useAppAvailability(session: Session | null | undefined, which: { slug?: string; app?: string }, tenancy: string,
  enabled: boolean): AppAvailability | null | undefined {
  const key = `${session?.user.id ?? ""}\u0000${which.slug ?? ""}\u0000${which.app ?? ""}\u0000${tenancy}`;
  // Undefined until answered; null when the server couldn't say.
  const [availability, setAvailability] = useState<AppAvailability | null | undefined>(() => recentAnswer(key, Boolean(tenancy)));
  // A build without the app platform has no one to ask.
  const platform = useAppPlatformKnown();
  // Asked again when apps change — "다시 시도", or an administrator's change
  // in a window over it — so the reason shown is the one that now holds.
  const [asked, setAsked] = useState(0);
  useEffect(() => enabled ? onAppsChanged(() => setAsked((value) => value + 1)) : undefined, [enabled]);
  useEffect(() => {
    if (!session || !enabled || platform === false) return undefined;
    let live = true;
    const query = new URLSearchParams();
    if (which.slug) query.set("slug", which.slug);
    if (which.app) query.set("app", which.app);
    if (tenancy) query.set("tenancy", tenancy);
    request<AppAvailability>(`${appPlatformOperations.availability.path}?${query}`, { method: appPlatformOperations.availability.method }, session)
      .then((answer) => {
        recentAnswers.set(key, { answer, at: Date.now() });
        if (live) setAvailability(answer);
      }, () => { if (live) setAvailability(null); });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [asked, enabled, key, platform, session]);
  return platform === false && availability === undefined ? null : availability;
}

/**
 * Why an app placed in a page — a block, a panel beside it — doesn't draw
 * there: asked of the page plugins and, where the server's platform answers,
 * of the platform too, whose answer holds for an app it has installed, as it
 * draws the app of the block's id where it has one. Where the platform
 * couldn't say, a page plugin's "not installed" says nothing either.
 */
export function usePagesAppAvailability(session: Session | null | undefined, appId: string, tenancy: string,
  enabled: boolean): PlacedAvailability | null | undefined {
  const plugin = useAppAvailability(session, { app: appId }, tenancy, enabled);
  const key = `${session?.user.id ?? ""}\u0000${appId}`;
  const [platform, setPlatform] = useState<{ key: string; answer: PlacedAvailability | null }>();
  // Asked again as apps change, as the page plugins' reason is; the reason shown stays until the new one is in.
  const [asked, setAsked] = useState(0);
  useEffect(() => enabled ? onAppsChanged(() => setAsked((value) => value + 1)) : undefined, [enabled]);
  useEffect(() => {
    if (!session || !enabled) return undefined;
    let live = true;
    readPlatformAvailability(session, appId).then((answer) => { if (live) setPlatform({ key, answer }); },
      () => { if (live) setPlatform({ key, answer: null }); });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [asked, enabled, key, session]);
  const theirs = platform?.key === key ? platform.answer : undefined;
  if (theirs && theirs.state !== "notInstalled") return theirs;
  if (theirs === undefined || plugin === undefined) return undefined;
  if (theirs === null && plugin?.state === "notInstalled") return null;
  return plugin;
}

/**
 * Why a platform app the organization turned off in its pages doesn't draw
 * in one of its places there, undefined for an app it didn't. To one who
 * can't read what the organization chose, every app is as off: they are told
 * they aren't among those who use it, not that it was turned off.
 */
export function turnedOffInPages(pages: Pick<PagesApps, "off" | "offUnread">, appId: string, language: string): PlacedAvailability | undefined {
  const app = pages.off.find((candidate) => candidate.id === appId);
  return app && { state: pages.offUnread ? "notGranted" : "turnedOffInPages", name: { [language]: app.name }, slug: app.slug, canManage: false };
}

/**
 * The app's name where it is placed — a block's mark, a side panel's head —
 * from the list of apps the person may use, or, while they can't use it here
 * (stopped, not given to them), from the reason asked for it: a page with
 * several app blocks said only "앱" on a stopped one.
 */
export function appPlaceName(usable: { name: Record<string, string> } | undefined, availability: Pick<PlacedAvailability, "name"> | null | undefined,
  language: string) {
  const name = usable?.name ?? availability?.name;
  return name ? appText(name, language) : "";
}

/**
 * The reason in a sentence, by who reads it. "You can turn it on" is for the
 * one who can: the organization's owner or IT admin (`managesApps`). Its other
 * admins (`organizationAdmin`) see its page plugins without changing them.
 */
function appUnavailableText(t: (key: string, options?: Record<string, string>) => string, availability: PlacedAvailability | null,
  organizationAdmin: boolean, managesApps: boolean | "unread") {
  // Not told why, it is named as the pages' own kind is, a page plugin.
  if (!availability) return t("appHost.missing");
  const manager = availability.canManage;
  // A platform app's administrator manages it on the platform's own page; no organization gives it to people.
  // It is an app, not a page plugin, so its sentences name it so.
  if (availability.platform) {
    switch (availability.state) {
      case "stopped":
        return t(manager ? "appHost.unavailable.platformStoppedManager" : "appHost.unavailable.platformStopped");
      case "revoked":
        return t(manager ? "appHost.unavailable.platformRevokedManager" : "appHost.unavailable.platformRevoked");
      case "notGranted":
        return t(manager ? "appHost.unavailable.platformNotGrantedManager" : "appHost.unavailable.platformNotGranted");
      case "guest":
        return t("appHost.unavailable.platformGuest");
    }
    return t("appHost.missingApp");
  }
  switch (availability.state) {
    case "stopped":
      return t(manager ? "appHost.unavailable.stoppedManager" : "appHost.unavailable.stopped");
    case "revoked":
      return t(manager ? "appHost.unavailable.revokedManager" : "appHost.unavailable.revoked");
    case "notGranted":
      // Its organization's owner or IT admin turns it on there; a server administrator outside it, for the workspaces outside any organization.
      if (managesApps === true) return t("appHost.unavailable.notGrantedOrganization");
      // Whether they turn it on couldn't be read: where it is turned on, as it is for anyone, not "ask an administrator".
      if (managesApps === "unread" || manager) return t("appHost.unavailable.notGrantedManager");
      return t(organizationAdmin ? "appHost.unavailable.notGrantedOrganizationAdmin" : "appHost.unavailable.notGranted");
    // Off in the organization's pages for all its people, which its owner or IT admin turns back on.
    case "turnedOffInPages":
      if (managesApps === "unread") return t("appHost.unavailable.turnedOffUnread");
      return t(managesApps ? "appHost.unavailable.turnedOffManager" : "appHost.unavailable.turnedOff");
    case "otherOrganization":
      return t("appHost.unavailable.otherOrganization");
    // Only a guest here: no administrator gives a guest an app, so the reason is that, not "ask an administrator".
    case "guest":
      return t("appHost.unavailable.guest");
    // Removed to the trash, it can still be restored until its date (Server › Apps' row says the same).
    case "trashed":
      return manager ? t("appHost.unavailable.trashedManager", { date: displayDate(availability.purgeAt ?? 0) })
        : t("appHost.unavailable.trashed");
    // Its server's administrator finds it with "플러그인 추가": in the organization's page plugins where they administer it, else in Server admin › Apps.
    case "notInstalled":
      return t(!manager ? "appHost.unavailable.notInstalled" : organizationAdmin ? "appHost.unavailable.notInstalledManager"
        : "appHost.unavailable.notInstalledServer");
  }
  return t("appHost.missing");
}

/** The reason and what to do next, where the app would be. */
export function AppUnavailableNotice({ availability, onRetry, compact = false, session }: {
  /** Undefined while the reason is being asked: the notice stays quiet until it can say why and offer what to do. */
  availability: PlacedAvailability | null | undefined;
  /** Asks again, once an administrator turned the app back on. */
  onRetry?: () => void;
  compact?: boolean;
  /** Whose organization the app belongs to, for whether they run it there. */
  session?: Session | null;
}) {
  const { t } = useTranslation("common");
  // The App Store edition has no apps at all (AppPlatformMissing.tsx).
  const missing = useAppPlatformMissing();
  // Who uses an app is the organization's: its owner and IT admins turn it on in its settings' page plugins.
  const pages = useProductPages();
  const organizationAdmin = useOrganizationAdministered(session ?? pages?.session, pages?.organizationId) === true;
  const managesApps = useOrganizationAppsManaged(session ?? pages?.session, pages?.organizationId);
  if (missing) return <AppPlatformMissingNotice missing={missing} compact={compact} />;
  // Not a sentence without its buttons while the reason is on its way (2026-11-15: "이 앱이 설치되지
  // 않았거나 멈췄거나…" stood for a moment before the stopped app's notice and its buttons), whether the
  // person turns the organization's apps on among it where that decides the sentence.
  const platform = Boolean(availability?.platform);
  const organizationTurnsOn = availability?.state === "turnedOffInPages" || (availability?.state === "notGranted" && !platform);
  if (availability === undefined || (managesApps === null && organizationTurnsOn)) {
    return <div className={compact ? styles.compact : styles.notice} data-app-unavailable="asking" />;
  }
  const openServerApps = availability?.canManage && availability.state !== "otherOrganization";
  // A page plugin not installed is found with "플러그인 추가": under its organization's page plugins, where its server
  // administrator administers the organization too, else at the head of Server admin › Apps; any other state, on its row there.
  const serverApps = () => (availability?.state === "notInstalled" ? (organizationAdmin ? requestAddPlugin()
    : requestSettingsWindow({ section: "server-apps", part: "plugins" }))
    : requestSettingsWindow(availability?.slug ? { section: "server-apps", appRow: availability.slug } : { section: "server-apps", part: "installed" }));
  // Not given it here, or off in its pages, its organization's owner or IT admin turns it on in the organization's page plugins.
  const openOrganizationApps = managesApps === true && organizationTurnsOn;
  // Asking again is for an app that stopped (an administrator stopped it, or
  // a catalog revoked its version): once it runs again it opens here. Not
  // being given it, or another organization's app, a retry doesn't change
  // (2026-11-06: "다시 시도" under "관리자에게 물어보세요").
  const retry = Boolean(onRetry && (availability?.state === "stopped" || availability?.state === "revoked"));
  return (
    <div className={compact ? styles.compact : styles.notice} data-app-unavailable={availability?.state ?? "unknown"}
      data-app-unavailable-platform={platform || undefined}>
      <span>{appUnavailableText(t, availability, organizationAdmin, managesApps ?? false)}</span>
      {openServerApps || openOrganizationApps || retry ? (
        <span className={styles.actions}>
          {openOrganizationApps ? (
            <button type="button" className={styles.action} data-app-unavailable-organization
              data-focus-return={`app-settings:${availability?.slug ?? ""}`}
              onClick={() => requestSettingsWindow({ section: "organization", part: "apps", appRow: availability?.slug })}>
              {t("appHost.unavailable.openOrganizationApps")}
            </button>
          ) : openServerApps ? (
            <button type="button" className={styles.action} data-app-unavailable-manage
              data-focus-return={`app-settings:${availability?.slug ?? ""}`}
              onClick={serverApps}>
              {t("appHost.unavailable.openServerApps")}
            </button>
          ) : null}
          {retry ? (
            <button type="button" className={styles.action} data-app-unavailable-retry onClick={onRetry}>{t("appHost.retry")}</button>
          ) : null}
        </span>
      ) : null}
    </div>
  );
}
