// What is typed for a page made to open in a new tab of the Mac or Windows
// app (⌘N's or "새로"'s "새 페이지", a search for a new tab's), from the press
// till that tab's title has the caret, goes into the title in the order it
// was typed, as what is typed for a new page opening in place does
// (pageTitleFocus.ts holdTypingForNewPage) and as Notion's new page takes
// typing at once. Two tabs share it: the one pressed in holds what is typed
// there — the page copy kept for the new tab to read, the app's answer and
// the new tab's page starting come first — and the new tab's page, once it
// holds what is typed there, asks the app for the keyboard, which it gives
// once the typing rests (desktop/window_tabs_new_page.go), and the other tab
// for what it held, and its title takes the two in turn. Before, what was typed in those moments
// went nowhere: on the Windows VM (2026-12-06) Enter on "새 페이지" and a
// title typed at once lost every letter of it, the first ones in the tab
// pressed in, the next in the new tab's page before its title had come —
// on a page made afresh (a second ⌘N's), 1.3 s of typing.
//
// The new tab's page asks the tab that made its page, by the page's id, on
// a channel the app's tabs share; that tab answers with what it held once
// the keyboard has gone from it, and holds no more.

import { type HeldPiece, heldTypingPlaying, playHeldTyping } from "./heldTypingPlayback";
import { takesTyping } from "./holdTypingAfterPress";
import { holdGoingFor, pageLeaving } from "./pageLeaving";
import { afterHeldComposition, holdTypingForNewPage, requestPageTitleFocus, takeHeldTyping } from "./pageTitleFocus";

const CHANNEL = "leafen:new-tab-typing";
// How long the tab pressed in holds for the new tab's page to ask: a page
// made afresh is made once the typing rests, up to 5 s after the press
// (desktop/window_tabs_views_ahead.go makeTyped), and starts in seconds more
// on a busy computer — 12 s after the press on the Windows VM with three
// quick Ctrl+N "새 페이지" (2026-12-07), when holding 10 s let its title go;
// one that never comes (its tab didn't open) lets what was held go.
const ASK_WAIT_MS = 30_000;
// How long the new tab's page waits for the answer before its title takes
// the caret with what it held itself: the tab pressed in answers as the
// keyboard leaves it, which the app gives this page once the typing rests
// after it said it holds, or 5 s on — 12 s while keys still reach the tab
// pressed in (desktop/window_tabs_new_page.go keysWait) — so
// AFTER_KEYS_CAME_MS once the keyboard has come here (waitWhileKeysAway),
// and at most past the tab pressed in's own most, ASK_WAIT_MS. Waiting 6 s
// from its asking, a page whose tab took the keyboard 5 s after it said it
// holds, the window's thread busy, gave up 0.1 s before the answer came,
// and the two Ctrl+N and the title typed after it went with it: of three
// quick Ctrl+N "새 페이지", one tab opened (the Windows VM, 2026-12-07, 1 try
// of 22, seen again in the trace of another).
const ANSWER_WAIT_MS = ASK_WAIT_MS + 2_000;
// How long a page waiting for what another held waits once the keyboard has
// come to it: the other hands it on as the keyboard leaves it, a moment on.
const AFTER_KEYS_CAME_MS = 3_000;
// How long after the last key the tab pressed in waits for more typed as the
// keyboard left it, still on their way to it.
const KEYS_ON_THEIR_WAY_MS = 100;

// A held piece as the channel carries it: a paste's data by its types.
type Wire = string | { paste: [string, string][] } | { keydown: KeyboardEventInit };
type Message = { ask: string } | { page: string; pieces: Wire[] } | { closed: string; pieces: Wire[] };

let channel: BroadcastChannel | null | undefined;
function open() {
  if (channel === undefined) channel = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel(CHANNEL);
  return channel;
}

function toWire(piece: HeldPiece): Wire {
  if (typeof piece === "string") return piece;
  if (piece instanceof DataTransfer) return { paste: piece.types.map((type) => [type, piece.getData(type)]) };
  return { keydown: { ...piece.keydown } };
}

/**
 * Calls end once `most` has passed, or AFTER_KEYS_CAME_MS once this page has
 * the keyboard, whichever comes first; gives what stops the wait.
 */
function waitWhileKeysAway(most: number, end: () => void): () => void {
  let short = 0;
  const came = () => { if (!short) short = window.setTimeout(end, AFTER_KEYS_CAME_MS); };
  const long = window.setTimeout(end, most);
  window.addEventListener("focus", came);
  if (document.hasFocus()) came();
  return () => {
    window.clearTimeout(long);
    window.clearTimeout(short);
    window.removeEventListener("focus", came);
  };
}

function holdField() {
  return document.querySelector<HTMLTextAreaElement>("textarea[data-new-page-typing-hold]");
}

function fromWire(wire: Wire): HeldPiece {
  if (typeof wire === "string" || "keydown" in wire) return wire;
  const data = new DataTransfer();
  for (const [type, value] of wire.paste) data.setData(type, value);
  return data;
}

/**
 * Starts holding what is typed in this tab as a press makes a page to open
 * in a new tab; handTypingToNewTab gives it to that tab's page, and
 * letGoOfTypingForNewTab lets it go when no page comes. A tab without the
 * keyboard (the strip's "새로" pressed) holds without taking the focus.
 *
 * The app's shortcut pressed first is held too, here and in the new tab's
 * page till its title has the caret, to be pressed there in its turn: the
 * new tab is the one chosen, so what it opens is that page's. Answered at
 * once, ⌘N's menu opened in this tab, about to go behind the new one, and
 * the new tab then took the keyboard with the Enter that was to choose "새
 * 페이지"; in the new tab's page, still starting, nothing heard it yet. On
 * the Windows VM (2026-12-07) a Ctrl+N pressed 0.3–1.2 s after a new page's
 * Enter did nothing, and the Enter and title typed after it went into the
 * new page's body.
 */
export function holdTypingForNewTab(): void {
  typedBefore = typingPlaceAsItIs();
  holdTypingForNewPage(document.hasFocus(), true);
}

/** What this tab held for a page that won't open in a new tab goes back where it was typed (giveBackTyping). */
export function letGoOfTypingForNewTab(): void {
  giveBackTyping();
}

// Where what this tab holds for a new tab's page goes when no tab opens for it:
// back where it was typed, as typed there. Let go, it was lost (the Windows
// VM, 2026-12-07: a held Ctrl+N played in a new tab's page made another page
// there, which the server didn't answer in time on a busy computer, and the
// title typed after it went 6.6 s on, no tab opened).
let typedBefore: (() => void) | null = null;

/** Gives what is held, or `pieces` taken from it, back where it was typed before the press for a new tab. */
function giveBackTyping(pieces?: HeldPiece[]) {
  const back = typedBefore;
  typedBefore = null;
  if (!pieces && !holdField()) return;
  const given = pieces ?? takeHeldTyping();
  back?.();
  if (given.length) playHeldTyping(given);
}

// The last field or text the focus was in, which a menu or window opened for a
// new page (⌘N's, search) takes it from.
let lastTypingPlace: HTMLElement | null = null;
if (typeof document !== "undefined") {
  document.addEventListener("focusin", ({ target }) => {
    if (target instanceof HTMLElement && takesTyping(target) && !target.dataset.newPageTypingHold) lastTypingPlace = target;
  }, true);
}

/** The way back to where the person was typing: the focus as it is, or, in a menu or window, the field or text before it, its caret as it was or at its end. */
function typingPlaceAsItIs(): () => void {
  const active = document.activeElement;
  const place = lastTypingPlace;
  if ((takesTyping(active) && !(active as HTMLElement).dataset.newPageTypingHold) || !place?.isConnected) return focusAsItIs();
  const selection = document.getSelection();
  const ranges = selection && selection.anchorNode && place.contains(selection.anchorNode)
    ? Array.from({ length: selection.rangeCount }, (_, at) => selection.getRangeAt(at).cloneRange()) : [];
  return () => {
    if (!place.isConnected) return;
    place.focus({ preventScroll: true });
    const now = document.getSelection();
    if (!now || place instanceof HTMLInputElement || place instanceof HTMLTextAreaElement) return;
    now.removeAllRanges();
    if (ranges.length) for (const each of ranges) now.addRange(each);
    else { now.selectAllChildren(place); now.collapseToEnd(); }
  };
}

/**
 * Gives what this tab held to the page it opened in a new tab, once that
 * page asks and the keyboard has left this tab. The keyboard back here
 * before it asks — its window left and come back to meanwhile — this tab
 * holds again, after what it held. Returns what lets it go at once, the tab
 * not opening.
 */
export function handTypingToNewTab(pageId: string): () => void {
  const shared = open();
  if (!shared) { giveBackTyping(); return () => {}; }
  let asked = false, holding = true, settling = 0, atBlur = "";
  const pieces: Wire[] = [];
  const take = () => {
    if (!holding) return;
    // A syllable being made as the keyboard left is taken back by the browser
    // just after (Korean "가나다라" handed over as "가나다", the Windows VM
    // 2026-12-06): it goes with the rest.
    const now = holdField()?.value ?? "", cut = atBlur.startsWith(now) ? atBlur.slice(now.length) : "";
    pieces.push(...takeHeldTyping().map(toWire), ...(cut ? [cut] : []));
    holding = false;
  };
  const answer = () => {
    if (!asked || holding) return;
    stop();
    shared.postMessage({ page: pageId, pieces } satisfies Message);
  };
  const heard = ({ data }: MessageEvent<Message>) => {
    if (!data || !("ask" in data) || data.ask !== pageId) return;
    asked = true;
    if (!document.hasFocus() && !settling) take();
    answer();
  };
  // The keyboard gone, what was typed here till now is all — once the keys
  // on their way as it went have come, each one waited on (one typed then
  // went nowhere, the Windows VM 2026-12-06) — unless it came back meanwhile.
  const settle = () => {
    window.clearTimeout(settling);
    settling = window.setTimeout(() => {
      settling = 0;
      if (document.hasFocus()) return;
      take();
      answer();
    }, KEYS_ON_THEIR_WAY_MS);
  };
  const left = () => {
    if (holding) atBlur = holdField()?.value ?? "";
    settle();
  };
  const keyAfter = () => { if (settling) settle(); };
  const back = () => { if (!holding) { holdTypingForNewPage(true, true); holding = true; atBlur = ""; } };
  const timer = window.setTimeout(() => {
    if (asked) { take(); answer(); } else { stop(); giveBackTyping(holding ? undefined : pieces.map(fromWire)); }
  }, ASK_WAIT_MS);
  function stop() {
    window.clearTimeout(timer);
    window.clearTimeout(settling);
    shared?.removeEventListener("message", heard);
    window.removeEventListener("blur", left);
    window.removeEventListener("focus", back);
    window.removeEventListener("keydown", keyAfter, true);
  }
  shared.addEventListener("message", heard);
  window.addEventListener("blur", left);
  window.addEventListener("focus", back);
  window.addEventListener("keydown", keyAfter, true);
  return () => { stop(); giveBackTyping(holding ? undefined : pieces.map(fromWire)); };
}

/**
 * This page, opened in a new tab for a page made in another, holds what is
 * typed here, asks the app for the keyboard and that tab for what it held,
 * and has the page's title take the caret with both, that tab's first.
 */
export function takeTypingForNewPage(pageId: string): void {
  holdTypingForNewPage(true, true);
  const shared = open();
  let done = false;
  const go = (pieces: Wire[]) => {
    if (done) return;
    done = true;
    stopWaiting();
    shared?.removeEventListener("message", heard);
    // A syllable being made here is finished first: taken now, it would be cut in two.
    afterHeldComposition(() => {
      if (pieces.length) {
        const mine = takeHeldTyping();
        holdTypingForNewPage(true, true);
        playHeldTyping([...pieces.map(fromWire), ...mine]);
      }
      requestPageTitleFocus(pageId);
    });
  };
  const heard = ({ data }: MessageEvent<Message>) => {
    if (data && "page" in data && data.page === pageId && Array.isArray(data.pieces)) go(data.pieces);
  };
  const stopWaiting = waitWhileKeysAway(shared ? ANSWER_WAIT_MS : 0, () => go([]));
  shared?.addEventListener("message", heard);
  shared?.postMessage({ ask: pageId } satisfies Message);
  void import("@wailsio/runtime").then(({ Call }) => Call.ByName("main.WindowTabs.Holding")).catch(() => undefined);
}

// ---- What is typed as a tab closes, for the tab shown in its place ----
//
// On Windows the keys typed as a tab closed went into the page closing, with
// it, or were lost on their way as the keyboard moved to the tab shown in its
// place (desktop/window_tabs_close_keys.go): the app now leaves the keyboard
// with the closing page till the typing rests, and tells the two pages as the
// tab closes. The closing page holds what is typed in it till the keyboard
// has left it and the keys on their way to it have come — the app taking it
// away waits for that — and hands it on; the next one holds what is typed in
// it meanwhile and takes the two in turn, where its focus was.

// The most a closing tab's page holds for the next one, the keyboard not
// leaving it: past the most the app leaves it there (5 s, or 12 s while keys
// still reach it — desktop/window_tabs_new_page.go keysWait), within
// the next one's wait and the most a page the app closes takes to go
// (lib/pageLeaving.ts, 15 s).
const CLOSING_HOLD_MS = 13_000;
// The most the page shown next holds what is typed in it for the closing
// page's, which hands on as the keyboard leaves it (waitWhileKeysAway): one
// that never hands on has the keys typed here go on after.
const CLOSED_WAIT_MS = 15_000;

// What the page shown next has coming from the closing one, and what keeps it
// from playing them here: its own tab closing too, they go on with what it holds.
let fromClosed: { pieces: Promise<Wire[]>; handOn: () => void } | null = null;

/** What a closing tab's page hands on, by the app's word for it: none if it doesn't come in time (waitWhileKeysAway). */
function closedPieces(shared: BroadcastChannel, token: string): Promise<Wire[]> {
  return new Promise((done) => {
    const heard = ({ data }: MessageEvent<Message>) => {
      if (data && "closed" in data && data.closed === token && Array.isArray(data.pieces)) end(data.pieces);
    };
    const end = (pieces: Wire[]) => {
      stopWaiting();
      shared.removeEventListener("message", heard);
      done(pieces);
    };
    const stopWaiting = waitWhileKeysAway(CLOSED_WAIT_MS, () => end([]));
    shared.addEventListener("message", heard);
  });
}

// The app's word that this page's tab closes comes through the window's thread
// and the browser, and a page takes the keys waiting for it first: on a busy
// computer the keys typed right after a Ctrl+W went into the closing page's
// title, with it, before the word came (the Windows VM, 2026-12-08: the first
// 2, 16 and 49 of 52 keys typed 0.1 s after a Ctrl+W, the Mac under load). So
// the page hears its Ctrl+W itself, in turn with the keys after it (the app
// lets that key reach the page as well, desktop/app_keys_windows.go), and
// holds what is typed from that key on; the word then hands it on. A tab that
// stays shown with no word gives it back where it was typed; one that went
// without a word keeps it out of its page, its focus put back as it was.
let heldAtClose: { timer: number; back: () => void } | null = null;

/**
 * This page's own Ctrl+W in the Windows app: what is typed from now on is
 * held for the page shown next (handTypingToNextTab), unless this page holds
 * or plays what was typed for another place already, which goes on as it was.
 */
export function holdAtCloseKey(): void {
  if (heldAtClose || holdField() || heldTypingPlaying() || fromClosed) return;
  const back = focusAsItIs();
  holdTypingForNewPage(true, true);
  heldAtClose = { back, timer: window.setTimeout(giveBackAtClose, CLOSING_HOLD_MS) };
}

function giveBackAtClose() {
  const at = heldAtClose;
  heldAtClose = null;
  if (!at || !holdField()) return;
  const shown = document.visibilityState === "visible" && document.hasFocus() && !pageLeaving();
  const pieces = takeHeldTyping();
  // The focus goes back as it was either way: a window its last tab's Ctrl+W hid comes back so.
  at.back();
  if (shown && pieces.length) playHeldTyping(pieces);
}

/**
 * This page's tab closes as it shows: what is typed here from now on is held,
 * and handed to the page shown next (takeTypingFromClosedTab) once the
 * keyboard has gone and the keys on their way here have come. Shown next as a
 * tab before it closed, this page hands on what that one hands it first.
 */
export function handTypingToNextTab(token: string): void {
  const shared = open();
  if (!shared) return;
  const before = fromClosed?.pieces ?? Promise.resolve<Wire[]>([]);
  // What this page held from its own Ctrl+W on is what it hands on.
  const early = heldAtClose !== null;
  if (heldAtClose) window.clearTimeout(heldAtClose.timer);
  heldAtClose = null;
  // A page holding for another place (a new tab's page) keeps what it holds there.
  const mine = early || fromClosed !== null || !holdField();
  fromClosed?.handOn();
  fromClosed = null;
  if (mine && !holdField()) holdTypingForNewPage(true, true);
  let atBlur = "", settling = 0, handed = false, gone = () => {};
  const going = new Promise<void>((done) => { gone = done; });
  const hand = () => {
    if (handed) return;
    handed = true;
    window.clearTimeout(timer);
    window.clearTimeout(settling);
    window.removeEventListener("blur", left);
    window.removeEventListener("keydown", keyAfter, true);
    window.removeEventListener("leafen:app-closes-page", closes, true);
    window.removeEventListener("pagehide", unloads, true);
    // A syllable being made as the keyboard left, taken back by the browser just after, goes with the rest.
    const now = holdField()?.value ?? "", cut = atBlur.startsWith(now) ? atBlur.slice(now.length) : "";
    const pieces = mine ? [...takeHeldTyping().map(toWire), ...(cut ? [cut] : [])] : [];
    void before.then((earlier) => {
      shared.postMessage({ closed: token, pieces: [...earlier, ...pieces] } satisfies Message);
      gone();
    });
  };
  // The keyboard gone, what was typed here is all once no key has come for a moment.
  const settle = () => {
    window.clearTimeout(settling);
    settling = window.setTimeout(hand, KEYS_ON_THEIR_WAY_MS);
  };
  const left = () => {
    if (mine) atBlur = holdField()?.value ?? "";
    settle();
  };
  const keyAfter = () => { if (settling) settle(); };
  // The app taking the page away waits for it to hand on (lib/pageLeaving.ts); a page unloading hands on at once.
  const closes = () => holdGoingFor(going);
  const unloads = (event: Event) => { if (event.isTrusted) hand(); };
  const timer = window.setTimeout(hand, mine ? CLOSING_HOLD_MS : 0);
  window.addEventListener("blur", left);
  window.addEventListener("keydown", keyAfter, true);
  window.addEventListener("leafen:app-closes-page", closes, true);
  window.addEventListener("pagehide", unloads, true);
  if (!document.hasFocus()) settle();
}

/**
 * This page shows as the tab before it closes: what is typed here is held
 * till that page hands on what was typed in it, then the two go in turn
 * where this page's focus was, its caret as it was. A page holding or
 * playing what was typed for another place takes what comes in its turn.
 */
export function takeTypingFromClosedTab(token: string): void {
  const shared = open();
  if (!shared) return;
  const coming = closedPieces(shared, token);
  if (holdField() || heldTypingPlaying()) {
    void coming.then((pieces) => { if (pieces.length) playHeldTyping(pieces.map(fromWire)); });
    return;
  }
  const back = focusAsItIs();
  holdTypingForNewPage(true, true);
  let handedOn = false;
  const waiting = { pieces: coming, handOn: () => { handedOn = true; } };
  fromClosed = waiting;
  void coming.then((pieces) => {
    if (fromClosed === waiting) fromClosed = null;
    if (handedOn) return;
    afterHeldComposition(() => {
      const holding = document.activeElement === holdField();
      const mine = takeHeldTyping();
      if (holding) back();
      if (pieces.length || mine.length) playHeldTyping([...pieces.map(fromWire), ...mine]);
    });
  });
}

/** The way back to the focus and caret the page has now: none, with nothing focused (the field holding is gone then). */
function focusAsItIs(): () => void {
  const active = document.activeElement;
  if (!(active instanceof HTMLElement) || active === document.body) return () => undefined;
  const field = active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement ? active : null;
  const kept = field ? { start: field.selectionStart, end: field.selectionEnd, direction: field.selectionDirection } : null;
  const selection = document.getSelection();
  const ranges = !field && selection ? Array.from({ length: selection.rangeCount }, (_, at) => selection.getRangeAt(at).cloneRange()) : [];
  return () => {
    if (!active.isConnected) return;
    active.focus({ preventScroll: true });
    if (field && kept) field.setSelectionRange(kept.start, kept.end, kept.direction ?? undefined);
    else if (selection && ranges.length) {
      selection.removeAllRanges();
      for (const each of ranges) selection.addRange(each);
    }
  };
}
