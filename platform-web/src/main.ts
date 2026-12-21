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
//                 | { leafen: "open", path }
//                 | { leafen: "credential", id, key }  (answered { leafen: "result", id, ok, given })
//                 | { leafen: "oauth", id, key }       (the provider's page opens; answered { leafen: "result", id, ok })
//                 | { leafen: "logins", id }           (answered { leafen: "result", id, ok, logins })
//                 | { leafen: "room", id, room }       (answered { leafen: "result", id, ok, room: { serverUrl, roomName, ticket, url }, unjoined: { error, message } }: unjoined what its socket says if the room doesn't let it in)
//                 | { leafen: "file", id, file, width?, poster? } (answered { leafen: "result", id, ok, blob }: its bytes as the person reads them)
//                 | { leafen: "words", id, language? }   (answered { leafen: "result", id, ok, language, dir, words, english }: ui/locales' files, screenWords.ts)
//   frame → screen: { leafen: "result", id, ok: true, output }
//                 | { leafen: "result", id, ok: false, error, message }  (every refusal, message in the person's language: refusals.ts)
//                 | { leafen: "answered", ask, allowed, answer }
//                 | { leafen: "context", place, language, … }
//
// open opens a page of Leafen's the person pressed (screen.ts leafenPage).
// answered is what came of a request the app left waiting for its person's
// yes (asks.ts): ask is the name its worker was told. context answers hello:
// "app" on the app's own page, "drive" on the page the drive opens a file at
// (/a/<slug>/_/drive?state=…, internal/platform/drive.go) with the drive's
// state, which the screen's own address carries too, as Google's does; or
// the place in one of Leafen's pages it is drawn at, which has messages of
// its own besides (seat.ts).
//
// Only messages from the app's own frame are taken, and the frame may go
// only to the app's own files: a screen that tries to take it elsewhere —
// carrying what it read out in an address, or handing the channel to
// another page — is stopped by this page's policy.
import { followAccountLanguage } from "@leafen/shared-web/accountLanguage";
import { asksMayDo, withoutMayDo } from "@leafen/shared-web/appMayDo";
import { watchServiceAppFiles } from "@leafen/shared-web/appFiles";
import "@leafen/shared-web/tabKeyNamed";
import { followStoredSession, loadSession, signInsRead } from "@leafen/shared-web/authSessionStore";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { currentLanguagePreference, documentDirectionForLanguage, hasCachedLanguagePreference, resolvedLanguageForPreference } from "@leafen/shared-web/languages";
import { showNewVersionCard } from "@leafen/shared-web/newBuildCard";
import { followNewBuild } from "@leafen/shared-web/newVersion";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn, signInAnewOnceEnded } from "@leafen/shared-web/signedInRequests";
import { askFirst, showMayDo } from "./allow";
import { askPerson, askWaiting } from "./asks";
import { guestPage, openAsGuest } from "./guest";
import { nameApp } from "./install";
import type { Answered } from "./asks";
import type { Asking } from "./allow";
import { failureLine, refusalOf } from "./parts";
import { drawScreen } from "./screen";
import { openSeat, pageSession, seatOfAddress } from "./seat";
import { currentTheme, followTheme } from "./theme";
import { readWords, wordsIn } from "./words";
import type { ScreenFiles } from "./whole";
import type { Reader } from "./seat";
import "./styles.css";

// A build file this browser kept cut short is fetched anew (shared-web
// appFiles, with vite.config.ts servicePage). What loads again for one is
// this page alone — in a page's place its own frame —, and not once the
// person is at work in it or in the app's screen.
watchServiceAppFiles(import.meta.env.BASE_URL);

type AppInfo = Asking & { screen: string; files: ScreenFiles; digest?: string; icon: string; manifest: string; actions: string[]; device?: string[] };

const slug = window.location.pathname.split("/")[2] ?? "";
// What a notice the person pressed has the app open (notices.go).
const opened = new URLSearchParams(window.location.search).get("open") ?? "";
// Where in a page this is drawn, "" for the app's own page, which has the tab to itself (styles.css).
const seat = seatOfAddress(window.location.pathname);
document.documentElement.toggleAttribute("data-app-page", !seat);
// The page the drive opens a person's file at, and what it says to open.
const drive = /^\/a\/[^/]+\/_\/drive$/u.test(window.location.pathname);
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
  const language = resolvedLanguageForPreference(currentLanguagePreference(session?.user.id ?? ""));
  document.documentElement.lang = language;
  document.documentElement.dir = documentDirectionForLanguage(language);
  return language;
}

// readerOf is how the person reads, for the app's screen to write as Leafen's
// do: without an answer in a moment the screen goes by the language alone.
async function readerOf(session: Session, language: string): Promise<Reader> {
  try {
    const response = await fetchSignedIn("/api/leafen/v1/account/display-preferences", { signal: AbortSignal.timeout(1500) }, session);
    const { dateMentionFormat } = (await response.json()) as { dateMentionFormat?: unknown };
    return { language, ...(response.ok && typeof dateMentionFormat === "string" ? { dateFormat: dateMentionFormat } : {}) };
  } catch {
    return { language };
  }
}

async function open(session: Session | null): Promise<void> {
  let language = languageFor(session);
  if (!session && !seat) {
    leaveForSignIn();
    return;
  }
  // Nothing is drawn before the words of the person's language are here.
  await readWords(language);
  let text = wordsIn(language, "main");
  if (!session) {
    place.replaceChildren(failureLine(text.log_in));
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
    place.replaceChildren(failureLine(said, again ? { label: text.again, run: () => void open(session) } : undefined));
  };
  const where = seat || (drive ? "drive" : "");
  const info = fetchSignedIn(`/a/${slug}/_/info${where ? `?place=${encodeURIComponent(where)}` : ""}`, {}, session)
    .then(async (response) => (response.ok ? { app: (await response.json()) as AppInfo } : { refused: (await refusalOf(response)).code }))
    .catch(() => ({ unreachable: true as const }));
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
    stopped(known ? text[code] : text.failed, !known);
    return;
  }
  const { app } = answer;
  if (seat) {
    document.title = app.name;
    openSeat(app, seat, place, session, await readerOf(session, language));
    return;
  }
  // The tab is the app's, named and drawn as a service's: its name before
  // Leafen's, its icon. The browser installs the app as one of its own from
  // its manifest, by its own means (install.ts).
  document.title = tabTitle(app.name);
  nameApp(serverPath(app.manifest), serverPath(app.icon));
  // What it asks for, asked here first, is what the window of what it may do would show.
  const askedHere = await askFirst(app, place, session, language);
  // What the person allowed, and how they read, still goes back and forth: it says it opens till the screen is drawn.
  place.replaceChildren(note);
  const reader = await readerOf(session, language);
  const address = driveState ? `${app.screen}?state=${encodeURIComponent(driveState.raw)}` : app.screen;
  const context = () => ({ place: drive ? "drive" : "app", ...reader, theme: currentTheme(), ...(opened ? { open: opened } : {}),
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
    slug, name: app.name, address, files: app.files, session, context, device: app.device,
    asks: (asks) => askPerson(app, asks, session, language, told),
    open: (path) => window.location.assign(serverPath(path)),
    installed: app.digest, newer, opening: note,
  });
  // A place in a page has the page say its new build; this tab says the frame's own.
  followNewBuild(import.meta.env.BASE_URL, newer);
  const told = ({ id, allowed, answer }: Answered) => screen.say({ leafen: "answered", ask: id, allowed, answer });
  // The screen hears the look change as it hears where it is.
  retell = () => screen.say({ leafen: "context", ...context() });
  // Opened from the menu of its icon on the start screen, the window of what
  // it may do stands over it; the address keeps no ask, for a reload to open
  // the app alone.
  if (asksMayDo(window.location.search)) {
    history.replaceState(history.state, "", window.location.pathname + withoutMayDo(window.location.search) + window.location.hash);
    if (!askedHere) showMayDo(app, session, language, screen.frame);
  }
  // Opening the app is seeing what it told.
  if (app.notices?.sends) void fetchSignedIn(`/a/${slug}/_/notices/seen`, { method: "POST" }, session).catch(() => undefined);
  if (app.uses.length > 0) void askWaiting(app, session, language, told).catch(() => undefined);
}

/**
 * The tab's title for an app's page: its name, then Leafen's, as a page of
 * the documents names its tab — a name past 100 UTF-16 units cut there, as
 * a window names its page by those.
 */
function tabTitle(name: string): string {
  const most = 100;
  const high = name.length > most ? name.charCodeAt(most - 1) : 0;
  const named = name.length <= most ? name : name.slice(0, high >= 0xd800 && high <= 0xdbff ? most - 1 : most);
  return `${named} | Leafen`;
}

// The app's screen, once drawn, is told the look anew as it changes.
let retell = () => undefined as void;
followTheme(() => retell());
let session: Session | null = null;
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
// Started with the sign-in this browser holds, as the disk has it where the page's storage lost it (signInsOnDisk.ts).
void signInsRead().then(() => {
  // A place in a page never turns into the sign-in screen there: the page it is in does.
  if (!seat) signInAnewOnceEnded();
  session = loadSession();
  followStoredSession(() => session, (next) => {
    const changed = next?.user.id !== session?.user.id;
    session = next;
    if (changed) window.location.reload();
  });
  // The words of the language this browser keeps start on their way at once,
  // beside what else the page waits for.
  if (session && hasCachedLanguagePreference(session.user.id)) void readWords(languageFor(session));
  // A place in a page goes with the page's person (seat.ts pageSession).
  // A guest's page opens with no account (guest.ts).
  if (guestPage) void openAsGuest(slug);
  else if (seat) void pageSession(session).then(open);
  else void accountLanguage(session).then(() => open(session));
});
