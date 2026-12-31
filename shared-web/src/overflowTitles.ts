// Text cut off with an ellipsis shows all of itself in a tooltip on hover, on
// every service's screens, and so does an empty box's hint longer than the box
// (2026-10-16: two servers' addresses cut alike in the switcher, an app's action name cut in a page's menu, with no way to read
// them; what @here does cut in most languages): browsers show none for an
// ellipsis. An element that names itself with its own title
// keeps it; one whose text fits again loses the tooltip it was given. Text an
// editor draws gets none, editable or not (a read-only editor's root is
// `contenteditable="false"`): the editor draws again what it did not write,
// the new text under the pointer asked for the tooltip again, and so on
// without end, so a press never landed (2026-11-13: a database's cut name in
// a page could not be pressed into). Pressed, an editable one shows its whole
// self, so it needs none.
//
// It looks after the pointer's next frame is painted, at the latest element
// the pointer came over: measuring in the pointer's own event made the
// browser work out the whole page's new hover styles there and then
// (2026-11-12: 60–100 ms each time the pointer came into a table of 30 rows
// by 40 properties). A tooltip shows only after the pointer rests, so a frame
// later changes nothing on screen.
//
// The page moving under a resting pointer (a side peek sliding shut from
// under it, a scroll) brings it over other elements with the pointer where
// it last moved: those wait for the pointer to move again, so nothing is
// measured while the page moves (2026-11-14: a side peek sliding shut from
// under the pointer on its "×" had the look work out some 310 elements'
// styles in its slide, 5–6 ms, four closes in six, NAS condition, CPU ×2).
//
// Words a tip or a card of the app's own reads whole as the pointer rests on
// them get no title as well: that tip already shows them whole, and the
// browser's white tip came up beside it (2026-12-07 in Edge: a view tab's cut
// name under its dark tip; a database page's cut property name so too). A
// title given to what holds them goes as
// the pointer reaches them. Words a tip only speaks about — a card value
// under its property's name, a row under what its access means — keep their
// title: it is the one way to read them whole. Each such tip says which words
// it reads (namedByOwnTip): one its element's own code draws marks them
// `data-own-tip`; the cards of members and of mentions name theirs by what
// marks them.

const GIVEN = "data-overflow-title";
const DEPTH = 3;

const ownTips = new Set(["[data-own-tip]"]);
let ownTipped = "[data-own-tip]";

/** Elements matching `selector` show a tip or a card of the app's own, reading their words whole, as the pointer rests on them. */
export function namedByOwnTip(selector: string) {
  if (ownTips.has(selector)) return;
  ownTips.add(selector);
  ownTipped = [...ownTips].join(", ");
}

function cut(element: HTMLElement) {
  const style = getComputedStyle(element);
  if (style.textOverflow === "ellipsis" && element.scrollWidth > element.clientWidth + 1) return true;
  return style.webkitLineClamp !== "none" && style.webkitLineClamp !== "" && element.scrollHeight > element.clientHeight + 1;
}

/** How wide what an empty box says of itself ("Find by name or email") is, as the box draws it: no width of it is the
 * box's own to the browser, so the words are drawn out of sight and measured (a canvas gave a dozen pixels more or less
 * for the same words). */
function hintWidth(box: HTMLInputElement): number {
  const { font, letterSpacing } = getComputedStyle(box), words = document.createElement("span");
  words.textContent = box.placeholder;
  Object.assign(words.style, { position: "fixed", visibility: "hidden", whiteSpace: "pre", font, letterSpacing });
  document.body.append(words);
  const { width } = words.getBoundingClientRect();
  words.remove();
  return width;
}

/** Tells the styles of a box, or of what holds it, how wide what it says of itself is (--said), for one drawn as wide as
 * that; again once its typeface is here. */
export function sayHintWidth(box: HTMLInputElement, holder: HTMLElement = box) {
  const say = () => holder.style.setProperty("--said", `${Math.ceil(hintWidth(box))}px`);
  say();
  void document.fonts?.ready.then(say);
}

/** What an empty box says of itself where the box is narrower than that, as it is in some languages. */
function cutHint(element: HTMLElement): string {
  if (!(element instanceof HTMLInputElement) || !element.placeholder || element.value) return "";
  // From the outer width: whether a box's clientWidth counts its padding isn't alike in every browser.
  const style = getComputedStyle(element), around = [style.paddingLeft, style.paddingRight, style.borderLeftWidth, style.borderRightWidth];
  const room = element.offsetWidth - around.reduce((sum, side) => sum + parseFloat(side), 0);
  return hintWidth(element) > room + 1 ? element.placeholder : "";
}

/** Whether an editor draws the element: inside editable text, or a read-only editor's. */
function editorDrawn(element: HTMLElement) {
  const owner = element.closest<HTMLElement>("[contenteditable]");
  return Boolean(owner && (owner.isContentEditable || owner.classList.contains("ProseMirror")));
}

/** What an element says and doesn't show whole, on one line; null where nothing is cut. */
const cutWords = (element: HTMLElement): string | null =>
  cutHint(element) || (cut(element) ? element.textContent?.replace(/\s+/gu, " ").trim() ?? "" : null);

/** The text cut off where the pointer rests, with the element that cuts it, for a screen whose tips are its own to draw:
 * it asks as the tip is to come, not as the pointer does. Null where nothing is cut, or its words have a tip already. */
export function cutTextAt(target: HTMLElement): { element: HTMLElement; text: string } | null {
  if (editorDrawn(target) || target.closest(ownTipped)) return null;
  let element: HTMLElement | null = target;
  for (let depth = 0; element && depth < DEPTH; depth += 1, element = element.parentElement) {
    const text = cutWords(element);
    if (text !== null) return text ? { element, text } : null;
  }
  return null;
}

function showWhole(target: HTMLElement) {
  if (editorDrawn(target)) return;
  if (target.closest(ownTipped)) {
    // A title given to what holds it, the pointer having been over the rest of it, goes.
    for (let element: HTMLElement | null = target, depth = 0; element && depth < DEPTH; depth += 1, element = element.parentElement) {
      if (element.hasAttribute(GIVEN)) { element.removeAttribute("title"); element.removeAttribute(GIVEN); }
    }
    return;
  }
  let element: HTMLElement | null = target;
  for (let depth = 0; element && depth < DEPTH; depth += 1, element = element.parentElement) {
    const given = element.hasAttribute(GIVEN);
    if (element.hasAttribute("title") && !given) return;
    const text = cutWords(element);
    if (text === null) {
      if (given) { element.removeAttribute("title"); element.removeAttribute(GIVEN); }
      continue;
    }
    if (text && element.getAttribute("title") !== text) {
      element.setAttribute("title", text);
      element.setAttribute(GIVEN, "");
    }
    return;
  }
}

/** Runs once the next frame is painted: a task set from the frame's own start comes after it. */
const afterNextPaint = (run: () => void) => void requestAnimationFrame(() => setTimeout(run));

let latest: HTMLElement | null = null;
let looking = false;

function lookAfterPaint(target: EventTarget | null) {
  latest = target instanceof HTMLElement ? target : null;
  if (looking || !latest) return;
  looking = true;
  afterNextPaint(() => {
    looking = false;
    const target = latest;
    latest = null;
    if (target?.isConnected) showWhole(target);
  });
}

// Where the pointer last moved to, and whether the page moved under it since.
let pointerX = Number.NaN, pointerY = Number.NaN;
let pageMoved = false;

// A finger has no hover for a tooltip to show on: its press looks at
// nothing, so a touch on a phone or a tablet runs none of this (2026-11-14 on
// a Galaxy A90: each press came over its target and looked after its paint).
function cameOver(event: PointerEvent) {
  if (event.pointerType === "touch") return;
  pageMoved = event.clientX === pointerX && event.clientY === pointerY;
  // What a look on its way was for has moved from under the pointer.
  if (pageMoved) latest = null;
  else lookAfterPaint(event.target);
}

function pointerMoved(event: PointerEvent) {
  if (event.pointerType === "touch") return;
  pointerX = event.clientX; pointerY = event.clientY;
  if (!pageMoved) return;
  pageMoved = false;
  lookAfterPaint(event.target);
}

let watching = false;

/** Gives cut-off text a tooltip of its whole, everywhere in the app. */
export function watchOverflowTitles() {
  if (watching || typeof document === "undefined") return;
  watching = true;
  document.addEventListener("pointerover", cameOver, { capture: true, passive: true });
  document.addEventListener("pointermove", pointerMoved, { capture: true, passive: true });
}
