import { focusOpener, layersOpened } from "./overlayLayer";
import { focusMovedSince, giveBackAsked } from "./focusMovedByPerson";
import { focusAsByKeys } from "./lastPress";
import { holdForChosenRow } from "./chosenItemFocus";
import { isTextField } from "./menuKeyboard";

/**
 * The focus given back as a window, menu or question closes, by the twenty-one
 * closings that give it themselves rather than through their layer
 * (overlayLayer's restoreFocus): the inbox's phone sheet, a comment's card,
 * the move picker, a reply's "delete?" question, a database's filter pill and
 * advanced filter window, a property's type-change card, the "+" line menu,
 * a phone's drawer, the sign-out question, a files cell's add window, the
 * reaction picker, ⌘N's menu, a picture's alt text window, a table's "+" and
 * a row page's "+ 속성 추가" put away, a column menu's icon window, a table cell's
 * editor left by Tab (to the cell beside), a template's "기본으로 설정"
 * question answered (to its row's "⋯"), an account's password removed (to
 * the row's other button, its own gone with the password) and the question of
 * who one is as a service's workspace is handed on (to the button it asked by).
 *
 * Each site keeps where the focus goes and when it may — judged site by site
 * (the comment beside each call) — and passes
 * how it gives it as it always has: once the closing is painted (the next
 * frame), the page kept where it is or not, the keyboard's ring as said or
 * as the browser judges, or a caret put back by the place's own focus (an
 * editor's selection, a field's end). Only a place still in the page takes it.
 *
 * Where a window or menu opened right as the closing one went keeps the
 * focus — Escape and ⌘⇧O at once, the share window keeping it and a letter
 * typed next going into its field (the move picker, the reaction picker, a
 * reply's "delete?" question, a filter pill, a picture's alt text window,
 * the "+" line menu and a files cell's add window) — the site says so (`unlessOpened`), and
 * a window or menu opened before the frame comes keeps it (overlayLayer's
 * count of layers opened, as focusOpenerAfterPaint; 2026-11-25, a row's menu).
 * A focus the person moved on before the frame came, by a key or a press,
 * stays where they put it (focusMovedByPerson.ts).
 */
type Place = HTMLElement | null | undefined;

export type FocusGiveBack = {
  /** Where: the element, or one read once the frame comes. */
  to?: Place | (() => Place);
  /** How, where the place gives its own focus: an editor's (its caret where it was), a field's at its end. */
  give?: () => void;
  /** Whether it is still given once the frame comes (the focus left on nothing, the editor still there…). */
  when?: () => boolean;
  /** The page stays where it is (focus's preventScroll). */
  keepScroll?: boolean;
  /** The keyboard's ring on it, read once the frame comes: given as by the keys (lastPress's focusAsByKeys), a press though
   *  it came last, or not (focus's focusVisible); unsaid, the browser judges. */
  ring?: () => boolean;
  /** Not given if a window or menu opened meanwhile: that one has the focus now. */
  unlessOpened?: boolean;
};

/** Gives the focus back a frame on, as `back` says; returns what cancels it before then. */
export function giveFocusBack(back: FocusGiveBack): () => void {
  const opened = layersOpened(), asked = giveBackAsked();
  const frame = window.requestAnimationFrame(() => {
    if (back.unlessOpened && layersOpened() !== opened) return;
    if (back.when && !back.when()) return;
    const place = back.give ? null : typeof back.to === "function" ? back.to() : back.to;
    if (focusMovedSince(asked, place)) return;
    if (back.give) { back.give(); return; }
    if (!place?.isConnected) return;
    holdForChosenRow(place);
    const options: FocusOptions & { focusVisible?: boolean } = {};
    if (back.keepScroll) options.preventScroll = true;
    const ring = back.ring?.();
    if (ring) { focusAsByKeys(place, options); return; }
    if (ring === false) options.focusVisible = false;
    place.focus(options);
  });
  return () => window.cancelAnimationFrame(frame);
}

const writtenIn = (element: Element | null) => isTextField(element) || element instanceof HTMLElement && element.isContentEditable;

/**
 * focusOpener once the closing is painted, by the same rules: not where
 * another window or menu opened meanwhile, which has the focus now
 * (2026-11-25: a row's menu closed by Escape gave its title cell the focus
 * after a right press at once had opened the next menu, and that menu's
 * Escape went to the cell, the menu staying open), nor where the person moved
 * it on since, nor where `when` says no then, nor from a field to write in the
 * menu's line opened, which took the focus as the menu went: a row's "이름
 * 바꾸기" from ⌘/ is no layer, and with the focus back on the row the name
 * typed went nowhere, Delete taking the row. Returns what cancels it.
 */
export function focusOpenerAfterPaint(control: Place, options?: FocusOptions, when?: () => boolean): () => void {
  const opened = layersOpened(), asked = giveBackAsked(), before = document.activeElement;
  const frame = window.requestAnimationFrame(() => {
    const now = document.activeElement;
    if (now !== before && now !== control && writtenIn(now)) return;
    if (layersOpened() === opened && when?.() !== false && !focusMovedSince(asked, control)) focusOpener(control, options);
  });
  return () => window.cancelAnimationFrame(frame);
}
