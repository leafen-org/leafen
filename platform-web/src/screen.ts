// An app's screen in its sandboxed frame with no origin, and the only
// channel it has (platform-web/src/main.ts lists the messages). Its page
// and each place it has in Leafen's pages draw it here.
import { readAppWords } from "@leafen/shared-web/appWords";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { followFramePresses, onFramePress } from "@leafen/shared-web/framePresses";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { answeredHere } from "./answeredHere";
import type { Need } from "./appNeed";
import type { Ask } from "./asks";
import { asPressed, notPressed, pressedInApp, pressedToOpen } from "./appPress";
import { windowBusy } from "./appWindow";
import { askAddress } from "./addresses";
import { askHook, type HookGiven } from "./hooks";
import { askCredential } from "./credentials";
import { saveOnDevice } from "./deviceSaves";
import { frameAllows } from "./frameAllows";
import { followLocation } from "./location";
import { explainPart, type Can } from "./explain";
import { guestLinkFor } from "./guestAsk";
import { keepsData, type AppNow } from "./keptData";
import { followWays, type Ways } from "./ways";
import { openWithKept } from "./keptFiles";
import { carriedOf, connectInWindow, disconnectLogin, followLogin, heardLogins, loginInWindow, type AppLogin, type CarriedLogin, type LoginBy } from "./login";
import type { Shows } from "./onlyHere";
import { followInstalled } from "./newVersion";
import { focusAsOpened } from "./openedFocus";
import { followOpening } from "./opening";
import { openOutside } from "./outsidePage";
import { goOutside, inLeafenApp, pressedTab, type PressedTab } from "./pressedTab";
import { pagesPageID } from "./pagesWords";
import { mostAsked, pickPeople, titleAsked } from "./pickPeople";
import { placeAddress, placeNamed } from "./places";
import { whileReadying } from "./readying";
import { refusal } from "./refusals";
import { docSays, roomAsked, roomName, unopened } from "./rooms";
import { keepScreenWhole, type ScreenFiles } from "./whole";
import { contextSaid } from "./words";
import { type AppFile, type Asker, keepFile, passedAddress, passedFile } from "./appFiles";
import { drivePicker } from "./driveWindow";
import { shareAsked } from "./takeWindow";
import { takeUploads } from "./uploads";

export type Screen = {
  frame: HTMLIFrameElement;
  /** Says something to the app's screen. */
  say: (message: object) => void;
  /** Tells it anew where it is and what it may do. */
  retell: () => void;
  /** It was said where it is, which a place in a page hears after its screen may have asked. */
  told: () => void;
};

export type ScreenOptions = {
  slug: string;
  name: string;
  /** The address the screen opens at for this person. */
  address: string;
  /** The app's files as its address gives them, with their sizes. */
  files: ScreenFiles;
  session: Session;
  /** The browser's features the app declared, which its frame lets it ask for. */
  device?: string[];
  /** What it reaches outside by itself as it opens, followed while it stands (ways.ts). */
  ways?: Ways | null;
  /** For a screen that may ask where the person is (location.ts), which a place in a page never does: told how that stands as it changes. */
  location?: (now: PermissionState) => void;
  /** Reads anew what the administrator lets the app, and tells the screen (context.can): one gave it something over the screen. */
  given: () => Promise<void>;
  /** The app as the server told it, which what its screen leaves here goes by (keptData.ts). */
  app: AppNow;
  /** The workspace whose page it is drawn in, once that page said, for what the screen leaves here; the app's own page is in none. */
  workspace?: () => Promise<string | undefined>;
  /** Where in a page its actions are run from, for the worker to be told. */
  from?: () => Record<string, string>;
  /** What the screen is told of where it is, as it asks and as that changes. */
  context: () => object | undefined;
  /** The app's logins that go by the registration it carries (login.ts). */
  logins?: readonly CarriedLogin[];
  /** What an action left waiting for the person. */
  asks: (asks: Ask[]) => void;
  /** What an action needed of another app and wasn't given; a place in a page leaves it to the app's own page. */
  needs?: (needs: Need[]) => void;
  /** An action ran for someone who is to be asked again what they let the app do: it could send what it sees further since they opened it. */
  asksAnew?: () => void;
  /** Opens a page of Leafen's the person pressed in the screen. */
  open: (path: string) => void;
  /**
   * Goes to a place in the app (places.ts): on its own page, whose address says it.
   * Whether it went there: a place in a page goes to the app's own page as its person pressed for it alone.
   */
  go: (open: string) => void | Promise<boolean>;
  /** What the screen calls what it shows, for the tab of the app's own page (tabTitle.ts); a place in a page has no tab. */
  title?: (title: unknown) => void;
  /** Where guests aren't let in this place but on the app's own page (guestAsk.ts): leads there. */
  guestsElsewhere?: () => void;
  /** What else the place it is in takes from it; false for what it doesn't. */
  takes?: (message: { leafen: string } & Record<string, unknown>) => boolean;
  /** The package the screen is drawn from (its digest), followed while it stands (newVersion.ts). */
  installed: string | undefined;
  /** Says over the screen that another package of the app was installed since. */
  newer: () => void;
  /** Whether the app is being made ready as its screen opens, which what the screen asks first waits for (readying.ts). */
  readying?: boolean;
  /** The line that says the app opens, kept in the screen's place till it is drawn; a block's has the page's own over it, as long as that stands. */
  opening?: HTMLElement;
  /** Told once the screen is drawn, unseen till then: a block's place tells its page. */
  shown?: () => void;
  /** Whether it stands beside what the person writes, which its frame's name says: its code moves no focus unasked (internal/appframe/focus.go). */
  beside?: boolean;
  /** Told of each press of the person's in the screen: a place in a page passes it on to its page. */
  pressed?: () => void;
};

/** The language the page reads, which its screen is told refusals in (refusals.ts). */
const spoken = () => document.documentElement.lang || "en";

/** Draws an app's screen in place and listens to it. */
export function drawScreen(place: HTMLElement, options: ScreenOptions): Screen {
  const address = serverPath(options.address);
  // Set before the frame goes anywhere: it stays within the app's own files.
  keepFrameTo(new URL(".", new URL(address, window.location.href)).href);
  const frame = document.createElement("iframe");
  // Leafen's windows over it go by when its person last pressed in it, too (appWindow.ts).
  followFramePresses();
  if (options.pressed) onFramePress((of) => { if (of === frame) options.pressed?.(); });
  frame.setAttribute("sandbox", "allow-scripts allow-forms");
  frame.setAttribute("referrerpolicy", "no-referrer");
  // The browser's features the app declared (its manifest's device), and none else.
  frame.setAttribute("allow", frameAllows(options.device));
  followLocation(frame, options, options.session, spoken, Boolean(options.location), options.location);
  frame.title = options.name;
  frame.dataset.appFrame = "";
  if (options.beside) frame.name = "leafen-beside";
  const focus = focusAsOpened(frame);
  // What it asked for but its words, not answered yet (opening.ts).
  const othersAsked = new Set<unknown>();
  const say = (message: object) => {
    frame.contentWindow?.postMessage(message, "*");
    const { leafen, id } = message as { leafen?: unknown; id?: unknown };
    if (leafen === "result" && othersAsked.delete(id)) opening.has();
  };
  const kept = openWithKept(frame, { slug: options.slug, digest: options.installed, address, files: options.files, say });
  // What one opening of the screen asked is answered to that one alone: another numbers its asks anew.
  const saying = (turn: number) => (message: object) => { if (turn === opening.turn()) say(message); };
  const keeping = (turn: number) => keepsData({ slug: options.slug, app: options.app, session: options.session,
    workspace: options.workspace ?? (async () => ""), say: saying(turn) });
  const readied = whileReadying(options.readying, spoken);
  const opening = followOpening({ frame, address, folder: options.files.folder, language: spoken, note: options.opening, shown: options.shown, focus,
    opened: () => keepScreenWhole(frame, options.files),
    again: (turn) => {
      othersAsked.clear();
      openedWith = undefined;
      keeps = keeping(turn);
    } });
  let keeps = keeping(opening.turn());
  // Of a login in a window of this page's: whose, and how the app hears that it is connected, or that it was let be.
  const loginBy = (): LoginBy => ({ slug: options.slug, name: options.name, session: options.session, language: spoken() });
  const tellLogin = (id: number, connected: boolean) => say(connected ? { leafen: "result", id, ok: true } : { leafen: "result", id, ok: false, ...refusal(spoken(), "oauth_closed") });
  // Where it is, with what was shut to it since it opened.
  const ways = followWays(frame, options.ways, () => retell());
  const context = () => {
    const told = options.context();
    return told && ways.within(told);
  };
  const retell = () => {
    const told = context();
    if (told) say(contextSaid(told));
  };
  // What the screen was told of its parts (context.can), nothing before it is told where it is.
  const can = () => (context() as { can?: Record<string, boolean> } | undefined)?.can;
  // What it opened with, where it was told otherwise since: one that doesn't listen goes by that still.
  let openedWith: Can | undefined;
  // Of what is asked now, for a window this page may show of it.
  const shows = (): Shows => ({ open: options.open });
  const heard = (event: MessageEvent, say: Screen["say"]) => {
    const message = event.data as { leafen: string; id?: unknown; action?: unknown; input?: unknown };
    if (typeof message !== "object" || message === null || typeof message.leafen !== "string") return;
    if (message.leafen === "hello") {
      const told = context();
      opening.hello();
      if (told) say(contextSaid(told));
      if (told) opening.told();
      return;
    }
    // Leafen's own scripts in its page tell that it goes out no more, what of it came, and that something of it is drawn.
    if (ways.takes(message) || opening.takes(message)) return;
    // What its page read before is handed to it, and what it reads now kept.
    if (kept.takes(message)) return;
    if (typeof message.id === "number" && message.leafen !== "words" && !othersAsked.has(message.id)) {
      othersAsked.add(message.id);
      opening.asks();
    }
    // What it leaves in this browser for its next opening, and what it left.
    if (keeps(message)) return;
    if (message.leafen === "action" && typeof message.id === "number" && typeof message.action === "string") {
      void readied(carry(say, message.id, message.action, message.input, options));
      return;
    }
    if (message.leafen === "open") {
      const path = leafenPage((message as { path?: unknown }).path);
      // Only as the person pressed something there just now.
      if (path) void asPressed("open_not_pressed", () => options.open(path), { opens: true });
      return;
    }
    // A place in the app the screen goes to, or hands on the address of.
    if (message.leafen === "go") {
      const open = placeNamed((message as { open?: unknown }).open), id = message.id;
      const went = open === undefined ? false : options.go(open);
      // Refused only in a place in a page, where it leads out of the page.
      if (typeof id === "number") void Promise.resolve(went).then((gone) => say({ leafen: "result", id, ...(gone === false ? { ok: false, ...refusal(spoken(), open === undefined ? "size" : "not_pressed") } : { ok: true }) }));
      return;
    }
    if (message.leafen === "title") return options.title?.((message as { title?: unknown }).title);
    if (message.leafen === "link" && typeof message.id === "number") {
      const { id, open } = message as { id: number; open?: unknown };
      void placeAddress(options.slug, open, options.session, spoken(), shows()).then((told) => say({ leafen: "result", id, ...told }));
      return;
    }
    // People its person chooses, in a window of Leafen's: those they chose alone are told.
    if (message.leafen === "pickPeople" && typeof message.id === "number") {
      const { id, most, title } = message as { id: number; most?: unknown; title?: unknown }, asks = titleAsked(title);
      if (asks === undefined) return say({ leafen: "result", id, ok: false, ...refusal(spoken(), typeof title === "string" ? "size" : "request") });
      void pickPeople({ slug: options.slug, name: options.name }, mostAsked(most), asks, options.session, spoken())
        .catch(() => null).then((people) => say({ leafen: "result", id, ...(people === "not_pressed" ? { ok: false, ...refusal(spoken(), people) } : { ok: true, people }) }));
      return;
    }
    if (message.leafen === "openOutside" && typeof message.id === "number") {
      const id = message.id;
      void openOutside(options.slug, spoken(), (message as { url?: unknown }).url, (body) => fetchSignedIn(`/a/${options.slug}/_/outside`, { method: "POST",
        headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }, options.session)
        .then(async (response) => ({ ok: response.ok, answer: (await response.json()) as Record<string, unknown> })))
        .then((told) => say({ leafen: "result", id, ...told }));
      return;
    }
    // A credential is asked for only as the person pressed something there just now.
    if (message.leafen === "credential" && typeof message.id === "number") {
      const { id, key } = message as { id: number; key?: unknown };
      const reply = (given: boolean) => say({ leafen: "result", id, ok: true, given });
      if (typeof key !== "string") reply(false);
      else void pressedInApp().then((pressed) => {
        if (!pressed) notPressed("credential_not_pressed");
        return pressed && askCredential({ slug: options.slug, name: options.name }, key, options.session, document.documentElement.lang || "en");
      }).then(reply, () => reply(false));
      return;
    }
    // So is an address for a list the administrator keeps.
    if (message.leafen === "address" && typeof message.id === "number") {
      const { id, key, name, address } = message as { id: number; key?: unknown; name?: unknown; address?: unknown }, app = { slug: options.slug, name: options.name };
      void pressedInApp().then(async (pressed): Promise<number | null | "not_pressed"> => {
        if (!pressed) return "not_pressed";
        if (typeof key !== "string") return null;
        const number = await askAddress(app, key, { name, address }, options.session, spoken());
        // Turned on, or with its first address, the part is open to the screen now.
        openedWith ??= can();
        await options.given().catch(() => undefined);
        return number;
      })
        .catch(() => null).then((number) => say({ leafen: "result", id, ...(number === "not_pressed" ? { ok: false, ...refusal(spoken(), number) } : { ok: true, number }) }));
      return;
    }
    // And a webhook of another service, which anyone who uses the app may give it.
    if (message.leafen === "hook" && typeof message.id === "number") {
      const { id, key, hook } = message as { id: number; key?: unknown; hook?: unknown };
      void pressedInApp().then(async (pressed): Promise<HookGiven | null | "not_pressed"> => (!pressed ? "not_pressed"
        : typeof key === "string" ? askHook({ slug: options.slug, name: options.name }, key, typeof hook === "string" ? hook : undefined, options.session, spoken()) : null))
        .catch(() => null).then((given) => say({ leafen: "result", id, ...(given === "not_pressed" ? { ok: false, ...refusal(spoken(), given) } : { ok: true, hook: given }) }));
      return;
    }
    // Something set up in the app its person lets other Leafens take, in the window every service has for it.
    if (message.leafen === "share" && typeof message.id === "number") return shareAsked({ slug: options.slug, message, language: spoken(), say });
    if (message.leafen === "oauth" && typeof message.id === "number") {
      const { id, key } = message as { id: number; key?: unknown };
      // Its answer comes to this window, where the app carries its registration and the server isn't on this computer.
      const inWindow = typeof key === "string" ? loginInWindow(options.logins, key) : undefined;
      if (inWindow) {
        void pressedToOpen().then(async (pressed) => {
          if (!pressed) return say({ leafen: "result", id, ok: false, ...refusal(spoken(), "oauth_not_pressed") });
          if (await windowBusy()) return say({ leafen: "result", id, ok: false, ...refusal(spoken(), "oauth_closed") });
          return tellLogin(id, await connectInWindow(loginBy(), key as string, inWindow.service));
        });
        return;
      }
      // In place of the app's page, or in a new tab from a place in a page, which a page's frame can't leave.
      const asked = window.top === window ? pressedToOpen().then((pressed) => ({ pressed, tab: null })) : pressedTab(options.slug, pressedToOpen);
      void asked.then(({ pressed, tab }) => {
        if (typeof key === "string" && pressed) {
          return startLogin(options, key, id, say, tab, (was) => void followLogin(loginBy(), was).catch(() => undefined),
            async (begun) => tellLogin(id, await connectInWindow(loginBy(), key, begun.service, { begun })));
        }
        tab?.close();
        say({ leafen: "result", id, ok: false, ...refusal(spoken(), "oauth_not_pressed") });
        return undefined;
      });
      return;
    }
    if (message.leafen === "room" && typeof message.id === "number") {
      const { id, room, again, pass, life } = message as { id: number; room?: unknown; again?: unknown; pass?: unknown; life?: unknown };
      if (typeof room !== "string" || !roomName.test(room)) {
        say({ leafen: "result", id, ok: false, ...refusal(spoken(), "room_not_found") });
        return;
      }
      // With the ticket goes what the screen says if the room's server then
      // doesn't let its socket in, which only the screen sees (unjoined).
      // again is the ticket it came in by before its connection dropped.
      void fetchSignedIn(`/a/${options.slug}/_/rooms/${encodeURIComponent(room)}`, { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify(roomAsked({ again, pass, life })) }, options.session)
        .then(async (response) => ({ response, body: (await response.json()) as Record<string, unknown> }))
        .then(({ response, body }) => say(response.ok ? { leafen: "result", id, ok: true, room: { ...body, says: docSays(spoken()) }, unjoined: refusal(spoken(), "room_failed") }
          : { leafen: "result", id, ok: false, ...refusal(spoken(), unopened(body.error), body.message, { otherwise: "room_failed" }) }),
        () => say({ leafen: "result", id, ok: false, ...refusal(spoken(), "room_failed") }));
      return;
    }
    if (message.leafen === "rooms" && typeof message.id === "number") {
      const id = message.id;
      void fetchSignedIn(`/a/${options.slug}/_/rooms`, {}, options.session)
        .then(async (response) => ({ response, body: (await response.json()) as Record<string, unknown> }))
        .then(({ response, body }) => say(response.ok ? { leafen: "result", id, ok: true, rooms: body.rooms }
          : { leafen: "result", id, ok: false, ...refusal(spoken(), body.error, body.message) }), () => say({ leafen: "result", id, ok: false, ...refusal(spoken(), "unreachable") }));
      return;
    }
    if (message.leafen === "guestLink" && typeof message.id === "number") {
      const { id, room, minutes } = message as { id: number; room?: unknown; minutes?: unknown };
      void guestLinkFor({ slug: options.slug, name: options.name }, { room, minutes }, options.session, spoken(), shows(), options.guestsElsewhere)
        .then((told) => say({ leafen: "result", id, ...told }));
      return;
    }
    // Why a part of the app doesn't work now, in a window of this page's; the app hears that it closed.
    if (message.leafen === "explain" && typeof message.id === "number") {
      const id = message.id, closed = (why?: unknown) => say({ leafen: "result", id, ...(why === "not_pressed" ? { ok: false, ...refusal(spoken(), why) } : { ok: true }) });
      void explainPart({ slug: options.slug, name: options.name }, (message as { part?: unknown }).part, options.session, spoken(),
        () => window.location.reload(), openedWith ?? can() ?? {}, Boolean(options.from)).then(closed, () => closed());
      return;
    }
    if (message.leafen === "disconnect" && typeof message.id === "number") {
      const { id, key } = message as { id: number; key?: unknown };
      void pressedInApp().then((pressed) => disconnectLogin(options, String(key ?? ""), pressed))
        .then((why) => say(why ? { leafen: "result", id, ok: false, ...refusal(spoken(), why) } : { leafen: "result", id, ok: true }));
      return;
    }
    if (message.leafen === "logins" && typeof message.id === "number") {
      const id = message.id;
      void fetchSignedIn(`/a/${options.slug}/_/oauth`, {}, options.session).then((response) => response.json())
        .then((body: { logins?: unknown }) => say({ leafen: "result", id, ok: true, logins: heardLogins(body.logins) }), () => say({ leafen: "result", id, ok: false, ...refusal(spoken(), "unreachable") }));
      return;
    }
    // The screen's words, in its person's language or the one it names: its frame can't read its own files.
    if (message.leafen === "words" && typeof message.id === "number") {
      const id = message.id, asked = (message as { language?: unknown }).language;
      const told = (options.context() as { language?: unknown } | undefined)?.language;
      const language = typeof asked === "string" ? asked : typeof told === "string" ? told : document.documentElement.lang || "en";
      void opening.words((reading) => readAppWords(options.files.folder, language, { ...reading, has: (file) => Object.hasOwn(options.files.sizes, file) }))
        .then((words) => say({ leafen: "result", id, ok: true, ...words }));
      return;
    }
    // One of the app's own files, by the pass its action gave (appFiles.ts); or a file of the person's, read as the app
    // acting as them: the screen reaches nothing of Leafen's itself.
    if (message.leafen === "file" && typeof message.id === "number") {
      const asked = message as { id: number; file?: unknown; width?: unknown; poster?: unknown; address?: unknown };
      void passedFile(spoken(), asked).then((told) => (told ? say({ leafen: "result", id: asked.id, ...told }) : readFile(options, asked, say)));
      return;
    }
    // What a screen keeps, or takes from its person, is answered; a text alone, with no ask of it, is kept as it ever was.
    if ((message.leafen === "save" || message.leafen === "upload") && typeof message.id === "number") {
      const by: Asker = { slug: options.slug, name: options.name, session: options.session, language: spoken() };
      const id = message.id;
      // An app that has no files of its own brings no window to choose them in.
      if (message.leafen === "upload" && can() && can()?.files === undefined) return say({ leafen: "result", id, ok: false, ...refusal(spoken(), "not_declared") });
      void (message.leafen === "save" ? keepFile(by, message as object) : takeUploads(by, message as object)).then((told) => say({ leafen: "result", id, ...told }));
      return;
    }
    if (message.leafen === "save") {
      const { name, text } = message as { name?: unknown; text?: unknown };
      void asPressed("save_not_pressed", () => void saveFile(name, text));
      return;
    }
    const made = typeof message.id === "number" ? answeredHere(message, spoken(), options.files.folder, can() ?? {}) : undefined;
    if (made) return void made.then((told) => say({ leafen: "result", id: message.id, ...told }));
    if (message.leafen === "reopen") {
      window.location.reload();
      return;
    }
    // For someone with no account (guest.ts): whoever is here is logged in.
    if (message.leafen === "logIn" && typeof message.id === "number") return say({ leafen: "result", id: message.id, ok: true });
    if (options.takes?.(message)) return;
    // A thing this page doesn't know, which a screen module made for a later Leafen asks for, is told so rather than left waiting.
    if (typeof message.id === "number") say({ leafen: "result", id: message.id, ok: false, ...refusal(spoken(), "not_here") });
  };
  window.addEventListener("message", (event) => {
    // A frame with no origin posts as "null"; only the app's own frame is heard.
    if (event.source === frame.contentWindow && event.origin === "null") heard(event, saying(opening.turn()));
  });
  place.replaceChildren(frame, ...(options.opening ? [options.opening] : []));
  followInstalled(options.slug, options.session, options.installed, options.newer);
  return { frame, say, retell, told: opening.told };
}

// saveFile keeps a file the app wrote on the person's device, which its
// sealed frame can't do: plain text of a kind that runs nothing, by a name
// with no folder in it. An app that asks so hears nothing of it.
async function saveFile(name: unknown, text: unknown): Promise<void> {
  const most = 20 * 1024 * 1024;
  if (typeof name !== "string" || typeof text !== "string" || text.length > most || !/^[^\\/:*?"<>|\p{Cc}\p{Cf}]{1,120}\.(csv|tsv|txt|md|json|ics)$/u.test(name) || name.startsWith(".")) return;
  const why = await saveOnDevice(new Blob([text], { type: "text/plain;charset=utf-8" }), name);
  if (why) console.warn(`Leafen: ${why}. The app's file wasn't saved on this device.`);
}

// leafenPage is an address an app may open for its person: a page of this
// server's that shows something, never one that answers a program or does
// something as it opens, and never another server's. A page is at /p/<ID>,
// or at /pages/<ID> as Leafen's API and agents now give its address — only a
// page's own there, never one of the pages' words (pagesWords.ts). The
// address is judged as the browser reads it too, so "/p/../v1" is no page.
const shown = /^\/(p|pages|drive|messenger|office|a)\//u;
export function leafenPage(path: unknown): string {
  if (typeof path !== "string" || !shown.test(path) || path.includes("\\") || path.includes("//") || path.length > 2000) return "";
  const address = new URL(path, window.location.origin);
  const tidy = address.pathname;
  const program = /^\/(drive\/(v\d|admin|activity|import|dav)|messenger\/(api|upload|files)|a\/[^/]*\/_|a\/_platform)(\/|$)/u.test(tidy);
  const page = !tidy.startsWith("/pages/") || pagesPageID(tidy.slice("/pages/".length));
  return address.origin === window.location.origin && shown.test(tidy) && !program && page ? tidy + address.search + address.hash : "";
}

// keepFrameTo narrows where the page's frames may go to one folder: the
// app's files, at the address this person opens them by. A policy added to
// the page holds beside those it has. Beside them is the drive's own window
// this page opens over the screen (driveWindow.ts), at that one address.
export function keepFrameTo(folder: string): void {
  const policy = document.createElement("meta");
  policy.httpEquiv = "Content-Security-Policy";
  policy.content = `frame-src ${folder} ${new URL(serverPath(drivePicker), window.location.href).href}`;
  document.head.append(policy);
}

// carry runs an action for the screen and gives it the answer.
async function carry(say: Screen["say"], id: number, action: string, input: unknown, options: ScreenOptions): Promise<void> {
  const reply = (value: object) => say({ leafen: "result", id, ...value });
  if (!/^[a-z][a-z0-9_]{0,39}$/u.test(action)) {
    reply({ ok: false, ...refusal(spoken(), "action_not_found") });
    return;
  }
  const from = new URLSearchParams(options.from?.() ?? {}).toString();
  try {
    const response = await fetchSignedIn(`/a/${options.slug}/_/actions/${action}${from ? `?${from}` : ""}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input ?? null),
    }, options.session);
    const body = (await response.json()) as { ok: boolean; output?: unknown; error?: string; message?: string; asks?: Ask[]; needs?: Need[]; asksAnew?: boolean };
    reply(body.ok ? { ok: true, output: body.output } : { ok: false, ...refusal(spoken(), body.error, body.message) });
    if (body.asks?.length) options.asks(body.asks);
    if (body.needs?.length) options.needs?.(body.needs);
    if (body.asksAnew) options.asksAnew?.();
  } catch {
    reply({ ok: false, ...refusal(spoken(), "unreachable") });
  }
}

// readFile reads a file's bytes as the app acting as its person
// (GET /a/<slug>/_/files/{id}) and gives the screen them whole, to show by
// an address of its own (blob:): a picture at one of the widths the pages
// keep a smaller copy at (512, 1024, 2048), or a film's still.
async function readFile(options: ScreenOptions, asked: { id: number; file?: unknown; width?: unknown; poster?: unknown; address?: unknown }, say: Screen["say"]): Promise<void> {
  const reply = (value: object) => say({ leafen: "result", id: asked.id, ...value });
  if (typeof asked.file !== "string" || !/^[A-Za-z0-9_-]{1,64}$/u.test(asked.file)) {
    reply({ ok: false, ...refusal(spoken(), "file_not_found") });
    return;
  }
  const query = new URLSearchParams();
  if (asked.width === 512 || asked.width === 1024 || asked.width === 2048) query.set("w", String(asked.width));
  if (asked.poster === true) query.set("poster", "1");
  // One of the app's own its person sees in the drive opens at an address of its own; the pages answer bytes to it.
  if (asked.address === true) query.set("address", "1");
  const search = query.toString();
  try {
    const response = await fetchSignedIn(`/a/${options.slug}/_/files/${asked.file}${search ? `?${search}` : ""}`, {}, options.session);
    if (!response.ok) {
      // The platform's refusal ({error, message}) or the pages' ({error: {code, message}}).
      const body = (await response.json().catch(() => ({}))) as { error?: string | { code?: string; message?: string }; message?: string };
      const said = typeof body.error === "object" ? body.error : { code: body.error, message: body.message };
      reply({ ok: false, ...refusal(spoken(), said?.code, said?.message, { otherwise: "file_unread" }), status: response.status });
      return;
    }
    const answered = asked.address === true && /^application\/json/u.test(response.headers.get("Content-Type") ?? "");
    const own = answered ? ((await response.clone().json()) as { ok?: unknown; file?: Partial<AppFile> } | null) : undefined;
    const url = own?.ok === true && own.file?.file === asked.file ? passedAddress(own.file.pass, own.file.name, { width: asked.width }) : undefined;
    reply(url ? { ok: true, url } : { ok: true, blob: await response.blob() });
  } catch {
    reply({ ok: false, ...refusal(spoken(), "unreachable") });
  }
}

// startLogin opens the provider's login page for one of the app's outside
// logins: in the tab opened for it, or in place of the app's page. One the
// server says comes back to a window after all goes on in one (`inWindow`), and
// one the Leafen app opened in a browser is followed here (`follows`).
async function startLogin(options: ScreenOptions, key: string, id: number, say: Screen["say"], opened: PressedTab | null,
  follows: (was: AppLogin) => void, inWindow: (begun: { road: "paste"; login: string; authorizeUrl: string; service: string }) => Promise<void>): Promise<void> {
  try {
    const response = await fetchSignedIn(`/a/${options.slug}/_/oauth/${encodeURIComponent(key)}`, { method: "POST",
      headers: { "Content-Type": "application/json" }, body: JSON.stringify(opened ? { tab: opened.key } : { inApp: inLeafenApp() }) }, options.session);
    const body = (await response.json()) as { road?: string; login?: string; authorizeUrl?: string; sent?: boolean; was?: AppLogin; error?: string; message?: string; cause?: string };
    if (response.ok && body.road === "paste" && body.login && body.authorizeUrl) {
      opened?.close();
      return await inWindow({ road: "paste", login: body.login, authorizeUrl: body.authorizeUrl, service: carriedOf(options.logins, key)?.service ?? key });
    }
    if (!response.ok || !body.authorizeUrl || !/^https:\/\//u.test(body.authorizeUrl)) {
      opened?.close();
      say({ leafen: "result", id, ok: false, ...refusal(spoken(), response.ok ? "oauth_failed" : body.error, body.message, { otherwise: "oauth_failed", cause: body.cause }) });
      return;
    }
    if (opened) opened.goes(body.authorizeUrl, body.sent);
    else if (!goOutside(body.authorizeUrl)) {
      say({ leafen: "result", id, ok: false, ...refusal(spoken(), "oauth_not_pressed") });
      return;
    } else if (body.was) follows(body.was);
    say({ leafen: "result", id, ok: true });
  } catch {
    opened?.close();
    say({ leafen: "result", id, ok: false, ...refusal(spoken(), "oauth_failed") });
  }
}
