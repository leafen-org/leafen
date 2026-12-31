import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { API_ROOT } from "@/apiTransport";
import { appPlatformErrorCodes, appPlatformOperations, type AppGuestSession } from "@/appPlatformWire.generated";
import { appMaker, appText, makerText } from "@/components/admin/administratorAppsApi";
import { TopBar } from "@/components/page/TopBar";
import pageStyles from "@/components/page/PageView.module.css";
import scrollers from "@/components/VerticalScroller.module.css";
import { GuestAppLoading } from "./GuestAppLoading";
import { setDocumentChrome } from "@/lib/documentChrome";
import { useProductToast } from "@/lib/productToast";
import { admissionRefusal, fetchAskingAgain } from "@/lib/serverBusy";
import { serverPath } from "@/lib/serverOrigin";
import { leafensAnswer } from "./appAskServer";
import { appCallResult, appFrameTheme, bridgeAppFrame, appBridgeRefusal } from "./appFrameBridge";
import { readAppWords } from "../../../../shared-web/src/appWords";
import { retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import { appFolder } from "./appFolder";
import { useAppFrameReveal } from "./useAppFrameReveal";
import { useAppLocation } from "./useAppLocation";
import { AppFrameBox } from "./AppFrameBox";
import { AppFrameStopped } from "./AppFrameStopped";
import styles from "./AppHost.module.css";
import { randomUUID } from "@/lib/browserCrypto";
import { namedSending } from "../../../../shared-web/src/signedInRequests";
import { appScreenContext } from "@/lib/leafenAppWords";

// A guest's view of an app (docs/app-platform.md 9, T9): someone with a
// guest link opens the app with no account. The link's token rides after "#"
// so no server log holds it; the server trades it for a guest session that
// ends with the link or after two hours. The app's frame reaches only the
// link's room, the organization's temporary store and a short notice —
// nothing of Leafen's data, actions or outside addresses.

type Phase =
  | { kind: "loading" }
  | { kind: "missing" }
  | { kind: "busy" }
  | { kind: "unreachable"; busy?: boolean }
  | { kind: "ended" }
  | { kind: "ready"; app: AppGuestSession };

/** Settles once the page is in view, or `signal` aborts. */
function untilInView(signal: AbortSignal) {
  return document.visibilityState === "visible" ? Promise.resolve() : new Promise<void>((resolve) => {
    const look = () => { if (signal.aborted || document.visibilityState === "visible") done(); };
    const done = () => { document.removeEventListener("visibilitychange", look); signal.removeEventListener("abort", look); resolve(); };
    document.addEventListener("visibilitychange", look);
    signal.addEventListener("abort", look);
  });
}

/** Settles once the server may answer again, or `signal` aborts. */
function untilServerMayAnswer(signal: AbortSignal) {
  return new Promise<void>((resolve) => {
    const stop = retryWhenServerMayAnswer(() => done());
    const done = () => { stop(); signal.removeEventListener("abort", done); resolve(); };
    signal.addEventListener("abort", done);
  });
}

/**
 * Whether a refusal says the guest's place went to another, of more than the
 * link or the server holds: their screen doesn't open the link again by
 * itself, as that would put the next one out.
 */
async function gavePlaceUp(response: Response) {
  if (response.status !== 503) return false;
  const answer = await response.clone().json().catch(() => null) as { error?: { code?: string } } | null;
  return answer?.error?.code === appPlatformErrorCodes.relayLimited;
}

/** The guest link's token, after "#". */
function guestLinkToken() {
  if (typeof window === "undefined") return "";
  return new URLSearchParams(window.location.hash.slice(1)).get("token") ?? "";
}

export function GuestAppView() {
  const { t, i18n } = useTranslation(["common", "serverConsole"]);
  const { notify } = useProductToast();
  const [token] = useState(guestLinkToken);
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const frameRef = useRef<HTMLIFrameElement>(null);
  // A frame stopped for flooding Leafen with calls, and how often it was opened again.
  const [flooded, setFlooded] = useState(false);
  const [generation, setGeneration] = useState(0);
  const nonceRef = useRef("");
  const app = phase.kind === "ready" ? phase.app : null;
  const { frameStyle, waiting, onChannelReady, onChannelOpened, onFrameLoad, readWords } = useAppFrameReveal(nonceRef.current, {
    of: token, frame: frameRef, address: app ? serverPath(app.frameUrl) : "", away: () => setPhase({ kind: "unreachable" }),
    again: () => {
      setPhase({ kind: "loading" });
      setAttempt((value) => value + 1);
    },
  });
  // When the page began opening, for the waiting line (AppFrameBox).
  const [openedAt] = useState(() => performance.now());
  const portRef = useRef<MessagePort | null>(null);

  useEffect(() => {
    let live = true;
    void (async () => {
      try {
        // Asked again while the server refuses it for now (lib/serverBusy.ts).
        const response = await leafensAnswer(await fetchAskingAgain(() => fetch(serverPath(`${API_ROOT}${appPlatformOperations.openGuestSession.path}`), {
          method: appPlatformOperations.openGuestSession.method, headers: { "content-type": "application/json" }, body: JSON.stringify({ token }),
        })));
        if (!live) return;
        // The server busy for a moment (a slow write held the database) or
        // short of memory isn't the guests' limit: it says so, with a way to
        // ask again (2026-11-18; 2026-11-23, a 429 of its memory's).
        const refusedForNow = await admissionRefusal(response);
        if (!live) return;
        if (refusedForNow) { setPhase({ kind: "unreachable", busy: true }); return; }
        if (response.status === 503 || response.status === 429) { setPhase({ kind: "busy" }); return; }
        if (!response.ok) { setPhase({ kind: "missing" }); return; }
        const opened = await response.json() as AppGuestSession;
        // A replaced run leaves the frame's nonce alone (see AppHost).
        if (!live) return;
        nonceRef.current = randomUUID();
        setPhase({ kind: "ready", app: opened });
      } catch {
        // No answer from the server isn't a broken link.
        if (live) setPhase({ kind: "unreachable" });
      }
    })();
    return () => { live = false; };
  }, [token, attempt]);

  // A page the server didn't answer for opens by itself once it may (lib/serverReach).
  const unreachable = phase.kind === "unreachable", [tries] = useState(triesInRow);
  useEffect(() => (unreachable ? retryWhenServerMayAnswer(() => setAttempt((value) => value + 1), tries) : undefined), [attempt, tries, unreachable]);
  // A guest's is told that it may not know where they are.
  useAppLocation(null, app, frameRef, generation);
  const name = app ? appText(app.name, i18n.language) : "";

  useEffect(() => {
    setDocumentChrome({ title: name || "Leafen", plain: true });
  }, [name]);

  // The session ends with the link or after two hours.
  useEffect(() => {
    if (!app) return undefined;
    const ends = window.setTimeout(() => setPhase({ kind: "ended" }), Math.max(0, app.expiresAt - Date.now()));
    return () => window.clearTimeout(ends);
  }, [app]);

  // An app stopped, a link cut or a guest blocked ends the session, and the
  // server says so as it does: it holds this request until then. The link is
  // opened again, which says how it stands — cut, it opens nothing; ended by a
  // server that started again, it opens anew. A page behind hears it as it is back.
  useEffect(() => {
    if (!app) return undefined;
    const over = new AbortController();
    const openAgain = () => { setPhase({ kind: "loading" }); setAttempt((value) => value + 1); };
    const { method, path } = appPlatformOperations.guestStanding;
    void (async () => {
      while (!over.signal.aborted) {
        await untilInView(over.signal);
        const response = await fetch(serverPath(`${API_ROOT}${path}`), { method, headers: { "x-leafen-guest": app.guestToken }, cache: "no-store", signal: over.signal }).catch(() => null);
        const status = response?.status ?? 0, full = response !== null && await gavePlaceUp(response);
        if (over.signal.aborted) return;
        if (full) { setPhase({ kind: "busy" }); return; }
        // Past its time the clock below says so.
        if (status === 401) { if (Date.now() < app.expiresAt) openAgain(); return; }
        if (status !== 204) await untilServerMayAnswer(over.signal);
      }
    })().catch(() => undefined);
    return () => over.abort();
  }, [app]);

  // Heard from the moment the frame is put in the page: one kept on this device is there, and has said its words, before a later effect runs.
  useLayoutEffect(() => {
    if (!app) return undefined;
    const call = async <T,>(path: string, body: unknown) => {
      const response = await leafensAnswer(await fetch(serverPath(`${API_ROOT}${path}`), namedSending({
        method: "POST", headers: { "x-leafen-guest": app.guestToken, "content-type": "application/json" }, body: JSON.stringify(body),
      })));
      // Refused before the link's time is up, the session was ended — the link
      // cut, guests turned off, the app stopped or removed, or the server started
      // again — and the link says which as it is opened again, not that the time ran out.
      if (await gavePlaceUp(response)) setPhase({ kind: "busy" });
      else if (response.status === 401) {
        if (Date.now() >= app.expiresAt) setPhase({ kind: "ended" });
        else { setPhase({ kind: "loading" }); setAttempt((value) => value + 1); }
      }
      return appCallResult<T>(response);
    };
    const answer = async (method: string, params: Record<string, unknown>, ended?: AbortSignal): Promise<unknown> => {
      if (method === "room") {
        // Only the link's room; the frame joins it with y-websocket.
        if (String(params.name ?? app.room) !== app.room) throw appBridgeRefusal("notForGuests");
        return call(appPlatformOperations.guestRoomTicket.path, {});
      }
      if (method === "kv") {
        const stored = await call<{ result?: unknown }>(appPlatformOperations.guestKV.path, params);
        return stored?.result ?? null;
      }
      if (method === "notice") {
        notify(String(params.message ?? "").slice(0, 200), "default");
        return null;
      }
      if (method === "navigate") return null;
      if (method === "words") return readWords((reading) => readAppWords(appFolder(app.frameUrl), typeof params.language === "string" ? params.language : i18n.language, reading), ended);
      throw appBridgeRefusal("notForGuests");
    };
    return bridgeAppFrame({
      frame: frameRef, nonce: nonceRef.current, port: portRef, answer, onReady: onChannelReady, onHello: onChannelOpened, onFlood: () => setFlooded(true),
      context: () => ({ locale: i18n.language, theme: appFrameTheme(), path: "", app: { slug: app.slug, version: app.version },
        guest: { room: app.room, expiresAt: app.expiresAt }, ...appScreenContext(app) }),
    });
    // The channel lives as long as this app's frame.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [app, generation]);

  // Opening a stopped frame again starts it with a fresh channel.
  const reopen = () => {
    nonceRef.current = randomUUID();
    setFlooded(false);
    setGeneration((value) => value + 1);
  };

  if (phase.kind === "loading") return <GuestAppLoading />;
  if (phase.kind !== "ready") {
    const [title, body] = phase.kind === "ended" ? [t("appGuest.endedTitle"), t("appGuest.ended")]
      : phase.kind === "busy" ? [t("appGuest.missingTitle"), t("appGuest.busy")]
        : phase.kind === "unreachable" ? [t("appHost.unreachableTitle"), phase.busy ? t("appPlace.busy") : t("appHost.unreachable")]
          : [t("appGuest.missingTitle"), t("appGuest.missing")];
    return (
      <div className={scrollers.windowToEdges} data-app-guest={phase.kind}>
        <TopBar title={t("appGuest.pageTitle")} standalone />
        <div className={pageStyles.missing} role="alert">
          <strong>{title}</strong>
          <p>{body}</p>
          {phase.kind === "unreachable" ? (
            <button type="button" className={styles.retry} onClick={() => { setPhase({ kind: "loading" }); setAttempt((value) => value + 1); }}>
              {t("appHost.retry")}
            </button>
          ) : null}
        </div>
      </div>
    );
  }
  return (
    <div className={styles.guestPage} data-app-guest="ready">
      <div className={styles.host} data-app-host={phase.app.slug}>
        <TopBar title={name} standalone />
        <div className={styles.bar}>
          <span className={styles.badge}>{t("appGuest.badge")}</span>
          <span className={styles.name}>{makerText(
            appMaker(phase.app.developer.name, { builtin: phase.app.builtin, claimed: phase.app.developer.claimed }, i18n.language), t, "appGuest.by")}</span>
        </div>
        {flooded ? <AppFrameStopped why="flooded" onReopen={reopen} /> : (
          <AppFrameBox className={styles.frameBox} waiting={waiting} since={openedAt} label={t("appHost.loading")} lineClassName={styles.state}>
          <iframe
            key={generation}
            ref={frameRef}
            className={styles.frame}
            title={name}
            style={frameStyle}
            src={`${serverPath(phase.app.frameUrl)}#leafen=${nonceRef.current}`}
            sandbox="allow-scripts allow-forms"
            referrerPolicy="no-referrer"
            onLoad={onFrameLoad}
            data-app-frame
          />
          </AppFrameBox>
        )}
      </div>
    </div>
  );
}
