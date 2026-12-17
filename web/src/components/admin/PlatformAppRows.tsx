import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import { AppSelect } from "@/components/AppSelect";
import { announceAppsChanged, keptAppsList, useAppsListReading } from "@/lib/appsChangedEvents";
import { displayDate } from "@/lib/displayDate";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import { formatFileSize } from "@/components/database/files";
import type { Session } from "@/types";
import { confirmAction } from "../ConfirmActionDialog";
import { openServiceAddress } from "@/components/serverAdmin/serverServices";
import { AppSampleMark } from "@/components/appMarket/AppSampleMark";
import { appDeveloperName } from "./administratorAppsApi";
import { AppRowIcon } from "./AppRowIcon";
import { AppRowMenu } from "./AppRowMenu";
import { administratorUserStyles as rowStyles } from "./administratorUserManagementStyles";
import { PlatformAppCallsDialog } from "./PlatformAppCallsDialog";
import { PlatformAppGroupsDialog } from "./PlatformAppGroupsDialog";
import { PlatformAppNetworkDialog } from "./PlatformAppNetworkDialog";
import { platformUseText } from "./PlatformAppUses";
import { platformRefusalText } from "./platformRefusals";
import { changePlatformApp, platformAppsChanged, readServerPlatformApps, type PlatformApp, type PlatformOverview } from "./platformAppsApi";
import pageStyles from "./AdministratorSettingsPage.module.css";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";

type Audience = "everyone" | "guests" | "groups";
const audienceOf = (app: PlatformApp): Audience => app.audience?.length ? "groups" : app.guests ? "guests" : "everyone";
// The list kept in the tab by this name, drawn at once when the page opens again (appsChangedEvents.ts).
const LIST = "server-platform-apps";

/**
 * How the rows stand, for the list's end to say (AdministratorAppsListEnd):
 * how many there are, whether the first read of them is still on its way, and
 * why the last one failed, "" when it didn't — the rows read before it stay.
 */
export type PlatformRowsRead = { rows: number; reading: boolean; failed: string };

/**
 * The apps on the app platform in Server admin › Apps' Installed, rows of
 * the one list beside the page plugins': each with its kind, version, maker
 * and signature — "샘플" by the name of one a trusted catalog lists as a
 * sample (AppSampleMark) —, where its version came from and whether Leafen reviewed it
 * (a version from the official catalog alone), what it uses as its people,
 * why it doesn't run if it doesn't; an update a trusted catalog lists — or,
 * for an app from a GitHub release, "새 버전 확인", which reads the
 * repository's newest release for its review (never an update by itself) —,
 * turning it on or off, who may use it (every account, guests too, or chosen
 * company groups) and, for one that shows in pages, that an organization
 * turns it off in its own, its latest calls and removing it. An app removed whose
 * data the platform keeps has a row of its own, to delete that data. None on
 * a server without the platform; a read that failed is told to the list
 * (`onRead`), which says so with a way to read again (`readTurn`).
 */
/**
 * Where an app reaches outside, in a line: its hosts, the private network
 * said, how many of its secrets wait to be given, and what comes in to it —
 * its logins, webhooks, endpoints (those open to anyone said) and guests.
 */
function reachText(app: PlatformApp, t: (key: string, options?: Record<string, unknown>) => string) {
  const hosts = [...new Set([...(app.network ?? []).map((relay) => { try { return new URL(relay.url).host; } catch { return relay.url; } }),
    ...(app.sockets ?? []).map((socket) => socket.setting ?? socket.url.replace(/^[a-z]+:\/\//u, ""))])];
  const missing = new Set((app.network ?? []).flatMap((relay) => (relay.secrets ?? []).filter((secret) => !secret.set || secret.unread).map((secret) => secret.name)));
  const unset = (app.settings ?? []).filter((setting) => !setting.value).length;
  const opened = (app.endpoints ?? []).filter((endpoint) => endpoint.open).length;
  return [hosts.join(", "), ...([...(app.network ?? []), ...(app.sockets ?? [])].some((each) => each.privateNetwork) ? [t("apps.platform.privateNetwork")] : []),
    ...(missing.size ? [t("apps.platform.secretsMissing", { count: missing.size })] : []),
    ...(unset ? [t("apps.platform.settingsMissing", { count: unset })] : []),
    ...(app.logins?.logins.length ? [t("apps.platform.rowLogins", { count: app.logins.logins.length })] : []),
    ...(app.hooks?.length ? [t("apps.platform.rowHooks", { count: app.hooks.length })] : []),
    ...(app.endpoints?.length ? [t("apps.platform.rowEndpoints", { count: app.endpoints.length })] : []),
    ...(opened ? [t("apps.platform.rowEndpointsOpen", { count: opened })] : []),
    // An app that takes guests says so either way: its row is where the administrator turns them on.
    ...(app.takesGuests ? [t(app.guestsOn ? "apps.platform.rowGuests" : "apps.platform.rowGuestsOff")] : [])].filter(Boolean).join(" · ");
}

/** Whether an app reaches outside, so its row and menu say where. */
const reaches = (app: PlatformApp) => Boolean(
  app.network?.length || app.sockets?.length || app.settings?.length || app.credentials || app.logins
  || app.hooks?.length || app.endpoints?.length || app.takesGuests);

export function PlatformAppRows({ session, rowAsked, catalog, busy, readTurn, onUpdate, onCheckGitHub, onRead, onFailed }: {
  session: Session;
  /** The app whose row it comes to — one just installed, or one "서버의 앱 관리" where the app would be names — its first button taking the focus. */
  rowAsked?: { slug: string; turn: number };
  /** Browse's apps, for a newer version and an icon. */
  catalog: readonly AppCatalogEntry[];
  busy: boolean;
  /** Another one reads the rows again, as "다시 시도" does. */
  readTurn: number;
  onUpdate(app: AppCatalogEntry): void;
  /** Reads the newest release of the repository an app came from, for its review, in the review's window. */
  onCheckGitHub(app: PlatformApp): void;
  onRead(read: PlatformRowsRead): void;
  onFailed(message: string): void;
}) {
  const { t, i18n } = useTranslation("serverConsole");
  // Undefined until read, null on a server without the platform.
  const [overview, setOverview] = useState<PlatformOverview | null | undefined>(() => keptAppsList<PlatformOverview | null>(session, LIST));
  const [unread, setUnread] = useState("");
  const [changing, setChanging] = useState("");
  const [choosing, setChoosing] = useState<PlatformApp | null>(null);
  const [callsOf, setCallsOf] = useState<PlatformApp | null>(null);
  const [networkOf, setNetworkOf] = useState<PlatformApp | null>(null);
  const adopt = useAppsListReading<PlatformOverview | null>(session, LIST, readServerPlatformApps, (read) => { setOverview(read); setUnread(""); },
    (failure) => setUnread(settingsErrorMessage(failure, t("apps.platform.readFailed"))), readTurn);
  // Pressed to read again, the line that said why goes until the answer.
  useEffect(() => setUnread(""), [readTurn]);
  const told = useRef(onRead);
  told.current = onRead;
  const rows = overview ? overview.apps.length + overview.removed.length : 0;
  const reading = overview === undefined && !unread;
  // Told before the screen draws, so the list's end never says it loads, or that there are none, under rows just drawn.
  useLayoutEffect(() => told.current({ rows, reading, failed: unread }), [rows, reading, unread]);

  // The row asked for comes into sight once it is drawn, once a time it is asked.
  const shownRow = useRef("");
  useEffect(() => {
    const asked = rowAsked ? `${rowAsked.slug}@${rowAsked.turn}` : "";
    if (!rowAsked || shownRow.current === asked || !overview?.apps.some((app) => app.slug === rowAsked.slug)) return;
    shownRow.current = asked;
    window.requestAnimationFrame(() => {
      const row = document.querySelector<HTMLElement>(`[data-platform-app="${CSS.escape(rowAsked.slug)}"]`);
      row?.scrollIntoView({ block: "center" });
      row?.querySelector<HTMLElement>("button:not(:disabled)")?.focus({ preventScroll: true });
    });
  }, [rowAsked, overview]);

  // A change shows in its row once the platform took it, and the list is read again; a refusal is thrown for who asked to say.
  async function save(app: { id: string }, kind: Parameters<typeof changePlatformApp>[1], body: Record<string, unknown>) {
    await changePlatformApp(session, kind, { app: app.id, ...body });
    const list = keptAppsList<PlatformOverview | null>(session, LIST);
    if (list) adopt(platformAppsChanged(list, kind, app.id, body));
    announceAppsChanged();
  }

  // One refused is said where the list's are.
  async function change(app: { id: string }, kind: Parameters<typeof changePlatformApp>[1], body: Record<string, unknown>) {
    setChanging(app.id);
    try {
      await save(app, kind, body);
    } catch (failure) {
      onFailed(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setChanging("");
    }
  }

  async function remove(app: PlatformApp) {
    if (await confirmAction({ message: t("apps.removeConfirmTitle", { name: app.name }), detail: t("apps.platform.removeAsk"), confirmLabel: t("apps.remove"), danger: true })) {
      await change(app, "remove", {});
    }
  }

  function audience(app: PlatformApp, value: Audience) {
    if (value === "groups") setChoosing(app);
    else void change(app, "audience", { everyone: true, guests: value === "guests" });
  }

  if (!overview) return null;
  const groups = overview.groups;
  return (
    <>
      {overview.apps.map((app) => {
        const entry = catalog.find((each) => each.kind === "service-app" && each.slug === app.slug);
        const newer = entry && entry.installedVersion === app.version && entry.installedChange === "update" && !entry.revoked ? entry : undefined;
        const held = busy || changing === app.id;
        const facts = [t("apps.kind.service-app"), t("apps.version", { version: app.version }),
          ...(app.developer ? [t("apps.by", { developer: appDeveloperName(app.developer, i18n.language) })] : []),
          t(app.signedBy ? "apps.platform.signed" : "apps.platform.unsigned"),
          ...(app.source?.kind === "github" ? [t("apps.platform.fromGitHub", { repo: app.source.repo ?? "" })]
            : app.source?.kind === "file" ? [t("apps.platform.fromFile")] : []),
          ...(app.source?.reviewed ? [] : [t("apps.market.detail.notReviewed")])];
        const chosenGroups = (app.audience ?? []).map((id) => groups.find((group) => group.ID === id)?.Name ?? "").filter(Boolean);
        return (
          <div key={app.id} className={styles.appRow} data-platform-app={app.slug} data-status={app.paused ? "stopped" : "active"}
            data-platform-app-reviewed={app.source?.reviewed ? "true" : "false"}>
            <AppRowIcon className={rowStyles.memberAvatar} name={app.name} iconUrl={app.icon ?? entry?.iconUrl} />
            <span className={rowStyles.memberText}>
              {entry?.example ? <span className={own.nameLine}><strong>{app.name}</strong><AppSampleMark /></span> : <strong>{app.name}</strong>}
              <span>{facts.join(" · ")}</span>
              {app.paused ? (
                <span className={styles.trashNote} data-platform-app-paused={app.paused}>
                  {app.paused === "revoked" ? t("apps.platform.pausedRevoked", { reason: app.revoked ?? "" })
                    : t(app.paused === "refusals" ? "apps.platform.pausedForRefusals" : "apps.platform.pausedByYou")}
                </span>
              ) : null}
              {app.problem ? <span className={styles.trashNote}>{t("apps.platform.unavailable")}</span> : null}
              {app.failed ? <span className={styles.runError}>{t("apps.platform.failedRun", { name: app.failed.name, date: displayDate(app.failed.at) })}</span> : null}
              {(app.trouble ?? []).map((each) => (
                <span key={each.name} className={styles.trashNote}>{t("apps.platform.trouble", { name: each.name, skipped: each.skipped, failed: each.failed })}</span>
              ))}
            </span>
            <span className={styles.appControls}>
              {newer ? (
                <button type="button" className={pageStyles.secondaryButton} disabled={held} data-platform-app-update={newer.version}
                  title={t("apps.updateTo", { version: newer.version })} onClick={() => onUpdate(newer)}>
                  {t("apps.browse.action.update", { version: app.version })}
                </button>
              ) : app.source?.kind === "github" ? (
                <button type="button" className={pageStyles.secondaryButton} disabled={held} data-platform-app-check-github
                  onClick={() => onCheckGitHub(app)}>{t("apps.platform.checkGitHub")}</button>
              ) : null}
              <AppSelect value={app.paused ? "stopped" : "active"} disabled={held || app.paused === "revoked"} aria-label={t("apps.statusLabel", { name: app.name })}
                menuWidth={280} menuAlign="end" data-platform-app-status
                onChange={(event) => void change(app, "pause", { paused: event.target.value === "stopped" })}>
                <option value="active" data-description={t("apps.statusHint.active")}>{t("apps.status.active")}</option>
                <option value="stopped" data-description={t("apps.platform.stoppedHint")}>{t("apps.status.stopped")}</option>
              </AppSelect>
              <AppRowMenu label={t("apps.rowMenu", { name: app.name })} disabled={held} items={[
                ...(app.paused ? [] : [{ key: "open", label: t("apps.openApp"), data: "data-platform-app-open", onSelect: () => openServiceAddress(`/a/${app.slug}/`) }]),
                { key: "calls", label: t("apps.platform.calls"), data: "data-platform-app-calls", onSelect: () => setCallsOf(app) },
                ...(reaches(app) ? [{ key: "network", label: t("apps.platform.network"), data: "data-platform-app-network-open", onSelect: () => setNetworkOf(app) }] : []),
                { key: "remove", label: t("apps.remove"), data: "data-platform-app-remove", danger: true, onSelect: () => void remove(app) },
              ]} />
            </span>
            <div className={own.reach}>
              <span className={own.title}>{t("apps.platform.usesShort")}</span>
              <span data-platform-app-uses>{app.uses.length ? app.uses.map((use) => platformUseText(use, t)).join(" · ")
                : t(reaches(app) ? "apps.platform.usesNoService" : "apps.platform.usesNothing")}</span>
              <span className={own.title}>{t("apps.users")}</span>
              <span>
                <AppSelect value={audienceOf(app)} disabled={held} aria-label={t("apps.platform.audienceLabel", { name: app.name })} look="value"
                  menuWidth={300} data-platform-app-audience onChange={(event) => audience(app, event.target.value as Audience)}>
                  <option value="everyone">{t("apps.platform.everyone")}</option>
                  <option value="guests">{t("apps.platform.everyoneAndGuests")}</option>
                  <option value="groups" disabled={!groups.length} data-description={groups.length ? undefined : t("apps.platform.noGroups")}>
                    {chosenGroups.length ? t("apps.platform.someGroupsNamed", { names: chosenGroups.join(", ") }) : t("apps.platform.someGroups")}
                  </option>
                </AppSelect>
              </span>
              {reaches(app) ? (
                <>
                  <span className={own.title}>{t("apps.platform.networkShort")}</span>
                  <span data-platform-app-reach>
                    <button type="button" className={styles.inlineLink} onClick={() => setNetworkOf(app)}>{reachText(app, t)}</button>
                  </span>
                </>
              ) : null}
              {app.inPages ? <span className={own.pages} data-platform-app-in-pages>{t("apps.platform.offInPages")}</span> : null}
            </div>
          </div>
        );
      })}
      {overview.removed.map((app) => (
        <div key={app.id} className={styles.appRow} data-platform-app-removed={app.id} data-status="stopped">
          <AppRowIcon className={rowStyles.memberAvatar} name={app.name} />
          <span className={rowStyles.memberText}>
            <strong>{app.name}</strong>
            <span>{t("apps.kind.service-app")}</span>
            <span className={styles.trashNote}>{t("apps.platform.removedNote", { date: displayDate(app.removedAt), size: formatFileSize(app.storageBytes) })}</span>
          </span>
          <span className={styles.appControls}>
            <button type="button" className={pageStyles.secondaryButton} disabled={busy || changing === app.id} data-platform-app-empty
              onClick={() => void confirmAction({ message: t("apps.platform.emptyTitle", { name: app.name }), detail: t("apps.platform.emptyAsk"),
                confirmLabel: t("apps.platform.empty"), danger: true }).then((yes) => yes ? change(app, "empty", {}) : undefined)}>
              {t("apps.platform.empty")}
            </button>
          </span>
        </div>
      ))}
      {choosing ? (
        <PlatformAppGroupsDialog name={choosing.name} groups={groups} chosen={choosing.audience ?? []} onClose={() => setChoosing(null)}
          onSave={async (picked) => {
            await save(choosing, "audience", { groups: picked });
            setChoosing(null);
          }} />
      ) : null}
      {callsOf ? <PlatformAppCallsDialog session={session} app={callsOf} onClose={() => setCallsOf(null)} /> : null}
      {networkOf ? (
        <PlatformAppNetworkDialog session={session} app={networkOf} onClose={() => setNetworkOf(null)}
          onChanged={(changed) => {
            const list = keptAppsList<PlatformOverview | null>(session, LIST);
            if (list) adopt({ ...list, apps: list.apps.map((each) => each.id === networkOf.id ? { ...each, ...changed } : each) });
          }} />
      ) : null}
    </>
  );
}
