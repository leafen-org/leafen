// A guest's page: someone with no account opens an app's room by a link a
// person made (/a/<slug>/_/guest#<token>). The token after "#" opens a guest
// session (sent back in X-Leafen-Guest, never a cookie), and the app's screen
// is drawn in its sealed frame, told it is a guest's; it reaches the link's
// room alone — no Leafen data, actions or outside addresses.
//
// The page loaded again in the same tab goes on with the visit: the tab keeps
// the session (sessionStorage), never the link's token. The session is this
// one guest's, lasts two hours at most and ends as the link is taken back;
// the token would open a new guest at every load, for as long as the link
// lasts, a day. The tab alone keeps it: no address, history or other site
// has it, and the app's frame, which has no origin, can't read it.
//
// An app the administrator opened to anyone with its address takes guests at
// that address too (openByAddress): the app's own page, to someone with no
// account, is its first screen, told it is a guest's with no room, and the
// guest joins and opens its rooms and makes invite links to them — what `can`
// says, for whoever came by a link there as well. Any other app's address
// goes to the login screen, the server's answer the same for each. Someone
// with an account comes in so too at a place the app has for its guests, till
// they let it know them (main.ts).
//
// An app may give its guests actions to run (its manifest's guests.actions):
// the screen runs them as a person's does, and the server says which of them
// this visit may. Around such a screen stands whose app it is (guestHost.ts).
import { pressedInFrame } from "@leafen/shared-web/appPress";
import { readAppWords } from "@leafen/shared-web/appWords";
import { leaveForSignIn, signInAddress } from "@leafen/shared-web/commonSignIn";
import { followFramePresses, onFramePress } from "@leafen/shared-web/framePresses";
import { browserLanguageTag } from "@leafen/shared-web/languages";
import { readPageIn } from "@leafen/shared-web/readingSides";
import { fetchAskingAgain } from "@leafen/shared-web/serverBusy";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { namedSending } from "@leafen/shared-web/signedInRequests";
import { answeredHere } from "./answeredHere";
import { notPressed, pressedInApp } from "./appPress";
import { frameAllows } from "./frameAllows";
import { explainToGuest } from "./explain";
import { keepAsGuest, passedFile } from "./appFiles";
import { takeFiles } from "./guestFiles";
import { hostLine, type GuestHost } from "./guestHost";
import { followGuestLocation, guestDeclinedLocation, withLocation } from "./location";
import { focusAsOpened, unfocused } from "./openedFocus";
import { followOpening, unansweredLine } from "./opening";
import { openOutside } from "./outsidePage";
import { element, failureLine } from "./parts";
import { followPlaces, placeNamed, placePath } from "./places";
import { onlyHere } from "./onlyHere";
import { refusal } from "./refusals";
import { docSays, passedRoom, roomAsked, unopened } from "./rooms";
import { keepFrameTo } from "./screen";
import { awayLine, followAsGuest } from "./serverBand";
import { followTabTitle } from "./tabTitle";
import { followTheme } from "./theme";
import { followWays, type Ways } from "./ways";
import { contextSaid, wordsIn, readWords } from "./words";

type Can = { rooms: boolean; invite: boolean } & Record<string, boolean>;
/** open is where in the app its own link opens it, places which of its places are its guests' too, linksAt the address others open the server at, "" where none do, and host whose the app is, for one that takes what a guest writes. */
export type Opened = {
  session: string; name: string; room: string; screen: string; expires: string; device?: string[] | null; location?: boolean; can?: Can; ways?: Ways | null;
  open?: string; linksAt?: string; host?: GuestHost; places?: string[];
};

/** Whether this page is a guest's. */
export const guestPage = /^\/a\/[^/]+\/_\/guest$/u.test(window.location.pathname);

/** The language a guest reads in, their browser's, its words read. */
export async function guestLanguage(): Promise<string> {
  const language = browserLanguageTag();
  readPageIn(language);
  await readWords(language).catch(() => undefined);
  return language;
}

/** Asks the server for a guest's visit, going on with the one this tab keeps. */
export function askVisit(slug: string, route: string, session: string, body: object): Promise<Response> {
  return fetchAskingAgain(() => fetch(`/a/${slug}/_/guest/${route}`, { method: "POST",
    headers: { "Content-Type": "application/json", ...(session ? { "X-Leafen-Guest": session } : {}) }, body: JSON.stringify(body) }));
}

/**
 * Opens an app for someone with no account at its own address, where it is
 * open to anyone with it; `otherwise` is what the address shows of any other,
 * a stopped one and none at all alike, and `asThemselves` how they go on as
 * someone with an account once they pressed for it: at the login screen.
 */
export async function openByAddress(slug: string, otherwise: () => void, asThemselves = () => leaveForSignIn(true)): Promise<void> {
  const place = document.getElementById("place") as HTMLElement;
  const kept = keptVisit(`${slug}:address`);
  const visit = async (): Promise<Opened | Response> => {
    const response = await askVisit(slug, "visit", kept.read(), {});
    if (!response.ok) return response;
    const opened = (await response.json()) as Opened;
    kept.keep(opened.session);
    return opened;
  };
  const open = async (): Promise<void> => {
    let came: Opened | Response | undefined;
    try {
      came = await visit();
    } catch {
      // The server didn't answer: the lines below say so.
    }
    if (came instanceof Response && came.status === 404) {
      otherwise();
      return;
    }
    const language = await guestLanguage();
    if (came && !(came instanceof Response)) {
      draw(slug, place, came, language, asThemselves, async () => {
        const next = await visit().catch(() => undefined);
        return next instanceof Response ? undefined : next;
      });
      followAsGuest(language, {});
      return;
    }
    // The server moved, or lets no one begin a visit just now; too many guests, or no answer: one with an account goes in as ever.
    const text = wordsIn(language, "guest"), busy = came?.status === 429 || came?.status === 503;
    const away = came?.status === 503 ? await awayLine(language, {}, () => void open()) : undefined;
    const again = wordsIn(language, "main").again;
    const line = away ?? (busy ? failureLine(text.busy, { label: again, run: () => void open() }) : unansweredLine(text.unreachable, again, () => void open()));
    if (line.dataset.serverBand !== "moved") {
      const logIn = element("button", text.logIn);
      logIn.type = "button";
      logIn.addEventListener("click", asThemselves);
      line.append(logIn);
    }
    place.replaceChildren(line);
  };
  await open();
}

/** Opens the app for a guest who came by an invite link. */
export async function openAsGuest(slug: string): Promise<void> {
  const language = await guestLanguage();
  const text = wordsIn(language, "guest");
  const kept = keptVisit(slug);
  const token = window.location.hash.slice(1);
  // The token leaves the address at once: nothing keeps it, and it goes on only as its guest presses to open their link at the server's new address.
  history.replaceState(null, "", window.location.pathname);
  // Another link opened in this tab changes only what follows "#": it opens anew.
  window.addEventListener("hashchange", () => window.location.reload(), { once: true });
  // In the page's own place: its style sheet stands in the body beside it (shared-web build/ground.mjs).
  const place = document.getElementById("place") as HTMLElement;
  const again = wordsIn(language, "main").again;
  const came = { secret: token, lost: !token };
  const open = async (): Promise<void> => {
    const session = token ? "" : kept.read();
    // The address with neither: its link was cut at the "#", or handed on from the address bar, which holds none.
    if (!token && !session) {
      place.replaceChildren(failureLine(text.whole));
      return;
    }
    try {
      const response = await askVisit(slug, "session", session, token ? { token } : {});
      if (response.ok) {
        const opened = (await response.json()) as Opened;
        kept.keep(opened.session);
        draw(slug, place, opened, language, () => window.location.assign(serverPath(signInAddress(`/a/${slug}/`))));
        followAsGuest(language, came);
        return;
      }
      // The link stands, and its door is shut just now.
      if (response.status === 403) {
        place.replaceChildren(failureLine(text.closed, { label: again, run: () => void open() }));
        return;
      }
      const away = response.status === 503 ? await awayLine(language, came, () => void open()) : undefined;
      if (away) {
        place.replaceChildren(away);
        return;
      }
      // Too many opened from here this minute, or the server full: the link itself still stands.
      if (response.status === 429 || response.status >= 500) {
        const busy = response.status === 429 || response.status === 503;
        place.replaceChildren(busy ? failureLine(text.busy, { label: again, run: () => void open() }) : unansweredLine(text.unreachable, again, () => void open()));
        return;
      }
      place.replaceChildren(failureLine(session ? text.over : text.gone));
    } catch {
      place.replaceChildren(unansweredLine(text.unreachable, again, () => void open()));
    }
  };
  await open();
}

/** The visit this tab keeps for its page loaded again, one on another website's page ("embed") under a name of its own; a browser that keeps nothing for a site keeps none. */
export function keptVisit(slug: string, by: "guest" | "embed" = "guest") {
  const key = `leafen:${by}:${slug}`;
  const quietly = <T>(does: () => T): T | undefined => {
    try {
      return does();
    } catch {
      return undefined;
    }
  };
  return {
    read: () => quietly(() => sessionStorage.getItem(key)) ?? "",
    keep: (session: string) => quietly(() => sessionStorage.setItem(key, session)),
  };
}

/** What a person's screen asks the page for and a guest's doesn't get, and which of it is of rooms. */
const persons = new Set(["file", "credential", "address", "hook", "oauth", "logins", "disconnect", "remember", "recall", "forget", "setValue", "blockProps"]);
const ofRooms = new Set(["room", "rooms", "guestLink"]);

/**
 * Why a guest's page does nothing of what the screen asked: what this app or
 * their link doesn't give them, or no guest has, as it is — a feature this
 * Leafen lacks is only what the page has no name for. Their code is the one
 * they ever had, and the sentence says which it is.
 */
function notGuests(asked: string, language: string, app: { rooms: boolean; room: string }): { error: string; message: string } {
  const says = (error: string, as: string) => ({ error, message: refusal(language, as).message });
  if (ofRooms.has(asked)) return says("guest_refused", !app.rooms ? "not_declared" : app.room ? "guest_refused" : "guests");
  if (persons.has(asked)) return says("guest_refused", "guests");
  if (asked === "action") return refusal(language, "guests");
  return asked === "upload" ? says("guests", "guest_no_files") : refusal(language, "not_here");
}

/**
 * Draws the app's screen for the guest, in the page's own place, and answers
 * what it asks. `asThemselves` is where they go as they press to log in there,
 * none on another website's page (embed.ts), which also leaves the page's
 * address and the keys as they are.
 * `anew` begins another visit, for one by the app's address:
 * such a visit may end while its guest is in no room — so many came since —,
 * and as nothing of theirs is lost with it, the next thing they ask begins
 * another. One who comes back to a room hears that it is over instead.
 */
export function draw(slug: string, place: HTMLElement, opened: Opened, language: string, asThemselves?: () => void, anew?: () => Promise<Opened | undefined>): void {
  const can: Can = opened.can ?? { rooms: false, invite: false };
  // The app's own files alone, as a person's screen (screen.ts): it carries nothing out in an address.
  keepFrameTo(new URL(".", new URL(opened.screen, window.location.href)).href);
  const frame = document.createElement("iframe");
  frame.setAttribute("sandbox", "allow-scripts allow-forms");
  frame.setAttribute("referrerpolicy", "no-referrer");
  // The browser's features the app declared, as a person's frame (screen.ts).
  frame.setAttribute("allow", frameAllows(opened.device));
  followGuestLocation(frame, { slug, name: opened.name }, () => opened.session, language, opened.location === true, (now) => { located = now; hello(); });
  frame.title = opened.name;
  const focus = asThemselves ? focusAsOpened(frame) : unfocused;
  frame.src = opened.screen;
  frame.className = "guest-screen";
  frame.dataset.appFrame = "";
  const pressed = pressedIn(frame);
  // The app's files open under the folder of their ticket, whichever of its folders the screen's page is in.
  const folder = opened.screen.split("/").slice(0, 6).join("/") + "/";
  const opening = followOpening({ frame, address: opened.screen, folder, language: () => language, focus, again: () => { heard = false; } });
  const tell = (message: object) => frame.contentWindow?.postMessage(message, "*");
  // At the app's own address a place in it is in the address, as for a person; an invite link's page keeps its own.
  const places = guestPage || !asThemselves ? undefined : followPlaces(slug, (open) => go(open));
  places?.guests(opened.places);
  const tab = followTabTitle({ app: opened.name, own: opened.name, at: places?.now() ?? opened.open ?? "" });
  const go = (open: string) => {
    tab.went(open);
    tell({ leafen: "open", open });
  };
  // Where it is, as it asks and as whether it may know where the guest is changes.
  let heard = false, located: PermissionState = guestDeclinedLocation(slug, opened.session) ? "denied" : "prompt";
  // What a guest asks the server for, by their visit: one that ended with them in no room begins anew, and what they asked goes by it.
  const asks = async (route: string, init: { method?: string; headers?: Record<string, string>; body?: BodyInit } = {}, again = true): Promise<Response> => {
    const sending = namedSending({ ...init, headers: { ...init.headers, "X-Leafen-Guest": opened.session } });
    const response = await fetchAskingAgain(() => fetch(`/a/${slug}/_/guest/${route}`, sending));
    const next = response.status === 401 && again ? await anew?.() : undefined;
    if (!next) return response;
    opened = next;
    return asks(route, init, false);
  };
  const hello = () => {
    if (!heard) return;
    const open = opened.open || places?.now();
    tell(contextSaid(ways.within({ place: "guest", guest: true, ...(asThemselves ? {} : { embedded: true }), ...(opened.room ? { room: opened.room } : {}), ...(open ? { open } : {}),
      can: withLocation(can, opened.location === true, located), language })));
  };
  const ways = followWays(frame, opened.ways, hello);
  // The screen hears the look change as it hears where it is, as a person's does (main.ts).
  followTheme(hello);
  // What an opening of the screen asked is answered to that one alone (screen.ts).
  const says = tell;
  window.addEventListener("message", (event) => {
    if (event.source !== frame.contentWindow || event.origin !== "null") return;
    const message = event.data as { leafen?: unknown; id?: unknown; room?: unknown };
    if (typeof message !== "object" || message === null || typeof message.leafen !== "string") return;
    const turn = opening.turn();
    const tell = (told: object) => { if (turn === opening.turn()) says(told); };
    if (message.leafen === "hello") {
      heard = true;
      opening.hello();
      hello();
      opening.told();
      return;
    }
    if (ways.takes(message) || opening.takes(message)) return;
    // To the login screen and back to the app, as the guest pressed for it there just now.
    if (message.leafen === "logIn") {
      const id = message.id;
      if (!asThemselves) {
        if (typeof id === "number") tell({ leafen: "result", id, ok: false, ...refusal(language, "embedded") });
        return;
      }
      void pressedInApp().then((yes) => {
        if (typeof id === "number") tell({ leafen: "result", id, ...(yes ? { ok: true } : { ok: false, ...refusal(language, "not_pressed") }) });
        if (yes) asThemselves();
      });
      return;
    }
    if (message.leafen === "reopen") {
      window.location.reload();
      return;
    }
    if (message.leafen === "go") {
      const open = placeNamed((message as { open?: unknown }).open), id = message.id;
      if (open !== undefined && places) places.go(open);
      else if (open !== undefined) go(open);
      if (typeof id === "number") tell({ leafen: "result", id, ...(open === undefined ? { ok: false, ...refusal(language, "size") } : { ok: true }) });
      return;
    }
    // What the tab is called, of the place the screen went to last.
    if (message.leafen === "title") {
      const says = () => tab.says((message as { title?: unknown }).title);
      if (places) places.after(says);
      else says();
      return;
    }
    // Kept on this device, a text with no word back.
    if (message.leafen === "save") {
      const saves = message.id;
      void keepAsGuest(language, message as object).then((told) => {
        if (typeof saves === "number") tell({ leafen: "result", id: saves, ...told });
        else if ((told as { error?: unknown }).error === "save_not_pressed") notPressed("save_not_pressed");
      });
      return;
    }
    if (typeof message.id !== "number") return;
    const id = message.id;
    // The app's address opens to anyone here, its places with it.
    if (message.leafen === "link" && places) {
      const open = placeNamed((message as { open?: unknown }).open);
      tell({ leafen: "result", id, ...(open === undefined ? { ok: false, ...refusal(language, "request") }
        : opened.linksAt ? { ok: true, url: new URL(placePath(slug, open, opened.places), opened.linksAt).href } : onlyHere(language, {}, false)) });
      return;
    }
    // Whom to choose among, an address only people with an account come in by, and a file asked for by its ID alone are none of a guest's.
    const unpassed = message.leafen === "file" && can["guests.files"] !== undefined && (message as { pass?: unknown }).pass === undefined;
    if (message.leafen === "pickPeople" || message.leafen === "link" || unpassed) {
      tell({ leafen: "result", id, ok: false, ...refusal(language, "guests") });
      return;
    }
    const reach = (route: string, body: unknown, otherwise: string, given: (answer: Record<string, unknown>) => object) => {
      const sends = body !== undefined;
      void pressed().then((said) => asks(route, { method: sends ? "POST" : "GET", headers: { ...(sends ? { "Content-Type": "application/json" } : {}), ...said },
        ...(sends ? { body: JSON.stringify(body) } : {}) }, !(message as { again?: unknown }).again))
        .then(async (response) => ({ response, answer: (await response.json()) as Record<string, unknown> }))
        .then(({ response, answer }) => {
          tell(response.ok ? { leafen: "result", id, ok: true, ...given(answer) }
            : answer.onlyHere === true ? { leafen: "result", id, ...onlyHere(language, answer, false) }
            : { leafen: "result", id, ok: false, ...refusal(language, route === "room" ? unopened(answer.error) : answer.error, answer.message, { otherwise }) });
        }).catch(() => tell({ leafen: "result", id, ok: false, ...refusal(language, otherwise) }));
    };
    if (message.leafen === "action" && can["guests.actions"] !== undefined) {
      const { action, input } = message as { action?: unknown; input?: unknown };
      if (typeof action !== "string" || !/^[a-z][a-z0-9_]{0,39}$/u.test(action)) tell({ leafen: "result", id, ok: false, ...refusal(language, "action_not_found") });
      else reach(`actions/${action}`, input ?? null, "failed", (answer) => ({ output: answer.output }));
      return;
    }
    if (message.leafen === "upload" && can["guests.files"] !== undefined) {
      void takeFiles(asks, message as object, language).then((told) => tell({ leafen: "result", id, ...told }));
      return;
    }
    // One of the app's files by the pass its action was given: the address it opens at, or its bytes.
    if (message.leafen === "file" && (message as { pass?: unknown }).pass !== undefined) {
      void passedFile(language, message as object).then((told) => told && tell({ leafen: "result", id, ...told }));
      return;
    }
    if (message.leafen === "room" && (can.rooms || message.room === opened.room || passedRoom(message.room))) {
      const { room, again, pass, life } = message as { room?: unknown; again?: unknown; pass?: unknown; life?: unknown };
      // What its socket says if the room doesn't let it in: of one the guest came to by its name, only that.
      const unjoined = refusal(language, room === opened.room && opened.can?.rooms !== true ? "room_failed" : "room_full");
      reach("room", { room, ...roomAsked({ again, pass, life }) }, "room_failed", (answer) => ({ room: { ...answer, says: docSays(language) }, unjoined }));
      return;
    }
    if (message.leafen === "rooms" && can.rooms) {
      reach("rooms", undefined, "unreachable", (answer) => ({ rooms: answer.rooms }));
      return;
    }
    if (message.leafen === "guestLink" && can.invite) {
      const { room, minutes } = message as { room?: unknown; minutes?: unknown };
      reach("links", { room, minutes }, "guest_failed", (answer) => ({ link: answer }));
      return;
    }
    if (message.leafen === "openOutside") {
      void openOutside(slug, language, (message as { url?: unknown }).url, (body) => asks("outside", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) })
        .then(async (response) => ({ ok: response.ok, answer: (await response.json()) as Record<string, unknown> })))
        .then((told) => tell({ leafen: "result", id, ...told }));
      return;
    }
    // The screen's words, in the guest's browser's language or the one it names (shared-web appWords.ts).
    if (message.leafen === "words") {
      const asked = (message as { language?: unknown }).language;
      void opening.words((reading) => readAppWords(folder, typeof asked === "string" ? asked : language, reading))
        .then((words) => tell({ leafen: "result", id, ok: true, ...words }));
      return;
    }
    const made = answeredHere(message, language, folder, can);
    if (made) {
      void made.then((told) => tell({ leafen: "result", id, ...told }));
      return;
    }
    if (message.leafen === "explain") {
      const closed = (why?: unknown) => tell({ leafen: "result", id, ...(why === "not_pressed" ? { ok: false, ...refusal(language, why) } : { ok: true }) });
      void explainToGuest({ slug, name: opened.name }, (message as { part?: unknown }).part, language, can, (part) => asks(`explain?part=${encodeURIComponent(part)}`),
        () => guestDeclinedLocation(slug, opened.session)).then(closed, () => closed());
      return;
    }
    tell({ leafen: "result", id, ok: false, ...notGuests(message.leafen, language, { rooms: can.realtime !== undefined, room: opened.room }) });
  });
  place.replaceChildren(frame, ...(opened.host ? [hostLine(opened.name, opened.host, language)] : []));
}

/**
 * What says to the server that the guest pressed or typed something in the
 * app's screen, without which an action that changes something doesn't run:
 * what opens a link by itself — a mail program looking what is there — changes
 * nothing. The frame tells of its presses (shared-web framePresses.ts), and
 * what was typed a moment ago is asked for as any press is (appPress.ts).
 * Whether this page was ever pressed (hasBeenActive) says less: it is so from
 * the start for one gone to from another of this server's.
 */
function pressedIn(screen: HTMLIFrameElement): () => Promise<Record<string, string>> {
  let once = false;
  followFramePresses();
  onFramePress((frame) => { once ||= frame === screen; });
  return async () => {
    once ||= await pressedInFrame(screen);
    return once ? { "X-Leafen-Pressed": "1" } : {} as Record<string, string>;
  };
}
