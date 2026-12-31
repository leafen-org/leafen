import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { isRefusedForNow } from "@/lib/serverBusy";
import { appPlatformErrorCodes, type AppConsent, type AppSession, type UsableApp } from "@/appPlatformWire.generated";
import { TopBar } from "@/components/page/TopBar";
import { FullscreenIcon } from "@/components/icons";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { appMaker, appText, makerText } from "@/components/admin/administratorAppsApi";
import { useProductPages } from "@/components/product/productPagesContext";
import { PAGES_PATH, pushRoute, replaceRoute } from "@/lib/router";
import { announceWorkspaceOpen } from "@/lib/workspaceOpenEvents";
import { serverPath } from "@/lib/serverOrigin";
import { appCallAnswerer, type AppToken } from "./appCalls";
import { openingOf, type AppOpening } from "./appOpening";
import { appBridgeRefusal, appFrameTheme, bridgeAppFrame } from "./appFrameBridge";
import { useAppFrameReveal } from "./useAppFrameReveal";
import { AppFrameBox, AppWaitingLine } from "./AppFrameBox";
import { AppBarMore } from "./AppBarMore";
import { isServerUnreachable, retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import { setAppFullWindow } from "@/lib/appFullWindow";
import { onFrameLetGo } from "../../../../shared-web/src/framesOfOthers";
import { AppFrameStopped, type AppFrameStop } from "./AppFrameStopped";
import { AppDataReadsDialog } from "./AppDataReadsDialog";
import { AppRunHistoryDialog } from "./AppRunHistoryDialog";
import { AppConsentDialog } from "./AppConsentDialog";
import { consentToApp } from "./personAppsApi";
import { forgetAppTenancy, useChosenAppTenancy } from "./appTenancyChoice";
import styles from "./AppHost.module.css";
import { AppUnavailableNotice, useAppAvailability } from "./AppUnavailable";
import { useAppStillUsable } from "./useAppStillUsable";
import { useAppFilesKept } from "./useAppFilesKept";
import { useAppLocation, withoutLocation } from "./useAppLocation";
import { useAppNewer } from "./useAppNewer";
import { AppNewerLine } from "./AppNewerLine";
import { useAppUnsaved } from "./useAppUnsaved";
import { useAppWays } from "./useAppWays";
import { resetDocumentChrome, setDocumentChrome } from "@/lib/documentChrome";
import { onAppsChanged } from "@/lib/appsChangedEvents";
import { useAppHomeScreenManifest } from "./useAppHomeScreenManifest";
import { randomUUID } from "@/lib/browserCrypto";
import { fetchRuntimeConfig, subscribeRuntimeConfig } from "@/lib/runtimeConfigService";
import { serverOrigin } from "@/lib/serverOrigin";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { appScreenContext } from "@/lib/leafenAppWords";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";

// An installed app's screen (docs/app-platform.md 4): Leafen draws the bar
// that names the app and holds the app in a frame with no origin of its own.
// Through the frame's channel (appFrameBridge.ts) Leafen runs what it asks
// (appCalls.ts) and moves within the app at its word.

/** The app's place: its path and the address's query and fragment. */
const appPlace = (path: string) => `${path}${window.location.search}${window.location.hash}`;

// An app in its full window leaves out Leafen's sidebar and page header and
// keeps only Leafen's own bar: the app's name, "App" and the way back
// (docs/app-platform.md 4). The address's query and fragment are the app's,
// so this tab remembers the choice per app instead, through reloads and back
// and forward; an app opened from its home-screen icon starts there.
const fullWindowKey = (slug: string) => `leafen:app-full-window:${slug}`;

function startsInFullWindow(slug: string) {
  try {
    const stored = window.sessionStorage.getItem(fullWindowKey(slug));
    if (stored !== null) return stored === "true";
  } catch {
    // Without the tab's storage it starts as the window was opened.
  }
  return window.matchMedia?.("(display-mode: standalone)").matches ?? false;
}

type Phase = { kind: "loading"; name?: Record<string, string> } | { kind: "missing" } | { kind: "unreachable"; busy?: boolean } | { kind: "ready"; app: AppSession }
  | { kind: "consent"; consent: AppConsent; installId: string; tenancyKey: string };

export default function AppHost({ slug, subpath }: { slug: string; subpath: string }) {
  const { t, i18n } = useTranslation(["common", "serverConsole"]);
  const pages = useProductPages();
  const session = pages?.session;
  const organizationId = pages?.organizationId;
  // The organization the person picked the app for in the workspace menu
  // comes first, then the open workspace's (appTenancyChoice.ts).
  const chosenTenancy = useChosenAppTenancy(slug);
  const tenancy = chosenTenancy || (organizationId ? `org:${organizationId}` : "");
  useEffect(() => () => forgetAppTenancy(slug), [slug]);
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0), [tries] = useState(triesInRow);
  const [fullWindow, setFullWindow] = useState(() => startsInFullWindow(slug));
  const { setChromeHidden } = useSidebarLayout(true);
  const frameRef = useRef<HTMLIFrameElement>(null);
  // A frame Leafen stopped, and how often it was opened again.
  const [stop, setStop] = useState<AppFrameStop | null>(null);
  useEffect(() => onFrameLetGo(() => frameRef.current, () => setStop("tookKeys")), []);
  const [generation, setGeneration] = useState(0);
  const [showingReads, setShowingReads] = useState(false);
  const [showingRuns, setShowingRuns] = useState(false);
  // Agreeing again opens the app afresh.
  const [consented, setConsented] = useState(0);
  const [consentBusy, setConsentBusy] = useState(false);
  const [consentError, setConsentError] = useState("");
  const nonceRef = useRef("");
  const portRef = useRef<MessagePort | null>(null);
  const tokenRef = useRef<AppToken>({ token: "", expiresAt: 0 });
  // An open app taken from the person, stopped or removed shows why in its
  // place; its frame stays, hidden, so what was typed in it and not yet sent
  // is still there when the app is given back.
  const stillUsable = useAppStillUsable(session, phase.kind === "ready" ? phase.app : null);
  const revoked = phase.kind === "ready" && !stillUsable;
  // A new version installed since the frame opened is said under the bar, until the person refreshes.
  const newer = useAppNewer(session, phase.kind === "ready" ? phase.app : null);
  // What the app has unsaved asks before the frame goes (useAppUnsaved.ts).
  const unsaved = useAppUnsaved(frameRef, "page");
  // Why the app isn't the person's to open here, once the list says so.
  const availability = useAppAvailability(session, { slug }, tenancy, phase.kind === "missing" || revoked);
  const loadsRef = useRef(0);
  const pathRef = useRef(subpath);
  // When this app began opening: the waiting line keeps one clock across the loading state and the frame.
  const loadingSince = useRef(performance.now());

  // The app the address names, in each organization the person may use it in.
  const [choices, setChoices] = useState<UsableApp[]>([]);
  // What this opening asked the server: the list, and beside it a session of the app it is likely to lead to (appOpening.ts).
  const openingRef = useRef<AppOpening | null>(null);
  // A server that didn't answer, or stayed busy past the transport's own
  // tries, says so, with a way to ask again (2026-10-17: it read "앱을
  // 찾을 수 없음"; 2026-11-18: so did a session refused while a slow
  // write held the database).
  const refused = (failure: unknown) => setPhase(isServerUnreachable(failure)
    ? { kind: "unreachable", busy: isRefusedForNow(failure) } : { kind: "missing" });
  useEffect(() => {
    if (!session) return;
    let live = true;
    loadingSince.current = performance.now();
    setPhase({ kind: "loading" });
    setChoices([]);
    const opening = openingRef.current = openingOf(session, slug, tenancy);
    void opening.listed.then((named) => {
      if (!live) return;
      setChoices(named);
      if (!named.length) setPhase({ kind: "missing" });
    }, (failure) => { if (live) refused(failure); });
    return () => { live = false; };
    // The organization only says which of its sessions is likely.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session, slug, consented, attempt]);

  // Which of them opens: that of the organization picked for it or of the
  // open workspace, when the person may use it there. The open workspace is
  // known only once the workspaces are read, often after the apps: till then
  // the one opened here last. Opened again as that came, though in the same
  // organization, the app started twice at each opening.
  const choice = choices.find((app) => app.tenancyKey === (tenancy || openingRef.current?.likely)) ?? choices[0];
  const chosen = choice ? `${choice.installId} ${choice.tenancyKey}` : "";
  useEffect(() => {
    const opening = openingRef.current;
    if (!session || !choice || !opening) return;
    let live = true;
    // The bar names the app while its frame opens, from the list read first.
    setPhase({ kind: "loading", name: choice.name });
    void (async () => {
      try {
        const opened = await opening.session(choice);
        // A run the next one replaced leaves the frame's nonce and token alone:
        // a stale nonce in the frame's address went unanswered, and the frame
        // showed its own white page for good (desktop app, 2026-11-05).
        if (!live) return;
        tokenRef.current = { token: opened.token ?? "", expiresAt: opened.expiresAt ?? 0 };
        nonceRef.current = randomUUID();
        // A frame opened anew is a first document again, with its channel.
        loadsRef.current = 0;
        unsaved.fresh();
        setPhase({ kind: "ready", app: opened });
      } catch (failure) {
        // An app the person added themselves whose permissions changed asks them again first.
        if (!(failure instanceof LeafenApiError) || failure.code !== appPlatformErrorCodes.consentNeeded) throw failure;
        const consent = await consentToApp(session, choice.installId, choice.tenancyKey);
        if (live) setPhase({ kind: "consent", consent, installId: choice.installId, tenancyKey: choice.tenancyKey });
      }
    })().catch((failure: unknown) => { if (live) refused(failure); });
    return () => { live = false; };
    // Each list read opens it anew, and another choice of the same list; the session is the list's.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [choices, chosen]);

  const app = phase.kind === "ready" ? phase.app : null;
  // The tab says the app it shows, not the page opened before.
  const appTitle = app ? appText(app.name, i18n.language) : "";
  // A stopped or revoked app's notice keeps the app's name in the tab, as
  // its top bar does, so it reads as the same screen.
  const missingTitle = (phase.kind === "missing" || revoked) && availability?.name ? appText(availability.name, i18n.language) : "";
  useEffect(() => {
    if (appTitle || missingTitle) setDocumentChrome({ title: appTitle || missingTitle });
    else if (phase.kind === "missing" || phase.kind === "unreachable") resetDocumentChrome();
  }, [appTitle, missingTitle, phase.kind]);
  // An app turned back on, granted or installed in the settings window the
  // notice opened is opened at once when the window says so, not after
  // "다시 시도".
  useEffect(() => phase.kind === "missing" ? onAppsChanged(() => setAttempt((value) => value + 1)) : undefined, [phase.kind]);
  // An app whose screen a service carries now (the office's editors) is
  // that service's: its address, and a shortcut kept to it, go there.
  const servicePath = phase.kind === "missing" && availability?.state === "service" ? availability.servicePath ?? "" : "";
  useEffect(() => { if (servicePath) replaceRoute(servicePath); }, [servicePath]);
  // The server's address from outside changed — turned on in the settings
  // window over the app, say: the app opens anew at it, as the addresses it
  // gives people and their programs come from it (homeUrl), not still the
  // http one a note just said to change — once it holds nothing the person
  // is writing in it.
  const [moved, setMoved] = useState(false);
  useEffect(() => {
    if (!moved || unsaved.loses) return;
    setMoved(false);
    setAttempt((value) => value + 1);
  }, [moved, unsaved.loses]);
  const homeOrigin = phase.kind === "ready" ? new URL(phase.app.homeUrl).origin : "";
  useEffect(() => {
    if (!homeOrigin) return undefined;
    let known: string | null = null;
    void fetchRuntimeConfig().then(({ config }) => { known ??= config.publicAddress ?? ""; });
    return subscribeRuntimeConfig((config) => {
      const address = config.publicAddress ?? "";
      const changed = known !== null && address !== known;
      known = address;
      const outward = address ? new URL(address).origin : serverOrigin();
      if (changed && outward !== homeOrigin) setMoved(true);
    });
  }, [homeOrigin]);
  const name = app ? appText(app.name, i18n.language) : "";
  const maker = appMaker(app?.developer.name ?? "", { builtin: app?.builtin, claimed: app?.developer.claimed }, i18n.language);
  useAppHomeScreenManifest(app?.manifestUrl, phase.kind !== "loading", name,
    app?.drawHomeScreenIcon && session ? { session, installId: app.installId } : undefined);
  const { frameStyle, waiting, onChannelReady, onChannelOpened, onFrameLoad, readWords } = useAppFrameReveal(nonceRef.current, {
    of: slug, frame: frameRef, address: app ? serverPath(app.frameUrl) : "", again: () => setAttempt((value) => value + 1), away: () => setPhase({ kind: "unreachable" }),
  });
  const kept = useAppFilesKept(app, frameRef, generation);
  useAppLocation(session, app, frameRef, generation);
  useAppWays(session, app, frameRef, generation, () => setAttempt((value) => value + 1));
  // An app the server didn't answer for opens by itself once the server may answer again (lib/serverReach).
  useEffect(() => {
    if (phase.kind !== "unreachable") return undefined;
    return retryWhenServerMayAnswer(() => setAttempt((value) => value + 1), tries);
  }, [phase.kind, tries]);
  // The bar's links fold into "⋯" when the bar can't show them beside the whole maker's name
  // (AppBarMore); they come back once the bar is as wide as they needed.
  const barRef = useRef<HTMLDivElement>(null), makerRef = useRef<HTMLSpanElement>(null);
  const [folded, setFolded] = useState(false);
  const unfoldedWidth = useRef(0);
  useLayoutEffect(() => {
    const bar = barRef.current, maker = makerRef.current;
    if (!bar || !maker) return undefined;
    const check = () => {
      if (!folded) {
        const cut = maker.scrollWidth - maker.clientWidth;
        unfoldedWidth.current = bar.scrollWidth + cut;
        if (cut > 0 || bar.scrollWidth > bar.clientWidth) setFolded(true);
      } else if (bar.clientWidth >= unfoldedWidth.current) setFolded(false);
    };
    check();
    const observer = new ResizeObserver(check);
    observer.observe(bar);
    return () => observer.disconnect();
  }, [folded, name, i18n.language, phase.kind, fullWindow]);

  // The hello, the channel and the app's calls.
  // Heard from the moment the frame is put in the page: one kept on this device is there, and has said its words, before a later effect runs.
  useLayoutEffect(() => {
    if (!app || !session) return undefined;
    const answer = appCallAnswerer({
      app, session, tokenRef, t, language: i18n.language,
      navigate: (next) => {
        // The path part is what the router compares; the query and fragment ride along.
        pathRef.current = next.split(/[?#]/u)[0];
        pushRoute(`/apps/${slug}${next ? `/${next}` : ""}`);
      },
      notice: (message) => pages?.onStatus?.(message, "default"),
      frame: () => frameRef.current, readWords,
      extra: async (method, params) => {
        if (method !== "setUnsaved") throw appBridgeRefusal("unknownCall");
        return unsaved.tell(params);
      },
    });
    return bridgeAppFrame({
      frame: frameRef, nonce: nonceRef.current, port: portRef, answer, onReady: onChannelReady, onHello: onChannelOpened, onFlood: () => setStop("flooded"),
      // Opening it again finds out why, and says so in place of the frame.
      onGone: () => setAttempt((value) => value + 1),
      context: () => ({ locale: i18n.language, theme: appFrameTheme(), path: appPlace(pathRef.current), homeUrl: app.homeUrl,
        app: { slug: app.slug, version: app.version }, place: "page", ...(app.administrator ? { administrator: true } : {}), ...appScreenContext(app) }),
    });
    // The channel lives as long as this app's frame.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app, generation]);

  // Back and forward within the app reach it as a new place.
  useEffect(() => {
    if (subpath === pathRef.current) return;
    pathRef.current = subpath;
    portRef.current?.postMessage({ type: "location", path: appPlace(subpath) });
  }, [subpath]);

  // The full window holds while the app is open; leaving the app gives
  // Leafen's sidebar and the bands over the app back. Laid out with the
  // app's own bar, so no frame shows the full window beside the sidebar.
  const showingFull = fullWindow && phase.kind === "ready" && !revoked;
  useLayoutEffect(() => {
    setChromeHidden(showingFull);
    setAppFullWindow(showingFull);
    return () => { setChromeHidden(false); setAppFullWindow(false); };
  }, [setChromeHidden, showingFull]);
  const chooseFullWindow = (next: boolean) => {
    setFullWindow(next);
    try {
      window.sessionStorage.setItem(fullWindowKey(slug), String(next));
    } catch {
      // The choice holds until the tab reloads.
    }
  };
  // Esc in Leafen's bar ends the full window; inside the app's frame the
  // keys are the app's.
  useEffect(() => {
    if (!showingFull || showingReads || showingRuns) return undefined;
    const leave = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || event.defaultPrevented || imeComposing(event)) return;
      chooseFullWindow(false);
    };
    window.addEventListener("keydown", leave);
    return () => window.removeEventListener("keydown", leave);
    // chooseFullWindow only writes this app's choice.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [showingFull, showingReads, showingRuns, slug]);

  // Opening a stopped frame again starts it with a fresh channel.
  const reopen = () => {
    nonceRef.current = randomUUID();
    loadsRef.current = 0;
    unsaved.fresh();
    setStop(null);
    setGeneration((value) => value + 1);
  };

  // Until the list names the app, the bar stays empty: a page's "새 페이지" read
  // as if a page were opening.
  if (phase.kind === "loading") {
    const loadingName = phase.name ? appText(phase.name, i18n.language) : "";
    return <><TopBar title={loadingName} crumbs={loadingName ? undefined : <></>} />
      <AppWaitingLine since={loadingSince.current} label={t("appHost.loading")} className={styles.state} /></>;
  }
  if (phase.kind === "consent") {
    const current = phase;
    const agree = async () => {
      if (!session) return;
      setConsentBusy(true);
      setConsentError("");
      try {
        await consentToApp(session, current.installId, current.tenancyKey, current.consent.permissionsHash);
        setConsented((count) => count + 1);
      } catch (error) {
        setConsentError(heldRefusalReason(error) || t("appConsent.failed"));
      } finally {
        setConsentBusy(false);
      }
    };
    return (
      <>
        <TopBar title={appText(current.consent.name, i18n.language)} />
        <AppConsentDialog consent={current.consent} again busy={consentBusy} error={consentError} onAgree={() => void agree()}
          onClose={() => pushRoute(PAGES_PATH)} />
      </>
    );
  }
  if (phase.kind === "unreachable") {
    return (
      <><TopBar title={t("appHost.unreachableTitle")} />
        <div className={styles.state} role="alert" data-app-unreachable>
          <p>{phase.busy ? t("appPlace.busy") : t("appHost.unreachable")}</p>
          <button type="button" className={styles.retry} onClick={() => setAttempt((value) => value + 1)}>{t("appHost.retry")}</button>
        </div></>
    );
  }
  if (phase.kind === "missing" && servicePath) {
    return <><TopBar title="" crumbs={<></>} />
      <AppWaitingLine since={loadingSince.current} label={t("appHost.loading")} className={styles.state} /></>;
  }
  if (phase.kind === "missing") {
    // While the reason is asked the bar stays empty, as its notice does and
    // as while the app opens: an app in the trash, stopped or not given to
    // the person is there, and only an answer that names no app says it
    // isn't found.
    const named = availability?.name ? appText(availability.name, i18n.language) : "";
    const asking = !named && availability === undefined;
    return (
      <><TopBar title={named || (asking ? "" : t("appHost.missingTitle"))} crumbs={asking ? <></> : undefined} />
        <div className={styles.state} data-app-missing>
          <AppUnavailableNotice availability={availability} session={session} onRetry={() => setAttempt((value) => value + 1)} />
        </div></>
    );
  }
  const allow = withoutLocation(phase.app.device).join("; ");
  return (
    <div className={styles.host} data-app-host={slug} data-app-full-window={showingFull ? "true" : undefined}>
      {showingFull ? null : <TopBar title={name} />}
      {revoked ? (
        <div className={styles.state} data-app-missing data-app-taken-away>
          <AppUnavailableNotice availability={availability} session={session} onRetry={() => setAttempt((value) => value + 1)} />
        </div>
      ) : showingFull ? (
        <div className={styles.bar}>
          <span className={styles.title}>{name}</span>
          <span className={styles.badge}>{t("appHost.badge")}</span>
          <button type="button" className={styles.workspaceLink} data-app-full-window-leave
            onClick={() => chooseFullWindow(false)}>{t("appHost.leaveFullWindow")}</button>
        </div>
      ) : (
        <div className={styles.bar} ref={barRef}>
          <span className={styles.badge}>{t("appHost.badge")}</span>
          <span className={styles.name} ref={makerRef}>{makerText(maker, t, "appHost.by")}</span>
          {folded ? (
            <AppBarMore className={`${styles.iconButton} ${styles.barMore}`} label={t("appHost.more")} links={[
              { key: "reads", label: t("appHost.reads.open"), onSelect: () => setShowingReads(true) },
              { key: "did", label: t("appHost.did.open"), onSelect: () => setShowingRuns(true) },
              ...(phase.app.workspaceId ? [{ key: "workspace", label: t("appHost.openWorkspace"),
                onSelect: () => announceWorkspaceOpen(phase.app.workspaceId) }] : []),
            ]} />
          ) : <>
          <button type="button" className={styles.workspaceLink} data-app-reads-open onClick={() => setShowingReads(true)}>{t("appHost.reads.open")}</button>
          <button type="button" className={styles.barLink} data-app-did-open onClick={() => setShowingRuns(true)}>{t("appHost.did.open")}</button>
          {phase.app.workspaceId ? (
            <button type="button" className={styles.barLink} data-app-workspace-link
              onClick={() => announceWorkspaceOpen(phase.app.workspaceId)}>{t("appHost.openWorkspace")}</button>
          ) : null}
          </>}
          <button type="button" className={styles.iconButton} data-app-full-window-open aria-label={t("appHost.fullWindow")}
            title={t("appHost.fullWindow")} onClick={() => chooseFullWindow(true)}>
            <FullscreenIcon size="small" aria-hidden="true" />
          </button>
        </div>
      )}
      {/* Refresh opens the app anew, as its version now is. */}
      {newer && !revoked ? <AppNewerLine version={newer} loses={unsaved.loses} language={i18n.language}
        onRefresh={() => void unsaved.mayRefresh().then((may) => { if (may) setAttempt((value) => value + 1); })} /> : null}
      {showingReads && session ? (
        <AppDataReadsDialog session={session} installId={phase.app.installId} name={name} onClose={() => setShowingReads(false)} />
      ) : null}
      {showingRuns && session ? (
        <AppRunHistoryDialog session={session} name={name} onClose={() => setShowingRuns(false)}
          usable={{ installId: phase.app.installId, tenancyKey: phase.app.tenancyKey, name: phase.app.name, slug: phase.app.slug }} />
      ) : null}
      {stop ? <AppFrameStopped why={stop} onReopen={reopen} /> : (
        <AppFrameBox className={styles.frameBox} style={revoked ? { display: "none" } : undefined} waiting={waiting} since={loadingSince.current} label={t("appHost.loading")}
          lineClassName={styles.state}>
        <iframe
          key={generation}
          ref={frameRef}
          className={styles.frame}
          title={name}
          name={kept || undefined}
          style={frameStyle}
          src={`${serverPath(phase.app.frameUrl)}#leafen=${nonceRef.current}`}
          sandbox="allow-scripts allow-forms"
          allow={allow || undefined}
          referrerPolicy="no-referrer"
          // One document, one hello: a frame that loads another page loses its channel.
          onLoad={() => {
            onFrameLoad();
            loadsRef.current += 1;
            if (loadsRef.current > 1) { portRef.current?.close(); portRef.current = null; }
          }}
          data-app-frame
        />
        </AppFrameBox>
      )}
    </div>
  );
}
