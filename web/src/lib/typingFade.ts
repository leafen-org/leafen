import { touchScreen } from "@/lib/screenKind";
import { followedEditorParts } from "@/components/editor/blockHolderMarks";
import { afterNextPaint } from "./afterPress";
import { blockChosenIn } from "./chosenBlockFrames";
import { fieldEnter } from "./fieldKeyBoundary";

// A key pressed while writing a page's title or text puts the page's chrome
// away until the mouse moves, so the words are all there is while writing:
// its top bar fades out over 0.7s and its block handles go, and they come back as the
// mouse moves — not as the page scrolls under a still one. Keys in a menu or
// a dialog (a row's page opened over the page aside) leave them, and so does a touch screen, with no mouse to bring
// them back. The document carries it as `data-typing`: "true" on a page,
// "title" on a full-page database, whose bar stays. The parts it puts away
// carry it themselves for their styles (fadesWhileTyping).

// A row page's title is a page's title too (2026-11-05: its row of
// "아이콘 추가 · 커버 추가 · 댓글 추가" stayed under a still pointer while one wrote).
// So is a comment's box (CommentRichField), wherever it sits: the bar goes at
// a key in the page's comment box under its title, in a new comment's card
// beside chosen text and in the reply box of the discussions panel.
const COMMENT_FIELD = "[data-comment-field]";
const WRITING = `[data-native-editor-content], [data-page-header-root] h1, [data-row-page-title], ${COMMENT_FIELD}`;
// The page's own text, in the app's main area.
const PAGE_TEXT = "[data-app-main] [data-native-editor-content]";

// With blocks chosen nothing holds the focus, and a press in the page's
// margin leaves it on the page's area: keys there are the page's too (↓ with
// a block chosen or after a margin press, ⌘Z after a block's deletion from
// its menu).
function writing(target: Element) {
  return !!target.closest(WRITING) || (target === document.body || target.matches("[data-app-main]"))
    && !!document.querySelector(PAGE_TEXT);
}

// Only where a key writes: on a locked page, or one only read, the bar stays
// while keys are pressed in its text, as they write nothing. With blocks
// chosen, the page's own text says whether it is written.
function writable(target: Element) {
  if (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement) return !target.readOnly && !target.disabled;
  if (target instanceof HTMLElement && target.isContentEditable) return true;
  return (target === document.body || target.matches("[data-app-main]"))
    && document.querySelector(PAGE_TEXT)?.getAttribute("contenteditable") === "true";
}

// A key that is only a modifier, which writes nothing by itself.
const MODIFIERS = new Set(["Shift", "Control", "Alt", "Meta"]);
// Keys that, with nothing holding the focus, only move the page.
const PAGE_MOVES = new Set(["Home", "End", "PageUp", "PageDown"]);

// A key that writes or takes away text where the focus is, with no ⌘, Ctrl or Option.
function writesWithoutModifier(event: KeyboardEvent) {
  return !event.metaKey && !event.ctrlKey && !event.altKey
    && (event.key.length === 1 || fieldEnter(event) || event.key === "Backspace" || event.key === "Delete");
}

// A press on a block's own frame, which holds no text (a picture, its size
// handles), chooses that block away from the text: keys with nothing holding
// the focus then write nothing, and the bar stays through Delete on it, ⌘Z
// after that, or a letter after a handle's drag. ↑ or ↓ moves the page's
// choice as a key in its text does and puts the bar away. A block chosen by a
// key in the text (Escape) stays the text's, its Delete putting the bar away.
// A database in the page is left out: ⌘Z after a card's drag in one puts the
// bar away.
const FRAME = "[data-native-editor-content] figure";
const CHOICE_KEYS = new Set(["ArrowUp", "ArrowDown"]);
const LAYERS = '[role="dialog"], [role="menu"], [role="listbox"]';
// A full-page database in the app's main area: its page's own frame is marked.
const DATABASE_PAGE = '[data-app-main] [data-database-page="true"]';
let pressedOnFrame = false;

// Whether the page's own text holds a chosen block (EditorBlockSelection),
// as its choice marks them (lib/chosenBlockFrames).
const blockChosen = () => blockChosenIn(PAGE_TEXT);

/**
 * Whether an element matching `selector` that `shown` passes stands in the
 * document. In the page's own editor only the parts its marks follow are
 * looked at (blockHolderMarks — every window, menu and list drawn in it; a
 * page's own frame marks stand outside it): looked for through all of it, a
 * page of 30,000 lines was gone through whole at a key with nothing holding
 * the focus, some 10 ms each look at CPU ×2. The rest of the document is
 * looked through as before.
 */
function shownInDocument(selector: string, shown: (element: Element) => boolean = () => true) {
  const editor = document.querySelector(PAGE_TEXT)?.closest("[data-editor-root]");
  const parts = editor && followedEditorParts(editor);
  if (!editor || !parts) return [...document.querySelectorAll(selector)].some(shown);
  for (const part of parts) if (part.isConnected && editor.contains(part) && part.matches(selector) && shown(part)) return true;
  if (editor.matches(selector) && shown(editor)) return true;
  for (let inside: Element = editor, around = editor.parentElement; around; inside = around, around = around.parentElement) {
    if (around.matches(selector) && shown(around)) return true;
    for (const beside of around.children) {
      if (beside === inside) continue;
      if (beside.matches(selector) && shown(beside)) return true;
      for (const found of beside.querySelectorAll(selector)) if (shown(found)) return true;
    }
  }
  return false;
}
const drawn = (element: Element) => element.getClientRects().length > 0;

let watching = false;
// Set as the browser goes back or forward, cleared by the next key or press.
let traversed = false;

// A block's row (EditorBlocks): its handles and "💬+" show only for the row
// the pointer is on or beside, so a key puts away only theirs, each row
// marked `data-typing-pointed` (EditorBlockHandles). The document's own flag
// on every row's handles restyled all of a long page's at the first key
// after a move (2026-11-14: 600 blocks, about 60 ms at CPU ×2).
const POINTED_ROW = '[role="group"][data-type]';
// What the pointer is on, the row it is beside in the page's room
// (useBlockHoverReach), and the rows marked.
let pointedAt: Element | null = null;
let besideRow: Element | null = null;
const marked = new Set<Element>();

// The parts a key puts away — the top bar, a row page's bar, the page's
// "아이콘 추가 …" row, a tip, a simple table's grips and "+" bars, a synced
// block's bar — each carry the document's flag as their own `data-typing`,
// which their styles ask of them alone. Asked of the document's root, as an
// element around them, the browser went through every element of the page
// for them at each change of it: some 28 ms of the first key after a move in
// a page of 30,000 lines, and of the move after it, at CPU ×2. A part takes
// the flag as it is drawn (fadesWhileTyping). The body's own children take it
// too, as they come there (watchTypingFade): every tip is drawn as one. Asked
// of the element itself, the flag costs only that element when it changes.
const fadingParts = new Set<Element>();

function markPart(part: Element, typing: string | undefined) {
  if (typing === undefined) part.removeAttribute("data-typing");
  else if (part.getAttribute("data-typing") !== typing) part.setAttribute("data-typing", typing);
}

function markParts() {
  const typing = document.documentElement.dataset.typing;
  for (const part of fadingParts) markPart(part, typing);
  for (const child of document.body.children) markPart(child, typing);
}

/**
 * A part the keys put away while someone writes, as a ref: it carries the
 * document's flag from now on, till its element goes.
 */
export function fadesWhileTyping(part: Element | null) {
  if (!part) return undefined;
  fadingParts.add(part);
  markPart(part, document.documentElement.dataset.typing);
  return () => { fadingParts.delete(part); };
}

function unmark() {
  for (const row of marked) row.removeAttribute("data-typing-pointed");
  marked.clear();
}

function markPointed() {
  const rows = new Set<Element>();
  for (let at = pointedAt; at; at = at.parentElement) if (at.matches(POINTED_ROW)) rows.add(at);
  if (besideRow?.isConnected) rows.add(besideRow);
  for (const row of marked) if (!rows.has(row)) { row.removeAttribute("data-typing-pointed"); marked.delete(row); }
  for (const row of rows) if (!marked.has(row)) { row.setAttribute("data-typing-pointed", ""); marked.add(row); }
}

/** The row the pointer is beside in the page's room, or none (useBlockHoverReach). */
export function notePointerBeside(row: Element | null) {
  besideRow = row;
  if (document.documentElement.dataset.typing === "true") markPointed();
}

/**
 * Shows the page's chrome as another page opens, whatever was typed to get
 * there ("/페이지"), but not on one reached by going back or forward: the bar
 * stays away there as the keys left it (⌘[).
 */
export function pageOpened() {
  if (traversed) {
    traversed = false;
    return;
  }
  delete document.documentElement.dataset.typing;
}

/** Starts putting the page's chrome away while someone writes. */
export function watchTypingFade() {
  if (watching || typeof window === "undefined") return;
  watching = true;
  const root = document.documentElement;
  let last: { x: number; y: number } | null = null;
  window.addEventListener("popstate", () => { traversed = true; });
  // A modifier held alone (the ⌘ of a ⌘V) is looked at once its frame is
  // painted, with the key after it looking for itself meanwhile: its look
  // went through the whole document and laid it out again ahead of the key
  // it starts, some 6 ms with blocks chosen in a 1,031-block page at CPU ×2
  // (2026-11-15). Its chrome goes as it did, a frame on.
  let modifierLook: (() => void) | null = null;
  window.addEventListener("keydown", (event) => {
    traversed = false;
    // Tab with nothing holding the focus and no block chosen only moves it
    // on — to the top bar's first crumb from its empty middle — and the bar
    // stays to show where (the top bar's middle pressed, then Tab, the first
    // crumb ringed in the bar; Tab, ⇧Tab and Enter on the bar alike).
    // Over chosen blocks Tab moves them in or out, as a key in the text does.
    // A key that writes (a letter, Space, Enter, Backspace, Delete) goes
    // nowhere then either, and the bar stays (a letter on a page opened with
    // nothing holding the focus, and on one whose reader was let edit it
    // while open). So do the keys that
    // only move the page as the browser does — Home, End, Page Up and Page
    // Down, with Ctrl or ⌘ or not — and a modifier held alone, whose chord's
    // key then decides: the bar stays through End, Page Down, Ctrl+End and
    // Ctrl, ⌘ or Shift held alone after a press above the title, and goes at
    // ⌘↓ and ⌘↑, which choose the page's last or first block.
    if ((event.key === "Tab" || writesWithoutModifier(event) || PAGE_MOVES.has(event.key) || MODIFIERS.has(event.key))
      && (event.target === document.body || event.target instanceof Element && event.target.matches("[data-app-main]"))
      && !blockChosen()) return;
    if (CHOICE_KEYS.has(event.key) || event.target instanceof HTMLElement && event.target.isContentEditable) pressedOnFrame = false;
    modifierLook?.();
    modifierLook = null;
    if (MODIFIERS.has(event.key)) {
      const target = event.target;
      modifierLook = afterNextPaint(() => { modifierLook = null; typed(target); });
      return;
    }
    typed(event.target);
  }, { capture: true, passive: true });
  const typed = (pressed: EventTarget | null) => {
    const target = pressed instanceof Element ? pressed : null;
    // A table's cell is no page text, though its database sits in one: the
    // bar stays while a cell is written in. A row's page open over the page,
    // side or center, is page text though it is a dialog: the page's bar
    // behind it fades and the peek's own stays. So is a page's peek, the
    // window a page made with a row's "+" opens in: its keys put its title's
    // "아이콘 추가 …" row away, and the Escape that closes it leaves the page's
    // bar away until the mouse moves.
    const layer = target?.closest('[role="dialog"]');
    const rowPage = target?.closest("[data-row-page], [data-page-peek]");
    // With the focus fallen to the page while a panel or menu is open (its
    // screen changed under a press), a key is still that layer's: Escape
    // closing a view's settings keeps the bar.
    const loose = target === document.body || target?.matches("[data-app-main]");
    // A comment's box writes wherever it is, a window or a cell's discussion too.
    const comment = !!target?.closest(COMMENT_FIELD);
    if (touchScreen() || !target || loose && pressedOnFrame || !writing(target) || !writable(target)
      || !comment && (layer && !(rowPage && layer.contains(rowPage)) || target.closest('[role="gridcell"]'))) return;
    // Writing a full-page database's name puts away only the "아이콘 추가 ·
    // 커버 추가 …" row over it; its top bar stays. So do both bars while a
    // row's page open over a full-page database (side, center, a template's)
    // is written in.
    const overDatabase = layer && shownInDocument(DATABASE_PAGE);
    const typing = target.closest('[data-database-page="true"]') || overDatabase ? "title" : "true";
    // Open layers are looked for only when the key would change the flag: the
    // look goes through the document around the page's text (shownInDocument),
    // and the ⌘ of a ⌘V has set the flag by its V, a frame after it. A full-page database's own
    // keys with nothing holding the focus keep its bar too, as its name's do
    // (⌘Z after a card's drag, Delete on a chosen card and ⌘Z after it).
    if (loose && root.dataset.typing !== typing && (shownInDocument(DATABASE_PAGE) || shownInDocument(LAYERS, drawn))) return;
    root.dataset.typing = typing;
    markParts();
    if (typing === "true") markPointed();
  };
  // A move of the pointer brings the chrome back.
  const bringBack = () => {
    // A modifier's look waiting for its frame is the pointer's now.
    if (modifierLook) {
      modifierLook();
      modifierLook = null;
    }
    if (root.dataset.typing) {
      delete root.dataset.typing;
      markParts();
    }
  };
  const show = (event: PointerEvent) => {
    if (event.type === "pointerdown") {
      traversed = false;
      const pressed = event.target instanceof Element ? event.target : null;
      if (!pressed?.closest(LAYERS)) pressedOnFrame = !!pressed?.closest(FRAME) && !(pressed instanceof HTMLElement && pressed.isContentEditable);
    }
    pointedAt = event.target instanceof Element ? event.target : null;
    const moved = event.type === "pointerdown" || !last || last.x !== event.clientX || last.y !== event.clientY;
    last = { x: event.clientX, y: event.clientY };
    if (moved) bringBack();
  };
  window.addEventListener("pointermove", show, { capture: true, passive: true });
  window.addEventListener("pointerdown", show, { capture: true, passive: true });
  // The page moving under a still pointer as one writes (a line made above
  // it) puts it on another row, whose handles stay away too.
  window.addEventListener("mouseover", (event) => {
    pointedAt = event.target instanceof Element ? event.target : null;
    if (root.dataset.typing === "true") markPointed();
  }, { capture: true, passive: true });
  // However the flag goes (the pointer, another page, ⌘⇧O's bar), the marks go with it.
  new MutationObserver(() => {
    if (root.dataset.typing !== "true") unmark();
    markParts();
  }).observe(root, { attributes: true, attributeFilter: ["data-typing"] });
  // A tip comes into the body with the flag as it is (a tip's copy fading out too).
  new MutationObserver((changes) => {
    for (const change of changes) for (const added of change.addedNodes) if (added instanceof Element) markPart(added, root.dataset.typing);
  }).observe(document.body, { childList: true });
}
