import { Suspense, useEffect, useLayoutEffect, useRef, useState } from "react";
import { lazyScreen } from "@/lib/lazyScreen";
import { isPackagedClient } from "@/lib/packagedClient";
import { appWindowHere } from "@/lib/desktopLanding";
import { isPhoneApp, servicesInAppWindow } from "@/lib/packagedOrigins";
import { underTabs } from "@/lib/windowTab";
import { chooserAt, pagesAddressAtRoot } from "@/lib/pagesEntrance";
import { askBeforeLeavingScreens } from "@/lib/screenLeaveAsks";
import { replaceRoute, routeInfoFromPath, usePathname } from "@/lib/router";
import { legacyServerAdminAddress } from "@/components/settings/settingsWindowModel";
import { noteServerAdminCameFrom } from "@/components/serverAdmin/serverAdminModel";
import { LeafenTransportError } from "@/apiTransport";
import type { GraphOperation } from "@/contentGraph";
import type { Session } from "@/types";
import { createNativePageMutationOutboxBrowser } from "@/lib/nativePageMutationBrowser";
import { graphWriteWaitsForServer } from "@/lib/nativePageMutationFailure";
import { blockChangeTextOf } from "@/lib/blockChangeText";
import { createDiagnosticReference } from "@/lib/diagnosticTrace";
import { hearBlockChangesAnswered } from "@/lib/blockChangesRefused";
import { keepContentGraphOutbox, sendContentGraphChangeNow } from "@/lib/contentGraphSend";
import { keptChangeRoutes } from "@/lib/keptChangeRoutes";
import { sendKeptPageMetadata } from "@/lib/nativePageMetadata";
import { sendPageText } from "@/lib/keptChangeTaken";
import { sendPageCreationHere } from "@/lib/pageCreationService";
import { localLockPending } from "@/lib/localLock";
import { tellKeptChanges } from "@/lib/pageTextBehindKeptChanges";
import { holdFormDraftLeft, holdRefusedForms } from "@/lib/formDraftsHeld";
import { keepTypedDrafts, recoverTypedDrafts, withTypedDraftsDiscarded } from "@/lib/typedDraftSender";
import { putBackCutPastesLeft } from "@/lib/cutPastes";
import { followPagesToComeLeft } from "@/lib/pagesToCome";
import { takeLeftPageText } from "@/lib/leftPageTextSend";
import { AuthenticatedAccountGates } from "./AuthenticatedAccountGates";
import LocalLockGate from "../LocalLockGate";
import { ProductLoadingScreen } from "../loading/ProductLoadingScreen";
import { ServerRestoredDialog } from "../product/ServerRestoredDialog";
import { loadAuthenticatedProduct } from "./authenticatedModules";
import { AnotherServerBand } from "../product/AnotherServerBand";
import { useAnotherServerHere } from "@/lib/anotherServer";
import { useSessionProfileSync } from "./useSessionProfileSync";
import { useAccountOutbox } from "./useAccountOutbox";
import type { WindowScreen } from "@/components/serviceChooser/ServiceWindow";
import { useGoesOnOnceSent } from "./useGoesOnOnceSent";
import { useTabRests } from "./useTabRests";
import { isAccountPageAddress, isServicePlace, isSignOutAddress, openServicePlace } from "./commonSignIn";
import { openAnewOnceServerBack } from "../../../../shared-web/src/openAnewOnceBack";
import { sayWhoseSignIn } from "../../../../shared-web/src/signedInByLink";

const AuthenticatedProduct = lazyScreen(loadAuthenticatedProduct, { entry: true });
/** Fetches the product's code ahead, so a screen handing over to it draws it in the same pass (lib/firstAdministratorStart.ts). */
export const preloadAuthenticatedProduct = () => AuthenticatedProduct.preload();
// The server's service chooser: a browser's root and the Mac and Windows app's
// window's (lib/pagesEntrance.ts).
const ServiceChooser = lazyScreen(() => import("@/components/serviceChooser/ServiceChooser").then((module) => ({ default: module.ServiceChooser })), { entry: true });
/** Fetches the chooser's code ahead, for a way in that lands on it (authenticatedModules.ts loadSessionWithChooser). */
export const preloadServiceChooser = () => ServiceChooser.preload();
// The server management page: the server's own, drawn on its own beside the chooser, not inside the pages (components/serverAdmin).
const ServerAdminPage = lazyScreen(() => import("@/components/serverAdmin/ServerAdminPage").then((module) => ({ default: module.ServerAdminPage })), { entry: true });
// The account's own page, every app's (commonSignIn.ts).
const AccountPage = lazyScreen(() => import("@/components/account/AccountPage").then((module) => ({ default: module.AccountPage })), { entry: true });
// The sign-out's own address, every app's (commonSignIn.ts).
const SignOutPage = lazyScreen(() => import("./SignOutPage").then((module) => ({ default: module.SignOutPage })), { entry: true });
// The Mac and Windows app's window naming the service it shows in its title bar (lib/serviceWindow.ts).
const ServiceWindow = lazyScreen(() => import("@/components/serviceChooser/ServiceWindow").then((module) => ({ default: module.ServiceWindow })), { standIn: () => null, entry: true });
const PackagedLinkOpener = lazyScreen(() => import("@/components/sidebar/PackagedLinkOpener").then((module) => ({ default: module.PackagedLinkOpener })), { standIn: () => null, entry: true });

/** Fetches the code of the screen an address opens at, for a page that starts there to draw it in its first pass (App.tsx preloadSignedIn). */
export const preloadScreenAt = (path: string): Promise<unknown> => ({
  pages: AuthenticatedProduct, chooser: ServiceChooser, server: ServerAdminPage, account: AccountPage, signOut: SignOutPage,
})[screenAt(path)].preload();

/** The account's outbox, its sends going with the session drawn last (useAccountOutbox.ts). */
function accountOutbox(now: () => Session) {
  const userId = now().user.id;
  return withTypedDraftsDiscarded(userId, createNativePageMutationOutboxBrowser({
    // A page's text taken already, its answer lost, is answered as taken (lib/keptChangeTaken.ts).
    send: (input, signal) => sendPageText(now(), input, signal),
    answeredCursor: (result) => result.receipt.cursor,
    // A database start the server makes goes by its own route (databaseStartKept.ts), loaded when one is sent;
    // so do rows going to the trash or out of it (rowTrashKept.ts), a row's values written by its page's route (rowValuesKept.ts), a row's page moved
    // (rowMoveKept.ts), a database item's copy (rowCopyKept.ts) and a form as its builder saves it (formSaveKept.ts), each taken at once when its module is loaded already (keptChangeRoutes.ts).
    sendGraph: ({ mutationId, operations, pageId, words, typing, pageKind, replacesPage, start, rowTemplates, rowTrash, rowValues, rowMove, rowCopy, formSave, inTurn },
      signal) => {
      const session = now();
      return start
        ? (keptChangeRoutes.start?.(session, { mutationId, pageId, start }, signal)
          ?? import("@/lib/databaseStartKept").then(({ sendKeptDatabaseStart }) => sendKeptDatabaseStart(session, { mutationId, pageId, start }, signal)))
        : rowTrash ? (keptChangeRoutes.rowTrash?.(session, { mutationId, rowTrash }, signal)
          ?? import("@/lib/rowTrashKept").then(({ sendKeptRowTrash }) => sendKeptRowTrash(session, { mutationId, rowTrash }, signal)))
        : rowValues ? (keptChangeRoutes.rowValues?.(session, { mutationId, rowValues }, signal)
          ?? import("@/lib/rowValuesKept").then(({ sendKeptRowValues }) => sendKeptRowValues(session, { mutationId, rowValues }, signal)))
        : rowMove ? (keptChangeRoutes.rowMove?.(session, { mutationId, rowMove }, signal)
          ?? import("@/lib/rowMoveKept").then(({ sendKeptRowMove }) => sendKeptRowMove(session, { mutationId, rowMove }, signal)))
        : rowCopy ? (keptChangeRoutes.rowCopy?.(session, { mutationId, rowCopy }, signal)
          ?? import("@/lib/rowCopyKept").then(({ sendKeptRowCopy }) => sendKeptRowCopy(session, { mutationId, rowCopy }, signal)))
        : formSave ? (keptChangeRoutes.formSave?.(session, { mutationId, pageId, formSave }, signal)
          ?? import("@/lib/formSaveKept").then(({ sendKeptFormSave }) => sendKeptFormSave(session, { mutationId, pageId, formSave }, signal)))
        : sendContentGraphChangeNow(session, pageId, { mutationId, operations: operations as GraphOperation[], ...(pageKind ? { pageKind } : {}),
          ...(pageKind && replacesPage ? { replacesPage } : {}), ...blockChangeTextOf({ words, typing }), ...(rowTemplates ? { rowTemplates } : {}),
          ...(inTurn ? { inTurn } : {}) }, signal);
    },
    // Not loaded, as the server went out of reach since, it waits as the change does: refused, its lines would go.
    remakeGraph: (...change) => keptChangeRoutes.remake?.(now(), ...change)
      ?? import("@/lib/blockChangeRemade").catch((error: unknown) => { throw new LeafenTransportError(createDiagnosticReference(), error); })
        .then(({ sendChangeMadeAgain }) => sendChangeMadeAgain(now(), ...change)),
    sendMetadata: (input, signal) => sendKeptPageMetadata(now(), input, signal),
    sendPageCreation: (input, signal) => sendPageCreationHere(now(), input, signal),
    userId, waitsForServer: graphWriteWaitsForServer,
    // What a tab gone kept as it was typed goes in as the store opens (lib/typedDraftSender.ts), then the text it wrote down of its pages (lib/leftPageTextSend.ts).
    takeLeftBeside: (store) => recoverTypedDrafts(userId, store, (draft) => holdFormDraftLeft(userId, draft),
      async (draft) => (await import("@/components/comments/commentDraftsKept")).takeCommentDraftLeft(userId, draft)).catch(() => undefined).then(() => takeLeftPageText(now())),
  }));
}

/** Past the account's first steps, says whose account a device link signed this browser in to (shared-web signedInByLink.ts). */
function WhoseSignIn() {
  useEffect(() => sayWhoseSignIn(), []);
  return null;
}

/** One account owns the outbox even while restored data requires account setup. */
export function AuthenticatedSession({ session, onSession }: {
  session: Session;
  onSession(session: Session | null): void;
}) {
  // One for the account in this tab, however often the session is drawn anew (useAccountOutbox.ts).
  const outbox = useAccountOutbox(session, accountOutbox);
  // Each key typed in a title-like field is kept on this device for the account (lib/typedDraftSender.ts).
  useLayoutEffect(() => keepTypedDrafts(session.user.id), [session.user.id]);
  // The outbox holds what asks about the pages it makes until made once a
  // drawing of it shows, not as it is made (lib/nativeGraphPagesWaiting.ts).
  // Before any part's own first reads.
  useLayoutEffect(() => outbox.tellPagesNotYetMade(), [outbox]);
  useTabRests(session, outbox);
  useGoesOnOnceSent(session, outbox);
  // A page's text kept here goes behind the changes it keeps (lib/pageTextBehindKeptChanges.ts).
  useLayoutEffect(() => tellKeptChanges(outbox), [outbox]);
  // What a paste of a tab gone since left in the trash goes back where it was cut from (lib/cutPastes.ts).
  useEffect(() => putBackCutPastesLeft(session), [session]);
  // What the server couldn't bring of the pages one pasted is said (lib/pagesToCome.ts).
  useEffect(() => followPagesToComeLeft(session), [session]);
  // Every change to a page's content this account makes waits in it (lib/contentGraphSend).
  useEffect(() => keepContentGraphOutbox(session.user.id, outbox), [outbox, session.user.id]);
  // One refused gives the words of its blocks back, its page closed or this page of the browser opened since too (lib/blockChangesRefused.ts).
  const sessionNow = useRef(session);
  useLayoutEffect(() => { sessionNow.current = session; }, [session]);
  useEffect(() => hearBlockChangesAnswered(outbox.subscribeGraphLane, (...refused) => {
    void import("@/lib/refusedWordsBack").then(({ putRefusedWordsBack }) => putRefusedWordsBack(sessionNow.current, ...refused)).catch(() => undefined);
  }), [outbox]);
  // A form the server refuses once it went stays for its builder (lib/formDraftsHeld.ts).
  useEffect(() => holdRefusedForms(outbox), [outbox]);
  useSessionProfileSync(session, onSession);
  // The product reads its copies as it opens, and those of a lock still closed
  // can't be read: unlocked, it opens anew with them (2026-11-04: unlocking
  // away from the server left an empty workspace).
  const [unlocks, setUnlocks] = useState(0);
  // A lock still closed is asked about first, alone: what the server's new
  // data means for this device's changes waits for it, and can't count them
  // before (2026-11-06: both windows came up at once, the count "being worked out").
  const [lockSettled, setLockSettled] = useState(() => !localLockPending(session.user.id));
  // Asked again over the product drawn, the lock turned on in another tab: the window about the server's data waits for it too.
  const [lockAskedAgain, setLockAskedAgain] = useState(false);
  // The Mac and Windows app's window shows the services as a browser's tab
  // does, each at its address, its title bar naming the one shown.
  const [inApp] = useState(appWindowHere);
  const [servicesHere] = useState(servicesInAppWindow);
  const [tabsHere] = useState(underTabs);
  // The bare root is the service chooser; a root naming a place of
  // the pages goes to their entrance first (a link the server made, an
  // invitation just taken, another account's workspace to open).
  const pathname = usePathname();
  const toPages = pagesAddressAtRoot(window.location);
  useLayoutEffect(() => { if (toPages) replaceRoute(toPages); }, [toPages]);
  // The phone's app draws no service: one its page came to — a link to another server's, a sign-in's end — opens in the
  // phone's browser, this page at its start (lib/serviceOnPhone.ts).
  const toBrowser = isPhoneApp() && isServicePlace(pathname);
  useEffect(() => {
    if (toBrowser) openServicePlace(`${window.location.pathname}${window.location.search}${window.location.hash}`, true);
  }, [toBrowser]);
  // A service beside the pages isn't drawn by the app's window's own page: the window goes to it, this page at its start screen (ServiceWindow.tsx).
  const chooser = !toPages && (chooserAt({ pathname, search: window.location.search, hash: window.location.hash })
    || (servicesHere && isServicePlace(pathname))
    // Under the row of tabs this page is the start screen's: one of the pages opens in a tab (ServiceWindow.tsx).
    || (tabsHere && screenAt(`${pathname}${window.location.search}`) === "pages"));
  // A settings address naming a server section — the former server console's,
  // the server's notices', a guide's — opens the server management page.
  const toServerAdmin = legacyServerAdminAddress(pathname, window.location.search);
  useLayoutEffect(() => {
    if (!toServerAdmin) return;
    // The place it names to go back to (an app's "외부 접속 켜기") is where the page's way back goes.
    noteServerAdminCameFrom(new URLSearchParams(window.location.search).get("from"));
    replaceRoute(toServerAdmin);
  }, [toServerAdmin]);
  const serverAdmin = !toServerAdmin && routeInfoFromPath(pathname).kind === "server";
  const accountPage = isAccountPageAddress(pathname);
  const signOutPage = isSignOutAddress(pathname);
  const another = useAnotherServerHere();
  // The pages and the server's settings read again by themselves once their server is back.
  useEffect(() => (accountPage || chooser ? openAnewOnceServerBack() : undefined), [accountPage, chooser]);
  // A move between those screens takes the one left down: what it holds unsaved asks first (lib/screenLeaveAsks.ts).
  useEffect(() => askBeforeLeavingScreens((from, to) => screenAt(from) !== screenAt(to)), []);
  // Its "페이지" card draws the pages on its own frame: their code comes while the chooser shows.
  useEffect(() => { if (chooser && lockSettled) void AuthenticatedProduct.preload(); }, [chooser, lockSettled]);
  // One boundary over the account's steps and the product: a step that ends
  // (the language) stays up until the product's code is there, instead of the
  // loading screen's blank moment between them.
  const lock = <LocalLockGate userId={session.user.id} onUnlocked={() => setUnlocks((count) => count + 1)}
    onSettled={() => { setLockSettled(true); setLockAskedAgain(false); }} onAskedAgain={() => setLockAskedAgain(true)} />;
  return <>
    <Suspense fallback={<ProductLoadingScreen source="workspace" />}>
      {/* Signing out asks nothing the account's first steps ask (its language, 2-step verification): someone who
          only used a service hasn't been through them. The lock is asked as everywhere: what waits behind it counts. */}
      {signOutPage ? <>
        {lock}
        {lockSettled ? <SignOutPage key={unlocks} session={session} onSession={onSession} outbox={outbox} /> : <ProductLoadingScreen source="workspace" />}
      </> : <AuthenticatedAccountGates session={session} onSession={onSession}>
        {lock}
        {lockSettled ? <WhoseSignIn /> : null}
        {/* Behind a lock still closed the product isn't drawn: it can't read its
            copies yet and said "워크스페이스 없음" there; unlocked or
            skipped, it opens as the lock leaves it. */}
        {!lockSettled || toPages || toServerAdmin || toBrowser ? <ProductLoadingScreen source="workspace" />
          : chooser
            ? <ServiceChooser key={unlocks} session={session} onSession={onSession} outbox={outbox} inApp={inApp} />
            : serverAdmin ? <ServerAdminPage key={unlocks} session={session} />
            : accountPage ? <AccountPage key={unlocks} session={session} onSession={onSession} outbox={outbox} />
            : <AuthenticatedProduct key={unlocks} session={session} onSession={onSession} pageMutationOutbox={outbox} />}
      </AuthenticatedAccountGates>}
    </Suspense>
    {another && (signOutPage || chooser || serverAdmin || accountPage) ? <AnotherServerBand over /> : null}
    <ServerRestoredDialog mutationOutbox={outbox} session={session} held={!lockSettled || lockAskedAgain} />
    {servicesHere && lockSettled ? <Suspense fallback={null}>
      <ServiceWindow session={session} outbox={outbox}
        screen={chooser && !tabsHere ? "chooser" : screenAt(`${pathname}${window.location.search}${window.location.hash}`)} />
    </Suspense> : null}
    {/* The app's links, taken here while signed in (another server's sign-in and the first start take their own). */}
    {isPackagedClient() ? <Suspense fallback={null}>
      <PackagedLinkOpener />
    </Suspense> : null}
  </>;
}

/**
 * Which of the server's screens an address of a browser's tab, or of the app's window, shows, as the
 * session above chooses one: the pages, the service chooser at the root, the
 * server's page, the account's or the sign-out's.
 */
function screenAt(path: string): WindowScreen {
  const address = new URL(path, window.location.origin);
  if (pagesAddressAtRoot(address)) return "pages";
  if (chooserAt(address)) return "chooser";
  if (legacyServerAdminAddress(address.pathname, address.search) || routeInfoFromPath(address.pathname).kind === "server") return "server";
  if (isSignOutAddress(address.pathname)) return "signOut";
  return isAccountPageAddress(address.pathname) ? "account" : "pages";
}
