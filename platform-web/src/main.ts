// The platform's frame: the page an installed app's address opens. It signs
// the person in through the shared web layer, reads the app (its name, its
// screen), draws a bar with the way back to the service chooser, and draws
// the app's screen in a sandboxed frame with no origin — the screen reaches
// neither the server's storage nor the person's sign-in. The screen calls
// its actions only through this page:
//
//   screen → frame: { leafen: "action", id, action, input }
//                 | { leafen: "hello" }
//                 | { leafen: "open", path }
//                 | { leafen: "credential", id, key }  (answered { leafen: "result", id, ok, given })
//                 | { leafen: "oauth", id, key }       (the provider's page opens; answered { leafen: "result", id, ok })
//                 | { leafen: "logins", id }           (answered { leafen: "result", id, ok, logins })
//                 | { leafen: "room", id, room }       (answered { leafen: "result", id, ok, room: { serverUrl, roomName, ticket, url } })
//                 | { leafen: "file", id, file, width?, poster? } (answered { leafen: "result", id, ok, blob }: its bytes as the person reads them)
//                 | { leafen: "words", id, language? }   (answered { leafen: "result", id, ok, language, dir, words, english }: ui/locales' files, screenWords.ts)
//   frame → screen: { leafen: "result", id, ok: true, output }
//                 | { leafen: "result", id, ok: false, error, message }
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
import { watchServiceAppFiles } from "@leafen/shared-web/appFiles";
import { followStoredSession, loadSession, signInsRead } from "@leafen/shared-web/authSessionStore";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { currentLanguagePreference, documentDirectionForLanguage, hasCachedLanguagePreference, resolvedLanguageForPreference } from "@leafen/shared-web/languages";
import { followNewBuild } from "@leafen/shared-web/newVersion";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn, signInAnewOnceEnded } from "@leafen/shared-web/signedInRequests";
import { allowedButton, askFirst } from "./allow";
import { askPerson, askWaiting } from "./asks";
import { guestPage, openAsGuest } from "./guest";
import { nameApp } from "./install";
import { newVersionLine } from "./newVersion";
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
// appFiles, with vite.config.ts appFilesAgain). What loads again for one is
// this page alone — in a page's place its own frame —, and not once the
// person is at work in it or in the app's screen.
watchServiceAppFiles(import.meta.env.BASE_URL);

type AppInfo = Asking & { screen: string; files: ScreenFiles; digest?: string; icon: string; manifest: string; actions: string[]; device?: string[] };

const slug = window.location.pathname.split("/")[2] ?? "";
// What a notice the person pressed has the app open (notices.go).
const opened = new URLSearchParams(window.location.search).get("open") ?? "";
// Where in a page this is drawn, "" for the app's own page.
const seat = seatOfAddress(window.location.pathname);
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
  const language = languageFor(session);
  if (!session && !seat) {
    leaveForSignIn();
    return;
  }
  // Nothing is drawn before the words of the person's language are here.
  await readWords(language);
  const text = wordsIn(language, "main");
  if (!session) {
    place.replaceChildren(failureLine(text.log_in));
    return;
  }
  const back = document.getElementById("back") as HTMLAnchorElement;
  back.href = serverPath("/");
  back.textContent = "← " + text.back;
  // The platform's own address names no app: the apps are administered in the server's one list of them.
  if (slug === "_platform") {
    location.replace(serverPath("/server/apps?part=installed"));
    return;
  }
  note.textContent = text.opening;
  place.replaceChildren(note);
  // What stops it stands beside the way back to the services.
  const stopped = (said: string, again: boolean) => {
    (document.getElementById("icon") as HTMLImageElement).hidden = true;
    (document.getElementById("bar") as HTMLElement).hidden = Boolean(seat);
    place.replaceChildren(failureLine(said, again ? { label: text.again, run: () => void open(session) } : undefined));
  };
  let app: AppInfo;
  try {
    const where = seat || (drive ? "drive" : "");
    const response = await fetchSignedIn(`/a/${slug}/_/info${where ? `?place=${encodeURIComponent(where)}` : ""}`, {}, session);
    if (!response.ok) {
      const { code } = await refusalOf(response);
      const known = code === "app_not_found" || code === "not_given" || code === "place_not_found" || code === "app_paused";
      stopped(known ? text[code] : text.failed, !known);
      return;
    }
    app = (await response.json()) as AppInfo;
  } catch {
    stopped(text.unreachable, true);
    return;
  }
  document.title = app.name;
  if (seat) {
    openSeat(app, seat, place, session, await readerOf(session, language));
    return;
  }
  const icon = document.getElementById("icon") as HTMLImageElement;
  icon.hidden = false;
  icon.src = serverPath(app.icon);
  // The browser installs the app as one of its own from its manifest, by its own means (install.ts).
  nameApp(serverPath(app.manifest), serverPath(app.icon));
  (document.getElementById("name") as HTMLElement).textContent = app.name;
  const bar = document.getElementById("bar") as HTMLElement;
  bar.hidden = false;
  await askFirst(app, place, session, language);
  bar.querySelector(".allowed")?.remove();
  const mayDo = allowedButton(app, session, language);
  if (mayDo) bar.append(mayDo);
  const reader = await readerOf(session, language);
  const address = driveState ? `${app.screen}?state=${encodeURIComponent(driveState.raw)}` : app.screen;
  const context = () => ({ place: drive ? "drive" : "app", ...reader, theme: currentTheme(), ...(opened ? { open: opened } : {}),
    ...(driveState ? { state: driveState.state } : {}) });
  // A new version of the app, or a new build of this frame the server went
  // to, is said once, in the line under the bar.
  let newerSaid = false;
  const newer = () => {
    if (newerSaid) return;
    newerSaid = true;
    bar.after(newVersionLine(language));
  };
  const screen = drawScreen(place, {
    slug, name: app.name, address, files: app.files, session, context, device: app.device,
    asks: (asks) => askPerson(app, asks, session, language, told),
    open: (path) => window.location.assign(serverPath(path)),
    installed: app.digest, newer,
  });
  // A place in a page has the page say its new build; this tab says the frame's own.
  followNewBuild(import.meta.env.BASE_URL, newer);
  const told = ({ id, allowed, answer }: Answered) => screen.say({ leafen: "answered", ask: id, allowed, answer });
  // The screen hears the look change as it hears where it is.
  retell = () => screen.say({ leafen: "context", ...context() });
  // Opening the app is seeing what it told.
  if (app.notices?.sends) void fetchSignedIn(`/a/${slug}/_/notices/seen`, { method: "POST" }, session).catch(() => undefined);
  if (app.uses.length > 0) void askWaiting(app, session, language, told).catch(() => undefined);
}

// The app's screen, once drawn, is told the look anew as it changes.
let retell = () => undefined as void;
followTheme(() => retell());
let session: Session | null = null;
// The page speaks the language the person chose for Leafen. This browser
// keeps it from the last time it was read; where it keeps none (a new device,
// the Leafen app's window) the page waits a moment for the account's before
// it draws. Read later — the tab back in sight, the account changed meanwhile
// — it is kept for the next time the page opens, and never opens this one
// again: an app's screen may hold what the person is writing. A place in a
// page goes by the page's, which keeps it.
function accountLanguage(held: Session | null): Promise<void> {
  if (!held || seat) return Promise.resolve();
  const known = hasCachedLanguagePreference(held.user.id);
  return new Promise((ready) => {
    const timer = window.setTimeout(ready, known ? 0 : languageWait);
    followAccountLanguage(held.user.id, () => {
      window.clearTimeout(timer);
      ready();
    });
  });
}
const languageWait = 1500;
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
