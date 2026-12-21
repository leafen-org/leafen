import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { X } from "@/icons/leafen";
import { desktopUpdater, type DesktopUpdaterState } from "@/lib/desktopUpdater";
import { packagedWindows } from "@/lib/desktopMenuCommands";
import { isComputerApp } from "@/lib/packagedOrigins";
import { closeServerNewerBand, updateAppForServer, useServerNewerThanApp } from "@/lib/serverNewerThanApp";
import type { Session } from "@/types";
import styles from "../admin/BackupFailureNotice.module.css";

/** A newer version, fetched, checked and ready to switch to. */
type Version = { version: string; security: boolean };
type RolledBack = { version: string };
/**
 * A newer version the app can't switch to where it runs: a Mac app from its
 * disk image or a translocated copy ("read-only"), the Windows program from
 * inside its zip ("zip"), or either in a folder this user can't change
 * ("locked"); or the Linux app, whose person installs each version themselves
 * ("by-hand").
 */
type Unswitchable = Version & { place: "read-only" | "zip" | "locked" | "by-hand" };

/** A security release the app's own server found (its daily check), which the app's band speaks for. */
export type OwnServerSecurityRelease = { version: string };

async function callUpdater<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await import("@wailsio/runtime");
  return Call.ByName(`main.Updater.${method}`, ...args) as Promise<T>;
}

/**
 * The desktop app's band about its own update — the Mac app's and the
 * Windows zip's, which update themselves: a newer version fetched and checked
 * says a restart switches to it, a security one more plainly, and the band
 * goes when updating is turned off; a version that didn't come up and was
 * rolled back says so once. An app that can't switch versions where it runs
 * (a Mac app opened from its disk image, the Windows program run from inside
 * its zip, or either in a folder its user can't change) fetches nothing and
 * says so instead, until closed for this run: move it to Applications, unzip
 * it, or take the new version from its download page — as the Linux app's
 * person always does, whose app only says one is out. Nothing shows in a
 * browser or on a phone.
 *
 * On the app's own server a security release that server found is this
 * band's to say, in place of the server's band (useProductTopNotice), with a
 * button that does what this install can: the app downloads it now and then
 * offers the restart, a store's app opens its page in the store, which
 * updates it once it has the version — so the band never asks for an update
 * the store can't give yet — and an app whose updating is off opens the
 * update settings, where its switch is. `urgent` says the band is about a
 * security release, which comes before the bands that only advise.
 *
 * Signed in to a server that runs a newer Leafen than the app, whose
 * addresses and answers the app's screens may not know yet, the band says so
 * plainly, with a button that updates the app in place, until closed while the
 * window is open (lib/serverNewerThanApp.ts).
 */
export function useAppUpdateNotice(ownServerSecurity: OwnServerSecurityRelease | null, openUpdates: () => void,
  session: Session | null): { notice: ReactNode; urgent: boolean } {
  const { t } = useTranslation("app");
  const serverNewer = useServerNewerThanApp(session);
  const [updater, setUpdater] = useState<DesktopUpdaterState | null>(null);
  const [staged, setStaged] = useState<Version | null>(null);
  const [dismissed, setDismissed] = useState<string | null>(null);
  const [rolledBack, setRolledBack] = useState<RolledBack | null>(null);
  const [unswitchable, setUnswitchable] = useState<Unswitchable | null>(null);
  const [restarting, setRestarting] = useState(false);
  const [fetching, setFetching] = useState(false);

  // Only the desktop app updates: a browser loads its server's version, a
  // phone app comes from its store.
  useEffect(() => {
    if (!isComputerApp()) return undefined;
    let live = true;
    const stops: Array<() => void> = [];
    const follow = <T extends Version>(event: string, set: (value: T | null) => void) => {
      void import("@wailsio/runtime").then(({ Events }) => {
        if (!live) return;
        stops.push(Events.On(event, (said: { data: unknown }) => {
          const value = (Array.isArray(said.data) ? said.data[0] : said.data) as T | null;
          set(value?.version ? value : null);
        }));
      }, () => undefined);
    };
    void desktopUpdater.state().then((state) => {
      if (!live) return;
      setUpdater(state);
      // A store's app has nothing of its own to fetch, keep or say.
      if (state.store) return;
      void callUpdater<Version | null>("Staged").then((value) => { if (live && value?.version) setStaged(value); }, () => undefined);
      void callUpdater<Unswitchable | null>("Unswitchable").then((value) => { if (live && value?.version) setUnswitchable(value); }, () => undefined);
      follow<Unswitchable>("leafen:update-unswitchable", setUnswitchable);
      const takeRolledBack = () => {
        void callUpdater<RolledBack | null>("TakeRolledBack").then((value) => { if (live && value?.version) setRolledBack(value); }, () => undefined);
      };
      takeRolledBack();
      // A ready version the app gave up on as it started (its switch
      // couldn't happen) goes, and the band says so at once.
      follow("leafen:update-staged", (value) => {
        setStaged(value);
        if (!value) takeRolledBack();
      });
    }, () => undefined);
    return () => { live = false; stops.forEach((stop) => stop()); };
  }, []);

  const dismiss = (version: string) => (
    <button type="button" className={styles.dismiss} onClick={() => setDismissed(version)}
      aria-label={t("appUpdate.dismiss")} title={t("appUpdate.dismiss")}>
      <X size="regular" aria-hidden="true" />
    </button>
  );

  if (rolledBack) {
    const text = t("appUpdate.rolledBack", { version: rolledBack.version });
    return { urgent: false, notice: (
      <div className={styles.suggestion} role="status" data-app-update-rolled-back>
        <span className={styles.text} title={text}>{text}</span>
        <button type="button" className={styles.dismiss} onClick={() => setRolledBack(null)}
          aria-label={t("appUpdate.dismiss")} title={t("appUpdate.dismiss")}>
          <X size="regular" aria-hidden="true" />
        </button>
      </div>
    ) };
  }
  if (unswitchable && unswitchable.version !== dismissed) {
    const byHand = unswitchable.place === "by-hand";
    const text = t(byHand ? (unswitchable.security ? "appUpdate.byHandSecurity" : "appUpdate.byHand")
      : unswitchable.place === "read-only" ? "appUpdate.moveToApplications"
      : unswitchable.place === "zip" ? "appUpdate.insideZip" : "appUpdate.folderLocked", { version: unswitchable.version });
    return { urgent: unswitchable.security, notice: (
      <div className={unswitchable.security ? styles.notice : styles.suggestion} role="status" data-app-update={`unswitchable-${unswitchable.place}`}>
        <span className={styles.text} title={text}>{text}</span>
        {(byHand || unswitchable.place === "locked") && (
          <button type="button" className={unswitchable.security ? styles.action : styles.suggestionAction}
            onClick={() => { void callUpdater("OpenDownload").catch(() => undefined); }}>
            {t("appUpdate.openDownload")}
          </button>
        )}
        {dismiss(unswitchable.version)}
      </div>
    ) };
  }
  if (staged) {
    const text = t(staged.security ? "appUpdate.securityReady" : "appUpdate.ready", { version: staged.version });
    return { urgent: staged.security, notice: (
      <div className={staged.security ? styles.notice : styles.suggestion} role="status" data-app-update={staged.security ? "security" : "ready"}>
        <span className={styles.text} title={text}>{text}</span>
        <button type="button" className={staged.security ? styles.action : styles.suggestionAction} disabled={restarting}
          onClick={() => { setRestarting(true); void callUpdater("RestartNow").catch(() => setRestarting(false)); }}>
          {t("appUpdate.restart")}
        </button>
      </div>
    ) };
  }
  if (!ownServerSecurity && serverNewer && !serverNewer.closed) {
    const store = packagedWindows() ? "Microsoft Store" : "App Store";
    const text = t(serverNewer.noneYet ? "appUpdate.serverNewerNone" : "appUpdate.serverNewer", { version: serverNewer.release });
    return { urgent: false, notice: (
      <div className={styles.suggestion} role="status" data-app-update="server-newer">
        <span className={styles.text} title={text}>{text}</span>
        {serverNewer.noneYet ? null : (
          <button type="button" className={styles.suggestionAction} disabled={serverNewer.updating}
            onClick={() => { void updateAppForServer(); }}>
            {serverNewer.store ? t("appUpdate.openStore", { store }) : t(serverNewer.updating ? "appUpdate.fetching" : "appUpdate.update")}
          </button>
        )}
        <button type="button" className={styles.dismiss} onClick={closeServerNewerBand}
          aria-label={t("appUpdate.dismiss")} title={t("appUpdate.dismiss")}>
          <X size="regular" aria-hidden="true" />
        </button>
      </div>
    ) };
  }
  if (!ownServerSecurity || !updater) return { notice: null, urgent: false };
  const version = ownServerSecurity.version;
  // The same version this app can't switch to, its band closed for this run.
  if (unswitchable?.version === version) return { notice: null, urgent: false };
  const updateNow = () => callUpdater("UpdateNow").catch(() => undefined);
  if (updater.store) {
    // The store updates its app when it has the version; until then the
    // band says that rather than asking for an update, and closes for this run.
    if (version === dismissed) return { notice: null, urgent: false };
    const store = packagedWindows() ? "Microsoft Store" : "App Store";
    const text = t("appUpdate.storeSecurity", { version, store });
    return { urgent: true, notice: (
      <div className={styles.notice} role="status" data-app-update="store-security">
        <span className={styles.text} title={text}>{text}</span>
        <button type="button" className={styles.action} onClick={() => { void updateNow(); }}>{t("appUpdate.openStore", { store })}</button>
        {dismiss(version)}
      </div>
    ) };
  }
  if (!updater.enabled) {
    const text = t("appUpdate.securityOff", { version });
    return { urgent: true, notice: (
      <div className={styles.notice} role="status" data-app-update="security-off">
        <span className={styles.text} title={text}>{text}</span>
        <button type="button" className={styles.action} onClick={openUpdates}>{t("appUpdate.openSettings")}</button>
      </div>
    ) };
  }
  // The app before its own look has fetched the version: the button fetches
  // it now, and the band then offers the restart (leafen:update-staged).
  const text = t("appUpdate.securityOut", { version });
  return { urgent: true, notice: (
    <div className={styles.notice} role="status" data-app-update="security-out">
      <span className={styles.text} title={text}>{text}</span>
      <button type="button" className={styles.action} disabled={fetching}
        onClick={() => { setFetching(true); void updateNow().finally(() => setFetching(false)); }}>
        {t(fetching ? "appUpdate.fetching" : "appUpdate.fetch")}
      </button>
    </div>
  ) };
}
