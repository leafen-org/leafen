import { ServerConnectConsent } from "@/components/sidebar/ServerConnectConsent";
import { LocalAgentRequests } from "@/components/mcp/LocalAgentRequests";
import { startTransition, Suspense, useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { lazyScreen } from "@/lib/lazyScreen";
import { api } from "@/api";
import { AddAccountWindow } from "@/components/auth/AddAccountWindow";
import { AuthGate } from "@/components/auth/AuthGate";
import { useSignedOutPageGone } from "@/components/auth/usePageLoginWall";
import { PublicNotFound } from "@/components/PublicNotFound";
import { ServiceNotHere } from "@/components/ServiceNotHere";
import {
  authAddressSpent, authLinkWaitsWhileSignedIn, invitationBesideDeviceLink, keepLinkStillToSay, linkLeftAtSignIn,
  linkLeftWhileSignedIn, openedAtPath, settleLinkLeftWhileSignedIn, signedInAuthAddress, signInAddressHeldForInvitation,
  signInAddressUnderPages,
  type LinkLeftWhileSignedIn,
} from "@/components/auth/initialAuthEntry";
import { SignedInLinkNotice } from "@/components/auth/SignedInLinkNotice";
import { goOnByInvitationSignedIn, goOnByLeftInvitation } from "@/components/auth/takeSignupInvitation";
import { deviceLinkGoesToService, leaveForDeviceLinkService, ownDeviceLinkRetired } from "@/components/auth/ownDeviceLink";
import { loadAuthenticatedSession, SignedInCodeAhead } from "@/components/auth/authenticatedModules";
import { BoxFaultToast } from "@/components/BoxFaultToast";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { ProductLoadingScreen } from "@/components/loading/ProductLoadingScreen";
import { SharedPageLoading } from "@/components/SharedPageLoading";
import { GuestAppLoading } from "@/components/apps/GuestAppLoading";
import { PublicFormLoading } from "@/components/forms/PublicFormLoading";
import { GuestAppView, PublicFormPage, PublicSiteView, SharedPageView, TakePage, ViewLinkView } from "@/components/publicEntryScreens";
import { PageAnalyticsRuntimeProvider } from "@/lib/pageAnalyticsRuntime";
import { ProductToastProvider, useProductToast } from "@/lib/productToast";
import { SlowScreenLoadNotice } from "@/components/product/SlowScreenLoadNotice";
import { PAGES_PATH, replaceRoute, routeInfoFromPath, usePathname } from "@/lib/router";
import { fetchRuntimeConfig, refreshRuntimeConfig } from "@/lib/runtimeConfigService";
import { useAnotherServerHere } from "@/lib/anotherServer";
import { goOnWithout } from "../../shared-web/src/passedOver";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { clearSessionIfCurrent, followSessionRenewals, followStoredSession, loadSession, signedInAgain } from "@/lib/authSessionStore";
import { rememberReauthReturnPath, signedInSignInAddressGoesTo, signOutComesBackTo } from "@/lib/reauthReturnPath";
import { isPackagedClient } from "@/lib/packagedOrigins";
import { isServicePlace, isSignOutAddress, openSignOut, signInAddress } from "@/components/auth/commonSignIn";
import { goOnSignedInToService, servicePlaceAhead, signInStanding } from "@/components/auth/signInGoesOn";
import { useFirstSteps } from "@/components/auth/useFirstSteps";
import { endedSignIn, markEndedByServer, signedOutByHand, signedOutByServer, type SessionEndedBy } from "@/lib/signOutMarks";
import { followServersMoved, followTabSignInsRefused, tabsWaitFor } from "@/lib/windowTab";
import { hearSignInEnded } from "../../shared-web/src/openOnServer";
import { activeProfileId } from "@/lib/profileRegistry";
import { resetDocumentChrome } from "@/lib/documentChrome";
import { addingAccount, checkOtherAccount, endAddingAccount, subscribeServerAccounts } from "@/lib/serverAccounts";
import { onSignedOutResponse } from "@/lib/signedOutResponse";
import { takeOtherAccountSessionNotice } from "@/lib/productSignOut";
import { forgetOwnServerSignOut } from "@/lib/ownServerSignOut";
import { accountLanguageSettled } from "@/lib/accountLanguageSettled";
import { afterRestoredQuestion, serverDataChangedFor } from "@/lib/dataEpoch";
import { onUpdateReady } from "@/lib/updateReadyNotice";
import { afterStart } from "@/lib/startSettled";
import {
  createNativeFormService,
  nativeFormSurfaceBounds,
} from "@/lib/nativeFormService";
import type { Session } from "@/types";
import { i18next } from "@/i18n";
import { standaloneConsent } from "@/lib/standaloneConsent";
import { followQuickSearchSignOut } from "@/lib/quickSearchPlace";
import { quickSearchWithoutSearch } from "@/lib/quickSearchWindow";
import { useStillSignedIn } from "@/lib/stillSignedIn";

// The screens the address opens as the page loads, each drawn with its start and opened by no press (lazyScreen `entry`).
const AuthenticatedSession = lazyScreen(() => loadAuthenticatedSession().then((module) => ({
  default: module.AuthenticatedSession,
})), { entry: true });
/**
 * Fetches the signed-in page's code, to the screen the address opens at, and
 * has its parts stand ready to be drawn in one pass (lazyScreen.tsx): a page
 * drawn before them shows its loading screen, which React then keeps up for
 * 300 ms though the code came at once. The sign-in's own address opens the
 * place it leads to.
 */
export async function preloadSignedIn(path: string): Promise<void> {
  await AuthenticatedSession.preload();
  await (await loadAuthenticatedSession()).preloadScreenAt(signedInSignInAddressGoesTo() ?? path);
}
const PasskeyBrowserPage = lazyScreen(() => import("@/components/auth/PasskeyBrowserPage").then((module) => ({
  default: module.PasskeyBrowserPage,
})), { entry: true });
const AppSignInBrowserPage = lazyScreen(() => import("@/components/auth/AppSignInBrowserPage").then((module) => ({
  default: module.AppSignInBrowserPage,
})), { entry: true });
const AuthorizationFailedPage = lazyScreen(() => import("@/components/mcp/AuthorizationFailedPage").then((module) => ({
  default: module.AuthorizationFailedPage,
})), { entry: true });
const passkeyBrowserEntry = window.location.pathname === "/auth/passkey";
// An app signing in through this browser (AppSignInBrowserPage).
const appSignInBrowserEntry = window.location.pathname === "/auth/app";
// A service's address the server has no service for (ServiceNotHere): the router never brings this page to one (router.ts),
// and a device code's link that goes on at one was opened at its own address. An app's own page starts over at one as it
// goes to another server for it, and opens it from there (AuthenticatedSession.tsx, ServiceWindow.tsx).
const serviceNotHere = !isPackagedClient() && isServicePlace(openedAtPath) ? openedAtPath : "";

// Another account goes on in this tab: the place shown was the last one's, so
// it starts at the start — but at the sign-in's address on its way to a
// service, which takes whoever is signed in here, as after a sign-out
// (useProductSignOut.ts).
function leaveForOtherAccount() {
  resetDocumentChrome();
  if (!servicePlaceAhead(window.location.pathname)) replaceRoute("/");
}

function ProductApp({ initialSession }: { initialSession: Session | null }) {
  const [session, setSession] = useState<Session | null>(initialSession);
  const heldSession = useRef(session);
  heldSession.current = session;
  // Whether this page has been signed in since it loaded: its sign-in screen
  // then isn't the one a page link brings someone to (2026-11-06: signing out
  // in another tab left this one saying "거의 다 됐습니다! …").
  const hadSession = useRef(false);
  if (session) hadSession.current = true;
  const [sessionEnded, setSessionEnded] = useState<SessionEndedBy>(false);
  // A members' form opened signed out: the sign-in screen shows at the
  // form's address, naming its workspace, and comes back to it (reauthReturnPath.ts).
  const [formSignIn, setFormSignIn] = useState(false);
  useEffect(() => { if (session) setFormSignIn(false); }, [session]);
  const pathname = usePathname();
  const route = routeInfoFromPath(pathname);
  // A page's address no page answers to, opened signed out: "찾지 못함", not the sign-in (usePageLoginWall.ts).
  const pageGone = useSignedOutPageGone(!session && !hadSession.current && route.kind === "page");
  // An auth link opened while signed in (AuthGate.tsx): its step shows here
  // until it's done or left; reached inside the app, the page starts again to
  // read its link, and a device code or setup link goes home.
  const [authLink, setAuthLink] = useState(() => !!initialSession && authLinkWaitsWhileSignedIn());
  // Someone else's invitation or device link, which this signed-in browser
  // doesn't use: said, not dropped — once the server still takes the stored
  // sign-in. One it no longer takes signs out and the sign-in screen uses the
  // link (2026-10-28: an ended sign-in dropped the invitation with it). It is
  // taken or said, and leaves the address, once the page reads in the
  // account's language, which a reload may bring (lib/accountLanguageSettled.ts);
  // unsaid, it goes with the tab through that reload (initialAuthEntry.ts).
  // The notice belongs to the sign-in it was said to, gone with it. Links are
  // said one after another — someone else's device link, then the invitation
  // its page carried beside it — the next once the one shown is closed; the
  // one still to come goes with the tab through a reload (initialAuthEntry.ts).
  // The question about a restored server's copies comes first, alone: the link
  // waits unsaid, so it goes on through the reload that takes the server's
  // data anew too (afterRestoredQuestion). The account's own invitation, which
  // goes on to another page, is taken before it (goOnByLeftInvitation).
  const [leftLinks, setLeftLinks] = useState<LinkLeftWhileSignedIn[]>([]);
  const sayLinks = useCallback((links: LinkLeftWhileSignedIn[]) => {
    keepLinkStillToSay(links[1] ?? null);
    setLeftLinks(links);
  }, []);
  const leftLink = leftLinks[0] ?? null;
  // A device link to a service's page is nothing to say: this app waits and leaves for it.
  const [serviceAhead, setServiceAhead] = useState(() => !!initialSession && deviceLinkGoesToService());
  // The sign-in's first steps, shown before it goes on to a service.
  const { show: showFirstSteps, shown: inFirstSteps, screen: firstSteps } = useFirstSteps(session, setSession);
  useEffect(() => {
    const link = initialSession ? linkLeftWhileSignedIn() : null;
    if (!initialSession || !link) return undefined;
    const toService = deviceLinkGoesToService();
    let current = true;
    void signInStanding(initialSession).then(async (standing) => {
      const live = standing !== "ended";
      // Its first steps come before it goes on to a service: the one whose invitation the sign-in's address carries, or whose page the device link goes on at.
      const toInvitation = link.kind === "invitation" && signInAddressHeldForInvitation();
      if (current && standing === "steps" && (toService || toInvitation)) await new Promise<void>(showFirstSteps);
      // Its password chosen in them, the sign-in is another.
      const held = () => heldSession.current ?? initialSession;
      // The code of the person's own sign-in ends; one an app of theirs made as another account isn't used, and the
      // service opens as who is signed in here, as its own address does.
      if (current && live && toService) {
        await ownDeviceLinkRetired(held(), link);
        settleLinkLeftWhileSignedIn();
        leaveForDeviceLinkService();
        return;
      }
      if (current) setServiceAhead(false);
      if (live && toInvitation && await goOnByInvitationSignedIn(held(), link.token)) return;
      if (live) await accountLanguageSettled();
      if (!current || !live) return;
      // A sign-in of the person's own carried here from another address goes on with nothing said, its code ended
      // (ownDeviceLink.ts); an invitation in the page it went on at is then taken or said — after someone else's
      // device link, which is said first (2026-12-11: the invitation went without a word).
      const own = await ownDeviceLinkRetired(held(), link);
      const beside = invitationBesideDeviceLink(link);
      const links = [...(own ? [] : [link]), ...(beside ? [beside] : [])];
      if (current && links[0] && await serverDataChangedFor(initialSession.user.id)) {
        if (links[0].kind === "invitation" && await goOnByLeftInvitation(held(), links[0].token)) return;
        if (current) await afterRestoredQuestion(initialSession.user.id);
      }
      if (!current) return;
      settleLinkLeftWhileSignedIn();
      sayLinks(links);
    });
    return () => { current = false; };
  }, [initialSession, sayLinks, showFirstSteps]);
  // One the sign-in screen signed in through but couldn't use — an invitation
  // the address carried, a device code's page's too — is said the same way in
  // place, once the page reads in the account's language (takeSignupInvitation.ts).
  const signedInId = session?.user.id ?? "";
  useEffect(() => {
    const link = signedInId ? linkLeftAtSignIn() : null;
    if (!link) return undefined;
    let current = true;
    void accountLanguageSettled().then(() => current ? afterRestoredQuestion(signedInId) : undefined).then(() => {
      if (!current || linkLeftAtSignIn() !== link) return;
      settleLinkLeftWhileSignedIn();
      sayLinks([link]);
    });
    return () => { current = false; };
  }, [sayLinks, signedInId]);
  useEffect(() => { if (!session) setLeftLinks([]); }, [session]);
  const { dismissErrors, dismissMessage, notify } = useProductToast();
  useEffect(() => {
    if (!session || authLink) return undefined;
    if (signInAddressUnderPages(pathname)) { replaceRoute(PAGES_PATH); return undefined; }
    const action = signedInAuthAddress(pathname);
    // A service's invitation in the sign-in's address is taken before the address goes on (goOnByInvitationSignedIn).
    if (action === "home" && signInAddressHeldForInvitation()) return undefined;
    // On to a service once the server says it still takes this sign-in, its
    // first steps done; one that sends the person back all the same leaves
    // them at the start, told so, with the way to sign in anew.
    const service = servicePlaceAhead(pathname);
    // Their last screen, with the recovery codes to keep, stays until its button, whatever the server says of the sign-in by then.
    if (service && inFirstSteps) return undefined;
    if (service) return goOnSignedInToService(session, service, { showFirstSteps, sentBack: () => {
      replaceRoute("/");
      notify(i18next.t("authGate:serviceSentBack"), "error", {
        label: i18next.t("authGate:serviceSentBackSignIn"), onClick: () => openSignOut(service), autoDismissMs: null,
      });
    } });
    if (action === "home" || (action === "gate" && authAddressSpent(pathname))) replaceRoute(signedInSignInAddressGoesTo() ?? "/");
    else if (action === "gate") window.location.reload();
    return undefined;
  }, [authLink, inFirstSteps, notify, pathname, session, showFirstSteps]);
  useEffect(() => { if (!session) setAuthLink(false); }, [session]);
  // Signed out, the command search's window has no search to open (quickSearchWindow.ts).
  useEffect(() => { if (!session) quickSearchWithoutSearch(); }, [session]);
  useEffect(() => (session ? followQuickSearchSignOut(session) : undefined), [session]);
  // The sign-out's address with nobody signed in has nothing to end: it is the sign-in that comes back to its place.
  useEffect(() => { if (!session && isSignOutAddress(pathname)) replaceRoute(signInAddress(signOutComesBackTo() ?? undefined)); }, [pathname, session]);
  // Another account signing in beside this one, in a window over the page; a
  // provider's way back to a new page goes on as an auth link does.
  const adding = useSyncExternalStore(subscribeServerAccounts, addingAccount);
  useEffect(() => { if (!session) endAddingAccount(); }, [session]);
  // Another account signing in closes the notice that an earlier one's
  // server session stayed open (productSignOut.ts).
  useEffect(() => {
    const message = session ? takeOtherAccountSessionNotice(session.user.id) : null;
    if (message) dismissMessage(message);
  }, [dismissMessage, session]);
  // A sign-in that ends takes its failures with it: what stopped working as it
  // ended isn't said over the sign-in screen (2026-11-06: "댓글을 불러오지
  // 못했습니다" stayed up after another device ended the session).
  useEffect(() => { if (!session) dismissErrors(); }, [dismissErrors, session]);
  // What "모든 계정에서 로그아웃" left signed in.
  useStillSignedIn();
  const formService = useMemo(
    () => createNativeFormService(api, () => session),
    [session],
  );

  // A sign-in renewed on a request, here or in another tab, carries on.
  useEffect(() => (session ? followSessionRenewals(session) : undefined), [session]);

  // What a service beside the pages keeps here of an account whose sign-in ended goes, whichever app was open then.
  useEffect(() => afterStart(() => {
    void import("@/lib/accountDeviceCopies").then(({ forgetCopiesLeftHere, letGoOfEndedSignInsInServices }) => { letGoOfEndedSignInsInServices(); forgetCopiesLeftHere(); }, () => undefined);
  }), [session?.user.id]);

  useEffect(() => followStoredSession(() => heldSession.current, (next) => {
    const session = heldSession.current;
    // A sign-out asked for in another tab keeps no place here either.
    if (session && !next && signedOutByHand(session)) replaceRoute("/");
    else if (session) rememberReauthReturnPath(session.user.id);
    if (session && next && session.user.id !== next.user.id) leaveForOtherAccount();
    // One the server ended, which another tab learned first, is said here too.
    setSessionEnded(session && !next ? signedOutByServer(session) : false);
    setSession(next);
  }), []);

  // The server refused the sign-in the app keeps for an account of this server as a tab of it signed in again: a
  // request of this page's learns whether its own is over, which then goes as below — another account's, with that
  // account's own sign-in, as its list is read (serverAccounts.ts).
  useEffect(() => followServersMoved(), []);
  useEffect(() => (session ? followTabSignInsRefused((profile, userId) => {
    if (profile !== activeProfileId()) return;
    if (userId === session.user.id) void api.listAuthSessions(session).catch(() => undefined);
    else void checkOtherAccount(userId);
  }) : undefined), [session]);

  // A screen that holds the server open and asks it nothing meanwhile — the start screen, the account's page — hears
  // from its socket that the sign-in ended: a request of this page's learns whether it is over, which then goes as below.
  useEffect(() => (session ? hearSignInEnded(() => void api.listAuthSessions(session).catch(() => undefined)) : undefined), [session]);

  // The server no longer takes this browser's sign-in: the sign-in screen
  // says so, and signing in as the same person opens this place again. The
  // changes this device holds for the account stay to be sent then, and the
  // rest of what it keeps of the account goes, as at a sign-out. One the
  // person signed out of in another tab keeps no place, as above, and the
  // next sign-in opens the start page: a tab of the app holds its own sign-in
  // and learns of that sign-out only from this answer.
  useEffect(() => {
    if (!session) return undefined;
    return onSignedOutResponse((token) => { void (async () => {
      if (token !== session.token) return;
      const byHand = signedOutByHand(session);
      // One that ended with the server's data says so (lib/dataEpoch.ts). The account's tabs wait for it too.
      if (!byHand) rememberReauthReturnPath(session.user.id);
      // Signed in again in another window meanwhile, the account's tabs wait for nothing, and this page goes on in that sign-in, below.
      const again = await signedInAgain(session);
      if (!byHand && !again) await tabsWaitFor(session.user.id);
      const ended = byHand || again ? false : await markEndedByServer(session);
      await clearSessionIfCurrent(session, true);
      if (heldSession.current?.token !== session.token) return;
      // Ended by the server, what this device keeps of the account goes as at
      // a sign-out but the changes still to send (accountDeviceCopies.ts),
      // read while the app holding its outbox is open, taken once it closed.
      // One the person signed out of did so as they asked.
      const leave = byHand || loadSession()?.user.id === session.user.id ? null
        : await import("@/lib/accountDeviceCopies").then(({ endedSignInLeaves }) => endedSignInLeaves(session.user.id), () => null);
      if (heldSession.current?.token !== session.token) return;
      // A sign-in held here instead goes on. None held, it ended whoever
      // cleared it: another tab that learned it first may have, its clear
      // landing before this tab heard of it (2026-11-14, more often without
      // Web Locks, where the clears queue in IndexedDB), and the end is said
      // all the same.
      const replacement = loadSession();
      const forget = replacement?.user.id === session.user.id ? null : leave;
      if (replacement) {
        setSessionEnded(false);
        if (replacement.user.id !== session.user.id) leaveForOtherAccount();
        setSession(replacement);
        forget?.();
        return;
      }
      // Left at once with the product: a root it still showed would open home.
      if (byHand) replaceRoute("/");
      setSessionEnded(ended);
      setSession(null);
      forget?.();
    })().catch(() => {
      if (heldSession.current?.token !== session.token) return;
      setSessionEnded(endedSignIn(session));
      setSession(null);
    }); });
  }, [session]);

  // A public address opens for anyone at the server that is here: a sign-in another server gave is passed over on this
  // page (lib/anotherServer.ts), as its address may be a new server's by now.
  const another = useAnotherServerHere();
  const publicAddress = route.kind === "share" || route.kind === "form";
  useEffect(() => { if (session && another && publicAddress) goOnWithout(session.token); }, [another, publicAddress, session]);

  if (route.kind === "share") {
    return <Suspense fallback={<SharedPageLoading />}><SharedPageView token={route.shareId} session={session} /></Suspense>;
  }
  if (route.kind === "view") {
    return <Suspense fallback={<SharedPageLoading />}><ViewLinkView /></Suspense>;
  }
  // Each public address waits in its own screen's frame: an app's guest
  // link in the guest screen's, a form's in the form page's, not a shared
  // page's head and outline.
  if (route.kind === "appGuest") {
    return <Suspense fallback={<GuestAppLoading />}><GuestAppView /></Suspense>;
  }
  // What a link lets other Leafens take, and how, for whoever has it.
  if (route.kind === "take") return <Suspense fallback={null}><TakePage token={route.takeToken} /></Suspense>;
  // Signed in, a form's link opens as a page of the app (MemberFormPage).
  if (route.kind === "form" && !session && !formSignIn) {
    return (
      <Suspense fallback={<PublicFormLoading />}>
        <PublicFormPage
          bounds={nativeFormSurfaceBounds}
          service={formService}
          token={route.formToken}
          onSignIn={() => setFormSignIn(true)}
        />
      </Suspense>
    );
  }
  if (route.kind === "site") {
    return <Suspense fallback={<SharedPageLoading />}><PublicSiteView slug={route.siteSlug} /></Suspense>;
  }
  if (session && authLink) {
    return <AuthGate signedInAs={session.user.id} addingAccount={adding} onReturn={() => {
      endAddingAccount();
      setAuthLink(false);
      replaceRoute(PAGES_PATH);
    }} onSession={(next) => {
      endAddingAccount();
      setAuthLink(false);
      setSessionEnded(false);
      setSession(next);
    }} />;
  }
  // Signed out and signed in share one boundary, and signing in is a
  // transition: the sign-in or setup screen stays up until the signed-in app's
  // code is there, instead of the loading screen's blank moment between a
  // first run's steps (2026-11-06, the name step to the language step).
  if (!session && pageGone) return <PublicNotFound />;
  // Why an app's authorize address couldn't go on is read without signing in.
  const authorizeFailure = session ? null : standaloneConsent(window.location.href);
  if (authorizeFailure?.kind === "failed") {
    return <Suspense fallback={<ProductLoadingScreen source="workspace" />}><AuthorizationFailedPage failure={authorizeFailure.value} /></Suspense>;
  }
  if (!session) {
    return (
      <Suspense fallback={<ProductLoadingScreen source="workspace" />}>
        <AuthGate sessionEnded={sessionEnded} pageWall={!hadSession.current} onSession={(next) => {
          setSessionEnded(false);
          // A sign-in ends the mark of a sign-out asked for on the app's own server.
          forgetOwnServerSignOut();
          startTransition(() => setSession(next));
        }} />
        <SignedInCodeAhead />
      </Suspense>
    );
  }

  if (firstSteps) return firstSteps;
  if (serviceAhead) return <ProductLoadingScreen source="workspace" />;
  // The sign-in side's own address goes on from here alone, by the effect above: at once, or its invitation taken or the
  // sign-in asked about for a service first. The documents draw nothing there: drawn, a screen of theirs read the address as
  // one of its own and sent it to the start, its place lost.
  if (signedInAuthAddress(pathname) === "home") return <ProductLoadingScreen source="workspace" />;

  return (
    <Suspense fallback={<ProductLoadingScreen source="workspace" />}>
      <AuthenticatedSession key={session.user.id} session={session} onSession={setSession} />
      {leftLink ? <SignedInLinkNotice key={leftLink.kind === "device" ? `device ${leftLink.code}` : `invitation ${leftLink.token}`}
        session={session} link={leftLink}
        onClose={() => sayLinks(leftLinks.slice(1))} /> : null}
      {adding ? <AddAccountWindow onSession={(next) => {
        endAddingAccount();
        setSessionEnded(false);
        if (next.user.id !== session.user.id) resetDocumentChrome();
        setSession(next);
      }} /> : null}
      <ServerConnectConsent session={session} />
      <LocalAgentRequests session={session} />
    </Suspense>
  );
}

function RuntimeConfigLifecycle() {
  const { notify } = useProductToast();

  useEffect(() => onUpdateReady(({ message, reloadLabel, reload }) => (
    // It stays until taken: one who comes back to the tab still sees it.
    notify(message, "default", { label: reloadLabel, onClick: reload, autoDismissMs: null })
  )), [notify]);

  useEffect(() => {
    let mounted = true;
    let stopRetry = () => {};
    void fetchRuntimeConfig().then((runtimeConfig) => {
      if (!mounted) return;
      // With the server unreachable, its settings are read again once it may answer.
      if (runtimeConfig.unreachable) {
        stopRetry = retryWhenServerMayAnswer(() => {
          void refreshRuntimeConfig().then((next) => {
            if (!next.unreachable) stopRetry();
          });
        });
        return;
      }
      if (runtimeConfig.degradation) notify(runtimeConfig.degradation.message, "error");
    });
    return () => {
      mounted = false;
      stopRetry();
    };
  }, [notify]);

  return null;
}

export default function App({ initialSession }: { initialSession: Session | null }) {
  return (
    <ErrorBoundary scope="root" reloadOnRetry>
      <PageAnalyticsRuntimeProvider>
        <ProductToastProvider>
          <RuntimeConfigLifecycle />
          <SlowScreenLoadNotice />
          <BoxFaultToast />
          {passkeyBrowserEntry
            ? <Suspense fallback={<ProductLoadingScreen source="auth" />}><PasskeyBrowserPage initialSession={initialSession} /></Suspense>
            : appSignInBrowserEntry
              ? <Suspense fallback={<ProductLoadingScreen source="auth" />}><AppSignInBrowserPage initialSession={initialSession} /></Suspense>
              : serviceNotHere ? <ServiceNotHere address={serviceNotHere} />
                : <ProductApp initialSession={initialSession} />}
        </ProductToastProvider>
      </PageAnalyticsRuntimeProvider>
    </ErrorBoundary>
  );
}
