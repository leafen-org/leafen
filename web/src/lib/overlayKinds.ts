import type { RefObject } from "react";
import type { OverlayLayerOptions } from "./overlayLayer";
import { holdPageUnder } from "./pageHoverShield";
import { holdPageUnderWindow } from "./pageScrollHold";
import { phoneScreen } from "./screenKind";

/**
 * The kinds of floating layer, named as WAI-ARIA and React Aria name the pattern, each with the options every window
 * of it takes (useOverlayLayer's `kind`). A site names its kind and passes only its own handlers (`onEscape`,
 * `onOutsidePress`…), its parts (`inside`, `modalOwned`, `returnFocusRef`) and the exceptions allowed it
 * (scripts/check-overlay-kinds.mjs); an option it passes itself wins over its kind's.
 *
 * - dialog — a modal window (aria-modal; React Aria Modal + Dialog): the page inert, Tab kept inside, Escape closes,
 *   the focus enters at its first control and goes back to its opener.
 * - alertdialog — a question asked before an action (React Aria AlertDialog): as a dialog, the focus on its answer.
 * - menu — a button's menu (menu button; React Aria MenuTrigger + Popover + Menu): the page under it shielded
 *   (pointer, press and wheel), a press beside it only closes it, Escape closes, the focus back to its button.
 * - submenu — a list beside a menu's row (React Aria SubmenuTrigger): as a menu, a press beside both closing both.
 * - picker — a listbox popover or a small window with a field (React Aria ComboBox / Select popover, Popover +
 *   Dialog): as a menu, its field taking the keys.
 * - popover — a database bar's window (React Aria Popover isNonModal): no shield, a press beside closes it and does
 *   its own work, the focus back to its pill or button; the page under it held still.
 * - caret-menu — a list at the text's caret ("/", "@", "+", "[[", ":"; React Aria useComboBox, the editor its
 *   input): the focus stays at the caret, a press beside closes it and goes on, the wheel over the page is held and
 *   the blocks' handles stay away (":" lets them come — `handlesUnder`).
 * - card — a non-modal card by the text (a comment's, a discussion's; React Aria Popover isNonModal): a press beside
 *   closes it and goes on.
 * - side-peek — a panel beside the page (a side peek, a docked panel): a press beside does its work, then closes it.
 * - panel — a non-modal panel only Escape or its own controls close (the trash, the inbox over the page); the focus
 *   goes back to what opened it, ringed after Escape.
 * - hovercard — a card shown while the pointer rests on a mention: Escape goes on to what is under it.
 * - tooltip — a hover tip (React Aria Tooltip): takes no key or press.
 * - toolbar — the text selection's toolbar (React Aria Toolbar): follows the chosen text, Escape is the text's, the
 *   blocks' handles stay away while it shows — over words of more than one block they come (`handlesUnder`) —, and
 *   Tab in the text (an indent) takes it away.
 * - inner — part of a layer that holds it (a list beside a menu's row its holder closes), with no close of its own.
 */
export type OverlayKind = "dialog" | "alertdialog" | "menu" | "submenu" | "picker" | "popover" | "caret-menu" | "card"
  | "side-peek" | "panel" | "hovercard" | "tooltip" | "toolbar" | "inner";

type KindOptions = Partial<Omit<OverlayLayerOptions, "ref" | "kind">>;

/**
 * What search's two keys, ⌘K and ⌘P, do pressed over a layer (searchKeyOverLayers.ts):
 * - "over" — search opens over it; the layer stays, and has the focus again as search closes.
 * - "p-over" — so for ⌘P; ⌘K does nothing.
 * - "closes" — the layer closes and search opens over the page.
 * - "none" — neither does anything, the layer and the focus as they were.
 */
export type SearchKeys = "over" | "p-over" | "closes" | "none";

const KINDS: Record<OverlayKind, KindOptions> = {
  dialog: { modal: true, searchKeys: "over" },
  alertdialog: { modal: true, searchKeys: "over" },
  menu: { floats: true, restoreFocus: true, searchKeys: "over" },
  submenu: { floats: true, restoreFocus: true, closesHost: true, searchKeys: "over" },
  picker: { floats: true, restoreFocus: true, searchKeys: "over" },
  popover: { pressGoesOn: true, restoreFocus: true, searchKeys: "over" },
  "caret-menu": { pressGoesOn: true, searchKeys: "closes" },
  card: { pressGoesOn: true, searchKeys: "over" },
  "side-peek": { pressGoesOn: true, closesAfterClick: true, restoreFocus: false, searchKeys: "over" },
  panel: { restoreFocus: true, searchKeys: "over" },
  hovercard: { floats: true, escapeGoesOn: true, searchKeys: "over" },
  tooltip: { passive: true, searchKeys: "over" },
  toolbar: { followsText: true, floats: true, restoreFocus: true, searchKeys: "over" },
  inner: { floats: true, searchKeys: "over" },
};

/** Exceptions a site may pass to its kind's ways, each allowed it in scripts/check-overlay-kinds.mjs. */
export type KindExceptions = {
  /** A menu at the caret, or the selection's toolbar, under which the blocks' handles still come to the pointer
   *  (":"'s emoji menu; the toolbar over words chosen across blocks). */
  handlesUnder?: boolean;
  /** Closed by a press beside it, it gives the focus back ringed, as after a key (the export window). */
  ringsAfterPress?: boolean;
  /** Closed by a press on its shade (its `modalOwned` part a press beside it lands on), it leaves the focus on the
   *  page, nothing focused, where its kind gives it back (the inbox lying over the page; the trash gives it back). */
  shadeLeavesPage?: boolean;
  /** What ⌘K and ⌘P do over it, where not its kind's: a window that keeps ⌘K (the settings, the share window, a move's
   *  places, a date's editor), one that keeps both (the version history, a sidebar row's or a database row's menu), a
   *  menu that closes for search (a block's). */
  searchKeys?: SearchKeys;
};

/**
 * What a layer's kind holds of the page under it while it is drawn (pageHoverShield.ts); returns the release. A database
 * bar's window, with no shield, holds the page it opens over still, so it stays by the pill or button it hangs from
 * (pageScrollHold.ts).
 */
export function holdUnderKind(layer: RefObject<HTMLElement | null>,
  options: Pick<OverlayLayerOptions, "kind" | "handlesUnder" | "inside">): (() => void) | undefined {
  if (options.kind === "caret-menu" && !phoneScreen()) return holdPageUnder(layer, { wheel: true, handles: options.handlesUnder !== true });
  if (options.kind === "toolbar" && !phoneScreen()) return holdPageUnder(layer, { wheel: false, handles: options.handlesUnder !== true });
  if (options.kind === "popover" && !phoneScreen()) return holdPageUnderWindow(layer, [layer.current, ...(options.inside?.() ?? [])]);
  return undefined;
}

// A layer closed with its ring asked for (ringsAfterPress) hands it to the one closing with it that gives the focus
// back: the export window opened from the page's "⋯" menu, which stays open under it and gives "⋯" back as it goes.
let ringHandedAt = 0;
/** A layer asking for its ring after a press closes (useOverlayLayer). */
export function handRingOn() { ringHandedAt = Date.now(); }
/** Whether a layer that closed a moment ago asked for its ring after a press; taken once. */
export function takeHandedRing() {
  const handed = Date.now() - ringHandedAt < 1000;
  ringHandedAt = 0;
  return handed;
}

/** A layer's options with its kind's under them: what the site passes itself wins. */
export function withKind<T extends { kind?: OverlayKind }>(options: T): T {
  return options.kind ? { ...KINDS[options.kind], ...options } : options;
}
