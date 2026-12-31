// A place an app has in Leafen's pages — a block in one, the panel beside
// it, or a database property's cell it draws and enters — drawn here for the
// page to frame (/a/<slug>/_/place/block/<key>, /a/<slug>/_/place/panel,
// /a/<slug>/_/place/propertyEditor/<key>). The page — on this same server, or the phone
// app's own on an origin of its own (PACKAGED_ORIGINS) — and this place talk
// by messages, each marked { leafen: "seat", type }:
//
//   place → page: ready { signIn? }     it can be told where it is; signIn: and the page's sign-in
//                 resize { height }     the block's height, 48–2,000, the line above its screen in it
//                 line { height }       the line above the screen, 0 for none: the page adds it to a height it gives the place itself
//                 blockProps { id, props }  settings to keep in the block
//                 navigate { path }     a page of Leafen's to open: the app's own, or one pressed in it
//                 setValue { id, value }    a property editor's new value, for the page to write as its person
//                 closeEditor           a property editor done
//                 escape                an Escape the screen, or the place, left unused: the page hears no key pressed here
//                 pressed               a press of the person's in the screen, which the page doesn't hear either (shared-web framePresses.ts)
//                 keep { id, name, file }   a file (Blob) to save on the device, where the page says it saves them
//                 login { id, asked }       a login for the page's Leafen app to go through (login.ts), where the page says it does; { id, ends } gives it up
//                 loginCame { id, account, app, held }  what came of it, for the page the browser is left at
//   page → place: context { pageId, blockId, block, props, editable, workspaceId, theme, user, language, session?,
//                           place?, rowId?, propertyId?, propertyType?, value?, options? }  (the screen hears propertyType as type)
//                         saves?        the page saves files on the device, as the phone app's does, whose window downloads none (deviceSaves.ts)
//                         logins?       the page's Leafen app takes what an app's login comes back with, as a computer's does
//                 props { props }       settings someone else changed
//                 value { value, options }  a property editor's cell changed elsewhere
//                 saved { id, ok, error }   what came of blockProps or setValue
//                 loggedIn { id, query } what a login came back with, "" for nothing
//                 kept { id, ok }       what came of keep: whether it could be saved, not whether its person went on with it
//
// The app's screen hears context, props and value, and sends resize,
// blockProps, navigate, setValue and closeEditor, by its own channel
// (screen.ts). What needs the person — letting
// the app act as them, saying yes to what it asks, letting it take guests —
// is done on the app's own page, which this place leads to: a block someone
// else put in a page never asks for it there.
//
// The phone app's page keeps its sign-in on its own origin, where this
// server's storage, which this place reads, doesn't reach: the page names
// its person (user), and where this place holds no sign-in of theirs it asks
// the page for its own (pageSession), kept only while the place stands —
// never by the app's screen, a frame with no origin inside this one.
import type { Session } from "@leafen/shared-web/authWire.generated";
import { fieldEscape } from "@leafen/shared-web/fieldKeyBoundary";
import { PACKAGED_ORIGINS } from "@leafen/shared-web/packagedOrigins";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { Asking } from "./allow";
import { followLets, givenNow, letsSaid } from "./appNow";
import { asPressed, pressedToOpen } from "./appPress";
import { windowsNeedRoom } from "./appWindow";
import { savedByPage } from "./deviceSaves";
import { footRoom, onFootRoom } from "./footSaid";
import { element } from "./parts";
import { sayNewVersion } from "./newVersion";
import { openingLine } from "./opening";
import { placePath } from "./places";
import { withLocation } from "./location";
import { loginsByPage, openLogins, type CarriedLogin } from "./login";
import type { AppLoginBy, AppLoginCame } from "@leafen/shared-web/appLogins";
import { refusal } from "./refusals";
import { drawScreen } from "./screen";
import type { Ways } from "./ways";
import { withApp, wordsIn } from "./words";
import type { ScreenFiles } from "./whole";

/** How the person reads: their language and the way they have dates written. */
export type Reader = { language: string; dateFormat?: string };

type Context = { pageId?: string; blockId?: string; block?: string; props?: unknown; editable?: boolean; workspaceId?: string; theme?: string;
  place?: string; rowId?: string; propertyId?: string; type?: string; value?: unknown; options?: unknown };

const lowest = 48;
const highest = 2000;
/** The least height a place has while a window of Leafen's stands over its screen, and what the page around it keeps above its writing. */
const windowRoom = 480, pageBar = 64;
/** That height, no more than the page around the place shows of itself: a window taller than it would have its buttons past its edge. */
function roomForWindow(): number {
  try {
    return Math.max(lowest, Math.min(windowRoom, window.parent.innerHeight - pageBar));
  } catch {
    return windowRoom; // The Leafen app's own page, of another origin, doesn't say how tall it is.
  }
}
const mostProps = 8 * 1024;

// The page's origin: the one the browser says frames this place (Chrome,
// Safari and the phones' web views say it), else this server's — a page
// elsewhere is talked to only on the origins it may be on.
const pageOrigin = ((): string | null => {
  if (window.parent === window) return null;
  const framing = window.location.ancestorOrigins?.[0] ?? window.location.origin;
  return framing === window.location.origin || PACKAGED_ORIGINS.includes(framing) ? framing : null;
})();

function fromPage(event: MessageEvent): boolean {
  return pageOrigin !== null && event.source === window.parent && event.origin === pageOrigin;
}

function tellPage(message: object): void {
  if (!pageOrigin) return;
  try {
    window.parent.postMessage(message, pageOrigin);
  } catch {
    // A custom scheme (the iPhone app's wails://) is an origin a message
    // can't be aimed at by name: the frame the browser says is that page's
    // is told without one.
    window.parent.postMessage(message, "*");
  }
}

/** Tells the page that what stands in this place is to be seen: why the app isn't there, as much as its screen once drawn. */
export const seatSays = (): void => tellPage({ leafen: "seat", type: "shown" });

let pageReads = "";
/**
 * The language the page around this place reads in, as it said once
 * pageSession answered: the place reads in it, whatever this server's storage
 * keeps here. "" from a page of an older version, which doesn't say.
 */
export const pageLanguage = () => pageReads;

/** A sign-in a page handed, where it is one. */
function handedSession(given: unknown): Session | null {
  const session = given as { token?: unknown; user?: { id?: unknown } } | null;
  return typeof session?.token === "string" && session.token !== "" && typeof session.user?.id === "string" ? (given as Session) : null;
}

/**
 * The sign-in this place goes with: this server's kept one where it is the
 * page's person's, else the page's own, which it hands when asked; null
 * where neither is. A page that names no person, or says nothing for a
 * while, leaves the place with its own.
 */
export function pageSession(held: Session | null): Promise<Session | null> {
  if (!pageOrigin) return Promise.resolve(held);
  return new Promise((resolve) => {
    let asked = false;
    const finish = (session: Session | null) => {
      window.removeEventListener("message", heard);
      window.clearTimeout(timer);
      resolve(session);
    };
    const heard = (event: MessageEvent) => {
      if (!fromPage(event)) return;
      const message = event.data as { leafen?: unknown; type?: unknown; user?: unknown; session?: unknown; language?: unknown };
      if (message?.leafen !== "seat" || message.type !== "context") return;
      if (typeof message.language === "string") pageReads = message.language;
      const handed = handedSession(message.session);
      if (handed) finish(handed);
      else if (typeof message.user !== "string" || message.user === held?.user.id) finish(held);
      else if (asked) finish(null);
      else {
        asked = true;
        tellPage({ leafen: "seat", type: "ready", signIn: true });
      }
    };
    window.addEventListener("message", heard);
    const timer = window.setTimeout(() => finish(held), 5000);
    tellPage({ leafen: "seat", type: "ready" });
  });
}

/** The place this address is of, "" for the app's own page. */
export function seatOfAddress(path: string): string {
  return /^\/a\/[^/]+\/_\/place\/(block\/[A-Za-z0-9_-]+|propertyEditor\/[A-Za-z0-9_-]+|panel)$/u.exec(path)?.[1] ?? "";
}

type SeatApp = Asking & { screen: string; files: ScreenFiles; ways?: Ways | null; digest?: string; readying?: boolean; logins?: readonly CarriedLogin[]; can: { rooms: boolean; invite: boolean } };

/** Draws an app's screen at a place of a page. */
export function openSeat(app: SeatApp, seat: string, place: HTMLElement, session: Session, reader: Reader): void {
  const { language } = reader;
  const text = wordsIn(language, "seat");
  let context: Context | undefined;
  const tell = (type: string, more: object = {}) => tellPage({ leafen: "seat", type, ...more });
  // An Escape pressed on the place itself, around its screen, is told as one its screen left unused is.
  addEventListener("keydown", (event) => { if (fieldEscape(event) && event.isTrusted && !event.defaultPrevented) tell("escape"); });
  const notice = element("p", undefined, "seat-notice");
  notice.hidden = true;
  // A line above the screen — what the person may do on the app's page, a
  // new version — never takes room from the screen: the place grows by it
  // (fit). A database's cell, which shows a value and takes no press, has
  // none, as its way on would be out of reach there: the box the cell opens
  // has it. Which of the two a property's editor is, its context says.
  const editorSeat = seat.startsWith("propertyEditor/");
  let saying = false;
  const showLine = () => {
    notice.hidden = !saying || (editorSeat && context?.place !== "propertyEditor");
  };
  // A new version installed meanwhile takes the line for good: opening it anew asks again what is still to ask.
  let newer = false;
  const lead = (said: string, label: string) => {
    if (newer) return;
    const link = element("a", label);
    link.href = serverPath(`/a/${app.slug}/`);
    link.target = "_top";
    // The phone app's page would give its window up to the link: it opens the app's page its own way.
    if (pageOrigin && pageOrigin !== window.location.origin) {
      link.addEventListener("click", (event) => {
        event.preventDefault();
        tell("navigate", { path: `/a/${app.slug}/` });
      });
    }
    notice.replaceChildren(said, " ", link);
    saying = true;
    showLine();
  };
  // The line stands on top of the screen's height, however many lines it
  // wraps to: on the height the app says, in the block's height it asks for;
  // on the one the page gives the place where the app says none — a block's
  // declared one, an editor's box —, told for the page to add. A place drawn
  // anew tells its line again, none at first.
  let asked = 0;
  let toldLine = -1;
  const fit = () => {
    const line = (notice.hidden ? 0 : Math.ceil(notice.getBoundingClientRect().height)) + footRoom();
    if (line !== toldLine) {
      toldLine = line;
      tell("line", { height: line });
    }
    if (asked) tell("resize", { height: Math.min(highest, Math.max(lowest, asked + line)) });
  };
  new ResizeObserver(fit).observe(notice);
  onFootRoom(fit);
  const inner = element("div", undefined, "seat");
  // What the screen leaves in this browser is of the workspace the page says it is in, known once it said.
  let placeSaid = () => {};
  const where = new Promise<void>((said) => { placeSaid = said; });
  const told = () => context && { ...reader, can: withLocation(app.can, false, "denied"), ...letsSaid(app), ...context, place: context.place ?? (seat === "panel" ? "panel" : "block") };
  windowsNeedRoom(() => {
    const was = window.innerHeight, room = roomForWindow();
    if (was >= room) return () => undefined;
    tell("resize", { height: room });
    return () => { if (asked) fit(); else tell("resize", { height: was }); };
  });
  const screen = drawScreen(inner, {
    slug: app.slug, name: app.name, address: app.screen, files: app.files, ways: app.ways, session, context: told, app, workspace: () => where.then(() => context?.workspaceId),
    from: () => Object.fromEntries(Object.entries({ page: context?.pageId, block: context?.blockId }).filter((each): each is [string, string] => Boolean(each[1]))),
    asks: () => lead(withApp(text.waits, app.name), text.answer),
    asksAnew: () => {
      app.allowed = false;
      lead(withApp(text.outgrown, app.name), text.allow);
    },
    logins: app.logins,
    guestsElsewhere: () => lead(withApp(text.guests, app.name), text.openApp),
    open: (path) => tell("navigate", { path }),
    // The page's address is the page's: a place in the app opens on the app's own page, as its person pressed for it.
    go: async (open) => {
      const pressed = await pressedToOpen();
      if (pressed) tell("navigate", { path: placePath(app.slug, open) });
      return pressed;
    },
    given: async () => {
      await givenNow(app, session);
      screen.retell();
    },
    installed: app.digest,
    pressed: () => tell("pressed"),
    beside: !editorSeat,
    // A database's cell has no room for a word over it.
    readying: !editorSeat && app.readying,
    // A block says it opens over its place till the app's screen is drawn (the pages' PlatformSeatFrame).
    ...(seat.startsWith("block/") ? { opening: openingLine(language, app.readying), shown: seatSays } : {}),
    newer: () => {
      // A database's cell shows a value, takes no press and holds nothing typed: it draws the new version itself.
      if (context?.place === "propertyCell") {
        window.location.reload();
        return;
      }
      newer = true;
      sayNewVersion(notice, language);
      saying = true;
      showLine();
    },
    takes: (message) => {
      switch (message.leafen) {
        case "resize": {
          const height = Math.round(Number(message.height));
          if (Number.isFinite(height)) {
            asked = Math.max(lowest, height);
            fit();
          }
          return true;
        }
        case "blockProps": {
          const { id, props } = message;
          if (typeof id !== "number") return true;
          const plain = typeof props === "object" && props !== null && !Array.isArray(props);
          if (!plain || new TextEncoder().encode(JSON.stringify(props)).length > mostProps) {
            screen.say({ leafen: "result", id, ok: false, ...refusal(language, "props_invalid") });
            return true;
          }
          tell("blockProps", { id, props });
          return true;
        }
        case "navigate":
          void asPressed("open_not_pressed", () => tell("navigate", { path: `/a/${app.slug}/` }), { opens: true });
          return true;
        case "setValue":
          if (typeof message.id === "number") tell("setValue", { id: message.id, value: message.value });
          return true;
        case "closeEditor":
          tell("closeEditor");
          return true;
        case "escape":
          tell("escape");
          return true;
      }
      return false;
    },
  });
  place.replaceChildren(notice, inner);
  const sayLet = () => lead(withApp(app.outgrown ? text.outgrown : text.notAllowed, app.name), text.allow);
  if (app.uses.some((use) => use.here) && !app.allowed) sayLet();
  // Let or taken back meanwhile, wherever: it draws here anew with what it is let, as below, and is told of the rest.
  followLets(app, session, (had) => {
    if (app.allowed && !had) return window.location.reload();
    if (had && !app.allowed) sayLet();
    screen.retell();
  });
  // Allowed meanwhile on the app's own page — in the phone's browser, or
  // another tab — the app draws here anew as the person comes back.
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState !== "visible" || !saying || app.allowed) return;
    void fetchSignedIn(`/a/${app.slug}/_/info?place=${encodeURIComponent(seat)}`, {}, session)
      .then(async (response) => { if (response.ok && ((await response.json()) as Asking).allowed) window.location.reload(); })
      .catch(() => undefined);
  });
  // The files handed to the page to save, till it says what came of each.
  const keeping = new Map<number, (kept: boolean) => void>();
  let handed = 0;
  const keep = (file: Blob, name: string) => new Promise<boolean>((came) => {
    keeping.set(++handed, came);
    tell("keep", { id: handed, name, file });
  });
  // Logins the page has its Leafen app go through for this place, till it says what each came back with.
  const loggingIn = new Map<number, (query: string) => void>();
  const byPage: AppLoginBy = { goes: (asked, signal) => new Promise((resolve, reject) => {
    const id = ++handed, told = (came: AppLoginCame | null) => tell("loginCame", { id, ...came });
    loggingIn.set(id, (query) => resolve({ query, told }));
    signal.addEventListener("abort", () => {
      loggingIn.delete(id);
      tell("login", { id, ends: true });
      reject(signal.reason);
    }, { once: true });
    tell("login", { id, asked });
  }) };
  window.addEventListener("message", (event) => {
    // Only the page that frames this place: on this server, or the phone app's own.
    if (!fromPage(event)) return;
    const message = event.data as { leafen?: string; type?: string } & Context & { id?: unknown; ok?: unknown; error?: unknown };
    if (message?.leafen !== "seat") return;
    if (message.type === "context") {
      const { pageId, blockId, block, props, editable, workspaceId, theme, place: at, rowId, propertyId, value, options } = message;
      // The property's type is the context's type, as a page plugin's screen is told it.
      const type = (message as { propertyType?: string }).propertyType;
      context = { pageId, blockId, block, props, editable, workspaceId, theme, place: at, rowId, propertyId, type, value, options };
      savedByPage((message as { saves?: unknown }).saves === true ? keep : undefined);
      loginsByPage((message as { logins?: unknown }).logins === true ? byPage : undefined);
      placeSaid();
      // A cell told so only now draws a new version itself, as one told before (newer).
      if (newer && at === "propertyCell") {
        window.location.reload();
        return;
      }
      showLine();
      screen.retell();
      screen.told();
    } else if (message.type === "props" && context) {
      context = { ...context, props: message.props };
      screen.say({ leafen: "props", props: message.props });
    } else if (message.type === "value" && context) {
      const { value, options } = message;
      context = { ...context, value, options };
      screen.say({ leafen: "value", value, options });
    } else if (message.type === "kept" && typeof message.id === "number") {
      keeping.get(message.id)?.(message.ok === true);
      keeping.delete(message.id);
    } else if (message.type === "loggedIn" && typeof message.id === "number") {
      const query = (message as { query?: unknown }).query;
      loggingIn.get(message.id)?.(typeof query === "string" ? query : "");
      loggingIn.delete(message.id);
    } else if (message.type === "saved" && typeof message.id === "number") {
      // A property editor's value refused says why in the page's words, in its person's language (read_only, invalid_value); block settings in the frame's.
      const said = (message as { message?: unknown }).message;
      screen.say({ leafen: "result", id: message.id, ok: message.ok === true, ...(message.ok === true ? {}
        : refusal(language, message.error, said, { otherwise: "not_saved", kept: true })) });
    }
  });
  tell("ready");
  // One begun before this place was drawn anew goes on; a login that comes back does at the app's own page.
  void openLogins({ slug: app.slug, name: app.name, session, language }, () => undefined).catch(() => undefined);
  // Its line, after its ready: the page takes a place's ready as one drawn anew, with none yet.
  fit();
}
