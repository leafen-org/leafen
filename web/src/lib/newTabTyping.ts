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

import { type HeldPiece, playHeldTyping } from "./heldTypingPlayback";
import { afterHeldComposition, dropHeldTyping, holdTypingForNewPage, requestPageTitleFocus, takeHeldTyping } from "./pageTitleFocus";

const CHANNEL = "leafen:new-tab-typing";
// How long the tab pressed in holds for the new tab's page to ask: a page
// made afresh starts in seconds on a busy computer; one that never comes
// (its tab didn't open) lets what was held go.
const ASK_WAIT_MS = 10_000;
// How long the new tab's page waits for the answer before its title takes
// the caret with what it held itself: the tab pressed in answers as the
// keyboard leaves it, which the app gives this page once the typing rests
// after it asked, or 5 s on (desktop/window_tabs_new_page.go).
const ANSWER_WAIT_MS = 6_000;
// How long after the last key the tab pressed in waits for more typed as the
// keyboard left it, still on their way to it.
const KEYS_ON_THEIR_WAY_MS = 100;

// A held piece as the channel carries it: a paste's data by its types.
type Wire = string | { paste: [string, string][] } | { keydown: KeyboardEventInit };
type Message = { ask: string } | { page: string; pieces: Wire[] };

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
  holdTypingForNewPage(document.hasFocus(), true);
}

/** What this tab held for a page that won't open in a new tab is let go. */
export function letGoOfTypingForNewTab(): void {
  dropHeldTyping();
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
  if (!shared) { dropHeldTyping(); return () => {}; }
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
    if (asked) { take(); answer(); } else { stop(); if (holding) dropHeldTyping(); }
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
  return () => { stop(); if (holding) dropHeldTyping(); };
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
    window.clearTimeout(timer);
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
  const timer = window.setTimeout(() => go([]), shared ? ANSWER_WAIT_MS : 0);
  shared?.addEventListener("message", heard);
  shared?.postMessage({ ask: pageId } satisfies Message);
  void import("@wailsio/runtime").then(({ Call }) => Call.ByName("main.WindowTabs.Holding")).catch(() => undefined);
}
