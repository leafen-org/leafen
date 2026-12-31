import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import { AppSelect } from "@/components/AppSelect";
import { announceAppsChanged, keptAppsList, useAppsListReading } from "@/lib/appsChangedEvents";
import { displayDate } from "@/lib/displayDate";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { openServicePlace } from "@/components/auth/commonSignIn";
import { AppSampleMark } from "@/components/appMarket/AppSampleMark";
import { appMaker, makerText } from "./administratorAppsApi";
import { AppRowIcon } from "./AppRowIcon";
import { AppRowMenu } from "./AppRowMenu";
import { administratorUserStyles as rowStyles } from "./administratorUserManagementStyles";
import { PlatformAppCallsDialog } from "./PlatformAppCallsDialog";
import { PlatformAppExportDialog } from "./PlatformAppExportDialog";
import { PlatformAppRoomsDialog } from "./PlatformAppRoomsDialog";
import { PlatformAppDoors } from "./PlatformAppDoors";
import { PlatformAppGroupsDialog } from "./PlatformAppGroupsDialog";
import { PlatformAppDoesDialog } from "./PlatformAppDoesDialog";
import { PlatformAppEmbedDialog } from "./PlatformAppEmbedDialog";
import { PlatformAppGuestActs } from "./PlatformAppGuestActs";
import { PlatformAppNetworkDialog } from "./PlatformAppNetworkDialog";
import { appEventLabel } from "./appPermissionWords";
import { platformSourceText } from "./appInstallWords";
import { runFailure } from "./appRunWords";
import { PlatformAppLinks } from "./PlatformAppLinks";
import { outsideHost } from "./outsideAddress";
import { PlatformAppManagers } from "./PlatformAppManagers";
import { TakeLinkPart } from "@/components/take/TakeLinkPart";
import { platformUseText } from "./PlatformAppUses";
import { chosenText, PlatformAppPeopleDialog } from "./PlatformAppWho";
import { newerVersionOf, tooNewVersionOf } from "@/components/manageApps/managedAppsModel";
import { platformRefusalText } from "./platformRefusals";
import { asksAgainText } from "./platformAsksAgain";
import { selfUpdateText, tooNewText } from "./selfUpdateWords";
import { ReadFailed } from "@/components/ReadFailed";
import { changePlatformApp, keepPlatformChange, reaches, readServerPlatformApps, SERVER_PLATFORM_APPS as LIST, setPlatformGuests, type PlatformApp, type PlatformGuestsSaid,
  type PlatformOverview } from "./platformAppsApi";
import pageStyles from "./AdministratorSettingsPage.module.css";
import styles from "./AdministratorApps.module.css";
import own from "./PlatformAppRows.module.css";
import reviewStyles from "./PlatformAppReview.module.css";
import { listed as inList } from "@/lib/sentenceGap";
import { ownWords } from "@/lib/textDirection";

type Audience = "everyone" | "guests" | "groups";
const audienceOf = (app: PlatformApp): Audience => app.who ? (app.who.of === "some" ? "groups" : app.who.of) : app.audience?.length ? "groups" : app.guests ? "guests" : "everyone";

/**
 * Where an app reaches outside, in a line: its hosts, the private network
 * said, how many of its secrets, addresses and accounts wait to be given (none a part that is off alone uses), and what comes in to it —
 * its logins, webhooks and endpoints (those open to anyone said). "" for one
 * that only asks people for accounts of theirs: its menu has the window of them.
 */
function reachText(app: PlatformApp, t: (key: string, options?: Record<string, unknown>) => string) {
  const hosts = [...new Set([...(app.network ?? []).map((relay) => outsideHost(relay.url, relay.setting)),
    ...(app.sockets ?? []).map((socket) => socket.setting ?? socket.url.replace(/^[a-z]+:\/\//u, ""))])];
  const missing = new Set((app.network ?? []).flatMap((relay) => (relay.secrets ?? []).filter((secret) => (!secret.set && !secret.spare) || secret.unread).map((secret) => secret.name)));
  const unset = (app.settings ?? []).filter((setting) => !setting.value && !setting.lines?.length && !setting.idle).length;
  const without = (app.accounts ?? []).filter((account) => (!account.given || account.unread) && !account.idle).length;
  const opened = (app.endpoints ?? []).filter((endpoint) => endpoint.open).length;
  return [inList(hosts),
    ...(app.settings ?? []).filter((setting) => setting.lines?.length).map((setting) => t("apps.platform.addresses.count", { name: setting.name, count: setting.lines!.length })),
    ...(app.hookAddresses ? [t("apps.platform.rowHookAddresses", { count: app.hookAddresses.addresses.length })] : []),
    ...(app.web ? [t("apps.platform.rowWeb")] : []),
    ...(app.outsidePages?.length ? [t("apps.platform.rowOutside")] : []),
    ...([...(app.network ?? []), ...(app.sockets ?? [])].some((each) => each.privateNetwork) || app.settings?.some((setting) => setting.lines?.some((line) => line.inside)) ? [t("apps.platform.privateNetwork")] : []),
    ...(missing.size ? [t("apps.platform.secretsMissing", { count: missing.size })] : []),
    ...(unset ? [t("apps.platform.settingsMissing", { count: unset })] : []),
    ...(without ? [t("apps.platform.accountsMissing", { count: without })] : []),
    ...(app.logins?.logins.length ? [t("apps.platform.rowLogins", { count: app.logins.logins.length })] : []),
    ...(app.hooks?.length ? [t("apps.platform.rowHooks", { count: app.hooks.length })] : []),
    ...(app.endpoints?.length ? [t("apps.platform.rowEndpoints", { count: app.endpoints.length })] : []),
    ...(opened ? [t("apps.platform.rowEndpointsOpen", { count: opened })] : [])].filter(Boolean).join(" · ");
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
 * guests too, or the people and company groups chosen), who manages it, what of it is off and
 * waits for the administrator, whether its people may make invite
 * links, where it reaches outside, and, for one that shows in pages, that an organization turns it off in its own; its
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
  const [exportOf, setExportOf] = useState<PlatformApp | null>(null);
  const [roomsOf, setRoomsOf] = useState<PlatformApp | null>(null);
  const [networkOf, setNetworkOf] = useState<PlatformApp | null>(null);
  const [doesOf, setDoesOf] = useState<PlatformApp | null>(null);
  const [embedding, setEmbedding] = useState(false);
  const [turn, setTurn] = useState(0);
  const adopt = useAppsListReading<PlatformOverview | null>(session, LIST, readServerPlatformApps, (read) => { setOverview(read); setUnread(""); },
    (failure) => setUnread(settingsErrorMessage(failure, t("apps.platform.readFailed"))), turn);
  // Pressed to read again, the line that said why goes until the answer.
  useEffect(() => setUnread(""), [turn]);

  // A change shows in its row, and in every screen that lists the app, once the platform took it, and the list is read
  // again; a refusal is thrown for who asked to say.
  async function save(app: { id: string }, kind: Parameters<typeof changePlatformApp>[1], body: Record<string, unknown>, shown: Record<string, unknown> = {}) {
    await changePlatformApp(session, kind, { app: app.id, ...body });
    keepPlatformChange(session, kind, app.id, { ...body, ...shown });
    announceAppsChanged();
  }

  // One refused is said where the list's are.
  async function change(app: { id: string }, kind: Parameters<typeof changePlatformApp>[1], body: Record<string, unknown>, shown?: Record<string, unknown>) {
    setChanging(app.id);
    try {
      await save(app, kind, body, shown);
    } catch (failure) {
      onFailed(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setChanging("");
    }
  }

  function audience(app: PlatformApp, value: Audience) {
    if (value === "groups") setChoosing(app);
    else void change(app, "audience", { everyone: true, guests: value === "guests" }, app.who ? { who: { of: value } } : {});
  }

  // Said where it is set, in the app's own line: people look for it by its name, whatever else the app reaches.
  async function letInviteLinks(app: PlatformApp, said: PlatformGuestsSaid) {
    setChanging(app.id);
    try {
      const { address } = await setPlatformGuests(session, app.id, said);
      took(app, { guestsOn: said !== "off", addressOn: address, addressShut: false });
      announceAppsChanged();
    } catch (failure) {
      onFailed(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setChanging("");
    }
  }

  // What the platform took of an app, in the list every screen holds.
  function took(app: { id: string }, changed: Partial<PlatformApp>) {
    const list = keptAppsList<PlatformOverview | null>(session, LIST);
    if (list) adopt({ ...list, apps: list.apps.map((each) => each.id === app.id ? { ...each, ...changed } : each) });
  }

  const failed = unread ? <ReadFailed message={unread} onRetry={() => setTurn((value) => value + 1)} /> : null;
  if (!overview) return failed ?? <p className={own.gone} role="status">{t("apps.loading")}</p>;
  const groups = overview.groups;
  const app = overview.apps.find((each) => each.slug === slug);
  if (!app) return <>{failed}<p className={own.gone} data-platform-app-gone>{t("apps.platform.gone")}</p></>;
  const entry = catalog.find((each) => each.kind === "service-app" && each.slug === app.slug);
  const newer = newerVersionOf(app, catalog);
  const tooNew = tooNewVersionOf(app, catalog);
  const held = busy || changing === app.id;
  const facts = [t("apps.kind.service-app"), t("apps.version", { version: app.version }),
    ...(app.developer ? [makerText(appMaker(app.developer, { claimed: app.developerClaimed }, i18n.language), t)] : []),
    t(app.signedBy ? "apps.platform.signed" : "apps.platform.unsigned"),
    ...[platformSourceText(app.source, t)].filter(Boolean),
    ...(app.source?.reviewed ? [] : [t("apps.market.detail.notReviewed")])];
  const { who } = app;
  const chosenGroups = ((who ? who.groups : app.audience) ?? []).map((id) => groups.find((group) => group.ID === id)?.Name ?? "").filter(Boolean);
  const chosenOnes = who ? chosenText(who.people ?? [], chosenGroups, t) : "";
  const chosen = who ? chosenOnes && t("apps.platform.whoSomeNamed", { names: chosenOnes }) : chosenGroups.length ? t("apps.platform.someGroupsNamed", { names: inList(chosenGroups) }) : "";
  // What was read stands, as a change the platform took left it; a reading after it that failed is said above it.
  return (
    <>
      {failed}
      <div className={styles.appRow} data-platform-app={app.slug} data-status={app.paused ? "stopped" : "active"}
        data-platform-app-reviewed={app.source?.reviewed ? "true" : "false"}>
        <AppRowIcon className={rowStyles.memberAvatar} name={app.name} iconUrl={app.icon ?? entry?.iconUrl} />
        <span className={rowStyles.memberText}>
          {entry?.example ? <span className={own.nameLine}><strong {...ownWords()}>{app.name}</strong><AppSampleMark /></span> : <strong {...ownWords()}>{app.name}</strong>}
          <span>{facts.join(" · ")}</span>
          {app.paused ? (
            <span className={styles.trashNote} data-platform-app-paused={app.paused}>
              {app.paused === "revoked" ? app.revoked ? t("apps.platform.pausedRevoked", { reason: app.revoked }) : t("apps.platform.pausedSinceRevoked")
                : t(app.paused === "refusals" ? "apps.platform.pausedForRefusals" : "apps.platform.pausedByYou")}
            </span>
          ) : null}
          {newer && selfUpdateText(newer, t) ? (
            <span className={styles.trashNote} data-platform-app-self-update={newer.selfUpdate}>
              {t("apps.updateLine", { version: newer.version, line: selfUpdateText(newer, t) })}
            </span>
          ) : null}
          {tooNew ? <span className={styles.trashNote} data-platform-app-needs-leafen={tooNew.minLeafen}>{tooNewText(tooNew, t)}</span> : null}
          {app.problem ? <span className={styles.trashNote}>{t(app.dataAhead ? "apps.platform.dataAhead" : "apps.platform.unavailable")}</span> : null}
          {app.failed ? <span className={styles.runError}>{t("apps.platform.failedRun", { name: app.failed.name, date: displayDate(app.failed.at) })}</span> : null}
          {(app.trouble ?? []).map((each) => (
            <span key={each.name} className={styles.trashNote}>{t("apps.platform.trouble", { name: each.name, skipped: each.skipped, failed: each.failed })}</span>
          ))}
          {app.longRunWaits ? <span className={styles.trashNote} data-platform-app-long-run-waits={app.longRunWaits}>{t("apps.platform.longRunWaits", { count: app.longRunWaits })}</span> : null}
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
            ...(app.paused ? [] : [{ key: "open", label: t("apps.openApp"), data: "data-platform-app-open", onSelect: () => openServicePlace(`/a/${app.slug}/`, false) }]),
            { key: "calls", label: t("apps.platform.calls"), data: "data-platform-app-calls", onSelect: () => setCallsOf(app) },
            ...(app.keepsRooms ? [{ key: "rooms", label: t("apps.platform.rooms.title"), data: "data-platform-app-rooms-open", onSelect: () => setRoomsOf(app) }] : []),
            ...(reaches(app) ? [{ key: "network", label: t("apps.platform.network"), data: "data-platform-app-network-open", onSelect: () => setNetworkOf(app) }] : []),
            ...(app.takesOut ? [{ key: "export", label: t("apps.platform.export.menu"), data: "data-platform-app-export", onSelect: () => setExportOf(app) }] : []),
            { key: "remove", label: t("apps.remove"), data: "data-platform-app-remove", danger: true, onSelect: () => onRemove(app) },
          ]} />
        </span>
        <div className={own.reach}>
          <span className={own.title}>{t("apps.platform.usesShort")}</span>
          <span data-platform-app-uses>{app.uses.some((use) => !use.app) ? app.uses.filter((use) => !use.app).map((use) => platformUseText(use, t)).join(" · ")
            : t(reaches(app) || app.links?.length ? "apps.platform.usesNoService" : "apps.platform.usesNothing")}
            {overview.tellsAsked ? <>{" "}<button type="button" className={styles.inlineLink} data-platform-app-does-open onClick={() => setDoesOf(app)}>{t("apps.platform.doesAll")}</button></> : null}</span>
          {app.links?.length ? (
            <>
              <span className={own.title}>{t("apps.platform.links.short")}</span>
              <span><PlatformAppLinks session={session} app={app} disabled={held} onChanged={announceAppsChanged} /></span>
            </>
          ) : null}
          <span className={own.title}>{t("apps.users")}</span>
          <span>
            <AppSelect value={audienceOf(app)} disabled={held} aria-label={t("apps.platform.audienceLabel", { name: app.name })} look="value"
              menuWidth={300} data-platform-app-audience onChange={(event) => audience(app, event.target.value as Audience)}>
              <option value="everyone">{t("apps.platform.everyone")}</option>
              <option value="guests">{t("apps.platform.everyoneAndGuests")}</option>
              {who ? <option value="groups">{chosen || t("apps.platform.whoSome")}</option> : (
                <option value="groups" disabled={!groups.length} data-description={groups.length ? undefined : t("apps.platform.noGroups")}>{chosen || t("apps.platform.someGroups")}</option>
              )}
            </AppSelect>
            {/* Those chosen are changed here: choosing the same line of the menu again says nothing. */}
            {audienceOf(app) === "groups" ? (
              <>{" "}<button type="button" className={styles.inlineLink} disabled={held} data-platform-app-audience-change onClick={() => setChoosing(app)}>{t("apps.platform.whoChange")}</button></>
            ) : null}
          </span>
          {who?.nobody ? <span className={`${own.pages} ${styles.runError}`} role="note" data-platform-app-nobody>{t("apps.platform.whoNobody")}</span> : null}
          {app.managers ? (
            <>
              <span className={own.title}>{t("apps.platform.managers.title")}</span>
              <span>
                <PlatformAppManagers session={session} app={{ ...app, managers: app.managers }} disabled={held}
                  onChanged={(managers) => { took(app, { managers }); announceAppsChanged(); }} />
              </span>
            </>
          ) : null}
          {app.doors?.length ? (
            <>
              <span className={`${own.title} ${reviewStyles.top}`}>{t("apps.platform.doors")}</span>
              <span><PlatformAppDoors session={session} app={app} disabled={held} onChanged={announceAppsChanged} /></span>
            </>
          ) : null}
          {app.takesGuests ? (
            <>
              <span className={own.title}>{t("apps.platform.inviteLinks")}</span>
              <span>
                <AppSelect value={app.addressOn ? "address" : app.guestsOn ? "on" : "off"} disabled={held} aria-label={t("apps.platform.inviteLinksLabel", { name: app.name })} look="value"
                  menuWidth={300} data-platform-app-guests onChange={(event) => void letInviteLinks(app, event.target.value as PlatformGuestsSaid)}>
                  {app.byAddress ? <option value="address" data-description={t("apps.platform.inviteLinksAddressHint")}>{t("apps.platform.inviteLinksAddress")}</option> : null}
                  <option value="on" data-description={t("apps.platform.inviteLinksOnHint")}>{t("apps.platform.inviteLinksOn")}</option>
                  <option value="off" data-description={t("apps.platform.inviteLinksOffHint")}>{t("apps.platform.inviteLinksOff")}</option>
                </AppSelect>
              </span>
              {overview.guestsBlocked ? <span className={own.pages} data-platform-app-guests-blocked>{t("apps.platform.guestLinksBlocked")}</span>
                : app.addressOn ? <span className={own.pages} data-platform-app-address="open">{t("apps.platform.inviteLinksAddressOpen")}</span>
                  // Given to some alone since, its address is shut till they say it is open all the same.
                  : app.byAddress && app.guestsOn && audienceOf(app) === "groups"
                    ? <span className={own.pages} data-platform-app-address="shut">{t(app.addressShut ? "apps.platform.inviteLinksAddressShut" : "apps.platform.inviteLinksAddressGroups")}</span>
                    : !app.guestsOn && app.guestsAskAgain ? <span className={own.pages} data-platform-asks-again={app.guestsAskAgain}>{asksAgainText("let", app.guestsAskAgain, t)}</span> : null}
              {app.embed ? (
                <>
                  <span className={own.title}>{t("apps.platform.embed.title")}</span>
                  <span data-platform-app-embeds>
                    <button type="button" className={`${styles.inlineLink} ${own.value}`} disabled={held} onClick={() => setEmbedding(true)}>
                      {app.embed.sites.length ? app.embed.sites.map((site) => site.slice("https://".length)).join(" · ") : t("apps.platform.embed.none")}
                    </button>
                  </span>
                </>
              ) : null}
              <PlatformAppGuestActs app={app} contact={overview.mail?.contact || overview.mail?.contactName || ""} />
            </>
          ) : null}
          {reachText(app, t) ? (
            <>
              <span className={own.title}>{t("apps.platform.networkShort")}</span>
              <span data-platform-app-reach>
                <button type="button" className={`${styles.inlineLink} ${own.value}`} onClick={() => setNetworkOf(app)}>{reachText(app, t)}</button>
              </span>
            </>
          ) : null}
          {app.events?.length ? (
            <>
              <span className={own.title}>{t("apps.jobs.events")}</span>
              <span data-platform-app-events>
                <button type="button" className={`${styles.inlineLink} ${own.value}`} onClick={() => setNetworkOf(app)}>
                  {[...new Set(app.events.flatMap((event) => event.types))].map((type) => appEventLabel(type, t)).join(" · ")}
                </button>
              </span>
            </>
          ) : null}
          {app.workHeld && app.schedules?.length ? (
            <>
              <span className={own.title}>{t("apps.platform.workTitle")}</span>
              <span data-platform-app-work-held>{t("apps.platform.workHeld")}</span>
            </>
          ) : null}
          {app.later?.length ? (
            <>
              <span className={own.title}>{t("apps.platform.laterTitle")}</span>
              <span className={own.later} data-platform-app-later>
                {app.later.map((each) => (
                  <span key={each.action} data-platform-app-later-action={each.action}>
                    <span {...ownWords()}>{each.name}</span>
                    <span className={own.title}>{[each.waiting || !each.held ? each.waiting ? t("apps.platform.laterWaiting", { count: each.waiting }) : t("apps.platform.laterNone") : "",
                      each.held ? t("apps.platform.laterHeld", { count: each.held }) : "",
                      each.missed ? t("apps.platform.laterMissed", { count: each.missed }) : ""].filter(Boolean).join(" · ")}</span>
                    {each.failed ? <span className={styles.runError}>{t("apps.platform.laterFailed", { count: each.failed, reason: runFailure(each.lastError ?? "", t) })}</span> : null}
                  </span>
                ))}
              </span>
            </>
          ) : null}
          {app.inPages ? <span className={own.pages} data-platform-app-in-pages>{t("apps.platform.offInPages")}</span> : null}
          <div className={own.take}><TakeLinkPart place="settings" things={[{ kind: "apps.app", id: app.slug }]} /></div>
        </div>
      </div>
      {choosing?.who ? (
        <PlatformAppPeopleDialog session={session} name={choosing.name} people={choosing.who.people ?? []} groups={choosing.who.groups ?? []} known={groups} onClose={() => setChoosing(null)}
          onSave={async (picked) => {
            const chosen = { people: picked.people.map((person) => person.userId), groups: picked.groups.map((group) => group.ID) };
            await changePlatformApp(session, "audience", { app: choosing.id, ...chosen });
            keepPlatformChange(session, "audience", choosing.id, { groups: chosen.groups, who: { of: "some", people: picked.people, groups: chosen.groups } });
            announceAppsChanged();
            setChoosing(null);
          }} />
      ) : choosing ? (
        <PlatformAppGroupsDialog name={choosing.name} groups={groups} chosen={choosing.audience ?? []} onClose={() => setChoosing(null)}
          onSave={async (picked) => {
            await save(choosing, "audience", { groups: picked });
            setChoosing(null);
          }} />
      ) : null}
      {callsOf ? <PlatformAppCallsDialog session={session} app={callsOf} onClose={() => setCallsOf(null)} /> : null}
      {exportOf ? <PlatformAppExportDialog session={session} app={exportOf} onClose={() => setExportOf(null)} /> : null}
      {embedding && app.embed ? (
        <PlatformAppEmbedDialog session={session} app={app} embed={app.embed} onClose={() => setEmbedding(false)}
          onChanged={(embed) => { took(app, { embed }); announceAppsChanged(); }} />
      ) : null}
      {doesOf ? <PlatformAppDoesDialog session={session} app={doesOf} onClose={() => setDoesOf(null)} /> : null}
      {roomsOf ? <PlatformAppRoomsDialog session={session} app={roomsOf} onClose={() => setRoomsOf(null)} /> : null}
      {networkOf ? (
        <PlatformAppNetworkDialog session={session} app={networkOf} now={app} onClose={() => setNetworkOf(null)} onChanged={(changed) => took(networkOf, changed)} />
      ) : null}
    </>
  );
}
