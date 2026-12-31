// Nothing of the app runs in another site's frame (packagedPageFrames.ts).
import "@/lib/packagedPageFrames";
import "@/lib/fetchDeadlineInstall";
// Tab named as Tab in every engine (shared-web tabKeyNamed.ts).
import "../../shared-web/src/tabKeyNamed";
// An input method's Escape leaves a search field its words (shared-web searchWordsKept.ts).
import "../../shared-web/src/searchWordsKept";
// What is typed goes where it is written, never into a frame that takes the focus (shared-web typingKept.ts).
import "../../shared-web/src/typingKept";
// ⌘Z takes back what is typed where the person is, never in the page behind (shared-web undoKeptInPlace.ts).
import "../../shared-web/src/undoKeptInPlace";
// A double click answers no window it opens (shared-web pressTwice.ts): the first press is seen from the start.
import "../../shared-web/src/pressTwice";
import { StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { announce } from "react-aria/private/live-announcer/LiveAnnouncer";
import { putPressStyleInAtStart } from "./lib/pressStyleAtStart";
import { keepDroppedFilesInApp } from "./lib/fileDropGuard";
import { composePastedText } from "./lib/composedPastes";
import { appStylesReady } from "./lib/appStyles";
import { KeychainPromptNotice } from "@/components/loading/KeychainPromptNotice";
import { ProductLoadingScreen } from "@/components/loading/ProductLoadingScreen";
import { ServerKeyChangedScreen } from "@/components/loading/ServerKeyChangedScreen";
import { StartupRecoveryScreen } from "@/components/loading/StartupRecoveryScreen";
import { loadSession, signInsRead } from "@/lib/authSessionStore";
import { startAppAhead } from "@/components/apps/startAppAhead";
import { initI18n } from "@/i18n";
import { AppLocale } from "@/lib/appLocale";
import { startLocalBundleFreshnessWatch } from "@/lib/devBundleFreshness";
import { FirstRunPending, LocalServerFailedError, startPackagedClient, type ServerStartState } from "@/lib/packagedClient";
import { openKeptAccountsOnFirstStart, openSignInKeptBeyondWindow } from "@/lib/firstStartAccounts";
import { followAgentSignIns } from "@/lib/agentCodeSignIn";
import { followKeychainPrompt, keychainPromptShowing } from "@/lib/keychainPrompt";
import { FirstInstall } from "@/components/firstInstall/FirstInstall";
import { ServerKeyChangedError } from "@/lib/serverKeyPin";
import { registerServiceWorker } from "@/lib/serviceWorker";
import { reloadAfterStartWithoutServer, reloadWhenAtRest } from "@/lib/reloadAtRest";
import { watchCutAppFiles } from "@/lib/failedAppFiles";
import { announceUpdateReady } from "@/lib/updateReadyNotice";
import { watchStaleBuild } from "@/lib/staleBuild";
import { watchOverflowTitles } from "@/lib/overflowTitles";
import { watchIconTips } from "@/lib/iconTips";
import { watchFieldRefusals } from "@/lib/fieldRefusals";
import { fitEmojiToTheirBoxes } from "@/lib/emojiFit";
import { loadFontsWholeOnLargePages } from "@/lib/largePageFonts";
import { watchPointerMoves } from "@/lib/pointerHover";
import { watchTypingFade } from "@/lib/typingFade";
import { startEachInputFresh } from "@/lib/inputUpdateCount";
import { watchFocusThroughWaits } from "@/lib/focusThroughWaits";
import { watchPressesThatTypeNext } from "@/lib/heldFromPress";
import { watchPressesBehindHeldTyping } from "@/lib/pressBehindHeldTyping";
import { tellHomeGround, tellHomeServer } from "@/lib/windowTab";
import { watchSwitchTurns } from "@/lib/switchTurns";
import { scrollWindowScreensByKeys } from "@/lib/windowScreenKeys";
import { watchWebKitPressFocus } from "@/lib/webkitPressFocus";
import { settleViewportKeys } from "@/lib/iosViewport";
import { watchSoftKeyboard } from "@/lib/softKeyboard";
import { watchKeyboardDownEndsEditing } from "@/lib/keyboardDownEndsEditing";
import { watchCommentBoxInSight } from "@/lib/commentBoxInSight";
import { forgetRetiredGenerationValues, takeCarriedDeviceValues } from "@/lib/browserStorage";
import { absorbSwitcherAddress } from "@/lib/switcherLists";
import { absorbAppComputerMark } from "@/lib/appComputerMark";
import { appWindowAccount, rememberAppWindowAccount } from "@/lib/appWindowAccount";
import { absorbRemoteSignOutAddress, checkRemoteSignOutRequest, signOutAhead, takeRemoteSignOutRequest } from "@/lib/remoteSignOut";
import { openHandedAccount } from "@/lib/serverAccounts";
import { forwardOldPageAddress } from "@/lib/router";
import { startQuickSearchAtPlace } from "@/lib/quickSearchPlace";
import { isQuickSearchWindow, markQuickSearchWindow, quickSearchWithoutSearch } from "@/lib/quickSearchWindow";
import { applyContrast, followContrastChanges, getContrastPref } from "@/lib/contrast";
import { applyTheme, followThemeChanges, getThemePref } from "@/lib/theme";
import { markScreenKind } from "@/lib/screenKind";
import { markScrollbarRoom } from "@/lib/scrollbarRoom";
import { fetchRuntimeConfig } from "@/lib/runtimeConfigService";
import { letGoOfAnothersSignIns } from "@/lib/anotherServer";
import { opensSignInSide } from "@/components/auth/initialAuthEntry";
import { startPublicEntry } from "@/components/publicEntryScreens";
import App, { preloadSignedIn } from "./App";
import "./app/typography.css";
import "./app/globals.css";
import "./app/dateDays.css";
import "./app/sidePanels.css";
import "./app/darkTip.css";
import "./app/linkBox.css";
import "./app/olderInk.css";
import "./app/buttonPress.css";
import "./app/numberFields.css";
import "./app/contrast.css";
import "./app/waitingWrites.css";
import "./app/touchHoverCells.css";
import "./app/iconPalette.css";
import "./app/optionColors.css";
import "./app/reds.css";
import "./app/fieldRefusal.css";
import "./app/pageFind.css";
import "./app/titleChosen.css";
import "./app/grounds.css";
import "../../shared-web/src/fieldWords.css";
import "./styles.css";
import "./app/print.css";

markQuickSearchWindow();
startQuickSearchAtPlace();
// The device values a tab brought from the server's earlier address, before anything is drawn.
takeCarriedDeviceValues();
applyTheme(getThemePref());
followThemeChanges();
applyContrast(getContrastPref());
followContrastChanges();
// The body says from the start whether this is a touch screen and a phone.
markScreenKind();
// And whether its scrollbars lie over what they scroll.
markScrollbarRoom();
startLocalBundleFreshnessWatch();
// Letters that come fast all reach their fields.
startEachInputFresh();
// A press waits behind the words typed before it, still on their way to their place.
watchPressesBehindHeldTyping();
watchPressesThatTypeNext();
// Home goes on into this page where it is the window's own, under the row of tabs.
tellHomeGround();
tellHomeServer();

const rootElement = document.getElementById("root");

/**
 * The page's own loading screen (index.html) goes once the app first draws
 * in the root, in that frame: told here, not by a "#root:not(:empty) ~
 * #boot-screen" rule, which Chrome kept in the set it sweeps under the
 * parent of every element put in anywhere — each new line of a page
 * (2026-11-14, check-css-sibling-invalidation.mjs).
 */
function hideBootScreenOnceDrawn(root: HTMLElement) {
  const boot = document.getElementById("boot-screen");
  if (!boot) return;
  const drawn = () => {
    if (!root.hasChildNodes()) return false;
    boot.hidden = true;
    return true;
  };
  if (drawn()) return;
  const watch = new MutationObserver(() => { if (drawn()) watch.disconnect(); });
  watch.observe(root, { childList: true });
}

if (!rootElement) {
  throw new Error("Missing root element");
}

keepDroppedFilesInApp();
// Text pasted in is read composed (composedPastes.ts).
composePastedText();
// React Aria's live announcer puts its box at the start of the body the first
// time something is announced (a list opening on an iPhone), and a box put in
// before the page restyles the whole page (overlayRoot.ts): made now, while
// the page is empty, not at the first list a tab opens (iPhone Safari, 38k
// elements: 277–285 ms in the phone's search and filter sheet, 2026-11-13).
announce("", "polite", 0);
// So with React Aria's pressables' style (pressStyleAtStart.tsx).
putPressStyleInAtStart();
const reactRoot = createRoot(rootElement);
hideBootScreenOnceDrawn(rootElement);
// Whatever is drawn waits for the app's styles (appStyles.ts), in the order
// asked; until then the page's own loading screen shows.
const styles = appStylesReady();
// Every screen says when a keychain call waits on macOS's prompt.
let drawn = false;
const root = { render: (node: ReactNode) => {
  drawn = true;
  void styles.then(() => reactRoot.render(<AppLocale>{node}<KeychainPromptNotice /></AppLocale>));
} };
// Before anything is drawn — the app opening another server waits on its
// sign-in kept there — the loading screen comes up to say it.
followKeychainPrompt(() => {
  if (drawn || !keychainPromptShowing()) return;
  const render = () => { if (!drawn) root.render(<StrictMode><ProductLoadingScreen source="auth" /></StrictMode>); };
  void initI18n(appWindowAccount()).then(render, render);
});

// The signed-in code is waited for before the app first draws while the page's own loading screen shows nothing yet
// (index.html boot-reveal), and at least as long as React would keep the app's own up once drawn.
const BOOT_SCREEN_UNSEEN_MS = 1_000;
const LEAST_WAITED_MS = 300;
const codeWaited = () => new Promise<void>((done) => {
  window.setTimeout(done, Math.max(LEAST_WAITED_MS, BOOT_SCREEN_UNSEEN_MS - performance.now()));
});

// The packaged client's page first finds its server, saying so while the
// app's own server starts; the sign-in it keeps is that server's.
function boot() {
  // The server's settings are asked for first, while the page's connections
  // are free: asked as the app first drew, they waited behind its code and
  // fonts for a connection, up to 0.9 s on a NAS's first visit (2026-11-13).
  void fetchRuntimeConfig();
  // Other servers' list keys handed over in the address, before routing,
  // and the desktop app's mark for this computer.
  absorbSwitcherAddress();
  absorbAppComputerMark();
  absorbRemoteSignOutAddress();
  forwardOldPageAddress();
  // An app's address is asked for by the sign-in the page's storage has, not once the disk has answered too.
  if (!signOutAhead()) startAppAhead(loadSession());
  // The sign-ins this browser holds come first, as the disk has them where the
  // page's storage lost them (signInsOnDisk.ts); then the account another
  // server's page asked this one to open in, or to sign out of, becomes the
  // one used here.
  // A page that comes up to sign out waits for the disk's whole answer.
  // An address that signs in, sets up or invites is the server's that is here, and so is the app's own server as its
  // window opens to set it up: a sign-in another one gave, left from before a new install there, goes first (anotherServer.ts).
  void signInsRead(signOutAhead()).then(openHandedAccount).then(checkRemoteSignOutRequest)
    .then(() => (opensSignInSide() ? letGoOfAnothersSignIns() : undefined)).then(() => {
    const initialSession = loadSession();
    // Another server's page asking this one to sign out finds nobody signed
    // in here: nothing to end, so it goes straight back (a signed-in page
    // signs out first, useProductSignOut).
    if (!initialSession) void takeRemoteSignOutRequest().then((request) => { if (request) window.location.assign(request.back); });
    const renderApp = () => root.render(
      <StrictMode><App initialSession={initialSession} /></StrictMode>,
    );
    rememberAppWindowAccount(initialSession?.user.id);
    const words = initI18n(initialSession?.user.id ?? "");
    // Signed in, the product's code is asked for right behind the words the
    // first screen is drawn in, not once they have come: after the English
    // words stopped bringing the reading view with them (start-chunks.mjs),
    // a database page's rows showed 0.5 s later over an 11 Mbps link, and the
    // product came 0.2 s later from this device's copy (2026-11-29). Asked
    // after the words, it doesn't hold up the loading screen they draw but
    // for a moment (codeWaited): from this device's copy it comes sooner, and
    // the first drawing is the screen itself.
    const code = initialSession ? Promise.race([preloadSignedIn(`${window.location.pathname}${window.location.search}`), codeWaited()]).catch(() => undefined) : null;
    void words.catch(() => undefined).then(() => code).then(renderApp);
    if (initialSession) startAppAhead(initialSession);
    // Signed out, a public address's screen and its page's first read are asked for the same way (publicEntryScreens.ts).
    else startPublicEntry(window.location.pathname);
  });
}

let started = false;
// A new version bringing its data up to date, or a start waiting for another
// program to finish with it, says so, not that it is slow.
function showStarting(state: ServerStartState) {
  const render = () => {
    if (!started) root.render(<StrictMode><ProductLoadingScreen deferred source="device" start={state} /></StrictMode>);
  };
  void initI18n(appWindowAccount()).then(render, render);
}

// Slow to start, the startup recovery screen shows what can be done while
// the server goes on starting; the app opens over it once it answers.
function showSlow() {
  const render = () => {
    if (!started) root.render(<StrictMode><StartupRecoveryScreen problem={null} /></StrictMode>);
  };
  void initI18n(appWindowAccount()).then(render, render);
}

function startPackaged() {
  // An agent may add another Leafen to the app from its conversation, past
  // the first screen (which takes its own while it shows).
  followAgentSignIns();
  void startPackagedClient(showStarting, showSlow).then(() => {
    started = true;
    boot();
  }, (error: unknown) => {
    started = true;
    // The command search's window has no search before the app's own window
    // has started it: the first screens stay that window's.
    if (isQuickSearchWindow()) {
      quickSearchWithoutSearch();
      return;
    }
    if (error instanceof FirstRunPending) {
      // A first start asks before anything; starting fresh here starts the
      // app's own server, and the page then finds it. One where another of
      // the maker's apps signed in opens on those accounts instead, and a
      // later one whose window lost a sign-in the app kept opens on that.
      const render = () => root.render(<StrictMode><FirstInstall onStartHere={() => {
        started = false;
        startPackaged();
      }} /></StrictMode>);
      const ask = () => void initI18n(appWindowAccount()).then(render, render);
      void (error.firstStart ? openKeptAccountsOnFirstStart() : openSignInKeptBeyondWindow()).then((opened) => { if (!opened) ask(); }, ask);
      return;
    }
    failed(error);
  });
}

// Each start that fails is shown anew: drawn in the same place, the screen
// kept the last try's "다시 시도하는 중…" and took no press (2026-11-06).
let failedStarts = 0;

function failed(error: unknown) {
  // The app's own server couldn't start: why, and what can be done without it.
  if (error instanceof LocalServerFailedError) {
    const problem = { reason: error.reason, message: error.message, backupAt: error.backupAt };
    const attempt = ++failedStarts;
    const render = () => root.render(<StrictMode><StartupRecoveryScreen key={attempt} problem={problem} onStartAgain={() => {
      started = false;
      startPackaged();
    }} /></StrictMode>);
    void initI18n(appWindowAccount()).then(render, render);
    return;
  }
  if (error instanceof ServerKeyChangedError) {
    const render = () => root.render(<StrictMode><ServerKeyChangedScreen origin={error.origin} pin={error.pin} /></StrictMode>);
    void initI18n(appWindowAccount()).then(render, render);
    return;
  }
  root.render(error instanceof Error ? error.message : String(error));
}

startPackaged();

// The offline worker, its idle warm-up and the notice of a new build.
registerServiceWorker(announceUpdateReady);
reloadAfterStartWithoutServer();
// A module a click needs that a newer build no longer has says so.
watchStaleBuild();
// A build file this browser kept cut short is fetched anew; a style sheet so
// loads the page again once it is at rest (failedAppFiles.ts).
watchCutAppFiles(() => reloadWhenAtRest({ shown: true, why: "cut-style" }));
watchOverflowTitles();
watchIconTips();
watchFieldRefusals();
fitEmojiToTheirBoxes();
// A large page has its faces loaded whole, not piece by piece as its text asks (largePageFonts.ts).
loadFontsWholeOnLargePages();
watchPointerMoves();
watchTypingFade();
watchFocusThroughWaits();
watchSwitchTurns();
scrollWindowScreensByKeys();
watchWebKitPressFocus();
settleViewportKeys();
watchSoftKeyboard();
watchKeyboardDownEndsEditing();
watchCommentBoxInSight();
// What the generation before Leafen kept here goes.
forgetRetiredGenerationValues();
