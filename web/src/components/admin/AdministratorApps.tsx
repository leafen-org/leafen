import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type {
  AppCatalogEntry, AppGrant, AppInstall, AppPackageReview, AppPermission, AppPlatformSettings, AppRemovalPreview,
  AppTenancy,
} from "@/appPlatformWire.generated";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { confirmAction } from "../ConfirmActionDialog";
import {
  appMaker,
  appText,
  installAppPackage,
  listInstalledApps,
  makerText,
  readAppRemoval,
  removeInstalledApp,
  restoreInstalledApp,
  setInstalledAppGrants,
  setInstalledAppStatus,
  updateAppPlatformSettings,
  fetchCatalogApp, listAppCatalogs, uploadAppPackage,
} from "./administratorAppsApi";
import { AppGrantPeopleDialog } from "./AppGrantPeopleDialog";
import { AppReach } from "./AppReach";
import { AppPackageReviewDialog } from "./AppPackageReviewDialog";
import { installedLine } from "./appInstallWords";
import { appPackageRefusal } from "./appPackageRefusal";
import { AppRemovalDialog } from "./AppRemovalDialog";
import { AppRowIcon } from "./AppRowIcon";
import { AppDataFailureNotes } from "./AppDataFailureNotes";
import { AppMarket } from "@/components/appMarket/AppMarket";
import { AdministratorAppPolicies } from "./AdministratorAppPolicies";
import { selfUpdateText, tooNewText, versionTooNew } from "./selfUpdateWords";
import { useOptionalProductToast } from "@/lib/productToast";
import { AppGuestsDialog } from "./AppGuestsDialog";
import { AdministratorAppsListEnd } from "./AdministratorAppsListEnd";
// The lines the secrets window fills: secrets, sign-ins, hooks, set addresses, people's own accounts.
const SECRET_KINDS = ["secret", "outsideSignIn", "webhook", "settingSocket", "personCredential"];
import { AppJobsDialog } from "./AppJobsDialog";
import { useAppInstallLink } from "./useAppInstallLink";
import { useAppPackageRead } from "./useAppPackageRead";
import { AppUsageDialog } from "./AppUsageDialog";
import { AppSecretsDialog } from "./AppSecretsDialog";
import pageStyles from "./AdministratorSettingsPage.module.css";
import styles from "./AdministratorApps.module.css";
import { administratorUserStyles as rowStyles } from "./administratorUserManagementStyles";
import { displayDate } from "@/lib/displayDate";
import { AppSelect } from "@/components/AppSelect";
import { AppRowMenu } from "./AppRowMenu";
import { AppPermissionsDialog } from "./AppPermissionsDialog";
import { useAppRowFile } from "./useAppRowFile";
import { formatFileSize } from "../database/files";
import { pushRoute } from "@/lib/router";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";
import { ownWords } from "@/lib/textDirection";
import { showInScreen } from "@/lib/scrollStartBeforePaint";

/**
 * The page plugins installed on the server, under the apps in "앱 관리" ›
 * "설치됨" (ManageApps), for its administrators: each with who made it, how
 * far it is trusted, whether it runs and whom it reaches (AppReach), its
 * secrets, and under them the server's rules for apps of both kinds
 * (AdministratorAppPolicies). "플러그인 추가" opens the market of the page
 * plugins over the screen (AppMarket), as an address asking for it does
 * (`market`) — an organization's settings browse it too, but a server's
 * administrator installs them, and may administer no organization; a link
 * naming a plugin's row lands on it.
 */
export function AdministratorApps({ session, appInstall, appRow, market: marketAsked = false, turn = 0 }: {
  session: Session;
  /** A catalog's plugin whose review opens, as a link names it ("<catalog>/<id>"). */
  appInstall?: string;
  /** A plugin whose row it comes to, by its id or slug. */
  appRow?: string;
  /** Opens on the market of the page plugins. */
  market?: boolean;
  /** Read again each time it changes: the lists of apps were, and plugins may have come to new versions. */
  turn?: number;
}) {
  const { t, i18n } = useTranslation("serverConsole");
  const [installs, setInstalls] = useState<AppInstall[]>([]);
  // "사용할 사람 정하기" on the apps page lands on its app's row, its "who can
  // use it" (a stopped app's state) taking the focus as after an install, once
  // the list has come in.
  const shownRow = useRef("");
  useEffect(() => {
    // The apps page names the app, an app's own address its slug.
    const shown = installs.find((install) => !install.removedAt && (install.appId === appRow || install.slug === appRow));
    if (!appRow || shownRow.current === appRow || !shown) return;
    shownRow.current = appRow;
    window.requestAnimationFrame(() => {
      const row = document.querySelector<HTMLElement>(`[data-app-install="${CSS.escape(shown.appId)}"]`);
      showInScreen(row, "center");
      // A stopped app is turned on first; another is given to people.
      const first = shown.status === "active" ? "[data-app-grant]" : "[data-app-status]";
      (row?.querySelector<HTMLElement>(`${first} button`) ?? row?.querySelector<HTMLElement>(first))?.focus({ preventScroll: true });
    });
  }, [appRow, installs]);
  const [tenancies, setTenancies] = useState<AppTenancy[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(""), [readFailed, setReadFailed] = useState(""); // a failed read of the list, said in its place
  const [review, setReview] = useState<AppPackageReview | null>(null);
  const [reviewError, setReviewError] = useState("");
  const [busy, setBusy] = useState(false);
  // A change says it was saved, or why not, wherever its control is on the
  // page (2026-10-16: changing the install policy or an app's state said
  // nothing, and a refusal showed under the whole list).
  const toast = useOptionalProductToast();
  const sayFailed = (failure: unknown) => {
    const message = settingsErrorMessage(failure, t("apps.changeFailed", { context: "plugin" }));
    setError(message);
    toast?.notify(message, "error");
  };
  const [removal, setRemoval] = useState<{ install: AppInstall; preview: AppRemovalPreview } | null>(null);
  const [removalError, setRemovalError] = useState("");
  const [settings, setSettings] = useState<AppPlatformSettings>({ strictNetwork: false });
  const [secretsFor, setSecretsFor] = useState<AppInstall | null>(null);
  const [jobsFor, setJobsFor] = useState<AppInstall | null>(null);
  const [usageFor, setUsageFor] = useState<AppInstall | null>(null);
  const [permissionsFor, setPermissionsFor] = useState<AppInstall | null>(null);
  const [guestsFor, setGuestsFor] = useState<AppInstall | null>(null);
  const [market, setMarket] = useState(marketAsked && !appRow);
  useEffect(() => { if (marketAsked) setMarket(!appRow); }, [appRow, marketAsked]);
  const reviewOpener = useRef<HTMLElement | null>(null);

  // A change saved while a reading of the list was on its way wins over it:
  // the list reread when installing changed the session came back after the
  // first "everyone" and unchecked it.
  const savedChanges = useRef(0);
  const [updates, setUpdates] = useState<AppCatalogEntry[]>([]);
  async function load() {
    setLoading(true);
    const changesBefore = savedChanges.current;
    try {
      const listed = await listInstalledApps(session);
      if (savedChanges.current === changesBefore) setInstalls(listed.installs);
      setTenancies(listed.tenancies);
      setSettings(listed.settings ?? { strictNetwork: false });
      setError(""); setReadFailed("");
      // A newer version shows on the app's row; only opening Browse apps said so.
      void listAppCatalogs(session).then((browse) => setUpdates(browse.apps.filter((app) => app.installedVersion && !app.revoked)), () => undefined);
    } catch (failure) {
      setReadFailed(settingsErrorMessage(failure, t("apps.readFailed", { context: "plugin" })));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void load();
    // The list reloads when the session changes, or on the word of who shows it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session, turn]);

  const replace = (next: AppInstall) => {
    savedChanges.current += 1;
    setInstalls((current) => {
      const found = current.some((install) => install.installId === next.installId);
      return found ? current.map((install) => (install.installId === next.installId ? next : install)) : [...current, next];
    });
  };

  // A package is read in the review's own window, which says what it is
  // reading from the press on and why it stopped if it did.
  const packages = useAppPackageRead<AppPackageReview>((next) => { setReviewError(""); setReview(next); });
  /** A catalog's app, read for its review: to install or update it. */
  function readCatalogApp(catalogId: string, appId: string, name?: Record<string, string>, version?: string) {
    setError("");
    setReviewError("");
    setFromFile(false);
    packages.read({ source: "catalog", name: name ? appText(name, i18n.language) : undefined, detail: version ? t("apps.version", { version }) : undefined },
      (signal) => fetchCatalogApp(session, catalogId, appId, signal), (failure) => appPackageRefusal(failure, t, t("apps.browse.fetchFailed")));
  }
  // A row's new version from its file, read for its review as a catalog's is; another plugin's file is said so, not reviewed.
  const [fromFile, setFromFile] = useState(false);
  const rowFile = useAppRowFile((install, file) => {
    setError("");
    setReviewError("");
    setFromFile(true);
    packages.read({ source: "file", name: file.name, detail: formatFileSize(file.size) }, async (signal) => {
      const read = await uploadAppPackage(session, file, signal);
      if (read.appId === install.appId) return read;
      throw new Error(t("apps.fileOfAnother", { name: appText(install.name, i18n.language), other: appText(read.name, i18n.language) }));
    }, (failure) => appPackageRefusal(failure, t, failure instanceof Error && !("code" in failure) ? failure.message : t("apps.uploadFailed"), "file"));
  });
  useAppInstallLink(appInstall, (catalogId, appId) => readCatalogApp(catalogId, appId));

  async function install(acceptDataRemovals: boolean, personCredentials?: boolean) {
    if (!review) return;
    setBusy(true);
    try {
      const installed = await installAppPackage(session, review, acceptDataRemovals, personCredentials);
      replace(installed);
      announceAppsChanged();
      setReview(null);
      toast?.notify(t(installedLine(review.installed ? review.installed.change || "update" : undefined), { context: "plugin", name: appText(installed.name, i18n.language),
        version: installed.version }), "success", { label: t("apps.openApp"), onClick: () => window.location.assign(pagesAddress(`/apps/${installed.slug}`)) });
      // What the app needs before it works — its secrets and the addresses the
      // administrator sets — right after installing; an update asks only for
      // what it newly needs (2026-10-16: every update opened the window again).
      const needs = (list: readonly AppPermission[]) => list.filter((permission) => SECRET_KINDS.includes(permission.kind))
        .map((permission) => `${permission.kind}\u0000${permission.detail}`);
      const had = new Set(review.installed ? needs(review.installed.permissions) : []);
      const setUp = needs(installed.permissions).some((need) => !had.has(need));
      // Its own row takes the focus, not the window's search. The window for
      // what it needs opens from there, so closing it comes back to the row
      // (2026-11-10: opened as the review closed, it went back to the
      // review's gone "설치", the focus nowhere).
      reviewOpener.current = null;
      const row = `[data-app-install="${CSS.escape(installed.appId)}"]`;
      window.requestAnimationFrame(() => {
        document.querySelector<HTMLElement>(`${row} button:not(:disabled)`)?.focus();
        if (setUp) setSecretsFor(installed);
      });
    } catch (failure) {
      setReviewError(appPackageRefusal(failure, t, t("apps.changeFailed", { context: "plugin" })));
    } finally {
      setBusy(false);
    }
  }

  async function change(action: () => Promise<AppInstall | void>, installId?: string, done?: string) {
    setBusy(true);
    setError("");
    try {
      const next = await action();
      if (next) replace(next);
      else if (installId) setInstalls((current) => current.filter((install) => install.installId !== installId));
      announceAppsChanged();
      // A change its row shows (the state's line, the people ticked) says
      // nothing more (2026-11-06, as a saved switch); one it doesn't, says so.
      if (done) toast?.notify(done, "success");
    } catch (failure) {
      sayFailed(failure);
    } finally {
      setBusy(false);
    }
  }

  // An app with data shows what goes with it and asks how; one without asks only to confirm.
  async function remove(install: AppInstall) {
    let preview: AppRemovalPreview;
    try {
      preview = await readAppRemoval(session, install.installId);
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("apps.changeFailed", { context: "plugin" })));
      return;
    }
    // A workspace the app made and nothing went into has nothing to decide about.
    if (preview.legalHold || preview.workspaces.some((workspace) => workspace.pages || workspace.databases || workspace.legalHold)) {
      setRemovalError("");
      setRemoval({ install, preview });
      return;
    }
    const name = appText(install.name, i18n.language);
    const confirmed = await confirmAction({
      message: t("apps.removeConfirmTitle", { context: "plugin", name }),
      detail: preview.workspaces.length ? t("apps.removeConfirmTrash", { count: preview.keepDays, days: preview.keepDays }) : t("apps.removeConfirmBody"), confirmLabel: t("apps.remove"), danger: true,
    });
    if (confirmed && preview.workspaces.length) await confirmRemoval("trash", install);
    else if (confirmed) await change(() => removeInstalledApp(session, install.installId), install.installId, t("apps.removedToast", { context: "plugin", name }));
  }

  async function confirmRemoval(mode: "trash" | "keep", target = removal?.install) {
    if (!target) return;
    const { appId } = target;
    const name = appText(target.name, i18n.language);
    setBusy(true);
    try {
      await removeInstalledApp(session, target.installId, mode);
      announceAppsChanged();
      setRemoval(null);
      toast?.notify(t(mode === "trash" ? "apps.trashedToast" : "apps.removedToast", { context: "plugin", name }), "success");
    } catch (failure) {
      setRemovalError(settingsErrorMessage(failure, t("apps.changeFailed", { context: "plugin" })));
    } finally {
      setBusy(false);
      // Focus goes to what the removal left: the row's way back.
      void Promise.resolve(load()).then(() => window.requestAnimationFrame(() => document.querySelector<HTMLElement>(
        `[data-app-install="${CSS.escape(appId)}"] [data-app-restore]`)?.focus()));
    }
  }

  function everyone(install: AppInstall, tenancy: AppTenancy, value: boolean) {
    const current = install.grants.find((grant) => grant.tenancyKey === tenancy.key);
    const named = { userIds: current?.userIds ?? [], groupIds: current?.groupIds ?? [] };
    const grant: AppGrant = { tenancyKey: tenancy.key, on: value || named.userIds.length + named.groupIds.length > 0, everyone: value, ...named };
    void change(() => setInstalledAppGrants(session, install.installId, [grant]));
  }

  async function saveSettings(next: AppPlatformSettings) {
    setBusy(true);
    setError("");
    try {
      // Its switch or choice already shows what was saved.
      setSettings(await updateAppPlatformSettings(session, next));
      // Who may add apps shows on /apps under this window.
      announceAppsChanged();
    } catch (failure) {
      sayFailed(failure);
    } finally {
      setBusy(false);
    }
  }


  const [choosing, setChoosing] = useState<{ install: AppInstall; tenancy: AppTenancy } | null>(null);
  // Back from the market the page reads its list again: an app installed there, or a catalog trusted there that revoked a version here.
  const closeMarket = () => { setMarket(false); void load(); };
  return (
    <section className={pageStyles.section} aria-label={t("apps.pluginsHeading")} data-administrator-apps>
      <div className={pageStyles.sectionHeader}>
        <div className={pageStyles.organizationMeta}>{t("apps.pluginsMeta")}</div>
        <div className={pageStyles.sectionActions}>
          <button type="button" className={`${pageStyles.secondaryButton} ${styles.headerButton}`} aria-haspopup="dialog" data-plugin-add
            onClick={() => setMarket(true)}>{t("apps.market.pluginsTitle")}</button>
        </div>
      </div>
      <div data-app-installed>
      <div className={rowStyles.memberList} aria-busy={loading}>
        {installs.map((install) => {
          const name = appText(install.name, i18n.language);
          // Only a version later than the one installed now, in Browse apps' words (one read before an update offered it again).
          const listed = updates.filter((app) => app.id === install.appId && app.installedVersion === install.version);
          const newer = listed.find((app) => app.installedChange === "update" && app.fits);
          const tooNew = listed.map(versionTooNew).find(Boolean);
          return (
            <div key={install.installId} className={styles.appRow} data-app-install={install.appId} data-status={install.status}>
              <AppRowIcon className={rowStyles.memberAvatar} name={name} iconUrl={install.iconUrl} />
              <span className={rowStyles.memberText}>
                <strong {...ownWords()}>{name}</strong>
                <span>{[t("apps.kind.page-plugin"), t("apps.version", { version: install.version }), ...(install.trust === "builtin" ? [] : [makerText(appMaker(install.developer.name, { claimed: install.developer.claimed }, i18n.language), t)]),
                  t(`apps.trust.${install.trust}`),
                  // A catalog's version is reviewed by Leafen only from the official catalog (Browse apps' words for its catalog).
                  ...(install.trust === "catalog" && updates.find((app) => app.id === install.appId)?.catalogKind === "partner"
                    ? [t("apps.market.detail.notReviewed")] : [])].join(" · ")}</span>
                {newer && !install.removedAt && selfUpdateText(newer, t) ? (
                  <span className={styles.trashNote} data-app-self-update={newer.selfUpdate}>
                    {t("apps.updateLine", { version: newer.version, line: selfUpdateText(newer, t) })}
                  </span>
                ) : null}
                {tooNew && !install.removedAt ? <span className={styles.trashNote} data-app-needs-leafen={tooNew.minLeafen}>{tooNewText(tooNew, t)}</span> : null}
                {install.pausedReason === "budget" ? (
                  <span className={styles.trashNote} data-app-paused="budget">{t("apps.pausedBudget")}</span>
                ) : null}
                <AppDataFailureNotes install={install} />
                {!install.removedAt && (install.status === "stopped" || install.status === "emergency") ? (
                  // One revoked before stays off with its new version until it is turned on here, as an app of the platform does.
                  install.pausedReason === "revoked" ? <span className={styles.trashNote} data-app-since-revoked>{t("apps.platform.pausedSinceRevoked")}</span>
                    : <span className={styles.trashNote} data-app-stopped-note>{t(`apps.statusNote.${install.status}`)}</span>
                ) : null}
                {install.status === "revoked" ? (
                  <span className={styles.trashNote} data-app-revoked>{t("apps.revokedNote", { reason: install.revokedReason || "—" })}</span>
                ) : null}
                {install.removedAt ? (
                  <span className={styles.trashNote} data-app-trashed>{t("apps.trashed", {
                    date: displayDate(install.purgeAt ?? 0) })}</span>
                ) : null}
              </span>
              {install.removedAt ? (
                <span className={styles.appControls}>
                  <button type="button" className={pageStyles.secondaryButton} disabled={busy} data-app-restore
                    onClick={() => void change(() => restoreInstalledApp(session, install.installId), undefined, t("apps.restoredToast", { name }))}>{t("apps.restore")}</button>
                </span>
              ) : (
              <span className={styles.appControls}>
                {newer ? (
                  <button type="button" className={pageStyles.secondaryButton} disabled={busy} data-app-update={newer.version}
                    title={t("apps.updateTo", { version: newer.version })} onClick={() => readCatalogApp(newer.catalogId, newer.id, newer.name, newer.version)}>{t("apps.browse.action.update", { version: install.version })}</button>
                ) : null}
                <AppSelect value={install.status === "revoked" ? "stopped" : install.status} disabled={busy || install.status === "revoked"}
                  aria-label={t("apps.statusLabel", { name })} menuWidth={280} menuAlign="end" data-app-status
                  onChange={(event) => void change(() => setInstalledAppStatus(session, install.installId,
                    event.target.value as "active" | "stopped" | "emergency"))}>
                  <option value="active" data-description={t("apps.statusHint.active", { context: "plugin" })}>{t("apps.status.active")}</option>
                  <option value="stopped" data-description={t("apps.statusHint.stopped")}>{t("apps.status.stopped")}</option>
                  <option value="emergency" data-description={t("apps.statusHint.emergency")}>{t("apps.status.emergency")}</option>
                </AppSelect>
                {install.permissions.some((permission) => ["secret", "outsideSignIn", "webhook", "settingSocket", "personCredential"].includes(permission.kind)) ? (
                  <button type="button" className={pageStyles.secondaryButton} disabled={busy} data-app-secrets-open
                    onClick={() => setSecretsFor(install)}>{t("apps.settings.open")}</button>
                ) : null}
                <AppRowMenu label={t("apps.rowMenu", { name })} disabled={busy} items={[
                  ...(install.status === "active"
                    ? [{ key: "open", label: t("apps.openApp"), data: "data-app-open", onSelect: () => window.location.assign(pagesAddress(`/apps/${install.slug}`)) }] : []),
                  { key: "file", label: t("apps.updateFromFile"), data: "data-app-update-file", onSelect: () => rowFile.choose(install) },
                  { key: "permissions", label: t("apps.permissions.open"), data: "data-app-permissions-open", onSelect: () => setPermissionsFor(install) },
                  { key: "jobs", label: t("apps.jobs.open"), data: "data-app-jobs-open", onSelect: () => setJobsFor(install) },
                  { key: "usage", label: t("apps.usage.open"), data: "data-app-usage-open", onSelect: () => setUsageFor(install) },
                  ...(install.permissions.some((permission) => permission.kind === "guests")
                    ? [{ key: "guests", label: t("apps.guests.open"), data: "data-app-guests-open", onSelect: () => setGuestsFor(install) }] : []),
                  { key: "remove", label: t("apps.remove"), data: "data-app-remove", danger: true, onSelect: () => void remove(install) },
                ]} />
              </span>
              )}
              <AppReach install={install} tenancies={tenancies} busy={busy} onEveryone={(tenancy, value) => everyone(install, tenancy, value)}
                onChoose={(tenancy) => setChoosing({ install, tenancy })} />
            </div>
          );
        })}
      </div>
      <AdministratorAppsListEnd readFailed={readFailed} loading={loading} onReadAgain={() => { setReadFailed(""); void load(); }}
        empty={!installs.length} error={error} />
      <AdministratorAppPolicies session={session} settings={settings} tenancies={tenancies} busy={busy} loading={loading}
        hidden={(loading || Boolean(readFailed)) && !installs.length} saveSettings={(next) => void saveSettings(next)} setTenancies={setTenancies}
        />
      </div>
      {choosing ? (
        <AppGrantPeopleDialog session={session} current={choosing.install.grants.find((grant) => grant.tenancyKey === choosing.tenancy.key)} tenancy={choosing.tenancy}
          name={appText(choosing.install.name, i18n.language)} onClose={() => setChoosing(null)} onSave={async (grant) => {
            replace(await setInstalledAppGrants(session, choosing.install.installId, [grant])); announceAppsChanged(); setChoosing(null); }} />
      ) : null}
      {removal ? (
        <AppRemovalDialog session={session} name={appText(removal.install.name, i18n.language)} preview={removal.preview} busy={busy}
          error={removalError} onRemove={(mode) => void confirmRemoval(mode)} onClose={() => setRemoval(null)} />
      ) : null}
      {permissionsFor ? (
        <AppPermissionsDialog install={permissionsFor} name={appText(permissionsFor.name, i18n.language)} onClose={() => setPermissionsFor(null)} />
      ) : null}
      {rowFile.input}
      {usageFor ? (
        <AppUsageDialog session={session} installId={usageFor.installId} name={appText(usageFor.name, i18n.language)} slug={usageFor.slug}
          onClose={() => setUsageFor(null)} />
      ) : null}
      {jobsFor ? (
        <AppJobsDialog session={session} installId={jobsFor.installId} name={appText(jobsFor.name, i18n.language)}
          onClose={() => setJobsFor(null)} />
      ) : null}
      {guestsFor ? (
        <AppGuestsDialog session={session} installId={guestsFor.installId} name={appText(guestsFor.name, i18n.language)}
          onClose={() => setGuestsFor(null)} />
      ) : null}
      {secretsFor ? (
        <AppSecretsDialog session={session} installId={secretsFor.installId} name={appText(secretsFor.name, i18n.language)} tenancies={tenancies}
          onClose={() => setSecretsFor(null)} />
      ) : null}
      {review || packages.reading ? (
        <AppPackageReviewDialog review={review} reading={packages.reading} busy={busy}
          inTrash={Boolean(review) && installs.some((install) => install.appId === review?.appId && Boolean(install.removedAt))} error={reviewError}
          onInstall={(acceptDataRemovals, personCredentials) => void install(acceptDataRemovals, personCredentials)}
          // Another file is chosen from the file window; a catalog's app is read again.
          onReadAgain={fromFile ? rowFile.again : packages.again}
          returnFocusRef={reviewOpener} onClose={() => { packages.stop(); setReview(null); }} />
      ) : null}
      {market ? <AppMarket session={session} kind="page-plugin" back={t("apps.title")} onClose={closeMarket} open={pushRoute} onInstalledApps={() => undefined} /> : null}
    </section>
  );
}
