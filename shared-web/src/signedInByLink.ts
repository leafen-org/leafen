// Whose account this browser is signed in to, said once after a device link
// signed it in. A device link signs in whichever browser opens it, as the
// person who made it, with nothing to press — that is what it is for: their
// phone, their other computer. But a link sent to someone else signed that
// person in to the sender's account, and no screen on their way in named it,
// so they could go on to write and keep things there as if it were theirs.
// So the first screen past the sign-in says whose account it is, with the
// way out of it for someone it isn't: the server's own sign-out
// (commonSignIn.ts openSignOut), which ends the sign-in there and takes what
// this browser kept of the account.
//
// It asks nothing and stops nothing: a small card in the window's corner
// (signedInByLink.css); no cover, no focus taken. It waits for someone to be
// there to read it: a minute after their first press or key on the screen it
// is gone, not to stand over what they work on in that corner — but not while
// it is under the pointer or holds the keys. It goes sooner when it is closed —
// in every tab at once, and never again for that sign-in — or the sign-in
// ends, and in any case an hour after it. A browser already
// signed in doesn't use a device link, and has none. Nor has a tab of the
// Leafen app's window: the app signs each of its tabs in by a code of its own,
// as the account the tab is under, and a link pressed in a tab opens in a tab
// of that link's server signed in the same way (desktop/window_tab_goes.go).
import { windowHasTabs } from "./appWindow";
import { loadSession } from "./authSessionStore";
import type { Session } from "./authWire.generated";
import { makeRoom } from "./cardRoom";
import { closeMark } from "./closeMark";
import { openSignOut } from "./commonSignIn";
import { standCard } from "./languageKnown";
import { wordsFrom } from "./sharedWords";
import en from "./locales/en/signedInByLink.json";
import "./signedInByLink.css";

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/signedInByLink.json", { eager: true }), en);

const NOTE_KEY = "leafen:signed-in-by-link";
const SAID_FOR_MS = 60 * 60_000;
const READ_FOR_MS = 60_000;
/** How soon it is looked at again whether a card in use at its time's end is still so. */
const IN_USE_MS = 5_000;

/** The sign-in a device link made here, not yet closed. */
type Note = { userId: string; sessionId: string; at: number };

/** Notes that a device link signed this browser in, for the first screen past it to say whose account it is. */
export function noteSignedInByLink(session: Session): void {
  if (windowHasTabs()) return;
  try {
    window.localStorage.setItem(NOTE_KEY, JSON.stringify({ userId: session.user.id, sessionId: session.sessionId ?? "", at: Date.now() } satisfies Note));
  } catch {
    // Without storage the sign-in itself is kept nowhere but this page.
  }
}

function forget(): void {
  try {
    window.localStorage.removeItem(NOTE_KEY);
  } catch {
    // Nothing was kept.
  }
}

/**
 * The session the card is for: the one a link made here, still signed in,
 * within the hour. With no one signed in the note stays, as another tab may
 * hear of it before the sign-in it is of is kept; a later sign-in takes it.
 */
function sessionToSay(): Session | null {
  try {
    const kept = JSON.parse(window.localStorage.getItem(NOTE_KEY) ?? "null") as Partial<Note> | null;
    if (!kept) return null;
    const session = loadSession();
    const over = typeof kept.at !== "number" || Math.abs(Date.now() - kept.at) > SAID_FOR_MS;
    // Another account's sign-in, or a later one of the same account, has nothing to say.
    if (!over && session && session.user.id === kept.userId && (!kept.sessionId || session.sessionId === kept.sessionId)) return session;
    if (over || session) forget();
    return null;
  } catch {
    return null;
  }
}

/**
 * Shows the card on this screen while there is one to show, until what it
 * gives is called: a screen says it once it is past the sign-in and the
 * account's first steps.
 */
export function sayWhoseSignIn(): () => void {
  // A screen framed in another leaves it to the one around it.
  if (typeof window === "undefined" || window.parent !== window) return () => undefined;
  let takeAway: (() => void) | null = null, ends = 0, read = 0;
  const away = () => {
    window.clearTimeout(ends);
    window.clearTimeout(read);
    read = 0;
    takeAway?.();
    takeAway = null;
  };
  const close = () => { forget(); away(); };
  const wasRead = () => {
    const card = document.querySelector("[data-signed-in-by-link]");
    if (card?.matches(":hover, :focus-within")) read = window.setTimeout(wasRead, IN_USE_MS);
    else close();
  };
  const someoneIsHere = () => { if (takeAway && !read) read = window.setTimeout(wasRead, READ_FOR_MS); };
  const follow = () => {
    const session = sessionToSay();
    if (!session) return away();
    if (takeAway) return;
    takeAway = standCard((language) => drawCard(session, language, close), makeRoom);
    ends = window.setTimeout(follow, SAID_FOR_MS);
  };
  // Closed, or signed out, in another tab.
  const heard = () => follow();
  follow();
  window.addEventListener("storage", heard);
  window.addEventListener("pointerdown", someoneIsHere, true);
  window.addEventListener("keydown", someoneIsHere, true);
  return () => {
    window.removeEventListener("storage", heard);
    window.removeEventListener("pointerdown", someoneIsHere, true);
    window.removeEventListener("keydown", someoneIsHere, true);
    away();
  };
}

function drawCard(session: Session, language: string, close: () => void): HTMLElement {
  const words = wordsIn(language);
  const name = session.user.name?.trim() ?? "", email = session.user.email?.trim() ?? "";
  const card = document.createElement("section");
  card.className = "leafen-signed-in-card";
  card.lang = language;
  card.dataset.signedInByLink = "";
  card.setAttribute("role", "status");
  const said = document.createElement("div");
  said.className = "leafen-signed-in-said";
  const line = document.createElement("p");
  // The name stands in the sentence as its own words, whatever way they read.
  const [before, after = ""] = words("signedInAs").split("{{account}}");
  const account = document.createElement("bdi");
  account.className = "leafen-signed-in-account";
  account.textContent = name || email;
  line.append(before, account, after);
  said.append(line);
  // Two people may share a name: the address, where the account has one, tells whose it is.
  if (name && email) {
    const address = document.createElement("p");
    address.className = "leafen-signed-in-address";
    address.dir = "ltr";
    address.textContent = email;
    said.append(address);
  }
  const leave = document.createElement("button");
  leave.type = "button";
  leave.className = "leafen-signed-in-leave";
  leave.textContent = words("notMine");
  leave.addEventListener("click", () => {
    leave.disabled = true;
    openSignOut();
  });
  const closer = document.createElement("button");
  closer.type = "button";
  closer.className = "leafen-signed-in-close";
  closer.setAttribute("aria-label", words("close"));
  closer.title = words("close");
  closer.append(closeMark());
  closer.addEventListener("click", close);
  card.append(said, leave, closer);
  // Its keys are its own: Escape closes it, and none reaches the screen under it.
  card.addEventListener("keydown", (event) => {
    event.stopPropagation();
    if (event.key === "Escape") close();
  });
  return card;
}
