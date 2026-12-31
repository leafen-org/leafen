import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { Trans, useTranslation } from "react-i18next";
import { accessRequestKind, accessRequestWords, type AccessRequestOutcome } from "@/lib/accessRequests";
import { SendIcon } from "@/components/icons";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { api } from "@/api";
import { loadSession } from "@/lib/authSessionStore";
import { useLinkTakenOutOf } from "@/lib/linkTakenOut";
import { resetDocumentChrome } from "@/lib/documentChrome";
import { PAGES_PATH, replaceRoute } from "@/lib/router";
import { AppUnavailableNotice, useAppAvailability } from "@/components/apps/AppUnavailable";
import { openWorkspaceApp, type WorkspaceApp } from "@/components/apps/workspaceApp";
import { onWindowReturn } from "@/lib/windowReturn";
import { usePageFloat } from "@/lib/pageFloats";
import { takeWholeWindow } from "@/lib/wholeWindowScreen";
import styles from "./PageNoAccess.module.css";
import { pageMarkSource } from "@/lib/pageMark";
import { nameInitial } from "@/lib/nameInitial";
import { useServerNewerHint } from "./ServerNewerHint";

/**
 * A screen that takes the whole window: what is behind it takes no focus and
 * isn't read out. What opens later over it,
 * such as adding an account, stays reachable, and so does a window already
 * open over it (2026-11-06: a restore took the open page, and the "서버의
 * 데이터가 바뀌었습니다" window over its "not found" took no press) — and
 * what stands in the top layer, as a modal window's isolation passes over it:
 * the field holding what is typed for a page opening (pageTitleFocus.ts) lost
 * the focus as a new tab's page showed this a moment before its page came,
 * and what was typed meanwhile went nowhere (the Windows VM, 2026-12-06).
 * Drawn in the page area, it lies over the sidebar as the page area's own
 * stacking is let go meanwhile (pageFloats.ts). What floats over a page goes
 * while it stands (wholeWindowScreen.ts): a phone's search and new page lay
 * over the line at its foot, taking no press.
 */
function WholeWindowScreen({ children, ...data }: { children: ReactNode; [key: `data-${string}`]: unknown }) {
  const screen = useRef<HTMLDivElement>(null);
  usePageFloat(screen, true);
  useLayoutEffect(takeWholeWindow, []);
  useEffect(() => {
    const behind: Element[] = [];
    const over = (element: Element) => element.getAttribute("aria-modal") === "true" || Boolean(element.querySelector("[aria-modal=true]"));
    for (let node: Element | null = screen.current; node?.parentElement; node = node.parentElement) {
      for (const sibling of node.parentElement.children) {
        if (sibling !== node && sibling.tagName !== "SCRIPT" && !sibling.hasAttribute("inert") && !over(sibling)
          && !sibling.hasAttribute("data-react-aria-top-layer")) behind.push(sibling);
      }
    }
    for (const element of behind) element.setAttribute("inert", "");
    return () => { for (const element of behind) element.removeAttribute("inert"); };
  }, []);
  return <div ref={screen} className={styles.screen} data-surface="route-problem" {...data}>{children}</div>;
}

// How often a card whose access was asked for looks whether it came.
const ACCESS_CHECK_MS = 10_000;

// The outline of a page behind the card:
// a title, then three headings each over its lines, each bar's top, width
// and height in a 708px column, fading out down its lower half.
const OUTLINE: ReadonlyArray<readonly [top: number, width: number, height: number]> = [
  [0, 540, 28],
  [79, 120, 22],
  [124, 708, 16], [150, 708, 16], [176, 676, 16], [202, 676, 16], [228, 644, 16], [254, 708, 16],
  [304, 112, 22],
  [347, 708, 16], [373, 708, 16], [399, 708, 16], [425, 692, 16], [451, 692, 16], [477, 692, 16], [503, 708, 16], [529, 708, 16],
  [572, 124, 22],
  [615, 708, 16], [641, 708, 16], [667, 692, 16], [693, 660, 16],
];

/** The faded page behind a screen's card; it takes no part in the page. */
function PageOutline() {
  return (
    <div className={styles.outline} aria-hidden="true">
      {OUTLINE.map(([top, width, height]) => <span key={top} style={{ top, width, height }} />)}
    </div>
  );
}

/** Leafen's mark and name in the window's corner; it opens what they can reach. */
function Brand() {
  const { t } = useTranslation("routeState");
  return (
    <button type="button" className={styles.brand} onClick={() => replaceRoute(PAGES_PATH)}>
      <img src={pageMarkSource()} alt="" aria-hidden="true" />{t("noAccessBrand")}
    </button>
  );
}

/**
 * A page someone can't open takes the whole window: a
 * card to ask for it over a faded page outline, and who they are signed in as. A page of an app's own workspace is asked of nobody: its
 * people are those who may use the app, so the card says who chooses them
 * and opens the app, which lets in one who may (2026-11-08: it offered a
 * request no one receives); to one who may not, it says so there (AppDoor).
 */
export function PageNoAccess({ pageId, workspaceName, app, account, onAddAccount, onRequest, onCheckAccess }: {
  pageId: string;
  workspaceName: string;
  /** The app whose own workspace the page is in, where it opens. */
  app?: WorkspaceApp;
  account: string;
  onAddAccount?: () => void;
  onRequest: (pageId: string) => Promise<AccessRequestOutcome>;
  /** Looks whether the page has opened to them; if it has, it replaces this screen. */
  onCheckAccess?: () => Promise<unknown>;
}) {
  const { t } = useTranslation("routeState");
  const [outcome, setOutcome] = useState<AccessRequestOutcome | "busy" | "">("");
  const requested = outcome === "requested";
  const unproven = useUnprovenAddress(account);
  const takenOut = useLinkTakenOutOf(pageId);
  // The card covers the sidebar: without this the way out was the address bar, or the name in the corner.
  const leave = <button type="button" className={styles.leave} data-route-no-access-leave onClick={() => replaceRoute(PAGES_PATH)}>{t("noAccessBackToContent")}</button>;
  // A page they lost keeps no name in the window.
  useEffect(() => { resetDocumentChrome(); }, []);
  // Access may come while the card is up: coming back to the window looks, and
  // so does waiting once it was asked for.
  useEffect(() => {
    if (!onCheckAccess) return;
    const check = () => { void onCheckAccess().catch(() => undefined); };
    const stopReturn = onWindowReturn(check);
    const timer = requested ? window.setInterval(() => {
      if (document.visibilityState === "visible") check();
    }, ACCESS_CHECK_MS) : undefined;
    return () => { stopReturn(); window.clearInterval(timer); };
  }, [onCheckAccess, requested]);
  return (
    <WholeWindowScreen data-page-no-access="">
      <PageOutline />
      <Brand />
      {requested ? (
        // Once asked, the card says it was sent and offers the way back.
        <div className={styles.card} role="status" data-route-access-request-outcome="requested">
          <span className={styles.sent} aria-hidden="true"><SendIcon size="card" /></span>
          <h1>{t("accessRequestSentTitle")}</h1>
          <p>{t("accessRequestSentBody")}</p>
          <button type="button" className={`${styles.request} ${styles.back}`} onClick={() => replaceRoute(PAGES_PATH)}>{t("noAccessBackToContent")}</button>
        </div>
      ) : <div className={styles.card} role="status">
        <span className={styles.mark} aria-hidden="true">{nameInitial(workspaceName, { asWritten: true })}</span>
        {/* The workspace's name alone is bold. */}
        <h1 className={styles.noAccessTitle}><Trans t={t} i18nKey="noAccessTitle" values={{ workspace: workspaceName }}
          components={{ name: <span className={styles.workspaceName} /> }} /></h1>
        {app ? <>
          <p>{t(app.platform ? "noAccessPlatformBody" : "noAccessAppBody")}</p>
          <AppDoor app={app} />
          {leave}
        </> : <>
          <p>{t("noAccessBody")}</p>
          <button type="button" className={styles.request} data-route-access-request disabled={outcome === "busy"}
            onClick={() => {
              setOutcome("busy");
              void onRequest(pageId).then(setOutcome);
            }}>
            {t("requestAccess")}
          </button>
          {leave}
          {outcome && outcome !== "busy" ? <p className={styles.outcome} data-route-access-request-outcome={accessRequestKind(outcome)}>
            {accessRequestWords(outcome, (kind) => t(`accessRequest_${kind}`))}</p> : null}
          {/* A guest invite link lets in only with its code after "#", which a chat app pasting it may cut off, leaving
              this card: it says so under the request at every page's address, so it tells no one which pages have such a
              link (Leafen's own, as the links are). One that did come whole, but was made before this account's access
              was taken away, says that instead. */}
          <p className={styles.inviteHint} data-route-no-access-invite-hint={takenOut ? "taken-out" : ""}>
            {t(takenOut ? "noAccessLinkTakenOut" : "noAccessInviteHint")}</p>
          {unproven ? <p className={styles.inviteHint} data-route-no-access-unproven><Trans t={t} i18nKey="noAccessUnproven" values={{ account: unproven }}
            components={{ name: <span className={styles.accountName} /> }} /></p> : null}
        </>}
      </div>}
      <SignedInAs account={account} onAddAccount={onAddAccount} />
    </WholeWindowScreen>
  );
}

/**
 * The way into the app whose workspace the page is in. A page plugin they may
 * not use has none: a button there led only to a page saying so, and the card
 * says it itself, with the way to the settings for one who chooses its people.
 */
function AppDoor({ app }: { app: WorkspaceApp }) {
  const { t } = useTranslation("routeState");
  const [session] = useState(loadSession);
  const availability = useAppAvailability(session, { slug: app.slug }, "", !app.platform);
  if (!app.platform && availability && availability.state !== "usable") {
    return <div className={styles.appDoor}><AppUnavailableNotice compact availability={availability} session={session} /></div>;
  }
  return (
    <button type="button" className={styles.request} data-route-open-app={app.slug} disabled={!app.platform && availability === undefined}
      onClick={() => openWorkspaceApp(app)}>
      {t(app.platform ? "noAccessOpenPlatform" : "noAccessOpenApp")}
    </button>
  );
}

/**
 * The address the signed-in person's account goes by while nobody has proven
 * it theirs, "" once it is or before it is known. An invitation to it opens
 * nothing to them, though the card says they are signed in under it: it says
 * so at every page's address, as whether this page was shared with it isn't
 * theirs to know.
 */
function useUnprovenAddress(account: string) {
  const [unproven, setUnproven] = useState("");
  useEffect(() => {
    const session = loadSession(), controller = new AbortController();
    setUnproven("");
    if (session && account.includes("@")) void api.readAccountEmails(session, controller.signal).then(({ emails }) => {
      if (!controller.signal.aborted && emails.some((address) => address.email === account && address.proven === false)) setUnproven(account);
    }, () => undefined);
    return () => controller.abort();
  }, [account]);
  return unproven;
}

/** The window a page's screen takes while what it is — closed to the reader, or gone — is read: its outline alone. */
export function PageProblemPending() {
  return <WholeWindowScreen data-page-problem-pending=""><PageOutline /><Brand /></WholeWindowScreen>;
}

function SignedInAs({ account, onAddAccount }: { account: string; onAddAccount?: () => void }) {
  const { t } = useTranslation("routeState");
  // The signed-in person's face as everywhere else, their photo or their
  // name's first letter, beside their address.
  const user = account ? loadSession()?.user : undefined;
  return (
    <p className={styles.account}>
      {account ? <PersonAvatar className={styles.accountMark} userId={user?.id} name={user?.name || account} size={20} /> : null}
      {account ? <Trans t={t} i18nKey="noAccessAccount" values={{ account }}
        components={{ name: <span className={styles.accountName} /> }} /> : null}
      {account && onAddAccount ? " · " : null}
      {onAddAccount ? <button type="button" onClick={onAddAccount}>{t("noAccessAddAccount")}</button> : null}
    </p>
  );
}

/**
 * A page that isn't there, or isn't there for this person, takes the whole
 * window too: nothing moves them elsewhere, and
 * the way back opens what they can still reach, or the offer to make a
 * workspace when they have none. An open tab shows it as soon as its workspace
 * is deleted. One open here and taken away (`deleted`) says it was deleted:
 * no link of theirs brought the person to it.
 */
export function PageNotFound({ account, deleted, onAddAccount }: { account: string; deleted?: boolean; onAddAccount?: () => void }) {
  const { t } = useTranslation("routeState");
  useEffect(() => { resetDocumentChrome(); }, []);
  // A newer server's address the app reads as a page may only open in the newer app (ServerNewerHint).
  const hint = useServerNewerHint();
  const back = <button type="button" onClick={() => replaceRoute(PAGES_PATH)}>{t("pageNotFoundBack")}</button>;
  return (
    <WholeWindowScreen data-page-not-found="">
      <Brand />
      <div className={styles.notFound} role="status">
        <h1>{t(deleted ? "pageDeletedTitle" : "pageNotFoundTitle")}</h1>
        <p>{t(deleted ? "pageDeletedBody" : "pageNotFoundBody")}</p>
        {hint ? <p data-server-newer-hint="">{hint.text}</p> : null}
        {hint?.action ? <div className={styles.notFoundActions}>{hint.action}{back}</div> : back}
      </div>
      <SignedInAs account={account} onAddAccount={onAddAccount} />
    </WholeWindowScreen>
  );
}
