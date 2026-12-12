import { Suspense, useEffect, useLayoutEffect, useMemo, useState } from "react";
import { lazyScreen } from "@/lib/lazyScreen";
import { isPackagedClient } from "@/lib/packagedClient";
import { desktopLandingHere } from "@/lib/desktopLanding";
import { chooserAt, pagesAddressAtRoot } from "@/lib/pagesEntrance";
import { askBeforeLeavingScreens } from "@/lib/screenLeaveAsks";
import { replaceRoute, routeInfoFromPath, usePathname } from "@/lib/router";
import { legacyServerAdminAddress } from "@/components/settings/settingsWindowModel";
import { noteServerAdminCameFrom } from "@/components/serverAdmin/serverAdminModel";
import { useDesktopHandoff } from "@/lib/desktopHandoff";
import type { GraphOperation } from "@/contentGraph";
import type { Session } from "@/types";
import { createNativePageMutationOutboxBrowser } from "@/lib/nativePageMutationBrowser";
import { graphWriteWaitsForServer } from "@/lib/nativePageMutationFailure";
import { blockChangeTextOf } from "@/lib/blockChangeText";
import { keepContentGraphOutbox, sendContentGraphChangeNow } from "@/lib/contentGraphSend";
import { keptChangeRoutes } from "@/lib/keptChangeRoutes";
import { sendKeptPageMetadata } from "@/lib/nativePageMetadata";
import { sendPageText } from "@/lib/keptChangeTaken";
import { sendPageCreationHere } from "@/lib/pageCreationService";
import { localLockPending } from "@/lib/localLock";
import { tellKeptChanges } from "@/lib/pageTextBehindKeptChanges";
import { keepTypedDrafts, recoverTypedDrafts, withTypedDraftsDiscarded } from "@/lib/typedDraftSender";
import { takeLeftPageText } from "@/lib/leftPageTextSend";
import { AuthenticatedAccountGates } from "./AuthenticatedAccountGates";
import LocalLockGate from "../LocalLockGate";
import { ProductLoadingScreen } from "../loading/ProductLoadingScreen";
import { ServerRestoredDialog } from "../product/ServerRestoredDialog";
import { useCommittedResourceDisposal } from "../product/useCommittedResourceDisposal";
import { loadAuthenticatedProduct } from "./authenticatedModules";
import { useSessionProfileSync } from "./useSessionProfileSync";
import { isAccountPageAddress } from "./commonSignIn";

const AuthenticatedProduct = lazyScreen(loadAuthenticatedProduct, { entry: true });
/** Fetches the product's code ahead, so a screen handing over to it draws it in the same pass (lib/firstAdministratorStart.ts). */
export const preloadAuthenticatedProduct = () => AuthenticatedProduct.preload();
// The server's service chooser: a browser's root, and a Mac or Windows app
// window in place of the pages (lib/pagesEntrance.ts, lib/desktopLanding.ts).
const ServiceChooser = lazyScreen(() => import("@/components/serviceChooser/ServiceChooser").then((module) => ({ default: module.ServiceChooser })), { entry: true });
/** Fetches the chooser's code ahead, for a way in that lands on it (authenticatedModules.ts loadSessionWithChooser). */
export const preloadServiceChooser = () => ServiceChooser.preload();
// The server management page: the server's own, drawn on its own beside the chooser, not inside the pages (components/serverAdmin).
const ServerAdminPage = lazyScreen(() => import("@/components/serverAdmin/ServerAdminPage").then((module) => ({ default: module.ServerAdminPage })), { entry: true });
// The account's own page, every app's (commonSignIn.ts); a Mac or Windows window opens it in the browser.
const AccountPage = lazyScreen(() => import("@/components/account/AccountPage").then((module) => ({ default: module.AccountPage })), { entry: true });
const PackagedLinkOpener = lazyScreen(() => import("@/components/sidebar/PackagedLinkOpener").then((module) => ({ default: module.PackagedLinkOpener })), { standIn: () => null, entry: true });

/** One account owns the outbox even while restored data requires account setup. */
export function AuthenticatedSession({ session, onSession }: {
  session: Session;
  onSession(session: Session | null): void;
}) {
  const outbox = useMemo(() => withTypedDraftsDiscarded(session.user.id, createNativePageMutationOutboxBrowser({
    // A page's text taken already, its answer lost, is answered as taken (lib/keptChangeTaken.ts).
    send: (input, signal) => sendPageText(session, input, signal),
    answeredCursor: (result) => result.receipt.cursor,
    // A database start the server makes goes by its own route (databaseStartKept.ts), loaded when one is sent;
    // so do rows going to the trash or out of it (rowTrashKept.ts), a row's values written by its page's route (rowValuesKept.ts), a row's page moved
    // (rowMoveKept.ts) and a database item's copy (rowCopyKept.ts), each taken at once when its module is loaded already (keptChangeRoutes.ts).
    sendGraph: ({ mutationId, operations, pageId, words, typing, pageKind, replacesPage, start, rowTemplates, rowTrash, rowValues, rowMove, rowCopy, inTurn },
      signal) => start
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
      : sendContentGraphChangeNow(session, pageId, { mutationId, operations: operations as GraphOperation[], ...(pageKind ? { pageKind } : {}),
        ...(pageKind && replacesPage ? { replacesPage } : {}), ...blockChangeTextOf({ words, typing }), ...(rowTemplates ? { rowTemplates } : {}),
        ...(inTurn ? { inTurn } : {}) }, signal),
    sendMetadata: (input, signal) => sendKeptPageMetadata(session, input, signal),
    sendPageCreation: (input, signal) => sendPageCreationHere(session, input, signal),
    userId: session.user.id, waitsForServer: graphWriteWaitsForServer,
    // What a tab gone kept as it was typed goes in as the store opens (lib/typedDraftSender.ts), then the text it wrote down of its pages (lib/leftPageTextSend.ts).
    takeLeftBeside: (store) => recoverTypedDrafts(session.user.id, store).catch(() => undefined).then(() => takeLeftPageText(session)),
  })), [session]);
  useCommittedResourceDisposal(outbox);
  // Each key typed in a title-like field is kept on this device for the account (lib/typedDraftSender.ts).
  useLayoutEffect(() => keepTypedDrafts(session.user.id), [session.user.id]);
  // The outbox in use holds what asks about the pages it makes until made:
  // an outbox this memo made for a screen drawn and thrown away holds none
  // (lib/nativeGraphPagesWaiting.ts). Before any part's own first reads.
  useLayoutEffect(() => outbox.tellPagesNotYetMade(), [outbox]);
  // A page's text kept here goes behind the changes it keeps (lib/pageTextBehindKeptChanges.ts).
  useLayoutEffect(() => tellKeptChanges(outbox), [outbox]);
  // Every change to a page's content this account makes waits in it (lib/contentGraphSend).
  useEffect(() => keepContentGraphOutbox(session.user.id, outbox), [outbox, session.user.id]);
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
  // A Mac or Windows window shows its start screen, but for the pages its
  // tabs kept from an earlier version while their changes are unsent here
  // (lib/desktopHandoff.ts).
  const [landingHere] = useState(desktopLandingHere);
  const shown = useDesktopHandoff(session, outbox, landingHere, lockSettled);
  // A browser's bare root is the service chooser; a root naming a place of
  // the pages goes to their entrance first (a link the server made, an
  // invitation just taken, another account's workspace to open).
  const pathname = usePathname();
  const toPages = landingHere ? null : pagesAddressAtRoot(window.location);
  useLayoutEffect(() => { if (toPages) replaceRoute(toPages); }, [toPages]);
  const chooser = !landingHere && !toPages && chooserAt({ pathname, search: window.location.search, hash: window.location.hash });
  // A settings address naming a server section — the former server console's,
  // the server's notices', a guide's — opens the server management page.
  const toServerAdmin = landingHere ? null : legacyServerAdminAddress(pathname, window.location.search);
  useLayoutEffect(() => {
    if (!toServerAdmin) return;
    // The place it names to go back to (an app's "외부 접속 켜기") is where the page's way back goes.
    noteServerAdminCameFrom(new URLSearchParams(window.location.search).get("from"));
    replaceRoute(toServerAdmin);
  }, [toServerAdmin]);
  const serverAdmin = !landingHere && !toServerAdmin && routeInfoFromPath(pathname).kind === "server";
  const accountPage = !landingHere && isAccountPageAddress(pathname);
  // A move between those screens takes the one left down: what it holds unsaved asks first (lib/screenLeaveAsks.ts).
  useEffect(() => landingHere ? undefined : askBeforeLeavingScreens((from, to) => screenAt(from) !== screenAt(to)), [landingHere]);
  // Its "페이지" card draws the pages on its own frame: their code comes while the chooser shows.
  useEffect(() => { if (chooser && lockSettled) void AuthenticatedProduct.preload(); }, [chooser, lockSettled]);
  // One boundary over the account's steps and the product: a step that ends
  // (the language) stays up until the product's code is there, instead of the
  // loading screen's blank moment between them.
  return <>
    <Suspense fallback={<ProductLoadingScreen source="workspace" />}>
      <AuthenticatedAccountGates session={session} onSession={onSession}>
        <LocalLockGate userId={session.user.id} onUnlocked={() => setUnlocks((count) => count + 1)}
          onSettled={() => { setLockSettled(true); setLockAskedAgain(false); }} onAskedAgain={() => setLockAskedAgain(true)} />
        {/* Behind a lock still closed the product isn't drawn: it can't read its
            copies yet and said "워크스페이스 없음" there; unlocked or
            skipped, it opens as the lock leaves it. */}
        {!lockSettled || shown === "checking" || toPages || toServerAdmin ? <ProductLoadingScreen source="workspace" />
          : (landingHere && shown === "start") || chooser
            ? <ServiceChooser key={unlocks} session={session} onSession={onSession} outbox={outbox} inApp={landingHere} />
            : serverAdmin ? <ServerAdminPage key={unlocks} session={session} />
            : accountPage ? <AccountPage key={unlocks} session={session} onSession={onSession} outbox={outbox} />
            : <AuthenticatedProduct key={unlocks} session={session} onSession={onSession} pageMutationOutbox={outbox} />}
      </AuthenticatedAccountGates>
    </Suspense>
    <ServerRestoredDialog mutationOutbox={outbox} session={session} held={!lockSettled || lockAskedAgain} />
    {/* The app's links, taken here while signed in (another server's sign-in and the first start take their own);
        the start screen hands its pages to the browser. */}
    {isPackagedClient() ? <Suspense fallback={null}>
      <PackagedLinkOpener handsToBrowser={landingHere && lockSettled && shown === "start"} />
    </Suspense> : null}
  </>;
}

/**
 * Which of the server's screens an address of a browser's tab shows, as the
 * session above chooses one: the pages, the service chooser at the root, the
 * server's page or the account's.
 */
function screenAt(path: string): "pages" | "chooser" | "server" | "account" {
  const address = new URL(path, window.location.origin);
  if (pagesAddressAtRoot(address)) return "pages";
  if (chooserAt(address)) return "chooser";
  if (legacyServerAdminAddress(address.pathname, address.search) || routeInfoFromPath(address.pathname).kind === "server") return "server";
  return isAccountPageAddress(address.pathname) ? "account" : "pages";
}
