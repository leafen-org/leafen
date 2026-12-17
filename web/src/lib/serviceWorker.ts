"use client";

// Registers the offline service worker (public/sw.js). Production bundles
// only — the Vite dev server has its own module graph and a worker there
// would only confuse HMR. Kill switch: localStorage
// "leafen.sw.disabled" = "1" unregisters and stops re-registering.

import { reloadKeepingPlace } from "@/lib/reloadKeepingPlace";
import { i18next } from "@/i18n";
import { onAppInteractiveForOfflineWarm } from "@/lib/appInteractive";
import { sayWindowAppForNotices } from "@/lib/installedAppWindow";
import { reloadWhenAtRest } from "@/lib/reloadAtRest";
import { sayAsPageStands } from "@/lib/leavingRequests";
import { pageGoing, whenPageStays } from "@/lib/pageLeaving";
import { logProductError } from "@/lib/safeErrorLog";
import { onServerAnswersAgain, serverAway } from "@/lib/serverAnswers";
import { entryPath } from "@/lib/keptBuild";
import { afterStart, whenStartSettled } from "@/lib/startSettled";
import { updateNoticeWordsReady } from "@/lib/updateReadyNotice";
import { hurryWaitingWorker } from "@/lib/workerTakeOver";
import { whenNewerMayHaveCome } from "../../../shared-web/src/newVersion";

const DISABLE_KEY = "leafen.sw.disabled";
const WARM_OFFLINE_MESSAGE = "leafen:warm-offline-assets";
const START_SETTLED_MESSAGE = "leafen:start-settled";
let registeredWorker: ServiceWorkerRegistration | undefined;
const trackedWorkers = new WeakSet<ServiceWorker>();
let offlineWarmRequested = false;
let offlineWarmScheduled = false;

function swDisabled(): boolean {
  try {
    return window.localStorage.getItem(DISABLE_KEY) === "1";
  } catch {
    return false;
  }
}

// The worker self-activates (skipWaiting/clients.claim in sw.js), but an open
// tab keeps running the OLD bundle — and the new precache may no longer hold
// the old hashed chunks it lazy-loads. Tell the user instead of leaving them
// on a stale (and potentially chunk-404ing) UI until a manual reload.
export type ServiceWorkerUpdateReadyNotifier = (input: {
  message: string;
  reloadLabel: string;
  reload: () => void;
}) => void;

// Told once: the worker's install and the build's file list (lookForNewBuild)
// may both find the same new build.
let toldOfNewBuild = false;

function notifyUpdateReady(notify: ServiceWorkerUpdateReadyNotifier) {
  if (toldOfNewBuild) return;
  toldOfNewBuild = true;
  // Its words come once i18next holds them (updateNoticeWordsReady).
  void updateNoticeWordsReady().then(() => notify({
    message: i18next.t("serviceWorker:updateReady"),
    reloadLabel: i18next.t("serviceWorker:reload"),
    reload: reloadKeepingPlace,
  }));
  // A tab behind others moves over by itself; one in front stays with its
  // notice until the person takes it or leaves the tab.
  reloadWhenAtRest({ shown: false, why: "new-build" });
}

// A new build shows only to one who asks (2026-11-05: tabs left open knew
// nothing until a new tab opened): when a tab shows again and each minute it
// shows, as every app's screens on the server look (shared-web newVersion.ts),
// and when the server answers after being away, as it is after an upgrade.
function whenBuildMayHaveChanged(check: () => void) {
  whenNewerMayHaveCome(check);
  onServerAnswersAgain(check);
}

// Without a worker, as at a plain http address where a browser gives none,
// the build's file list says the same.
function watchBuildWithoutWorker(notify: ServiceWorkerUpdateReadyNotifier) {
  let known: unknown;
  let told = false;
  const check = () => {
    if (told) return;
    void fetch("/sw-precache.json", { cache: "no-store" })
      .then((response) => response.ok ? response.json() as Promise<{ version?: unknown }> : null)
      .then((list) => {
        if (typeof list?.version !== "string" || told) return;
        known ??= list.version;
        if (list.version === known) return;
        told = true;
        notifyUpdateReady(notify);
      })
      .catch(() => {});
  };
  check();
  whenBuildMayHaveChanged(check);
}

// Pages come from the server first, so a tab opened after the server moved
// to a new build already runs it while the worker it met is the old one: the
// new worker's install is no news to that tab (2026-11-05, a first visit was
// told of a new version). The build's file list names the tab's own entry;
// null when the list can't be read or the tab doesn't know its entry.
async function tabRunsServedBuild(): Promise<boolean | null> {
  const path = entryPath();
  if (!path) return null;
  try {
    const response = await fetch("/sw-precache.json", { cache: "no-store" });
    if (!response.ok) return null;
    const list = await response.json() as { assets?: unknown };
    return Array.isArray(list.assets) ? list.assets.includes(path) : null;
  } catch {
    return null;
  }
}

// A worker that stops before it has installed, as when the server went away
// while it kept the build's files, is said in the diagnostic log; the page
// registers again after a pause, and when it shows or the server answers
// (registerWorker, registerAgainAfterFailedInstall).
function watchForUpdates(
  registration: ServiceWorkerRegistration,
  notify: ServiceWorkerUpdateReadyNotifier,
) {
  const track = (worker: ServiceWorker | null) => {
    // A first install is the registration's worker as it resolves and the
    // one its "updatefound" names after: watched once.
    if (!worker || trackedWorkers.has(worker)) return;
    trackedWorkers.add(worker);
    let installed = false;
    worker.addEventListener("statechange", () => {
      if (worker.state === "redundant" && !installed) {
        logProductError("warn", "service-worker.install", new Error("The offline worker stopped before it installed."), { errorCode: "install_failed" });
        registerAgainAfterFailedInstall(notify);
      }
      if (worker.state !== "installed") return;
      installed = true;
      installTries = 0;
      // "installed" with an existing controller = an UPDATE finished installing
      // (first-ever install has no controller and needs no prompt).
      if (navigator.serviceWorker.controller) {
        hurryWaitingWorker(registration);
        void tabRunsServedBuild().then((current) => { if (current !== true) notifyUpdateReady(notify); });
      }
    });
  };
  hurryWaitingWorker(registration);
  // A page that started with a new worker already waiting may run the build
  // before it, from the worker still in charge (a reload of the person's own
  // the server was slow to answer): it learns of the new build as one that
  // saw it install does.
  if (registration.waiting && navigator.serviceWorker.controller) {
    void tabRunsServedBuild().then((current) => { if (current !== true) notifyUpdateReady(notify); });
  }
  track(registration.installing);
  registration.addEventListener("updatefound", () => track(registration.installing));
}

// The worker keeps every screen's code once the app has drawn and its start
// has settled (startSettled.ts), while the person works: waiting for ten
// quiet seconds first, and again after each key or click, a person who wrote
// on and then lost the connection had only the screens already opened, and
// another page or settings opened offline showed only "화면을 불러오는 데
// 시간이 걸리고 있습니다" (2026-11-11); begun as the app drew, its four files
// at a time took the connections the page's first reads went out on
// (2026-11-13). The worker fetches a few files at a time, at low priority,
// and skips what it keeps; one that stopped without the server goes on when
// the page asks again — on the next page, a new worker, or the server
// answering again. The tab says which build it runs, so the worker keeps the
// build before for a tab still on it (public/sw.js), and says so again each
// time it shows.
function scheduleOfflineWarm() {
  if (!offlineWarmRequested || !registeredWorker || offlineWarmScheduled) return;
  offlineWarmScheduled = true;
  const run = () => {
    offlineWarmScheduled = false;
    void navigator.serviceWorker.ready
      .then((readyRegistration) => readyRegistration.active?.postMessage({ type: WARM_OFFLINE_MESSAGE, entry: entryPath() }))
      .catch(() => {});
  };
  afterStart(run);
}

function requestOfflineWarm() {
  offlineWarmRequested = true;
  scheduleOfflineWarm();
}

// The worker registers once the page's start has settled: by then the page
// holds the code and styles the worker keeps first. Registered as the page
// loaded, its script, its list and the files it starts with that the page
// hadn't (the shell, English, the manifest) went out while the start's reads
// waited for a connection (2026-11-13). A registration that fails without the
// server (registrationFailed), or a worker that stops before it has installed
// (the server gone while it kept the build's files), is said in the
// diagnostic log and tried again when the
// page shows again or the server answers again, not only as a page loads: a
// web app on a phone's home screen stays open for days. One that has not
// answered in a minute is said too: a home screen web app on iOS can leave a
// registration unanswered until the app is closed and opened again, every
// later one waiting behind it, the page's reloads too (2026-11-12, the server
// gone part way: three minutes and more, then a worker 19 seconds after the
// app was reopened).
//
// The first registration waits for a page a person stays on — the signed-in
// app or a public page (appInteractive.ts) — and isn't made from a sign-in
// screen. A page left for another address before WebKit has answered its
// registration (a sign-in link typed into the tab, a sign-in provider's page)
// goes into the back-forward cache holding that answer, and WebKit starts
// the install only once that page shows again or is gone: every later
// registration and look for a new build waits behind it, and the tab or the
// home screen web app has no offline copy until it is closed (2026-12-10,
// iPhone 17 simulator: the answer waited for the worker's own process, which
// took from 20 seconds to 4 minutes to start). A page that reloads or
// replaces itself isn't kept so. A worker already registered is asked again
// as the page settles, as before.
const REGISTRATION_SILENT_MS = 60_000;
let registering = false;

// A browser that turns the worker down while the server serves its script —
// an app's own browser view, as an agent's (2026-11-27: every page it went
// to tried again and left an error and a warning) — is asked no more in that
// tab, its reloads and the pages it goes to included; a new tab asks again.
// The page learns of new builds as one with no worker does. A failure is said
// in the diagnostic log once in the tab; one that the server's absence made
// is still tried again as above, unsaid.
const REFUSED_KEY = "leafen.sw.refused";
const FAILURE_SAID_KEY = "leafen.sw.failure-said";

function tabNoted(key: string): boolean {
  try {
    return window.sessionStorage.getItem(key) === "1";
  } catch {
    return false;
  }
}

function noteTab(key: string) {
  try {
    window.sessionStorage.setItem(key, "1");
  } catch {
    // Without the tab's storage it holds for this page alone.
  }
}

let refused = typeof window !== "undefined" && tabNoted(REFUSED_KEY);
let failureSaid = typeof window !== "undefined" && tabNoted(FAILURE_SAID_KEY);

// Whether the server serves the worker's script now: a registration that
// failed while it does was the browser's refusal.
async function serverServesWorker(): Promise<boolean> {
  try {
    return (await fetch("/sw.js", { cache: "no-store" })).ok;
  } catch {
    return false;
  }
}

function registrationFailed(error: unknown, notify: ServiceWorkerUpdateReadyNotifier) {
  if (!failureSaid) {
    failureSaid = true;
    noteTab(FAILURE_SAID_KEY);
    logProductError("warn", "service-worker.register", error, { errorCode: error instanceof Error ? error.name : undefined });
  }
  void serverServesWorker().then((serves) => {
    if (!serves || refused) return;
    refused = true;
    noteTab(REFUSED_KEY);
    watchBuildWithoutWorker(notify);
  });
}

// An install that failed — a file of the build's that didn't come once, as a
// request dropped, one that went silent and the worker gave up (public/sw.js
// keeping), or the server gone a moment — leaves no worker, and
// nothing asked again while the page stayed in sight with the server
// answering: a home screen web app on iOS went 133 seconds and more without
// one (2026-12-09), and one whose first install met a file missing for a
// moment, the file back, a minute and more (2026-12-10, iPhone 17
// simulator). The page registers again after a pause, longer for each
// install that failed in a row, while it shows and the server answers;
// hidden, it registers as it shows again, and with the server away, as the
// server answers again.
const INSTALL_AGAIN_MS = [5_000, 15_000, 60_000, 300_000];
let installTries = 0;
let installAgain = 0;

function registerAgainAfterFailedInstall(notify: ServiceWorkerUpdateReadyNotifier) {
  if (installAgain) return;
  const wait = INSTALL_AGAIN_MS[Math.min(installTries, INSTALL_AGAIN_MS.length - 1)];
  installTries += 1;
  installAgain = window.setTimeout(() => {
    installAgain = 0;
    if (document.visibilityState === "visible" && !serverAway()) registerWorker(notify);
  }, wait);
}

function registerWorker(notify: ServiceWorkerUpdateReadyNotifier) {
  const current = registeredWorker;
  if (refused || registering || current?.active || current?.installing || current?.waiting) return;
  // Asked as the page goes, the browser refuses it, as it does a read (lib/leavingRequests.ts): it waits till the page stays.
  if (pageGoing()) {
    void whenPageStays().then(() => registerWorker(notify));
    return;
  }
  registering = true;
  const silent = globalThis.setTimeout(() => {
    logProductError("warn", "service-worker.register", new Error("The offline worker's registration has not answered."), { errorCode: "unanswered" });
  }, REGISTRATION_SILENT_MS);
  navigator.serviceWorker
    .register("/sw.js")
    .then((registration: ServiceWorkerRegistration | undefined) => {
      // A browser that keeps workers out may answer none (an automated one does): nothing to watch.
      if (!registration) return;
      if (registration !== registeredWorker) {
        registeredWorker = registration;
        watchForUpdates(registration, notify);
      }
      // An install that failed before this answer leaves nothing to watch.
      if (!registration.installing && !registration.waiting && !registration.active) registerAgainAfterFailedInstall(notify);
      scheduleOfflineWarm();
    }, (error: unknown) => sayAsPageStands(() => registrationFailed(error, notify)))
    .finally(() => {
      globalThis.clearTimeout(silent);
      registering = false;
    });
}

export function registerServiceWorker(notify: ServiceWorkerUpdateReadyNotifier) {
  if (typeof window === "undefined") return;
  if (import.meta.env.DEV) return;
  if (!("serviceWorker" in navigator)) {
    watchBuildWithoutWorker(notify);
    return;
  }
  // A worker about to fetch asks each open window first, so that a page's
  // start has its connections to itself (public/sw.js windowsStarted): the
  // page answers once its start has settled.
  navigator.serviceWorker.addEventListener("message", (event: MessageEvent) => {
    const answer = event.ports[0];
    if ((event.data as { type?: unknown } | null)?.type !== START_SETTLED_MESSAGE || !answer) return;
    whenStartSettled(() => answer.postMessage(true));
  });
  sayWindowAppForNotices();
  if (swDisabled()) {
    void navigator.serviceWorker
      .getRegistration()
      .then((registration) => registration?.unregister())
      .catch(() => {});
    return;
  }
  // Turned down earlier in this tab (registrationFailed).
  if (refused) {
    watchBuildWithoutWorker(notify);
    return;
  }
  // Until a page a person stays on shows, or a worker is already registered,
  // nothing registers (the first registration's paragraph above).
  let mayRegister = false;
  const register = () => {
    if (mayRegister) registerWorker(notify);
  };
  const letRegister = () => {
    if (mayRegister) return;
    mayRegister = true;
    afterStart(register);
  };
  onAppInteractiveForOfflineWarm((staysHere) => {
    requestOfflineWarm();
    if (staysHere) letRegister();
  });
  onServerAnswersAgain(() => {
    register();
    scheduleOfflineWarm();
  });
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState !== "visible") return;
    register();
    scheduleOfflineWarm();
  });
  navigator.serviceWorker.addEventListener("controllerchange", scheduleOfflineWarm);
  void navigator.serviceWorker.getRegistration().then((existing) => {
    if (existing) letRegister();
  }, letRegister);
  whenBuildMayHaveChanged(() => lookForNewBuild(notify));
}

// The worker's look at the server for a new build can wait behind a job that
// never ends: a browser runs a registration's jobs one at a time, and in
// iPhone Safari an install whose files stopped coming held every later look,
// and the registration of the page reloaded after it, so an open page never
// asked again and never heard of the build the server had gone to
// (2026-12-09: eleven minutes without a look, its server restarted on another
// build behind a proxy). A look that hasn't answered by the next one, an
// install still going then, or no registration yet asks the build's file list
// instead whether it still names the tab's own entry.
let looking = false;

function lookForNewBuild(notify: ServiceWorkerUpdateReadyNotifier) {
  const registration = registeredWorker;
  if (toldOfNewBuild) return;
  if (!registration || looking || registration.installing) {
    void tabRunsServedBuild().then((current) => { if (current === false) notifyUpdateReady(notify); });
    return;
  }
  looking = true;
  void registration.update().catch(() => {}).finally(() => { looking = false; });
}
