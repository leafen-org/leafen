import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import auth from "@/components/AuthGate.module.css";
import { readThisComputerSettings, ThisComputerRows, type ThisComputerRead } from "@/components/account/ThisComputerSettings";
import { AppAutoUpdateSetting } from "@/components/admin/AppAutoUpdateSetting";
import { desktopBackgroundAvailable } from "@/lib/desktopBackground";
import { desktopUpdater, type DesktopUpdaterState } from "@/lib/desktopUpdater";
import { serverOnThisComputer } from "@/lib/deviceFolder";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { onWindowReturn } from "@/lib/windowReturn";
import { PagesAtLaunchSetting } from "./pagesAtLaunch";
import css from "./ServiceChooser.module.css";

// How long the preferences, opened before their values were read ahead,
// wait for them before showing the parts that came: this computer's
// settings ask the system whether the app opens at login, which can take
// most of a second.
const PREFERENCES_READ_WAIT_MS = 3_000;

/** The preferences' values; a part whose read failed is null and left out. */
export type PreferencesRead = { thisComputer: ThisComputerRead | null; updater: DesktopUpdaterState | null };

async function readPreferences(): Promise<PreferencesRead> {
  const [thisComputer, updater] = await Promise.allSettled([
    desktopBackgroundAvailable() ? readThisComputerSettings() : Promise.resolve(null),
    serverOnThisComputer() ? desktopUpdater.state() : Promise.resolve(null),
  ]);
  return {
    thisComputer: thisComputer.status === "fulfilled" ? thisComputer.value : null,
    updater: updater.status === "fulfilled" ? updater.value : null,
  };
}

/**
 * The preferences' values read ahead by the start screen — as it opens, as
 * its window comes back, and after the preferences close (`take`) — so ⌘,
 * draws the whole window at once.
 */
export function usePreferencesAhead(inApp: boolean) {
  const [read, setRead] = useState<PreferencesRead | null>(null);
  const live = useRef(true);
  const take = useCallback(() => {
    void readPreferences().then((value) => { if (live.current) setRead(value); });
  }, []);
  useEffect(() => {
    if (!inApp) return undefined;
    live.current = true;
    take();
    const stop = onWindowReturn(take);
    return () => {
      live.current = false;
      stop();
    };
  }, [inApp, take]);
  return { read, take };
}

/** What the window shows, decided as it is first drawn: a part left out then stays out until it opens again. */
type Shown = PreferencesRead & { pages: boolean };

/**
 * The app's own preferences over its service chooser — the pages as the app
 * starts (PagesAtLaunchSetting) first, then keeping on in the background,
 * opening at login, keeping the computer awake, the command search and the
 * network proxy (ThisComputerRows), and updating the app by itself
 * (AppAutoUpdateSetting) — as ⌘, the tray's command search key and the
 * update band ask: they are this computer's, which a browser doesn't have.
 * The window draws every part at once, from the values read ahead (`ahead`),
 * so no part comes in later and moves the others. It reads them again as it
 * opens and puts any value that changed meanwhile in place, unless the
 * person has pressed something in it by then. Opened before anything was
 * read ahead, it waits for that read, up to PREFERENCES_READ_WAIT_MS.
 */
export function DesktopPreferences({ ahead, onClose, pagesAtLaunch, onPagesAtLaunch }: {
  ahead: PreferencesRead | null;
  onClose(): void;
  pagesAtLaunch: boolean | null;
  onPagesAtLaunch(atLaunch: boolean): void;
}) {
  const [fresh, setFresh] = useState<PreferencesRead | null>(null);
  const [waited, setWaited] = useState(false);
  const [shown, setShown] = useState<Shown | null>(() => (ahead ? { ...ahead, pages: pagesAtLaunch !== null } : null));
  // Rows drawn again from values that changed meanwhile.
  const [version, setVersion] = useState(0);
  const touched = useRef(false);
  useEffect(() => {
    let live = true;
    void readPreferences().then((value) => { if (live) setFresh(value); });
    const timer = window.setTimeout(() => setWaited(true), PREFERENCES_READ_WAIT_MS);
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, []);
  // Decided before the frame is drawn. The pages as the app starts, which
  // the start screen read as it opened, is there by then; where its read
  // failed the row is left out.
  useLayoutEffect(() => {
    if (shown === null) {
      const values = fresh ?? ahead;
      if (values !== null || waited) {
        setShown({ pages: pagesAtLaunch !== null, thisComputer: values?.thisComputer ?? null, updater: values?.updater ?? null });
      }
      return;
    }
    if (fresh === null || touched.current) return;
    const thisComputer = shown.thisComputer && fresh.thisComputer ? fresh.thisComputer : shown.thisComputer;
    const updater = shown.updater && fresh.updater ? fresh.updater : shown.updater;
    if (JSON.stringify(thisComputer) === JSON.stringify(shown.thisComputer) && JSON.stringify(updater) === JSON.stringify(shown.updater)) return;
    setShown({ pages: shown.pages, thisComputer, updater });
    setVersion((current) => current + 1);
  }, [ahead, fresh, pagesAtLaunch, shown, waited]);
  if (shown === null) return null;
  return (
    <PreferencesWindow shown={shown} version={version} onTouch={() => { touched.current = true; }} onClose={onClose}
      pagesAtLaunch={pagesAtLaunch} onPagesAtLaunch={onPagesAtLaunch} />
  );
}

function PreferencesWindow({ shown, version, onTouch, onClose, pagesAtLaunch, onPagesAtLaunch }: {
  shown: Shown;
  version: number;
  onTouch(): void;
  onClose(): void;
  pagesAtLaunch: boolean | null;
  onPagesAtLaunch(atLaunch: boolean): void;
}) {
  const { t } = useTranslation("desktopLanding");
  const dialog = useRef<HTMLDivElement>(null);
  // The pages as the app starts, the first of this computer's rows.
  const pages = shown.pages && pagesAtLaunch !== null ? <PagesAtLaunchSetting on={pagesAtLaunch} onChange={onPagesAtLaunch} /> : null;
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: dialog, modalOwned: () => [dialog.current?.parentElement], onEscape: onClose });
  return (
    <div className={auth.addAccountBackdrop} style={{ zIndex }} role="presentation" onMouseDown={(event) => {
      if (event.target === event.currentTarget) onClose();
    }}>
      <div ref={dialog} className={`${auth.addAccountWindow} ${css.preferences}`} role="dialog" aria-modal="true" aria-label={t("preferences")}
        data-desktop-landing-preferences onPointerDownCapture={onTouch} onKeyDownCapture={onTouch}>
        {shown.thisComputer ? <ThisComputerRows key={`computer-${version}`} read={shown.thisComputer} first={pages} /> : null}
        <AppAutoUpdateSetting key={`update-${version}`} initial={shown.updater} />
        <button className={auth.addAccountCancel} type="button" onClick={onClose}>{t("close")}</button>
      </div>
    </div>
  );
}
