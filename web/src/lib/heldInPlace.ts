import { announce } from "react-aria/private/live-announcer/LiveAnnouncer";
import { flushSync } from "react-dom";
import { imeComposing } from "./fieldKeyBoundary";
import { standInPlace } from "./heldFocus";
import { KEYBOARD_SHORTCUTS, matchesKeyboardShortcut } from "./keyboardShortcuts";
import { dropTypedPageTitle, showTypedPageTitle } from "./pageNames";
import { dropHeldTyping, dropHeldUnasked, endHeldComposition, heldTyping, letGoHeldWords, pageTitleFocusAsked, waitForHeldComposition } from "./pageTitleFocus";
import { playHeldTypingNow } from "./heldTypingPlayback";
import { spellingMarked } from "./spellingSwitch";
import { takeWordsPutIn } from "./tiptapDomSelection";

// How long nothing is typed before the title takes over by itself, and how long after a key the pointer moving counts as
// a hand off the keys; with a syllable still being made, which would end there as it stands.
const RESTS_MS = 3000, HAND_MS = 300, HALF_MADE_RESTS_MS = 15_000, HALF_MADE_HAND_MS = 1000;
// How many frames a title is missed before it counts as gone: a row may be drawn anew in one.
const GONE_FRAMES = 3;

// What an input method may be making: a letter of these scripts, or what is typed among them — a digit, a space, the
// marks a sentence takes.
const COMPOSED = /^[\p{Script=Hangul}\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Bopomofo}\p{N}\s.,!?…'"’”·()\-–—~]$/u;

// The hold given on: its title takes the focus now.
let given = 0;
let stopKeeping: (() => void) | null = null, giveNow: (() => void) | null = null;
// Another field is asked for: what is typed in the place of one stays that one's.
let passOn: ((next: HTMLElement | null, names?: Names) => void) | null = null;

/** What is told the words typed in a title's place as they are: the page it names, or its field's owner. */
type Names = string | ((words: string) => void);
// The page named by what is typed in its title's place.
let namedHere: string | null = null;

/** Whether the page's name being typed is what is held for its own title, which it goes into as typing: no name from
 * elsewhere for the title to follow (usePageTitleSave.ts). */
export function namedByHeld(pageId: string) { return namedHere === pageId; }

/** What a title does with words typed in its place, whoever asked the caret there. */
type HeldWordsOwner = {
  /** What is told them, whatever the asker names. */
  names?: Names;
  /**
   * Told, they are the title's own typing, its Undo's step too: they stay, and the caret goes after what it shows by then.
   * Taken back to be typed again, a database's name went from the path for a frame, and went over one given it elsewhere
   * since.
   */
  stay?: true;
  /** They begin to be typed: what keeps them on this device meanwhile. */
  begin?(): void;
  /** The title is gone from the screen with them not in it: they are saved as its last typing. */
  left?(words: string): void;
};
const owners = new WeakMap<Element, HeldWordsOwner>();
/** Says what is done with words typed in this title's place. */
export function ownsHeldWords(title: Element, owner: HeldWordsOwner) { owners.set(title, { ...owners.get(title), ...owner }); }
let rowTitleLeft: (() => boolean) | null = null;
/** What saves a row's title held in its place, once that is gone from the screen, from where it is kept (heldRowTitleKept.ts); says whether it did. */
export function saveLeftRowTitleBy(save: () => boolean) { rowTitleLeft = save; }

/** What stands behind an element: the nearest color that lets nothing through. */
function groundOf(element: Element) {
  for (let at: Element | null = element; at; at = at.parentElement) {
    const color = getComputedStyle(at).backgroundColor, clear = /(?:,|\/)\s*([\d.]+)\)$/u.exec(color.startsWith("rgb(") ? "" : color)?.[1];
    if (color && color !== "transparent" && (clear === undefined || Number(clear) >= 1)) return color;
  }
  return "Canvas";
}

const LOOKS = ["fontFamily", "fontSize", "fontWeight", "fontStyle", "fontFeatureSettings", "lineHeight", "letterSpacing", "color", "caretColor", "textAlign", "direction",
  "paddingTop", "paddingRight", "paddingBottom", "paddingLeft"] as const;

type Over = { title: HTMLElement; ground: string };
/** Whether an element is written in, asleep (sleepingFields.ts) or not, and has nothing in it yet. */
const empty = (title: HTMLElement | null) => title !== null && (title instanceof HTMLInputElement || title instanceof HTMLTextAreaElement ? !title.value
  : (title.isContentEditable || title.getAttribute("role") === "textbox") && !title.textContent?.trim());

/**
 * Whether a field is no name but a value or a comment, which takes the caret as it opens. Tab goes on from one value to
 * the next, and a window's key is pressed over a reply: held on in their place, what was typed for the one went into the
 * next value, the window's own field or nowhere — Korean, Japanese, Chinese, digits and marks alone, what is dictated.
 */
const takesItsTyping = (title: HTMLElement | null) => Boolean(title?.closest("[data-row-property-value], [data-comment-field]"));

/** Draws the field over the title, as the title draws its own words; out of sight while there is no title to be over. */
function drawOver(field: HTMLTextAreaElement, title: HTMLElement | null, over: Over | null): Over | null {
  const at = title?.getBoundingClientRect();
  if (!title || !at || at.width === 0) {
    field.style.opacity = "0";
    return null;
  }
  if (over?.title !== title) {
    // A table's cell is drawn open meanwhile, as its editor is (chosenCellComposition.ts).
    over?.title.removeAttribute("data-field-held");
    title.setAttribute("data-field-held", "");
    over = { title, ground: groundOf(title) };
    title.scrollIntoView({ block: "nearest", inline: "nearest" });
    const looks = getComputedStyle(title);
    for (const look of LOOKS) field.style[look] = looks[look];
    // Words a title keeps to one line stay on one here: past its end, still as wide as it was, they turned to a second below it.
    Object.assign(field.style, { boxSizing: "border-box", margin: "0", border: "0", outline: "none", resize: "none", overflow: "hidden", whiteSpace: looks.whiteSpace === "nowrap" ? "pre" : "pre-wrap",
      overflowWrap: "break-word", opacity: "1", zIndex: "2147483000" });
    field.spellcheck = spellingMarked();
    field.removeAttribute("aria-hidden");
    field.setAttribute("aria-label", title.getAttribute("aria-label") ?? "");
  }
  Object.assign(field.style, { left: `${at.left}px`, top: `${at.top}px`, width: `${at.width}px`, minHeight: `${at.height}px`,
    // With nothing typed yet the title's own faint words show through it.
    background: field.value ? over.ground : "transparent" });
  if (field.style.whiteSpace !== "pre" && field.scrollHeight > field.clientHeight + 1) field.style.height = `${field.scrollHeight}px`;
  return over;
}

/**
 * A new row's or page's title can take the caret, and what was typed for it goes in: but what holds the typing keeps the
 * focus while it is typed in, drawn over the title as the title is, so nothing moves under an input method. A browser on
 * a Mac tells it of a focus that moved a moment late, and what it was composing by then is dropped there while the page
 * still shows it: the next key took its place, and the first letter was gone (2026-12-27: "바로" typed right after "새
 * 페이지" read "ㅏ로"). Nothing says whether an input method is on before it has made a letter, so it is so for everyone,
 * and the title takes over where no letter of one can be under way: as a letter or a mark is typed that none makes, before
 * it goes in; at what is no typing (Enter, Tab, Escape, an arrow, a shortcut, a paste); as the pointer moves or presses,
 * the focus or the window goes elsewhere, or the page goes or is hidden; and once nothing was typed for a while. What
 * is typed meanwhile is told to `names`: a page's ID, the page named by it as its title's own typing names it. Says whether it is waited for; then is called
 * when it is over. Where nothing is held, or the title has words already (its template's), a syllable being made is
 * waited for alone.
 *
 * A title gone from the screen meanwhile, by the way back or whatever took it, takes nothing, and what was typed for it
 * is its name still (2026-12-28: a new page's Korean name, left within three seconds of its last key, was lost): it is
 * saved as the title's own typing is — a page's as its title goes (usePageTitleSave.ts), a row's from where it is
 * kept (heldRowTitleKept.ts), another's by its field (ownsHeldWords).
 */
export function waitForHeldToRest(title: () => HTMLElement | null, then: () => void, namesGiven?: Names): boolean {
  passOn?.(title(), namesGiven);
  const own = heldTyping(), field = own?.field;
  if (!own || !field || given === own.hold || document.activeElement !== field || !empty(title()) || takesItsTyping(title())) return waitForHeldComposition(then);
  stopKeeping?.();
  const owner = owners.get(title()!), names = owner?.names ?? namesGiven;
  let last = performance.now(), frame = 0, gone = 0, shown = false, over: Over | null = null;
  const still = () => { const held = heldTyping(); return held?.hold === own.hold ? held : null; };
  const give = (now: boolean) => {
    stop();
    if (!still()) return;
    const titleGone = over && !over.title.isConnected;
    given = own.hold;
    if (now) endHeldComposition();
    // Its field's owner has the words already: a title drawn anew shows them.
    if (titleGone && shown && typeof names === "function") { dropHeldTyping(); then(); return; }
    const stay = shown && owner?.stay && letGoHeldWords();
    // The title itself may read the page's name: it is typed into as it was, and names the page again in this same step.
    if (shown && names && !stay) flushSync(() => { if (typeof names === "function") names(""); else dropTypedPageTitle(names); });
    namedHere = null;
    then();
    if (now) playHeldTypingNow();
    // A title drawn anew in its place has it by now, or is asked for still.
    if (!titleGone || !still() || typeof names === "string" && pageTitleFocusAsked(names)) { dropHeldUnasked(); return; }
    saveLeft();
    dropHeldTyping();
  };
  // Its title takes them no more: they are saved as its last typing, by its own field while that is on the screen, which
  // shows them so; a row's once it is gone, from where it is kept. Says whether they were.
  const saveLeft = () => {
    const words = field.value.split("\n")[0], title = over?.title, left = (title && owners.get(title) || owner)?.left;
    if (!words) return false;
    if (left && title?.isConnected) { left(words); return true; }
    if (rowTitleLeft?.()) return true;
    left?.(words);
    return Boolean(left);
  };
  // As give(true), for what comes next where the title can't take them any more: they are no typing of that. Shown where
  // its page is named, they may be in the title already, which is drawn no sooner than this step is over: they are saved
  // so, the caret after them, as typed in it again they stood there twice.
  const giveWhole = () => {
    if (shown && typeof names === "string" && still()?.keys === 0 && saveLeft()) {
      stop();
      given = own.hold;
      namedHere = null;
      dropTypedPageTitle(names);
      endHeldComposition();
      dropHeldTyping();
      then();
      return;
    }
    give(true);
    if (still() && saveLeft()) dropHeldTyping(); else takeWordsPutIn();
  };
  // The focus goes on from its title, which is on the screen still: it has its words first, and nothing of it where none
  // were typed.
  const leave = () => {
    if (names || field.value || still()?.keys !== 0) { giveWhole(); return; }
    stop();
    endHeldComposition();
    dropHeldTyping();
  };
  const look = () => {
    const held = still();
    // What is no typing goes in its turn, a frame between what it sets off and the next (playHeldTyping).
    if (!held || held.keys > 0 || field.value.includes("\n")) { give(false); return; }
    if (performance.now() - last >= (held.composing ? HALF_MADE_RESTS_MS : RESTS_MS)) { give(true); return; }
    // Its page shut or its row gone, nothing more is waited for.
    const drawn = drawOver(field, title(), over);
    gone = over && !drawn?.title.isConnected ? gone + 1 : 0;
    if (gone > GONE_FRAMES) { give(true); return; }
    if (!over && drawn) announce(drawn.title.getAttribute("aria-label") ?? "", "polite");
    if (drawn && drawn.title !== over?.title) standInPlace({ of: drawn.title, held: field, give: giveWhole });
    over = drawn ?? over;
    frame = window.requestAnimationFrame(look);
  };
  const typed = () => {
    last = performance.now();
    if (!names || !still()) return;
    shown = true;
    // Its words are those before an Enter, which goes to the field in its turn.
    if (typeof names === "function") { names(field.value.split("\n", 1)[0]); return; }
    namedHere = names;
    showTypedPageTitle(names, field.value, "");
  };
  // Before anything of the page's hears the key: it goes on where the focus is by then.
  const pressed = (key: KeyboardEvent) => {
    if (imeComposing(key)) { last = performance.now(); return; }
    const chord = key.metaKey || key.ctrlKey || key.altKey;
    if (chord ? !field.value && !still()?.keys && KEYBOARD_SHORTCUTS.some(({ id, scope }) => scope !== "editor" && matchesKeyboardShortcut(id, key))
      : Array.from(key.key).length === 1 && !COMPOSED.test(key.key)) give(true);
  };
  const moved = (pointer: PointerEvent) => {
    if ((pointer.movementX || pointer.movementY) && performance.now() - last >= (still()?.composing ? HALF_MADE_HAND_MS : HAND_MS)) give(true);
  };
  const went = (focus: FocusEvent) => {
    const to = focus.target;
    if (to === field || !(to instanceof HTMLElement)) return;
    if (to === (over?.title ?? title())) give(true); else leave();
    if (to.isConnected) to.focus({ preventScroll: true });
  };
  const leaving = () => give(true);
  const passing = (next: HTMLElement | null, page?: Names) => {
    if (next && next !== (over?.title ?? title()) && !(page && (page === names || page === namesGiven))) leave();
  };
  // An owner told the words has them as the page goes: taken back to be typed again, they could go without them.
  const going = () => { if (typeof names !== "function") give(true); };
  // A phone's other app says no more than this; heard at the window, ahead of what saves the title then (typedWrites.ts).
  // A syllable its input method has not ended yet goes on here once the page shows again, rather than there and here.
  const hidden = () => { if (document.hidden && !still()?.composing) give(true); };
  const stop = () => {
    window.cancelAnimationFrame(frame);
    standInPlace(null);
    over?.title.removeAttribute("data-field-held");
    field.removeEventListener("input", typed);
    field.removeEventListener("compositionend", typed);
    window.removeEventListener("keydown", pressed, true);
    window.removeEventListener("pointermove", moved, true);
    document.removeEventListener("focusin", went, true);
    window.removeEventListener("blur", leaving);
    window.removeEventListener("pagehide", going, true);
    window.removeEventListener("visibilitychange", hidden, true);
    if (stopKeeping === stop) stopKeeping = giveNow = passOn = null;
  };
  field.addEventListener("input", typed);
  field.addEventListener("compositionend", typed);
  window.addEventListener("keydown", pressed, true);
  window.addEventListener("pointermove", moved, { capture: true, passive: true });
  document.addEventListener("focusin", went, true);
  window.addEventListener("blur", leaving);
  window.addEventListener("pagehide", going, true);
  window.addEventListener("visibilitychange", hidden, true);
  stopKeeping = stop;
  giveNow = leaving;
  passOn = passing;
  standInPlace({ of: title()!, held: field, give: giveWhole });
  owner?.begin?.();
  // Typed before its title was there.
  if (field.value) typed();
  look();
  return true;
}

/** Calls then now, or once what is held for this title rests (waitForHeldToRest). */
export function onceHeldRests(title: () => HTMLElement | null, then: () => void, names?: Names) {
  if (!waitForHeldToRest(title, then, names)) then();
}

/** Whether what is held is kept in its title's place now. */
export function heldKeptInPlace() { return stopKeeping !== null; }

/** What is held in its title's place goes in now, before a press goes on (pressBehindHeldTyping.ts). */
export function giveHeldInPlace() { giveNow?.(); }
