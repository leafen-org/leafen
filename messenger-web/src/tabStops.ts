// Where Tab goes, decided here once for every screen and window. Tab goes
// round the part of the screen the keys are in — the sidebar, the
// conversation, a pane beside it — and F6 goes from part to part
// (focusPlaces.ts). A row of tools or of tabs is one stop, the one of it the
// keys were on last; ← → (↑ ↓, Home, End) go along it. Of a conversation's
// messages one is a stop, the one the keys are in or else the lowest in sight
// (a thread's first), and then what is in it; the others' own buttons are not. A
// small window keeps Tab in itself, and a menu leaves it be: its items are gone
// through by the arrows (menuKeys.ts).
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

import { broadcast } from "./liveBus";

const STOPS = 'a[href], button, input:not([type="hidden"]), textarea, select, iframe, video[controls], audio[controls], [tabindex], [contenteditable="true"]';
// A message's own tools are gone through one by one.
const GROUP = '[role="tablist"], [role="toolbar"]:not(.m-tools), .m-composer-tools, .m-composer-bottom';
const LIST = ".m-messages, .m-thread-body";
const PARTS = ".m-top, .m-rail-end, .m-rail, .m-sidebar, .m-list-pane, .m-thread:not(.m-talk), .m-view";
// A window over the screen without its ground: a picker, what a button opened under it.
const SMALL = ".m-emoji-picker, .m-under, .m-quick";

const shown = (one: HTMLElement) => one.checkVisibility({ visibilityProperty: true });
const writing = (one: Element | null) =>
  one instanceof HTMLElement && (one.isContentEditable || (/^(INPUT|TEXTAREA|SELECT)$/.test(one.tagName) && !/^(checkbox|radio|button)$/.test((one as HTMLInputElement).type)));

/** What Tab may stop at in it, as it stands, but for the rows and lists that are one stop. */
function all(own: HTMLElement): HTMLElement[] {
  return [...own.querySelectorAll<HTMLElement>(STOPS)]
    // A box written in says -1 of itself with no tabindex of its own, and is one all the same.
    .filter((one) => (one.tabIndex >= 0 || one.matches('.m-message, [contenteditable="true"]:not([tabindex])')) && !(one as HTMLButtonElement).disabled && !one.closest("[inert]") && shown(one));
}

// The one of each row the keys were on last.
const lastIn = new WeakMap<Element, WeakRef<HTMLElement>>();
const members = (group: Element) => all(group as HTMLElement).filter((one) => one.closest(GROUP) === group && !one.closest('[role="menu"], .m-under'));

function entryOf(group: Element): HTMLElement | undefined {
  const own = members(group);
  const last = lastIn.get(group)?.deref();
  return last && own.includes(last) ? last : own.find((one) => one.getAttribute("aria-selected") === "true") ?? own[0];
}

const inSight = (list: Element) => {
  const { top, bottom } = list.getBoundingClientRect();
  return (one: Element) => {
    const at = one.getBoundingClientRect();
    return at.bottom > top && at.top < bottom;
  };
};

/** A list's message the keys come to. */
function messageOf(list: Element): Element | undefined {
  const own = [...list.querySelectorAll(".m-message")];
  const at = document.activeElement?.closest(".m-message");
  return at && own.includes(at) ? at : list.matches(".m-thread-body") ? own[0] : own.filter(inSight(list)).at(-1) ?? own.at(-1);
}

/** Where Tab stops in a part of the screen or a window, in order. */
export function stopsIn(own: HTMLElement): HTMLElement[] {
  const entries = new Map<Element, unknown>();
  const only = (of: Element, find: (of: Element) => unknown) => (entries.has(of) || entries.set(of, find(of)), entries.get(of));
  const stops = all(own).filter((one) => {
    const group = one.closest(GROUP);
    if (group && own.contains(group)) return only(group, entryOf) === one;
    const list = one.closest(LIST);
    if (!list) return true;
    const message = one.closest(".m-message");
    // What stands among them is one while it is in sight, but for the days' names.
    return message ? only(list, messageOf) === message : !one.closest(".m-day") && inSight(list)(one);
  });
  // Of choices only one can be of, the one chosen; a window's ✕ that comes after what it holds (data-tab-last).
  const chosen = stops.filter((one) => {
    if (!(one instanceof HTMLInputElement) || one.type !== "radio" || !one.name || one.checked) return true;
    const group = stops.filter((other): other is HTMLInputElement => other instanceof HTMLInputElement && other.type === "radio" && other.name === one.name);
    return group[0] === one && !group.some((other) => other.checked);
  });
  const after = (one: HTMLElement) => Number(one.matches("[data-tab-last]"));
  return chosen.sort((a, b) => after(a) - after(b));
}

// A field of several parts (a day, a time), which Tab goes through by itself first.
const inParts = (one: Element) => one instanceof HTMLInputElement && /^(date|time|datetime-local|month|week)$/.test(one.type);

/** Tab pressed in a part of the screen or a window: on to its next stop, or the one before, round from the last to the
 * first; whether it came round. */
function step(own: HTMLElement, event: KeyboardEvent): boolean {
  const stops = stopsIn(own);
  const at = document.activeElement;
  if (!stops.length || !at) return (event.preventDefault(), false);
  const by = event.shiftKey ? -1 : 1;
  let now = stops.indexOf(at as HTMLElement);
  // From what is no stop itself, on to the next one after it, or before.
  if (now < 0) {
    const after = at.contains(stops[0]!) ? 0 : stops.findIndex((one) => at.compareDocumentPosition(one) & Node.DOCUMENT_POSITION_FOLLOWING);
    now = after < 0 ? (by > 0 ? stops.length - 1 : stops.length) : by > 0 ? after - 1 : after;
  }
  const next = now + by, round = next < 0 || next >= stops.length;
  if (inParts(at) && !round) return false;
  event.preventDefault();
  stops[(next + stops.length) % stops.length]!.focus();
  return round;
}

/** The window the keys are in, or the one over the others where they are in none; within one, a small window's own. */
function windowOf(at: Element | null): HTMLElement | undefined {
  const own = at?.closest<HTMLElement>(".m-modal-back .m-modal");
  if (own) return at!.closest<HTMLElement>(`.m-modal :is(${SMALL})`) ?? own;
  const over = (back: HTMLElement) => Number(getComputedStyle(back).zIndex) || 0;
  const backs = [...document.querySelectorAll<HTMLElement>(".m-modal-back")];
  const front = backs.reduce<HTMLElement | undefined>((top, back) => (!top || over(back) >= over(top) ? back : top), undefined);
  return front?.querySelector<HTMLElement>(".m-modal") ?? undefined;
}

// How often Tab came round one part with nothing else done: someone looking for the next part is told of its keys.
let round = { part: null as Element | null, times: 0 };

function tab(event: KeyboardEvent) {
  const at = document.activeElement;
  // A menu's keys are the arrows.
  if (at?.closest('[role="menu"]')) return event.preventDefault();
  // A window over the screen keeps Tab, so nobody is taken to what is dimmed behind it; so does a small one.
  const own = windowOf(at) ?? at?.closest<HTMLElement>(SMALL);
  if (own) return void step(own, event);
  const part = at?.closest<HTMLElement>(PARTS);
  if (!part || !step(part, event)) return;
  round = { part, times: round.part === part ? round.times + 1 : 1 };
  if (round.times === 2) broadcast({ type: "keys_tip" });
}

/** The arrows, along a row of tools or tabs. */
function arrow(event: KeyboardEvent) {
  const at = event.target instanceof HTMLElement ? event.target : null;
  const group = at?.closest(GROUP);
  if (!at || !group || writing(at) || at.closest('[role="menu"], .m-under')) return;
  const by = event.key === aheadKey() || event.key === "ArrowDown" ? 1 : event.key === backKey() || event.key === "ArrowUp" ? -1 : 0;
  if (!by && event.key !== "Home" && event.key !== "End") return;
  const own = members(group);
  const now = own.indexOf(at);
  const next = event.key === "Home" ? own[0] : event.key === "End" ? own.at(-1) : own[now + by];
  if (now < 0) return;
  event.preventDefault();
  next?.focus();
}

/** Hears Tab and the arrows for the whole page, after what has the focus had them. */
export function followTab(): void {
  window.addEventListener("keydown", (event) => {
    if (event.key !== "Tab") round.part = event.key === "Shift" ? round.part : null;
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.isComposing) return;
    if (event.key === "Tab") tab(event);
    else if (!event.shiftKey) arrow(event);
  });
  // The message the keys are in, its tools shown as they go on to them (messageKeys.css).
  let within: Element | null = null;
  const go = (message: Element | null) => {
    if (message === within) return;
    within?.removeAttribute("data-keys");
    message?.setAttribute("data-keys", "");
    within = message;
  };
  document.addEventListener("focusin", (event) => {
    if (!(event.target instanceof HTMLElement)) return;
    const group = event.target.closest(GROUP);
    if (group) lastIn.set(group, new WeakRef(event.target));
    go(event.target.matches(":focus-visible") ? event.target.closest(".m-message") : null);
  }, true);
  document.addEventListener("focusout", (event) => void (event.relatedTarget || window.setTimeout(() => within?.contains(document.activeElement) || go(null))), true);
}
