import { type CSSProperties, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { i18next } from "@/i18n";
import { appLoginsOf, shellTakesAppLogins } from "@/lib/appLoginByShell";
import { loadSession } from "@/lib/authSessionStore";
import { savesOnDevice, triggerBrowserFileDownload } from "@/lib/browserFileDownload";
import { pushRoute } from "@/lib/router";
import { serverOrigin, serverPath } from "@/lib/serverOrigin";
import type { AppLoginAsked } from "../../../../shared-web/src/appLogins";
import { onFrameLetGo } from "../../../../shared-web/src/framesOfOthers";
import { isPhoneApp } from "../../../../shared-web/src/packagedOrigins";
import { pressesWaitPast } from "../../../../shared-web/src/pressGuard";
import { AppWaitingLine } from "./AppFrameBox";
import { AppFrameStopped } from "./AppFrameStopped";
import { appFrameTheme, onAppFrameTheme } from "./appFrameBridge";
import type { PlatformPageApp } from "./platformPageApps";
import { useSeatComes } from "./useSeatComes";
import styles from "./AppPlaceFrame.module.css";

// A place of a platform app in a page — one of its blocks, the panel beside
// the page, or an editor of a database property's cells — framed from the
// platform (/a/<slug>/_/place/block/<key>, /a/<slug>/_/place/panel,
// /a/<slug>/_/place/propertyEditor/<key>): a screen of this same server,
// which signs in by itself and holds the app's own screen shut in a frame of
// its own. The page and it talk by messages, each { leafen: "seat", type },
// from the frame's window and this server's origin only, both ways:
//
//   place → page: ready { signIn? } · shown (a block's screen is drawn) · resize { height } · blockProps { id, props } · navigate { path }
//                 line { height }                                (Leafen's line above the app's screen, 0 for none)
//                 setValue { id, value } · closeEditor          (a property's editor)
//                 escape                                         (an Escape its screen left unused)
//                 pressed                                        (a press of the person's in its screen: shared-web framePresses.ts hears it)
//                 keep { id, name, file }                        (a file to save on the device, where the context says saves)
//                 login { id, asked } or { id, ends } · loginCame { id, account?, app? }   (a login the desktop app goes through, where the context says logins)
//   page → place: context { pageId, blockId, block, props, editable, workspaceId, theme, user, language, session? }
//                 context { place, rowId, propertyId, propertyType, value, options, editable, workspaceId, theme, user, language, session? }   (a property's)
//                 context { …, saves }                          (in the phone app, whose window downloads nothing, the page saves the place's files as its own)
//                 context { …, logins }                         (in the desktop app, which takes what an app's login comes back with)
//                 props { props } · value { value, options } · saved { id, ok, error, message? } · kept { id, ok } · loggedIn { id, query }
//
// A block's settings are kept as the page plugins' are: by someone who may
// edit the page, an object of at most 8 KB. A property's editor is drawn
// twice, as a page plugin's is: in the cell, where it takes no presses and
// its context's place is "propertyCell", and in the box the cell opens,
// "propertyEditor", which alone may set the value — checked against the
// property's type and written by the page as the person, who must be one who
// may edit the row; saved says what came of it (read_only, invalid_value).
// The property's type is propertyType here, as every message's own type is
// the message's: the app's screen is told it as its context's type, as a
// page plugin's is.
// What the place asks to open is a page of this server's, opened the page's
// own way. The page names its person in the context (user); the phone app's
// page, whose sign-in this server's storage doesn't hold, hands the place its
// own when the place asks (ready { signIn }) — to this server's origin alone,
// where Leafen's own screen takes it (platform-web/src/seat.ts pageSession).
// Leafen's line above the app's screen in the place — the way to let the app
// act as the person, a new version — never takes room from the screen: a
// height the place asks for holds it already, and a height given here (a
// block's declared one, an editor's box) has it added. A place drawn anew
// (ready) has none till it tells one.

export type SeatContext = {
  pageId?: string; blockId?: string; block?: string; props?: unknown; editable?: boolean; workspaceId?: string;
  /** A property's cell or its editor: the row, the property and its type, and the value and options the cell holds. */
  place?: "propertyCell" | "propertyEditor"; rowId?: string; propertyId?: string; propertyType?: string; value?: unknown; options?: unknown;
};

const LOWEST = 48;
// The most a place that never says its screen is drawn is covered by the line that it opens.
const OPENING_MOST_MS = 10_000;
const HIGHEST = 2000;
const MOST_PROPS = 8 * 1024;
// A line of a few wrapped rows at most, in the narrowest place.
const MOST_LINE = 200;

// The places of one app a page opens at a time, the next once one has drawn
// (its first height) or a while has passed: the app runs two calls at once,
// and a page of many of its blocks would leave the rest waiting past their
// limit.
const SEATS_AT_ONCE = 2;
const SEAT_SETTLE_MS = 4000;
const openings = new Map<string, { running: number; waiting: (() => void)[] }>();

function takeTurn(slug: string, go: () => void): () => void {
  const line = openings.get(slug) ?? { running: 0, waiting: [] };
  openings.set(slug, line);
  let state: "waiting" | "running" | "done" = "waiting";
  const start = () => { state = "running"; line.running += 1; go(); };
  if (line.running < SEATS_AT_ONCE) start();
  else line.waiting.push(start);
  return () => {
    if (state === "waiting") line.waiting = line.waiting.filter((each) => each !== start);
    else if (state === "running") {
      line.running -= 1;
      line.waiting.shift()?.();
    }
    state = "done";
  };
}

/** Whether a place's files are this page's to save: in the phone app. A desktop app's window downloads them itself. */
const savesForPlaces = () => isPhoneApp() && savesOnDevice();

/** A path the place may have the page open: one of this server's, never another's. */
function seatPath(path: unknown, origin: string): string {
  if (typeof path !== "string" || !path.startsWith("/") || path.startsWith("//") || path.includes("\\") || path.length > 2000) return "";
  const address = new URL(path, origin);
  return address.origin === origin ? `${address.pathname}${address.search}${address.hash}` : "";
}

export function PlatformSeatFrame({ app, seat, title, style, lineHeld = false, opening = "", context, queued = true, onResize, onBlockProps, onSetValue, onCloseEditor, onEscape }: {
  app: PlatformPageApp;
  /** The place: "block/<key>", "panel" or "propertyEditor/<key>". */
  seat: string;
  title: string;
  style?: CSSProperties;
  /** Whether the height given is one the place said itself before, which holds its line already. */
  lineHeld?: boolean;
  /** What stands over a block till its screen is drawn: that it opens. */
  opening?: string;
  context: SeatContext;
  /**
   * Whether it opens in its app's turn. A cell, which shows a value, and an
   * editor a person opened, open as they come on screen, as a page plugin's
   * do.
   */
  queued?: boolean;
  onResize?(height: number): void;
  /** Keeps the block's settings; one it can't keep (the block gone) throws. */
  onBlockProps?(props: Record<string, unknown>): void;
  /** Writes a property's value; returns why it can't be, in the property's type. */
  onSetValue?(value: unknown): string | null;
  onCloseEditor?(): void;
  /** An Escape pressed in the place that its screen left unused, which the page's own keys never hear. */
  onEscape?(): void;
}) {
  const boxRef = useRef<HTMLDivElement>(null);
  const frameRef = useRef<HTMLIFrameElement>(null);
  const [open, setOpen] = useState(false);
  // Let go for taking the keys typed in a window over it, until the person opens it again.
  const [stopped, setStopped] = useState(false);
  useEffect(() => onFrameLetGo(() => frameRef.current, () => setStopped(true)), []);
  // The place's line, and whether its own height came (which holds the line).
  const [line, setLine] = useState(0);
  const [asked, setAsked] = useState(false);
  // Whether the app's screen is drawn in the place: the line that it opens stands over it till then.
  const [drawn, setDrawn] = useState(!opening);
  const { t } = useTranslation("common");
  const address = serverPath(`/a/${app.slug}/_/place/${seat}`);
  const { away, turn, ready, onReady, onLoad, again } = useSeatComes(open && !stopped, address, frameRef);
  // When the place there now said it was ready; one that isn't there has nothing to show.
  const [readyAt, setReadyAt] = useState(0);
  useEffect(() => {
    if (!readyAt) return undefined;
    const most = window.setTimeout(() => setDrawn(true), OPENING_MOST_MS);
    return () => window.clearTimeout(most);
  }, [readyAt]);
  const release = useRef<() => void>(() => {});
  const latest = useRef({ context, onResize, onBlockProps, onSetValue, onCloseEditor, onEscape });
  latest.current = { context, onResize, onBlockProps, onSetValue, onCloseEditor, onEscape };
  const origin = serverOrigin();
  // The message's own type comes last, so nothing told with it stands in its place.
  // `void`: said as the last thing a function does, Safari has it come from the window it is said to.
  const say = (type: string, more: object = {}) => void frameRef.current?.contentWindow?.postMessage({ leafen: "seat", ...more, type }, origin);
  const told = () => ({
    ...latest.current.context, theme: appFrameTheme(), user: loadSession()?.user.id ?? "", language: i18next.language,
    ...(savesForPlaces() ? { saves: true } : {}), ...(shellTakesAppLogins() ? { logins: true } : {}),
  });

  // Opened once it nears the screen, in its app's turn where it takes one.
  useEffect(() => {
    const box = boxRef.current;
    if (!box) return undefined;
    let stop = () => {};
    let settle = 0;
    const watch = new IntersectionObserver((seen) => {
      if (!seen.some((each) => each.isIntersecting)) return;
      watch.disconnect();
      if (!queued) {
        setOpen(true);
        return;
      }
      stop = takeTurn(app.slug, () => {
        setOpen(true);
        settle = window.setTimeout(() => release.current(), SEAT_SETTLE_MS);
      });
      release.current = () => { window.clearTimeout(settle); stop(); };
    }, { rootMargin: "200px" });
    watch.observe(box);
    return () => { watch.disconnect(); release.current(); };
  }, [app.slug, queued]);

  // Heard from the moment the frame is put in the page: one kept on this device is there, and has said its words, before a later effect runs.
  useLayoutEffect(() => {
    if (!open) return undefined;
    const logins = appLoginsOf(origin, () => loadSession()?.user.id ?? "", (id, query) => say("loggedIn", { id, query }));
    const heard = (event: MessageEvent) => {
      const frame = frameRef.current;
      if (!frame || event.source !== frame.contentWindow || event.origin !== origin) return;
      const message = event.data as { leafen?: unknown; type?: unknown; signIn?: unknown; height?: unknown; id?: unknown; props?: unknown; path?: unknown;
        value?: unknown; name?: unknown; file?: unknown; asked?: unknown; ends?: unknown; account?: unknown; app?: unknown; held?: unknown };
      if (typeof message !== "object" || message === null || message.leafen !== "seat") return;
      if (message.type === "ready") {
        onReady();
        setReadyAt(performance.now());
        setLine(0);
        const session = message.signIn === true ? loadSession() : null;
        say("context", { ...told(), ...(session ? { session } : {}) });
      } else if (message.type === "shown") {
        setDrawn(true);
      } else if (message.type === "resize") {
        const height = Math.round(Number(message.height));
        const resize = latest.current.onResize;
        if (Number.isFinite(height) && resize) {
          resize(Math.min(HIGHEST, Math.max(LOWEST, height)));
          setAsked(true);
        }
        release.current();
      } else if (message.type === "line") {
        const height = Math.round(Number(message.height));
        setLine(Number.isFinite(height) ? Math.min(MOST_LINE, Math.max(0, height)) : 0);
      } else if (message.type === "blockProps" && typeof message.id === "number") {
        const { id, props } = message;
        const answer = (ok: boolean, error?: string) => say("saved", { id, ok, ...(error ? { error } : {}) });
        const keep = latest.current.onBlockProps;
        if (!keep || !latest.current.context.editable) return answer(false, "read_only");
        const plain = typeof props === "object" && props !== null && !Array.isArray(props);
        if (!plain || new TextEncoder().encode(JSON.stringify(props)).length > MOST_PROPS) return answer(false, "props_invalid");
        try {
          keep(props as Record<string, unknown>);
          answer(true);
        } catch {
          answer(false, "not_saved");
        }
      } else if (message.type === "setValue" && typeof message.id === "number") {
        // Only the editor a person opened sets a value, as one who may edit the row.
        const { id } = message;
        const set = latest.current.onSetValue;
        if (!set || latest.current.context.place !== "propertyEditor" || !latest.current.context.editable) {
          say("saved", { id, ok: false, error: "read_only" });
          return undefined;
        }
        const refused = set(message.value);
        say("saved", { id, ok: !refused, ...(refused ? { error: "invalid_value", message: `The value must be ${refused}.` } : {}) });
      } else if (message.type === "closeEditor") {
        latest.current.onCloseEditor?.();
      } else if (message.type === "escape") {
        latest.current.onEscape?.();
      } else if (message.type === "keep" && typeof message.id === "number") {
        const { id, name, file } = message;
        if (!savesForPlaces() || !(file instanceof Blob) || typeof name !== "string" || !name) {
          say("kept", { id, ok: false });
          return undefined;
        }
        void triggerBrowserFileDownload(file, name, { revokeAfterMs: 0 }).then((came) => say("kept", { id, ok: came !== "failed" }));
      } else if (message.type === "login" && typeof message.id === "number" && shellTakesAppLogins()) {
        // What the app opens and listens at it reads strictly itself (internal/signinreturn/app_login.go).
        if (message.ends === true) logins.ends(message.id);
        else if (typeof message.asked === "object" && message.asked !== null) logins.goes(message.id, message.asked as AppLoginAsked);
      } else if (message.type === "loginCame" && typeof message.id === "number") {
        logins.came(message.id, { ...(typeof message.account === "string" ? { account: message.account } : {}), ...(typeof message.app === "string" ? { app: message.app } : {}), held: message.held === true });
      } else if (message.type === "navigate") {
        const path = seatPath(message.path, origin);
        if (path) {
          pressesWaitPast(frame);
          pushRoute(path);
        }
      }
      return undefined;
    };
    window.addEventListener("message", heard);
    return () => {
      window.removeEventListener("message", heard);
      logins.over();
    };
    // The place's own messages are heard as long as its frame stands.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, origin]);

  // What changed where it is reaches the place: its settings by themselves, the rest as its context.
  const propsJson = JSON.stringify(context.props ?? null);
  useEffect(() => { if (ready.current) say("props", { props: JSON.parse(propsJson) as unknown }); }, [propsJson]); // eslint-disable-line react-hooks/exhaustive-deps
  // A property's value and options, changed here or by someone else, reach its cell and its editor alike.
  const valueJson = JSON.stringify({ value: context.value ?? null, options: context.options ?? [] });
  useEffect(() => {
    if (ready.current && latest.current.context.place) say("value", JSON.parse(valueJson) as object);
  }, [valueJson]); // eslint-disable-line react-hooks/exhaustive-deps
  const { pageId, blockId, editable, workspaceId, rowId, propertyId } = context;
  useEffect(() => { if (ready.current) say("context", told()); }, [pageId, blockId, editable, workspaceId, rowId, propertyId]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => onAppFrameTheme(() => { if (ready.current) say("context", told()); }), []); // eslint-disable-line react-hooks/exhaustive-deps

  // A height given here stands for the app's screen: the line goes on top.
  const given = style?.height;
  const shown = typeof given === "number" && !asked && !lineHeld && line > 0 ? { ...style, height: given + line } : style;
  return (
    <div ref={boxRef} style={drawn && !away ? shown : { position: "relative", ...shown }} data-platform-seat={seat} data-platform-app={app.id}>
      {stopped ? <AppFrameStopped why="tookKeys" onReopen={() => { ready.current = false; setStopped(false); }} /> : open ? (
        <iframe key={turn} ref={frameRef} className={styles.frame} style={{ height: "100%" }} title={title} referrerPolicy="same-origin"
          src={address} data-platform-seat-frame={seat}
          data-work-frame={context.place === "propertyEditor" ? "" : undefined} onLoad={onLoad} />
      ) : null}
      {away ? (
        <div className={`${styles.state} ${styles.away}`} role="status" data-app-place-state="unreachable">
          <span>{t("appHost.unreachable")}</span>
          <button type="button" className={styles.action} onClick={again} data-app-place-retry>{t("appHost.retry")}</button>
        </div>
      ) : drawn ? null : <AppWaitingLine since={Number.NEGATIVE_INFINITY} label={opening} className={styles.opening} over />}
    </div>
  );
}
