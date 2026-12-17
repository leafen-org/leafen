// The one way a service in early access — the messenger, the drive, the
// office — says so: on the start screen, a small grey "Early access" mark
// beside each such service's name; and the first time a person opens the
// service on a day of theirs, a small card in a corner of the window saying
// what early access means there. Inside the service its name stands alone:
// the card says it, and the mark isn't repeated by the name on every screen.
// The card stops nothing: no cover, no focus taken, the screen under it in
// use; its "×" closes it, and the person's account keeps when they did, so it
// shows on none of their devices again that day — the next day of theirs it
// shows once more (internal/app/account_early_access.go, through the
// account's display preferences, which answer the cards closed today: the
// account's clock decides the day, not this device's). One card at most a
// service on a page, however many of its screens show the name.
//
// A service puts <EarlyAccess service="…" /> in its name's place, which
// draws nothing there and, the first time, the card; the start screen draws
// the mark (<EarlyAccessMark />). The words are this folder's own
// (locales/<language>/earlyAccess.json), English the source every other
// language follows; a language without its bundle reads English.
//
// The card is drawn straight into the page's body, not through the screen's
// own tree: a name's place may be a button, which then neither holds the
// card nor hears its presses.
//
// A service's own first-time window, as the office's introduction, is put
// away the same way, but for good (firstTimeWindowClosed,
// closeFirstTimeWindow): read from the account first, kept in this browser
// too, and sent again where the account didn't take it.
import { useEffect } from "react";
import { loadSession } from "./authSessionStore";
import { fetchSignedIn } from "./signedInRequests";
import { languageRead, wordsFrom } from "./sharedWords";
import "./earlyAccess.css";
import en from "./locales/en/earlyAccess.json";

/** The services in early access, by the names the server answers them under. */
export type EarlyAccessService = "messenger" | "drive" | "office";
/** The services' own first-time windows the account keeps with the cards. */
export type FirstTimeWindow = "officeIntro";

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/earlyAccess.json", { eager: true }), en);

/** The small grey mark beside a service's name on the start screen. */
export function EarlyAccessMark({ language, id }: { language?: string; id?: string }) {
  return <span id={id} className="leafen-early-access-mark" data-early-access-mark>{wordsIn(languageRead(language))("mark")}</span>;
}

/**
 * For a service's name's place: the first time the person opens the
 * service, the card, until they close it; nothing beside the name.
 */
export function EarlyAccess({ service, language }: { service: EarlyAccessService; language?: string }) {
  const shown = languageRead(language);
  useEffect(() => holdCard(service), [service]);
  useEffect(() => sayCardIn(service, shown), [service, shown]);
  return null;
}

const PREFERENCES = "/api/leafen/v1/account/display-preferences";
// What the person closed in this browser, by account: a first-time window
// they put away, and a service's card whose closing the account hasn't taken
// yet, each with the moment it was closed. A list of names alone is what this
// browser kept before a closing had its moment, read as closed at no moment.
const CLOSED_KEY = "leafen:early-access-closed";

type Closed = EarlyAccessService | FirstTimeWindow;

function closedKey(userId: string): string {
  return `${CLOSED_KEY}:${encodeURIComponent(userId)}`;
}

function closedHere(userId: string): Record<string, number> {
  try {
    const kept = JSON.parse(localStorage.getItem(closedKey(userId)) ?? "{}") as unknown;
    if (Array.isArray(kept)) return Object.fromEntries(kept.filter((name): name is string => typeof name === "string").map((name) => [name, 0]));
    if (!kept || typeof kept !== "object") return {};
    return Object.fromEntries(Object.entries(kept).filter((one): one is [string, number] => typeof one[1] === "number"));
  } catch {
    return {};
  }
}

function writeClosedHere(userId: string, closed: Record<string, number>): void {
  try {
    if (Object.keys(closed).length === 0) localStorage.removeItem(closedKey(userId));
    else localStorage.setItem(closedKey(userId), JSON.stringify(closed));
  } catch {
    // A browser that keeps nothing goes by the account alone.
  }
}

/** Keeps here that the person closed it, at a moment: the later of it and one kept before. */
function keepClosedHere(userId: string, name: Closed, at: number): void {
  const closed = closedHere(userId);
  if ((closed[name] ?? -1) >= at) return;
  writeClosedHere(userId, { ...closed, [name]: at });
}

function forgetClosedHere(userId: string, name: Closed): void {
  const closed = closedHere(userId);
  if (!(name in closed)) return;
  delete closed[name];
  writeClosedHere(userId, closed);
}

/** The names an answer of the display preferences says stay closed now, or null where it doesn't say. */
function closedIn(answer: unknown): string[] | null {
  const { earlyAccessCardsClosed } = (answer ?? {}) as { earlyAccessCardsClosed?: unknown };
  return Array.isArray(earlyAccessCardsClosed) ? earlyAccessCardsClosed.filter((name): name is string => typeof name === "string") : null;
}

// The reading of what the account closed on its way, which whoever asks meanwhile takes: a service's
// card and its first-time window ask as its screen starts.
let closedReading: Promise<string[] | null> | null = null;

/**
 * The cards the account closed today, and the first-time windows it put
 * away, or null where the server didn't say or `signal` stopped the asking.
 */
async function closedOnAccount(signal: AbortSignal): Promise<string[] | null> {
  closedReading ??= (async () => {
    const response = await fetchSignedIn(PREFERENCES).catch(() => null);
    if (!response?.ok) return null;
    return closedIn(await response.json().catch(() => null));
  })().finally(() => {
    closedReading = null;
  });
  const closed = await closedReading;
  return signal.aborted ? null : closed;
}

/**
 * Has the account keep that the person closed a card or window — `at`, for
 * one closed here before that the account didn't take then, the moment it
 * was, which says the day it keeps a card closed. Answers what stays closed
 * now, or null where the account didn't take it.
 */
async function closeOnAccount(name: Closed, at?: number): Promise<string[] | null> {
  const response = await fetchSignedIn(PREFERENCES, {
    method: "PATCH",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ earlyAccessCardClosed: name, ...(at ? { earlyAccessCardClosedAt: at } : {}) }),
  }).catch(() => null);
  if (!response?.ok) return null;
  return closedIn(await response.json().catch(() => null));
}

/**
 * Whether the person put a first-time window away, on any of their devices:
 * read from the account first, so one put away elsewhere doesn't show for a
 * moment. One put away in this browser — `closedBefore` says where the
 * service kept that before the account did — whose putting away the account
 * didn't take is sent again. Where the account can't be read, this browser
 * answers.
 */
export async function firstTimeWindowClosed(name: FirstTimeWindow, closedBefore = false, signal?: AbortSignal): Promise<boolean> {
  const userId = loadSession()?.user.id;
  if (!userId) return closedBefore;
  const here = closedBefore || name in closedHere(userId);
  const closed = await closedOnAccount(signal ?? new AbortController().signal);
  if (closed === null) return here;
  if (closed.includes(name)) return (keepClosedHere(userId, name, 0), true);
  if (here) return (keepClosedHere(userId, name, 0), void closeOnAccount(name), true);
  return false;
}

/** The person put a first-time window away: kept here and on the account. */
export function closeFirstTimeWindow(name: FirstTimeWindow): void {
  const userId = loadSession()?.user.id;
  if (!userId) return;
  keepClosedHere(userId, name, Date.now());
  void closeOnAccount(name);
}

/** A service's card on this page: the screens showing the service's name now, the language it speaks, and the card once drawn. */
type Offer = { holders: number; language: string; controller: AbortController; card: HTMLElement | null };
const offers = new Map<EarlyAccessService, Offer>();

/**
 * Holds the service's card while a screen shows the service's name: the
 * first offers it, and it goes once none does — not as one screen gives way
 * to the next, which shows the same name. Answers the way to let go.
 */
function holdCard(service: EarlyAccessService): () => void {
  const held = offers.get(service);
  if (held) held.holders += 1;
  else offerCard(service);
  return () => {
    const offer = offers.get(service);
    if (!offer) return;
    offer.holders -= 1;
    setTimeout(() => {
      if (offers.get(service) !== offer || offer.holders > 0) return;
      offer.controller.abort();
      offer.card?.remove();
      offers.delete(service);
      sayRoom();
    });
  };
}

/** Has the service's card speak a language, as its screens do now. */
function sayCardIn(service: EarlyAccessService, language: string): void {
  const offer = offers.get(service);
  if (!offer || offer.language === language) return;
  offer.language = language;
  if (!offer.card) return;
  const card = drawCard(service, language, () => closeCard(service));
  offer.card.replaceWith(card);
  offer.card = card;
  makeRoom(card);
}

/**
 * Shows the service's card where the person's account hasn't closed it
 * today: read first, so a card closed on another device doesn't show for a
 * moment. One closed on this device whose closing the account didn't take is
 * sent again with its moment, and the account says whether that was today;
 * while the account doesn't take it, it shows no more here.
 */
function offerCard(service: EarlyAccessService): void {
  const offer: Offer = { holders: 1, language: languageRead(), controller: new AbortController(), card: null };
  offers.set(service, offer);
  const userId = loadSession()?.user.id;
  if (!userId) return;
  const { signal } = offer.controller;
  void (async () => {
    let closed = await closedOnAccount(signal);
    if (signal.aborted || closed === null) return;
    const closedBefore = closedHere(userId)[service];
    if (!closed.includes(service) && closedBefore) {
      closed = await closeOnAccount(service, closedBefore);
      if (signal.aborted || closed === null) return;
    }
    forgetClosedHere(userId, service);
    if (closed.includes(service)) return;
    offer.card = drawCard(service, offer.language, () => closeCard(service));
    document.body.append(offer.card);
    makeRoom(offer.card);
  })();
}

/**
 * The person closed the card: gone at once, and closed for the rest of their
 * day on the account — kept here too until the account takes it.
 */
function closeCard(service: EarlyAccessService): void {
  const offer = offers.get(service);
  offer?.card?.remove();
  if (offer) offer.card = null;
  sayRoom();
  const userId = loadSession()?.user.id;
  if (!userId) return;
  keepClosedHere(userId, service, Date.now());
  void closeOnAccount(service).then((closed) => {
    if (closed?.includes(service)) forgetClosedHere(userId, service);
  });
}

// The room the card takes at the bottom of the window, its height and the
// gap under it, a phone's bottom edge beside (earlyAccess.css), which a service's lists leave below their
// last line where the card stands over them, so it covers none: what the
// page's --leafen-early-access-room says while a card shows.
const roomTaken = new Map<HTMLElement, number>();
const sizes = typeof ResizeObserver === "undefined" ? null : new ResizeObserver((seen) => {
  for (const one of seen) if (one.target instanceof HTMLElement) roomTaken.set(one.target, one.target.offsetHeight);
  sayRoom();
});

function sayRoom(): void {
  for (const card of roomTaken.keys()) if (!card.isConnected) (roomTaken.delete(card), sizes?.unobserve(card));
  const most = Math.max(0, ...roomTaken.values());
  // Its gap under it, a phone's bottom edge beside, as the card stands (earlyAccess.css).
  if (most > 0) document.documentElement.style.setProperty("--leafen-early-access-room", `calc(${most + 16}px + env(safe-area-inset-bottom, 0px))`);
  else document.documentElement.style.removeProperty("--leafen-early-access-room");
}

/** Has the page leave room for a card just drawn, as long as it shows. */
function makeRoom(card: HTMLElement): void {
  roomTaken.set(card, card.offsetHeight);
  sizes?.observe(card);
  sayRoom();
}

let cards = 0;

/** The card: what early access means in the service, and its "×". */
function drawCard(service: EarlyAccessService, language: string, close: () => void): HTMLElement {
  const words = wordsIn(language);
  const titleId = `leafen-early-access-title-${++cards}`;
  const card = document.createElement("section");
  card.className = "leafen-early-access-card";
  card.lang = language;
  card.dataset.earlyAccessCard = service;
  card.setAttribute("aria-labelledby", titleId);
  const head = document.createElement("div");
  head.className = "leafen-early-access-head";
  const title = document.createElement("h2");
  title.id = titleId;
  title.className = "leafen-early-access-title";
  title.textContent = words("title");
  const closer = document.createElement("button");
  closer.type = "button";
  closer.className = "leafen-early-access-close";
  closer.setAttribute("aria-label", words("close"));
  closer.title = words("close");
  closer.append(closeMark());
  closer.addEventListener("click", close);
  head.append(title, closer);
  const lines = [`${words(`about.${service}` as const)} ${words("use")}`, ...(service === "messenger" ? [words("calls")] : [])];
  card.append(head, ...lines.map((line) => {
    const paragraph = document.createElement("p");
    paragraph.className = "leafen-early-access-line";
    paragraph.textContent = line;
    return paragraph;
  }));
  // Its keys are its own: Escape closes it, and none reaches the screen under it.
  card.addEventListener("keydown", (event) => {
    event.stopPropagation();
    if (event.key === "Escape") close();
  });
  return card;
}

/** The "×": two crossing lines in the text's colour (the new-version card's too, newBuildCard.ts). */
export function closeMark(): SVGSVGElement {
  const space = "http://www.w3.org/2000/svg";
  const mark = document.createElementNS(space, "svg");
  mark.setAttribute("viewBox", "0 0 16 16");
  mark.setAttribute("width", "16");
  mark.setAttribute("height", "16");
  mark.setAttribute("aria-hidden", "true");
  const lines = document.createElementNS(space, "path");
  lines.setAttribute("d", "M4 4l8 8M12 4l-8 8");
  lines.setAttribute("stroke", "currentColor");
  lines.setAttribute("stroke-width", "1.5");
  lines.setAttribute("stroke-linecap", "round");
  lines.setAttribute("fill", "none");
  mark.append(lines);
  return mark;
}
