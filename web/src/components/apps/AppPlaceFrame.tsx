import { type CSSProperties, type MutableRefObject, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { LeafenApiError } from "@/apiTransport";
import { isRefusedForNow } from "@/lib/serverBusy";
import { appPlatformErrorCodes, type AppSession, type AppSessionInput, type UsableApp } from "@/appPlatformWire.generated";
import { useProductPages } from "@/components/product/productPagesContext";
import { pushRoute } from "@/lib/router";
import { serverPath } from "@/lib/serverOrigin";
import type { Session } from "@/types";
import { appCallAnswerer, type AppToken } from "./appCalls";
import type { AppFileSaveTarget } from "./appFileSave";
import { forgetSharedAppSessions, forgetSharedAppSessionsDrawnFrom, openAppSession, sharedAppSession } from "./appSessions";
import { appFrameTheme, bridgeAppFrame, type AppFrameAnswer, appBridgeRefusal } from "./appFrameBridge";
import { useAppFrameReveal } from "./useAppFrameReveal";
import { AppFrameBox, AppWaitingLine } from "./AppFrameBox";
import { AppFrameStopped, type AppFrameStop } from "./AppFrameStopped";
import { AppUnavailableNotice, useAppAvailability } from "./AppUnavailable";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { onFrameLetGo } from "../../../../shared-web/src/framesOfOthers";
import { pressesWaitPast } from "../../../../shared-web/src/pressGuard";
import styles from "./AppPlaceFrame.module.css";
import { randomUUID } from "@/lib/browserCrypto";
import { isServerUnreachable, retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import { withAppInstalledAgain } from "./useUsableApps";
import { appScreenContext } from "@/lib/leafenAppWords";
import { reloadKeepingPlace } from "@/lib/reloadKeepingPlace";
import { useAppFilesKept } from "./useAppFilesKept";
import { useAppLocation, withoutLocation } from "./useAppLocation";
import { useAppNewer } from "./useAppNewer";
import { AppNewerLine } from "./AppNewerLine";
import { useAppUnsaved } from "./useAppUnsaved";
import { useAppWays } from "./useAppWays";

// An app drawn in a place of a page — one of its blocks, or beside the page
// (docs/app-platform.md 2) — in a frame with no origin of its own, with the
// calls its own screen has, what the place adds and the page it is in. An app
// the person must agree to again opens on its own screen for that; moving
// within the app goes there too.

type Phase = { kind: "loading" } | { kind: "ready"; app: AppSession } | { kind: "consent" } | { kind: "stopped" } | { kind: "failed" }
  | { kind: "unreachable"; busy: boolean };

export function AppPlaceFrame({ session, usable, place, opens, shared = false, title, style, context, extra, port, fileSave, onShown, onEscape }: {
  session: Session;
  usable: UsableApp;
  /** Where the app is drawn, as its context says. */
  place: "block" | "sidePanel" | "propertyCell" | "propertyEditor" | "fileOpener" | "importSource";
  /** The place the session opens, with its block's or editor's key. */
  opens: Omit<AppSessionInput, "tenancyKey">;
  /** One session for many frames of the same place. */
  shared?: boolean;
  title: string;
  style?: CSSProperties;
  /** What the place tells the app beside the app's own context. */
  context: () => Record<string, unknown>;
  extra?: AppFrameAnswer;
  /** The open channel, for the place to tell the app what changed. */
  port: MutableRefObject<MessagePort | null>;
  /** The file a file opener's screen may save. */
  fileSave?: MutableRefObject<AppFileSaveTarget | null>;
  /** Called as the frame shows the app, once for each frame it draws. */
  onShown?: (frame: HTMLIFrameElement) => void;
  /** An Escape pressed in the frame that the app's page left unused, which the page's own keys never hear. */
  onEscape?: () => void;
}) {
  const { t, i18n } = useTranslation("common");
  const pages = useProductPages();
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [stop, setStop] = useState<AppFrameStop | null>(null);
  const [generation, setGeneration] = useState(0);
  // Each opening of the app's session, again after "다시 시도".
  const [opening, setOpening] = useState(0), [tries] = useState(triesInRow);
  const frameRef = useRef<HTMLIFrameElement>(null);
  useEffect(() => onFrameLetGo(() => frameRef.current, () => setStop("tookKeys")), []);
  const nonceRef = useRef("");
  const tokenRef = useRef<AppToken>({ token: "", expiresAt: 0 });
  const loadsRef = useRef(0);
  // The installs this frame opened again from when a call found them gone:
  // once each, so a refusal that stays ends in the notice, not in a loop.
  const reopenedFrom = useRef(new Set<string>());
  // The latest of what the place adds, for a channel opened earlier.
  const placeRef = useRef({ context, extra, opens });
  placeRef.current = { context, extra, opens };
  // The frame tells of an Escape its page left unused (the script Leafen runs first there, appframe.EscapeOut).
  const escaped = useRef(onEscape);
  escaped.current = onEscape;
  useEffect(() => {
    const heard = (event: MessageEvent) => {
      const data = event.data as { leafen?: unknown } | null;
      if (event.source !== null && event.source === frameRef.current?.contentWindow && data?.leafen === "escape") escaped.current?.();
    };
    window.addEventListener("message", heard);
    return () => window.removeEventListener("message", heard);
  }, []);
  // Whether the frame holds what a new frame would lose: a file's window
  // whose app hasn't said it has nothing unsaved.
  const holdsEdits = () => Boolean(fileSave?.current && !fileSave.current.nothingToSave);
  // A file's window asks about its own changes (AppFileOpener); any other place's here.
  const unsaved = useAppUnsaved(frameRef, place, place !== "fileOpener");

  // When the app began opening, for the waiting line (AppFrameBox).
  const loadingSince = useRef(performance.now());
  useEffect(() => {
    let live = true;
    loadingSince.current = performance.now();
    setPhase({ kind: "loading" });
    // An install the page's list still holds may have been removed and the
    // app installed again elsewhere: the app opens as the list reads now.
    withAppInstalledAgain(session, usable, (app) => (shared ? sharedAppSession : openAppSession)(session, app.installId, app.tenancyKey, opens)).then(
      (opened) => {
        // A replaced run leaves the frame's nonce and token alone (see AppHost).
        if (!live) return;
        tokenRef.current = { token: opened.token ?? "", expiresAt: opened.expiresAt ?? 0 };
        nonceRef.current = randomUUID();
        loadsRef.current = 0;
        unsaved.fresh();
        setPhase({ kind: "ready", app: opened });
      },
      (failure: unknown) => {
        const code = failure instanceof LeafenApiError ? failure.code : "";
        if (!live) return;
        // A server that stayed busy past the transport's own tries (a slow
        // write held the database), or didn't answer, says so and opens the
        // app again once it answers, or at "다시 시도" (2026-11-18: a file's
        // app window said only "앱을 열지 못했습니다." for good).
        if (isServerUnreachable(failure)) setPhase({ kind: "unreachable", busy: isRefusedForNow(failure) });
        else setPhase({ kind: code === appPlatformErrorCodes.consentNeeded ? "consent" : code === appPlatformErrorCodes.appStopped ? "stopped" : "failed" });
      },
    );
    return () => { live = false; };
    // The place is fixed for the frame's life.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [opening, session, shared, usable.installId, usable.tenancyKey]);

  const unreachable = phase.kind === "unreachable";
  useEffect(() => (unreachable ? retryWhenServerMayAnswer(() => setOpening((value) => value + 1), tries) : undefined), [tries, unreachable]);

  // A stopped app turns every open place to the notice at once: the lists of
  // apps are read again past their shared few seconds (useUsableApps), as a
  // block's own write does when it finds the app stopped, and until its place
  // takes over this frame says why in the same notice, with what to do next
  // (2026-11-15: after an emergency stop a side panel said only "관리자만
  // 다시 켤 수 있습니다", with no button, for up to ten seconds).
  const stopped = phase.kind === "stopped";
  useEffect(() => { if (stopped) announceAppsChanged(); }, [stopped]);
  const availability = useAppAvailability(session, { app: usable.appId }, usable.tenancyKey, stopped);

  const app = phase.kind === "ready" ? phase.app : null;
  // A new version installed since the frame opened is said over it, until the
  // person refreshes; a database's cell shows a value, takes no press and
  // holds nothing typed, so it opens the new version itself.
  const newer = useAppNewer(session, app);
  const cellRenews = Boolean(newer) && place === "propertyCell";
  useEffect(() => {
    if (!cellRenews || !app) return;
    forgetSharedAppSessionsDrawnFrom(app.installId, app.digest ?? "");
    setOpening((value) => value + 1);
    // Each time the cell finds the version it opened replaced.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cellRenews]);
  // Refresh opens the frame anew, as the app's version now is; a file's
  // window holding changes not saved loads the page again instead, which asks
  // first (the screen's setUnsaved), as any other place does here.
  const refresh = async () => {
    if (holdsEdits()) {
      reloadKeepingPlace();
      return;
    }
    if (!await unsaved.mayRefresh()) return;
    if (app && shared) forgetSharedAppSessionsDrawnFrom(app.installId, app.digest ?? "");
    setOpening((value) => value + 1);
  };
  const newerLine = newer && place !== "propertyCell" ? <AppNewerLine version={newer} loses={unsaved.loses && !fileSave?.current?.nothingToSave}
    language={i18n.language} onRefresh={() => void refresh()} /> : null;
  const { frameStyle, waiting, onChannelReady, onChannelOpened, onFrameLoad, readWords } = useAppFrameReveal(nonceRef.current, {
    of: usable.installId, frame: frameRef, address: app ? serverPath(app.frameUrl) : "", again: () => setOpening((value) => value + 1), away: () => setPhase({ kind: "unreachable", busy: false }),
    holds: holdsEdits,
  });
  const kept = useAppFilesKept(app, frameRef, generation);
  useAppLocation(session, app, frameRef, generation);
  useAppWays(session, app, frameRef, generation, () => {
    // The session its place shares says what was open as that one began.
    if (app) forgetSharedAppSessions(app.installId);
    setOpening((value) => value + 1);
  });
  const shownRef = useRef(onShown);
  shownRef.current = onShown;
  useEffect(() => { if (app && !waiting && frameRef.current) shownRef.current?.(frameRef.current); }, [app, generation, waiting]);
  // Heard from the moment the frame is put in the page: one kept on this device is there, and has said its words, before a later effect runs.
  useLayoutEffect(() => {
    if (!app) return undefined;
    const answer = appCallAnswerer({
      app, session, tokenRef, t, language: i18n.language, fileSave, place: () => placeRef.current.opens,
      // A file's window holding changes keeps its frame when its install is
      // gone: its calls go on with the app as the list reads now
      // (withAppInstalledAgain), the changes in place; a server that didn't
      // answer fails the call, to be tried again.
      moveInstall: fileSave ? async (from) => {
        if (!holdsEdits()) return null;
        try {
          return await withAppInstalledAgain(session, { ...usable, installId: from },
            (again) => openAppSession(session, again.installId, again.tenancyKey, placeRef.current.opens));
        } catch (failure) {
          if (isServerUnreachable(failure)) throw failure;
          return null;
        }
      } : undefined,
      navigate: (next) => {
        pressesWaitPast(frameRef.current);
        pushRoute(`/apps/${app.slug}${next ? `/${next}` : ""}`);
      },
      notice: (message) => pages?.onStatus?.(message, "default"),
      frame: () => frameRef.current, readWords,
      extra: (method, params) => {
        const own = placeRef.current.extra;
        if (method === "setUnsaved" && place !== "fileOpener") return Promise.resolve(unsaved.tell(params));
        if (!own) throw appBridgeRefusal("unknownCall");
        return own(method, params);
      },
    });
    return bridgeAppFrame({
      frame: frameRef, nonce: nonceRef.current, port, answer, onReady: onChannelReady, onHello: onChannelOpened, onFlood: () => setStop("flooded"),
      onGone: (code) => {
        // An administrator removed the install the frame opened with and
        // installed the app again, in another window or through the API: the
        // frame's next call found its token no longer held or its install
        // gone (2026-11-19: an open block, file window or side panel said
        // "앱을 열지 못했습니다" until it was closed and opened again). It
        // opens again as the list reads now (withAppInstalledAgain), past any
        // session its place shared; an app removed for good, or no longer the
        // person's, ends in the notice as before. A file's window holding
        // changes stays, its changes kept, and says why it can't save
        // (AppFileOpener) — its calls found no install to go on with.
        if (code !== appPlatformErrorCodes.appStopped && holdsEdits()) {
          fileSave?.current?.appGone();
          return "kept";
        }
        if (code !== appPlatformErrorCodes.appStopped && !reopenedFrom.current.has(app.installId)) {
          reopenedFrom.current.add(app.installId);
          forgetSharedAppSessions(app.installId);
          setOpening((value) => value + 1);
          return;
        }
        setPhase({ kind: code === appPlatformErrorCodes.appStopped ? "stopped" : "failed" });
      },
      context: () => ({ locale: i18n.language, theme: appFrameTheme(), path: "", homeUrl: app.homeUrl,
        app: { slug: app.slug, version: app.version }, place, ...(app.administrator ? { administrator: true } : {}), ...appScreenContext(app),
        ...placeRef.current.context() }),
    });
    // The channel lives as long as this app's frame.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app, generation]);

  if (phase.kind !== "ready") {
    return (
      <div className={styles.state} style={style} role="status" data-app-place-state={phase.kind} data-place={place}>
        {phase.kind === "loading" ? <AppWaitingLine since={loadingSince.current} label={t("appPlace.loading")} />
          : phase.kind === "stopped" ? <AppUnavailableNotice availability={availability} session={session}
            compact={place === "block" || place === "propertyCell"} onRetry={() => { announceAppsChanged(); setOpening((value) => value + 1); }} />
          : phase.kind === "unreachable" ? <span>{phase.busy ? t("appPlace.busy") : t("appHost.unreachable")}</span>
          : <span>{phase.kind === "consent" ? t("appPlace.consent") : t("appPlace.failed")}</span>}
        {phase.kind === "unreachable" ? (
          <button type="button" className={styles.action} onClick={() => setOpening((value) => value + 1)} data-app-place-retry>
            {t("appHost.retry")}
          </button>
        ) : null}
        {phase.kind === "consent" ? (
          <button type="button" className={styles.action} onClick={() => pushRoute(`/apps/${usable.slug}`)} data-app-place-consent>
            {t("appPlace.consentAction")}
          </button>
        ) : null}
      </div>
    );
  }
  if (stop) {
    return (
      <div className={styles.stoppedBox} style={style}>
        <AppFrameStopped why={stop} onReopen={() => {
          nonceRef.current = randomUUID();
          loadsRef.current = 0;
          unsaved.fresh();
          setStop(null);
          setGeneration((value) => value + 1);
        }} />
      </div>
    );
  }
  const allow = withoutLocation(phase.app.device).join("; ");
  // A place the frame fills says the app is opening until it shows; a cell or a block keeps its quiet box.
  const fills = place === "fileOpener" || place === "sidePanel" || place === "importSource";
  const frame = (
    <iframe
      key={generation}
      ref={frameRef}
      className={styles.frame}
      style={fills ? frameStyle : { ...style, ...frameStyle }}
      title={title}
      // Beside what is written, its code moves no focus unasked, from its opening on (internal/appframe/focus.go); and
      // what the browser kept of it is waited for (useAppFilesKept).
      name={[kept, place === "block" || place === "sidePanel" || place === "propertyCell" ? "leafen-beside" : ""].filter(Boolean).join(" ") || undefined}
      src={`${serverPath(phase.app.frameUrl)}#leafen=${nonceRef.current}`}
      sandbox="allow-scripts allow-forms"
      allow={allow || undefined}
      referrerPolicy="no-referrer"
      // One document, one hello: a frame that loads another page loses its channel.
      onLoad={() => {
        onFrameLoad();
        loadsRef.current += 1;
        if (loadsRef.current > 1) { port.current?.close(); port.current = null; }
      }}
      data-app-place-frame={place}
      // Opened to work in, not to stand beside what is written (shared-web typingKept.ts).
      data-work-frame={fills && place !== "sidePanel" || place === "propertyEditor" ? "" : undefined}
    />
  );
  // The line stands before the frame, which stays as it is when the line comes.
  if (!fills) return <>{newerLine}{frame}</>;
  return (
    <>
      {newerLine}
      <AppFrameBox waiting={waiting} since={loadingSince.current} label={t("appPlace.loading")} lineClassName={styles.state} style={style}>
        {frame}
      </AppFrameBox>
    </>
  );
}
