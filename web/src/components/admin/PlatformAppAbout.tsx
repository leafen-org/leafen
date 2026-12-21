import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import { AppSelect } from "@/components/AppSelect";
import { announceAppsChanged, keptAppsList, useAppsListReading } from "@/lib/appsChangedEvents";
import { displayDate } from "@/lib/displayDate";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { openServiceAddress } from "@/components/serverAdmin/serverServices";
import { AppSampleMark } from "@/components/appMarket/AppSampleMark";
import { appDeveloperName } from "./administratorAppsApi";
import { AppRowIcon } from "./AppRowIcon";
import { AppRowMenu } from "./AppRowMenu";
import { administratorUserStyles as rowStyles } from "./administratorUserManagementStyles";
import { PlatformAppCallsDialog } from "./PlatformAppCallsDialog";
import { PlatformAppGroupsDialog } from "./PlatformAppGroupsDialog";
import { PlatformAppNetworkDialog } from "./PlatformAppNetworkDialog";
import { appEventLabel } from "./appPermissionWords";
import { platformUseText } from "./PlatformAppUses";
import { platformRefusalText } from "./platformRefusals";
import { ReadFailed } from "@/components/ReadFailed";
import { changePlatformApp, keepPlatformChange, reaches, readServerPlatformApps, SERVER_PLATFORM_APPS as LIST, type PlatformApp,
  type PlatformOverview } from "./platformAppsApi";
import pageStyles from "./AdministratorSettingsPage.module.css";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";

type Audience = "everyone" | "guests" | "groups";
const audienceOf = (app: PlatformApp): Audience => app.audience?.length ? "groups" : app.guests ? "guests" : "everyone";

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

/**
 * An app on the app platform as "앱 관리" › "앱 정보와 권한" shows it: its
 * kind, version, maker and signature — "샘플" by the name of one a trusted
 * catalog lists as a sample (AppSampleMark) —, where its version came from
 * and whether Leafen reviewed it (a version from the official catalog alone),
 * what it uses as its people, why it doesn't run if it doesn't; an update a
 * trusted catalog lists — or, for an app from a GitHub release, "새 버전
 * 확인", which reads the repository's newest release for its review (never an
 * update by itself) —, turning it on or off, who may use it (every account,
 * guests too, or chosen company groups), where it reaches outside, and, for
 * one that shows in pages, that an organization turns it off in its own; its
 * latest calls and removing it. One no longer installed says so.
 */
export function PlatformAppAbout({ session, slug, catalog, busy, onUpdate, onCheckGitHub, onRemove, onFailed }: {
  session: Session;
  /** The app it is of. */
  slug: string;
  /** Browse's apps, for a newer version and an icon. */
  catalog: readonly AppCatalogEntry[];
  busy: boolean;
  onUpdate(app: AppCatalogEntry): void;
  /** Reads the newest release of the repository an app came from, for its review, in the review's window. */
  onCheckGitHub(app: PlatformApp): void;
  onFailed(message: string): void;
  /** Asks whether to remove the app, as its line in the list does. */
  onRemove(app: PlatformApp): void;
}) {
  const { t, i18n } = useTranslation("serverConsole");
  // Undefined until read, null on a server without the platform.
  const [overview, setOverview] = useState<PlatformOverview | null | undefined>(() => keptAppsList<PlatformOverview | null>(session, LIST));
  const [unread, setUnread] = useState("");
  const [changing, setChanging] = useState("");
  const [choosing, setChoosing] = useState<PlatformApp | null>(null);
  const [callsOf, setCallsOf] = useState<PlatformApp | null>(null);
  const [networkOf, setNetworkOf] = useState<PlatformApp | null>(null);
  const [turn, setTurn] = useState(0);
  const adopt = useAppsListReading<PlatformOverview | null>(session, LIST, readServerPlatformApps, (read) => { setOverview(read); setUnread(""); },
    (failure) => setUnread(settingsErrorMessage(failure, t("apps.platform.readFailed"))), turn);
  // Pressed to read again, the line that said why goes until the answer.
  useEffect(() => setUnread(""), [turn]);

  // A change shows in its row, and in every screen that lists the app, once the platform took it, and the list is read
  // again; a refusal is thrown for who asked to say.
  async function save(app: { id: string }, kind: Parameters<typeof changePlatformApp>[1], body: Record<string, unknown>) {
    await changePlatformApp(session, kind, { app: app.id, ...body });
    keepPlatformChange(session, kind, app.id, body);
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

  function audience(app: PlatformApp, value: Audience) {
    if (value === "groups") setChoosing(app);
    else void change(app, "audience", { everyone: true, guests: value === "guests" });
  }

  const failed = unread ? <ReadFailed message={unread} onRetry={() => setTurn((value) => value + 1)} /> : null;
  if (!overview) return failed ?? <p className={own.gone} role="status">{t("apps.loading")}</p>;
  const groups = overview.groups;
  const app = overview.apps.find((each) => each.slug === slug);
  if (!app) return <>{failed}<p className={own.gone} data-platform-app-gone>{t("apps.platform.gone")}</p></>;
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
  // What was read stands, as a change the platform took left it; a reading after it that failed is said above it.
  return (
    <>
      {failed}
      <div className={styles.appRow} data-platform-app={app.slug} data-status={app.paused ? "stopped" : "active"}
        data-platform-app-reviewed={app.source?.reviewed ? "true" : "false"}>
        <AppRowIcon className={rowStyles.memberAvatar} name={app.name} iconUrl={app.icon ?? entry?.iconUrl} />
        <span className={rowStyles.memberText}>
          {entry?.example ? <span className={own.nameLine}><strong>{app.name}</strong><AppSampleMark /></span> : <strong>{app.name}</strong>}
          <span>{facts.join(" · ")}</span>
          {app.paused ? (
            <span className={styles.trashNote} data-platform-app-paused={app.paused}>
              {app.paused === "revoked" ? app.revoked ? t("apps.platform.pausedRevoked", { reason: app.revoked }) : t("apps.platform.pausedSinceRevoked")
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
          <AppSelect value={app.paused ? "stopped" : "active"} disabled={held || app.paused === "revoked" && Boolean(app.revoked)}
            aria-label={t("apps.statusLabel", { name: app.name })}
            menuWidth={280} menuAlign="end" data-platform-app-status
            onChange={(event) => void change(app, "pause", { paused: event.target.value === "stopped" })}>
            <option value="active" data-description={t("apps.statusHint.active")}>{t("apps.status.active")}</option>
            <option value="stopped" data-description={t("apps.platform.stoppedHint")}>{t("apps.status.stopped")}</option>
          </AppSelect>
          <AppRowMenu label={t("apps.rowMenu", { name: app.name })} disabled={held} items={[
            ...(app.paused ? [] : [{ key: "open", label: t("apps.openApp"), data: "data-platform-app-open", onSelect: () => openServiceAddress(`/a/${app.slug}/`) }]),
            { key: "calls", label: t("apps.platform.calls"), data: "data-platform-app-calls", onSelect: () => setCallsOf(app) },
            ...(reaches(app) ? [{ key: "network", label: t("apps.platform.network"), data: "data-platform-app-network-open", onSelect: () => setNetworkOf(app) }] : []),
            { key: "remove", label: t("apps.remove"), data: "data-platform-app-remove", danger: true, onSelect: () => onRemove(app) },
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
          {app.events?.length ? (
            <>
              <span className={own.title}>{t("apps.jobs.events")}</span>
              <span data-platform-app-events>
                <button type="button" className={styles.inlineLink} onClick={() => setNetworkOf(app)}>
                  {[...new Set(app.events.flatMap((event) => event.types))].map((type) => appEventLabel(type, t)).join(" · ")}
                </button>
              </span>
            </>
          ) : null}
          {app.inPages ? <span className={own.pages} data-platform-app-in-pages>{t("apps.platform.offInPages")}</span> : null}
        </div>
      </div>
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
