// The platform's frame: the page an installed app's address opens. It signs
// the person in through the shared web layer, reads the app (its name, its
// screen) and gives the app's screen the whole tab, as a service has its
// own: the tab is named after the app, with its icon, and the way back to
// the services is the start screen's tab the app opened from. The screen is
// drawn in a sandboxed frame with no origin — it reaches neither the
// server's storage nor the person's sign-in —, and calls its actions only
// through this page:
//
//   screen → frame: { leafen: "action", id, action, input }
//                 | { leafen: "hello" }
//                 | { leafen: "draws" }, { leafen: "drawn" }  (Leafen's own script in its page: it tells when something is drawn, and that it is)
//                 | { leafen: "page" }, { leafen: "missed", file }, { leafen: "whole" }  (Leafen's own script too: its page is there, a script or a style of it isn't, it has loaded: shared-web frameCame.ts)
//                 | { leafen: "kept", page }, { leafen: "reads", page, files, faces }  (Leafen's own script too: its files kept in this browser, keptFiles.ts)
//                 | { leafen: "remember", id, key, text }, { leafen: "recall", id, key }, { leafen: "forget", id, key? }  (what it leaves in this browser for its next opening: keptData.ts)
//                 | { leafen: "open", path }
//                 | { leafen: "credential", id, key }  (answered { leafen: "result", id, ok, given })
//                 | { leafen: "address", id, key }     (answered { leafen: "result", id, ok, number }: null where none was written: addresses.ts)
//                 | { leafen: "hook", id, key, hook? } (answered { leafen: "result", id, ok, hook: { id, name, host } | null }, never the address: hooks.ts)
//                 | { leafen: "oauth", id, key }       (the provider's page opens; answered { leafen: "result", id, ok })
//                 | { leafen: "rooms", id }            (answered { leafen: "result", id, ok, rooms: [{ room, left, about }] })
//                 | { leafen: "guestLink", id, room, minutes } (answered { leafen: "result", id, ok, link }; guests off, this page asks its person over the screen: guestAsk.ts)
//                 | { leafen: "logins", id }           (answered { leafen: "result", id, ok, logins })
//                 | { leafen: "disconnect", id, key }  (one account of a login let go of; answered { leafen: "result", id, ok })
//                 | { leafen: "room", id, room, again? } (again its ticket before its connection dropped; answered { leafen: "result", id, ok, room: { serverUrl, roomName, ticket, url }, unjoined: { error, message } }: unjoined what its socket says if the room doesn't let it in)
//                 | { leafen: "file", id, file, width?, poster? } (answered { leafen: "result", id, ok, blob }: its bytes as the person reads them)
//                 | { leafen: "go", open }              (its own page then says the place, and it is told { leafen: "open", open }: places.ts)
//                 | { leafen: "title", title }          (what the tab is called till its person goes to another place, the app's name after it: tabTitle.ts)
//                 | { leafen: "link", id, open }        (answered { leafen: "result", id, ok, url }: the address of that place)
//                 | { leafen: "pickPeople", id, most, title }  (answered { leafen: "result", id, ok, people: [{ id, name }] }, null where its person closed the window: pickPeople.ts)
//                 | { leafen: "words", id, language? }   (answered { leafen: "result", id, ok, language, dir, words, english }: ui/locales' files, shared-web appWords.ts)
//                 | { leafen: "opens" }               (from Leafen's own script in the page, never the app: it may be given the focus: openedFocus.ts)
//   frame → screen: { leafen: "result", id, ok: true, output }
//                 | { leafen: "result", id, ok: false, error, message }  (every refusal, message in the person's language: refusals.ts)
//                 | { leafen: "answered", ask, allowed, answer }
//                 | { leafen: "context", place, language, … }
//                 | { leafen: "open", open }            (its person went to that place in the app, "" its first)
//                 | { leafen: "focus" }               (heard by that script alone: the frame was given the focus)
//
// open opens a page of Leafen's the person pressed (screen.ts leafenPage).
// answered is what came of a request the app left waiting for its person's
// yes (asks.ts): ask is the name its worker was told. context answers hello:
// "app" on the app's own page, "drive" on the page the drive opens a file at
// (/a/<slug>/_/drive?state=…, internal/platform/drive.go) with the drive's
// state, which the screen's own address carries too; or the place in one of
// Leafen's pages it is drawn at, which has messages of its own besides
// (seat.ts).
//
// Only messages from the app's own frame are taken, and the frame may go
// only to the app's own files: a screen that tries to take it elsewhere —
// carrying what it read out in an address, or handing the channel to
// another page — is stopped by this page's policy.
import { followAccountLanguage } from "@leafen/shared-web/accountLanguage";
import { asksManage, withoutManage } from "@leafen/shared-web/appManage";
import { asksMayDo, withoutMayDo } from "@leafen/shared-web/appMayDo";
import { watchServiceAppFiles } from "@leafen/shared-web/appFiles";
import { letGoOfApp, warmKept } from "@leafen/shared-web/appFilesKept";
import "@leafen/shared-web/tabKeyNamed";
import "@leafen/shared-web/searchWordsKept";
// An app's own fields may be smaller than an iPhone types in without zooming.
import "@leafen/shared-web/fingerTaps";
import { loadSession, signInsRead } from "@leafen/shared-web/authSessionStore";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { currentLanguagePreference, hasCachedLanguagePreference, resolvedLanguageForPreference } from "@leafen/shared-web/languages";
import { readPageIn } from "@leafen/shared-web/readingSides";
import { showNewVersionCard } from "@leafen/shared-web/newBuildCard";
import { followNewBuild } from "@leafen/shared-web/newVersion";
import { answerInTime, standingBy } from "@leafen/shared-web/serverBack";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { sayWhoseSignIn } from "@leafen/shared-web/signedInByLink";
import { neverRests } from "@leafen/shared-web/tabRest";
import { fetchSignedIn, signInAnewOnceEnded } from "@leafen/shared-web/signedInRequests";
import { askAsThemselves, askFirst, openedWithout, showMayDo } from "./allow";
import { sayNeed } from "./appNeed";
import { followLets, givenNow, letsSaid } from "./appNow";
import { askPerson, askWaiting } from "./asks";
import { embedPage, openEmbedded } from "./embed";
import { guestPage, openAsGuest, openByAddress } from "./guest";
import { nameApp } from "./install";
import { connectLogin, openLogins, type CarriedLogin } from "./login";
import { showManage } from "./manage";
import type { Answered } from "./asks";
import type { Asking } from "./allow";
import { locationStands, withLocation } from "./location";
import { failureLine, refusalOf } from "./parts";
import { unansweredLine } from "./opening";
import { followPlaces } from "./places";
import { drawScreen } from "./screen";
import { followSeen } from "./seenNotices";
import { openSeat, pageLanguage, pageSession, seatOfAddress, seatSays } from "./seat";
import { followAsMember } from "./serverBand";
import { sayShut } from "./shutBand";
import { followSignIn, staysSignedOut } from "./signedOutBand";
import { followTabTitle } from "./tabTitle";
import { followTheme } from "./theme";
import { askToUse } from "./useAsk";
import { readWords, wordsIn } from "./words";
import type { Ways } from "./ways";
import type { ScreenFiles } from "./whole";
import type { Reader } from "./seat";
import "@leafen/shared-web/readingSides.css";
import "./styles.css";

// A build file this browser kept cut short is fetched anew (shared-web
// appFiles, with vite.config.ts servicePage). What loads again for one is
// this page alone — in a page's place its own frame —, and not once the
// person is at work in it or in the app's screen.
watchServiceAppFiles(import.meta.env.BASE_URL);

type AppInfo = Asking & {
  screen: string; files: ScreenFiles; ways?: Ways | null; digest?: string; icon: string; manifest: string; actions: string[]; device?: string[];
  can: { rooms: boolean; invite: boolean }; logins?: CarriedLogin[];
  /** Whether the server compiles the app just now, which what it does first waits for (internal/platform/ready_apps.go). */
  readying?: boolean;
  /** Whether the place it was opened at is its guests' too, and they come in as one till they let the app know them. */
  asGuest?: boolean;
  /** What the server's administrator hasn't turned on of what it asks to reach (shutBand.ts); none from an older server. */
  shut?: string[];
  /** Which of its places are its guests' too, whose addresses are short (places.ts). */
  guestPlaces?: string[] | null;
};

const slug = window.location.pathname.split("/")[2] ?? "";
// Started beside the sign-in and the app's info, for the screen that waits for its files (keptFiles.ts).
warmKept(slug);
// Where in the app its person is: what a notice they pressed has it open, an address to a place in it, or where the screen went (places.ts).
let tellPlace = (_open: string) => undefined as void;
const places = followPlaces(slug, (open) => tellPlace(open));
// Where in a page this is drawn, "" for the app's own page, which has the tab to itself (styles.css).
const seat = seatOfAddress(window.location.pathname);
document.documentElement.toggleAttribute("data-app-page", !seat);
neverRests();
// The page the drive opens a person's file at, and what it says to open.
const drive = /^\/a\/[^/]+\/_\/drive$/u.test(window.location.pathname);
// The app's own address, which an app may be open to anyone by: no page of Leafen's under "_/", nor the platform's.
const ownAddress = /^\/a\/[a-z0-9][a-z0-9-]*\/(?!_\/)/u.test(window.location.pathname);
const driveState = drive ? stateOf(new URLSearchParams(window.location.search).get("state")) : undefined;

// stateOf is the drive's state, a JSON object; undefined for none.
function stateOf(given: string | null): { raw: string; state: object } | undefined {
  try {
    const state: unknown = JSON.parse(given ?? "");
    return typeof state === "object" && state !== null && !Array.isArray(state) ? { raw: given ?? "", state } : undefined;
  } catch {
    return undefined;
  }
}
const place = document.getElementById("place") as HTMLElement;
const note = document.getElementById("note") as HTMLElement;

function languageFor(session: Session | null): string {
  const language = resolvedLanguageForPreference(pageLanguage() || currentLanguagePreference(session?.user.id ?? ""));
  readPageIn(language);
  return language;
}

// dateFormatOf is how the person has dates written, for the app's screen to write
// them as Leafen's do: without an answer in a moment it goes by the language alone.
async function dateFormatOf(session: Session): Promise<Pick<Reader, "dateFormat">> {
  try {
    const response = await fetchSignedIn("/api/leafen/v1/account/display-preferences", { signal: AbortSignal.timeout(1500) }, session);
    const { dateMentionFormat } = (await response.json()) as { dateMentionFormat?: unknown };
    return response.ok && typeof dateMentionFormat === "string" ? { dateFormat: dateMentionFormat } : {};
  } catch {
    return {};
  }
}

async function open(session: Session | null, asThemselves = false): Promise<void> {
  let language = languageFor(session);
  // The one place that says what someone signed out gets at an app's address:
  // the login screen, the same for an app that is there, stopped, takes no
  // guests or isn't there at all, which says to ask for an invite link
  // (web/src/components/auth/PageLoginWall.tsx AppWallNotice) — or, in an app
  // its administrator opened to anyone with its address, the app itself, as a
  // guest's (guest.ts). The server says which, alike of every other.
  if (!session && !seat) {
    if (ownAddress) await openByAddress(slug, leaveForSignIn);
    else leaveForSignIn();
    return;
  }
  // Nothing is drawn before the words of the person's language are here.
  await readWords(language);
  let text = wordsIn(language, "main");
  if (!session) {
    place.replaceChildren(failureLine(text.log_in));
    seatSays();
    return;
  }
  // A server started to try apps has a page of the tries; it answers the address on no other (internal/platform try.go).
  if (window.location.pathname === "/a/_platform/try/") {
    (await import("./tryApps")).openTries(place, session, language);
    return;
  }
  // The platform's own address names no app: the apps are administered in the server's one list of them.
  if (slug === "_platform") {
    location.replace(serverPath("/server/apps?part=installed"));
    return;
  }
  note.textContent = text.opening;
  place.replaceChildren(note);
  // What stops it has the tab to itself, as the line that it opens had.
  const stopped = (said: string, again: boolean) => {
    followStanding(language);
    const anew = () => void open(session);
    const answers = async () => standingBy((await askInfo({ signal: answerInTime() })).status) !== "away";
    place.replaceChildren(said === text.unreachable ? unansweredLine(said, text.again, anew, answers) : failureLine(said, again ? { label: text.again, run: anew } : undefined));
    seatSays();
  };
  const where = seat || (drive ? "drive" : "");
  const manage = (app: { slug: string; name: string }) => {
    if (!asksManage(window.location.search)) return;
    history.replaceState(history.state, "", window.location.pathname + withoutManage(window.location.search) + window.location.hash);
    void showManage(app, session, language).catch(() => undefined);
  };
  // Told where it opens, but for whoever goes on as themselves or came for a window of Leafen's own over the app.
  const at = ownAddress && !asThemselves && !asksMayDo(window.location.search) && !asksManage(window.location.search) ? places.now() : "";
  const asked = new URLSearchParams({ ...(where ? { place: where } : {}), ...(at ? { open: at } : {}) }).toString();
  const askInfo = (init: { signal?: AbortSignal } = {}) => fetchSignedIn(`/a/${slug}/_/info${asked && `?${asked}`}`, init, session);
  const info = askInfo()
    .then(async (response) => {
      if (response.ok) return { app: (await response.json()) as AppInfo };
      const { code } = await refusalOf(response);
      // A proxy that says the server is away gives no reason of the server's.
      return !code && standingBy(response.status) === "away" ? { unreachable: true as const } : { refused: code };
    })
    .catch(() => ({ unreachable: true as const }));
  // Asked beside it, not once it has come: it holds the screen till it is here, a round trip more at every opening.
  const dates = dateFormatOf(session);
  // The account's language, read as the page opened beside the app's info:
  // one chosen elsewhere since this browser last kept one — another device,
  // an agent, another tab while this one was away — is the one the app opens
  // in, its own words too, as the server already speaks it.
  const [answer] = await Promise.all([info, languageSettled]);
  if (languageFor(session) !== language) {
    language = languageFor(session);
    await readWords(language);
    text = wordsIn(language, "main");
  }
  if ("unreachable" in answer) {
    stopped(text.unreachable, true);
    return;
  }
  if ("refused" in answer) {
    const code = answer.refused;
    const known = code === "app_not_found" || code === "not_given" || code === "place_not_found" || code === "app_paused";
    // What this browser kept of an app that is no more, stopped or not theirs goes.
    if (known && code !== "place_not_found") void letGoOfApp(slug, code === "not_given" ? session.user.id : undefined);
    const said = () => {
      if (code !== "not_given") return stopped(known ? text[code] : text.failed, !known);
      followStanding(language);
      seatSays();
      void askToUse(place, slug, session, language, text[code]);
    };
    // Not for their account, yet open to anyone with its address: they come in as anyone does, and as themselves they may ask for it.
    if (code === "not_given" && ownAddress) await openByAddress(slug, said, said);
    else said();
    // A stopped app's people run nothing of it, and whoever manages it manages it still; one removed they may export the data of.
    if (code === "app_paused" || code === "app_not_found") manage({ slug, name: slug });
    return;
  }
  const { app } = answer;
  places.guests(app.guestPlaces ?? undefined);
  if (seat) {
    document.title = app.name;
    openSeat(app, seat, place, session, { language, ...await dates });
    return;
  }
  // A place that is the app's guests' too opens as it does to them: the app hears of a guest and nothing of this person,
  // who is asked once they press in it to go on as themselves (the server says where: internal/platform/guest_places.go).
  if (app.asGuest && !openedWithout(app)) {
    await openByAddress(slug, () => void open(session, true), () => void askAsThemselves(app, session, language).then((yes) => { if (yes) window.location.reload(); }));
    return;
  }
  followStanding(language);
  // The tab is the app's, named and drawn as a service's: its name before
  // Leafen's, or what it says of the place before its name (tabTitle.ts), its
  // icon. The browser installs the app as one of its own from its manifest, by
  // its own means (install.ts).
  const tab = followTabTitle({ app: app.name, own: ownTitle(app.name), at: places.now() });
  nameApp(serverPath(app.manifest), serverPath(app.icon));
  // What it asks for, asked here first, is what the window of what it may do would show.
  const askedHere = await askFirst(app, place, session, language);
  // What the person allowed, and how they read, still goes back and forth: it says it opens till the screen is drawn.
  note.textContent = app.readying ? text.readying : text.opening;
  place.replaceChildren(note);
  const reader: Reader = { language, ...await dates };
  const address = driveState ? `${app.screen}?state=${encodeURIComponent(driveState.raw)}` : app.screen;
  let located = await locationStands(app.location?.let);
  const context = () => ({ place: drive ? "drive" : "app", ...reader, can: withLocation(app.can, Boolean(app.location), located), ...letsSaid(app), ...(places.now() ? { open: places.now() } : {}),
    ...(driveState ? { state: driveState.state } : {}) });
  // A new version of the app, or a new build of this frame the server went
  // to, is said once, in the corner card a service says its new build in.
  let newerSaid = false;
  const newer = () => {
    if (newerSaid) return;
    newerSaid = true;
    showNewVersionCard(language);
  };
  const screen = drawScreen(place, {
    slug, name: app.name, address, files: app.files, ways: app.ways, session, context, device: app.device, app,
    ...(app.location ? { location: (now: PermissionState) => { located = now; retell(); } } : {}),
    asks: (asks) => askPerson(app, asks, session, language, told),
    needs: (needs) => sayNeed(app, needs, session, language, () => void askAgain()),
    // Where the page didn't know as it opened: once, in the window of what the app may do.
    asksAnew: () => {
      if (app.outgrown) return;
      app.outgrown = true;
      void askAgain();
    },
    logins: app.logins,
    open: (path) => window.location.assign(serverPath(path)),
    go: places.go,
    title: (title) => places.after(() => tab.says(title)),
    given: async () => {
      await givenNow(app, session);
      sayOff();
      retell();
    },
    installed: app.digest, newer, readying: app.readying, opening: note,
  });
  // What they are writing in it stays where their sign-in ends (signedOutBand.ts).
  staysSignedOut(session, language);
  const sayOff = () => sayShut(app, app.shut ?? [], session, language, app.can, () => window.location.reload());
  sayOff();
  // A place in a page has the page say its new build; this tab says the frame's own.
  followNewBuild(import.meta.env.BASE_URL, newer);
  const told = ({ id, allowed, answer }: Answered) => screen.say({ leafen: "answered", ask: id, allowed, answer });
  // Another app let here by the administrator is asked of them as a person next, in the window of what the app may do.
  const askAgain = async () => {
    const read = await fetchSignedIn(`/a/${slug}/_/info`, {}, session).catch(() => undefined);
    if (!read?.ok) return;
    Object.assign(app, (({ uses, allowed, held, out, outgrown, shut }) => ({ uses, allowed, held, out, outgrown, shut }))((await read.json()) as AppInfo));
    sayOff();
    if (!app.allowed) void showMayDo(app, session, language);
  };
  tellPlace = (open) => {
    tab.went(open);
    screen.say({ leafen: "open", open });
  };
  // The screen hears the look change as it hears where it is, and what its person lets it do.
  retell = screen.retell;
  followLets(app, session, () => retell());
  // Opened from the menu of its icon on the start screen, the window of what
  // it may do stands over it; the address keeps no ask, for a reload to open
  // the app alone.
  if (asksMayDo(window.location.search)) {
    history.replaceState(history.state, "", window.location.pathname + withoutMayDo(window.location.search) + window.location.hash);
    if (!askedHere) await showMayDo(app, session, language);
  }
  // So does the window of its management, for whoever was given it to manage (manage.ts).
  manage(app);
  // A login that came back is told, and one begun before the page was loaded anew goes on (login.ts).
  void openLogins({ slug, name: app.name, session, language }, (key) => connectLogin({ slug, name: app.name, session, language }, app.logins, key)).catch(() => undefined);
  if (app.notices?.sends) followSeen(slug, session, !seat);
  if (app.uses.length > 0) void askWaiting(app, session, language, told).catch(() => undefined);
}

/**
 * What the tab of an app's page is called by itself: its name, then Leafen's,
 * as a page of the documents names its tab — a name past 100 UTF-16 units cut
 * there, as a window names its page by those.
 */
function ownTitle(name: string): string {
  const most = 100;
  const high = name.length > most ? name.charCodeAt(most - 1) : 0;
  const named = name.length <= most ? name : name.slice(0, high >= 0xd800 && high <= 0xdbff ? most - 1 : most);
  return `${named} | Leafen`;
}

// Where the server's data went is said over whatever this page shows someone with an account — a page opened again
// after a failure follows it on —, but in a place in a page, under that page's own band, and to one let in as a
// guest, whose page says it itself (guest.ts).
let followed = false;
function followStanding(language: string): void {
  if (seat || followed) return;
  followed = true;
  followAsMember(language);
}
// The app's screen, once drawn, is told the look anew as it changes.
let retell = () => undefined as void;
followTheme(() => retell());
// The page speaks the language the person chose for Leafen. This browser
// keeps it from the last time it was read, which the line that the app opens
// is said in at once; the account's is read as the page opens, beside the
// app's info, and the app opens in it (open) — where the browser keeps none
// (a new device, the Leafen app's window) the page waits a moment for it
// before it draws anything. Read later — the tab back in sight, the account
// changed meanwhile — it is kept for the next time the page opens, and never
// opens this one again: an app's screen may hold what the person is writing.
// A place in a page goes by the page's, which keeps it.
function accountLanguage(held: Session | null): Promise<void> {
  if (!held || seat) return Promise.resolve();
  const known = hasCachedLanguagePreference(held.user.id);
  languageSettled = new Promise((ready) => {
    const timer = window.setTimeout(ready, languageWait);
    followAccountLanguage(held.user.id, () => {
      window.clearTimeout(timer);
      ready();
    });
  });
  return known ? Promise.resolve() : languageSettled;
}
const languageWait = 1500;
// The account's language read as the page opened, or the wait for it over.
let languageSettled: Promise<void> = Promise.resolve();
// A guest's page opens with no account (guest.ts), and goes by no sign-in this browser holds: one that ended here
// takes no guest to the login screen, which has no way in for them, nor does one made or ended in another tab load
// the page again over what they are writing.
if (guestPage) void openAsGuest(slug);
// Nor does the page another website holds, whoever is signed in here (embed.ts).
else if (embedPage) void openEmbedded(slug);
// Started with the sign-in this browser holds, as the disk has it where the page's storage lost it (signInsOnDisk.ts).
else void signInsRead().then(() => {
  // A place in a page never turns into the sign-in screen there: the page it is in does.
  if (!seat) signInAnewOnceEnded();
  // Whose account a device link signed this browser in to, said once (shared-web signedInByLink.ts).
  sayWhoseSignIn();
  const session = loadSession();
  followSignIn(session);
  // The words of the language this browser keeps start on their way at once,
  // beside what else the page waits for.
  if (session && hasCachedLanguagePreference(session.user.id)) void readWords(languageFor(session));
  // A place in a page goes with the page's person (seat.ts pageSession).
  if (seat) void pageSession(session).then(open);
  else void accountLanguage(session).then(() => open(session));
});
