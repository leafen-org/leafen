import { useCallback, useState } from "react";
import { closeTopSheet, phoneSheetOpen } from "@/components/shell/PhoneSheet";
import { escapeLayerOver, layerOpenOver } from "@/lib/overlayLayer";
import { settingsWindowStore } from "@/lib/productWindows";
import { ROUTE_CHANGE_EVENT, type RouteMove } from "@/lib/router";
import { phoneScreen } from "@/lib/screenKind";
import { legacySettingsAddress, PHONE_SETTINGS_SECTIONS, type SettingsPlace, type SettingsSection, type SettingsWindowState } from "./settingsWindowModel";
import { mayLeaveSettings, settingsChangesLost } from "./settingsUnsaved";

/*
 * A phone's settings show one screen at a time, and each takes a step of the
 * tab's history as it opens — the long screen first, then a row of it, an
 * app's connection opened from 사람, the account's email page — so its "‹",
 * the browser's back and the phone's swipe back are one way: to the screen the
 * person came from, where they left it, and from the first one out of the
 * settings. The address stays the page's under them, so the step carries what
 * it shows in its history state; a page opened from the settings comes back
 * to them the same way, and a reload opens them at the step. A computer's
 * window, which has its list beside every section, takes no steps.
 */
const STEP = "leafenSettings";

type Step = {
  /** How many steps it is from the page the settings opened over. */
  depth: number;
  shows: Pick<SettingsWindowState, "section" | "email" | "importPlace">;
  /** Where the screen was as another was opened from it. */
  place?: SettingsPlace;
  /** The tabs chosen in its section, by name. */
  tabs?: Record<string, string>;
};

function stepNow(): Step | null {
  const state: unknown = window.history.state;
  const step = state && typeof state === "object" ? (state as Record<string, unknown>)[STEP] : undefined;
  return step && typeof step === "object" && typeof (step as Step).depth === "number" ? step as Step : null;
}

// The step the tab shows, as this last saw it: at a move, the one it leaves.
let at: Step | null = typeof window === "undefined" ? null : stepNow();
let address = typeof window === "undefined" ? "" : window.location.href;
// When a "‹" went back whose move hasn't come yet: a second press meanwhile is the same one.
let backAsked = -500;

function write(step: Step | null, added = false) {
  const state: unknown = window.history.state;
  const next: Record<string, unknown> = state && typeof state === "object" ? { ...(state as Record<string, unknown>) } : {};
  if (step) next[STEP] = step;
  else delete next[STEP];
  window.history[added ? "pushState" : "replaceState"](next, "", window.location.href);
  at = step;
}

// What a step opens again: the screen, not what was asked of it once (its invitation form, a row lit).
const shownBy = ({ section, email, importPlace }: SettingsWindowState): Step["shows"] => ({ section, email, importPlace });
const stateOf = ({ shows, depth, place }: Step): SettingsWindowState => ({ ...shows, step: { depth, place } });
// The person's own sections are one long screen.
const screenOf = ({ section, email }: Pick<SettingsWindowState, "section" | "email">) =>
  email ? "email" : (PHONE_SETTINGS_SECTIONS as readonly SettingsSection[]).includes(section) ? "list" : section;
// The window an address opened stands on that address till the product has gone on to the page behind it.
const onSettingsAddress = () => legacySettingsAddress(window.location.pathname, window.location.search) !== null;

/** Where the phone's screen is: the last part of it begun by its foot, and how far under its top; its scroll with no part. */
function placeNow(): SettingsPlace | undefined {
  const panel = document.querySelector<HTMLElement>("[data-settings-window] [data-settings-phone]");
  if (!panel) return undefined;
  const { top, bottom } = panel.getBoundingClientRect();
  const begun = [...panel.querySelectorAll<HTMLElement>("[data-settings-part]")]
    .filter((part) => part.getClientRects().length > 0 && part.getBoundingClientRect().top < bottom).at(-1);
  return begun ? { part: begun.dataset.settingsPart, at: Math.round(begun.getBoundingClientRect().top - top) } : { at: Math.round(panel.scrollTop) };
}

function keepPlace() {
  const step = stepNow();
  if (step) write({ ...step, place: placeNow() });
}

/** The state the window shows for one it is asked for, a phone's on a step of its own where it is another screen. */
export function takeSettingsStep(next: SettingsWindowState): SettingsWindowState {
  const shown = settingsWindowStore.get(), step = stepNow();
  if (!phoneScreen() || onSettingsAddress()) {
    if (step) write({ depth: step.depth, shows: shownBy(next) });
    return next;
  }
  if (step && (!shown || screenOf(shown) === screenOf(next))) {
    write({ ...step, shows: shownBy(next) });
    return { ...next, step: { depth: step.depth } };
  }
  // A window turned to a phone's width since it opened has no step yet.
  if (shown && !step) write({ depth: 1, shows: shownBy(shown) }, true);
  if (shown) keepPlace();
  const depth = (at?.depth ?? 0) + 1;
  write({ depth, shows: shownBy(next) }, true);
  return { ...next, step: { depth } };
}

/** What the settings show on the step the tab is on, for the product as it opens. */
export function settingsOnStep(): SettingsWindowState | null {
  const step = typeof window === "undefined" || onSettingsAddress() ? null : stepNow();
  return step && stateOf(step);
}

/** Back a step, as the browser's own back; false where the window is on none. */
export function backSettingsStep(): boolean {
  if (!stepNow()) return false;
  if (performance.now() - backAsked < 500) return true;
  backAsked = performance.now();
  window.history.back();
  return true;
}

/** Leaves the steps taken as the window closes on the page it opened over. */
export function leaveSettingsSteps() {
  const step = stepNow();
  if (step) window.history.go(-step.depth);
}

/** Keeps where the screen is as a link closes the window: the way back opens it there. */
export function keepSettingsPlaceForBack() {
  if (settingsWindowStore.get()) keepPlace();
}

/**
 * A section's tab, kept on its step: the way back opens the section at the
 * tab another screen was opened from.
 */
export function useSettingsStepTab<T extends string | null>(name: string, first: T): [T, (next: T) => void] {
  const [tab, setTab] = useState<T>(() => (stepNow()?.tabs?.[name] as T | undefined) ?? first);
  const choose = useCallback((next: T) => {
    const step = stepNow();
    if (step && next) write({ ...step, tabs: { ...step.tabs, [name]: next } });
    setTab(next);
  }, [name]);
  return [tab, choose];
}

/** Has the window follow the tab's way back and forward over its steps; `arrive` shows what the step reached shows, null for the page. */
export function followSettingsSteps(arrive: (state: SettingsWindowState | null) => void): () => void {
  // The step left comes back first where something of the settings waits for the person; what then follows.
  let returned: (() => void) | null = null;
  at = stepNow();
  address = window.location.href;
  const moved = (event: PopStateEvent) => {
    const left = at, reached = stepNow(), samePage = window.location.href === address;
    at = reached;
    address = window.location.href;
    backAsked = -500;
    if (!left && !reached) return;
    // Nothing of the page's moved: the rest of the app hears only of moves between pages.
    if (samePage) event.stopImmediatePropagation();
    if (returned) {
      const then = returned;
      returned = null;
      then();
      return;
    }
    const by = (reached?.depth ?? 0) - (left?.depth ?? 0);
    const dialog = document.querySelector<HTMLElement>("[data-settings-window] > [role='dialog']");
    if (samePage && left && by && dialog && settingsWindowStore.get()) {
      // A sheet or menu open over the screen closes first, as with Escape.
      const sheet = phoneSheetOpen(), over = sheet || layerOpenOver(dialog);
      if (over || settingsChangesLost(reached?.shows.section)) {
        returned = () => {
          const escape = new KeyboardEvent("keydown", { key: "Escape" });
          if (sheet) closeTopSheet(escape);
          else if (over) escapeLayerOver(dialog, escape);
          else void mayLeaveSettings(reached?.shows.section).then((leave) => { if (leave) window.history.go(by); });
        };
        window.history.go(-by);
        return;
      }
    }
    if (reached) arrive(stateOf(reached));
    else arrive(null);
  };
  const routed = (event: Event) => {
    const elsewhere = window.location.href !== address;
    address = window.location.href;
    // A link's step copies the state of the one it leaves (router.ts), and an address put in the place of the settings' own closes them.
    if (stepNow() && (elsewhere && !(event as CustomEvent<RouteMove | undefined>).detail?.replace || !settingsWindowStore.get())) write(null);
    // The window an address opened takes its first step once the page's address stands under it.
    window.queueMicrotask(() => {
      const shown = settingsWindowStore.get();
      if (shown && !stepNow() && phoneScreen() && !onSettingsAddress()) write({ depth: 1, shows: shownBy(shown) }, true);
    });
  };
  // Before the app's own listeners, which hear nothing of a move within the settings.
  window.addEventListener("popstate", moved, true);
  window.addEventListener(ROUTE_CHANGE_EVENT, routed);
  return () => {
    window.removeEventListener("popstate", moved, true);
    window.removeEventListener(ROUTE_CHANGE_EVENT, routed);
  };
}
