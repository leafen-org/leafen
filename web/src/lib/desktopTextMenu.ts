import type { MouseEvent as ReactMouseEvent } from "react";
import { hasDesktopMenuBar, onDesktopWindowEvent, packagedWithoutMenuBar } from "./desktopMenuCommands";
import { servicesInAppWindow } from "./packagedOrigins";
import { rightPressChose } from "./rightPressChoice";
import { setSpellingMarked } from "./spellingSwitch";
import { fetchAheadInTurn } from "./startSettled";

// A right press in the Mac, Windows or Linux app's pages opens the page's own short
// menu where its own screens take no right press, so the person gets the few
// things they can do there, drawn as the page's other menus are: the menu a
// press in a block, a row or the sidebar opens stays theirs, and the web
// view's whole menu (WebKit's 찾아보기·번역·서체·말하기·공유·서비스 …,
// WebView2's 이모지·쓰기 방향·검사 …) never shows. What it offers comes from
// the press (here) and from the app (desktop/text_menu_darwin.go,
// text_menu_windows*.go, text_menu_linux.go: spelling, cut, copy, paste, and on a Mac look-up) —
// whether a word is misspelt as the checker that draws the web view's red
// underline has it; the menu is components/desktop/DesktopTextMenu.tsx. What
// the page doesn't draw — a frame inside a page, a site in a pop-up — keeps
// the app's own short menu on a Mac (desktop/text_menu_darwin.m), the web
// view's on Windows and Linux.

/** What a right press was on, read as it came. */
export type TextMenuPress = {
  x: number;
  y: number;
  editable: boolean;
  /** The words chosen at the press (the press chooses the word under it, as the Mac does). */
  selection: string;
  /** The text the chosen words are in, and where they start in it: spelling is checked there, as WebKit's underline is. */
  context: { text: string; at: number } | null;
  /** Where those words are, in a page's text (not a field's). */
  selectionRect: { left: number; right: number; top: number; bottom: number } | null;
  fontSize: number;
  link: { href: string; text: string } | null;
  image: string | null;
  /** The choice at the press, put back before the menu's line acts. */
  restore: () => void;
  /**
   * On Windows and Linux, where a right press only moves the caret, the word the caret
   * stands in when nothing is chosen: chosen once its spelling turns out
   * wrong, as the web view's own menu chooses a misspelt word for its
   * corrections.
   */
  caretWord?: { text: string; at: number; context: string; choose: () => TextMenuPress } | null;
};

const TEXT_FIELD_TYPES = new Set(["", "text", "search", "url", "tel", "email", "password", "number"]);

function textField(target: Element): HTMLInputElement | HTMLTextAreaElement | null {
  const field = target.closest("input, textarea");
  if (field instanceof HTMLTextAreaElement) return field;
  if (field instanceof HTMLInputElement && TEXT_FIELD_TYPES.has(field.type.toLowerCase())) return field;
  return null;
}

function readPress(event: MouseEvent): TextMenuPress | null {
  const target = event.target instanceof Element ? event.target : event.target instanceof Node ? event.target.parentElement : null;
  if (!target) return null;
  const field = textField(target);
  const anchor = target.closest("a[href]");
  const image = target.closest("img");
  const link = anchor instanceof HTMLAnchorElement && anchor.href
    ? { href: anchor.href, text: (anchor.textContent ?? "").trim() } : null;
  const fontSize = Number.parseFloat(getComputedStyle(field ?? target).fontSize) || 16;
  const base = { x: event.clientX, y: event.clientY, fontSize, link, image: image instanceof HTMLImageElement ? image.currentSrc || image.src || null : null };
  if (field) {
    const start = field.selectionStart ?? 0, end = field.selectionEnd ?? start;
    const editable = !field.readOnly && !field.disabled;
    const fieldPress = (from: number, to: number): TextMenuPress => ({ ...base, editable, selection: field.value.slice(from, to),
      context: { text: field.value, at: from }, selectionRect: null,
      restore: () => { if (document.activeElement !== field) field.focus({ preventScroll: true }); field.setSelectionRange(from, to); } });
    const press = fieldPress(start, end);
    const around = editable && start === end && packagedWithoutMenuBar() ? wordAround(field.value, start) : null;
    return around ? { ...press, caretWord: { ...around, context: field.value, choose: () => fieldPress(around.at, around.at + around.text.length) } } : press;
  }
  const chosen = window.getSelection();
  const range = chosen && chosen.rangeCount ? chosen.getRangeAt(0).cloneRange() : null;
  const selection = chosen ? String(chosen) : "";
  const editable = target instanceof HTMLElement ? target.isContentEditable : target.closest("[contenteditable=true]") !== null;
  const context = range && range.startContainer === range.endContainer && range.startContainer instanceof Text
    ? { text: range.startContainer.data, at: range.startOffset } : null;
  const pagePress = (words: Range | null, text: string, at: typeof context): TextMenuPress => {
    const rect = words && text ? words.getBoundingClientRect() : null;
    return { ...base, editable, selection: text, context: at, selectionRect: rect && rect.width + rect.height > 0
      ? { left: rect.left, right: rect.right, top: rect.top, bottom: rect.bottom } : null,
    restore: () => {
      const now = window.getSelection();
      if (!words || !now) return;
      const same = now.rangeCount && now.getRangeAt(0).compareBoundaryPoints(Range.START_TO_START, words) === 0
        && now.getRangeAt(0).compareBoundaryPoints(Range.END_TO_END, words) === 0;
      if (!same) { now.removeAllRanges(); now.addRange(words); }
    } };
  };
  const press = pagePress(range, selection, context);
  const node = range?.startContainer;
  const around = editable && !selection && context && node instanceof Text && packagedWithoutMenuBar() ? wordAround(context.text, context.at) : null;
  if (!around || !context || !(node instanceof Text)) return press;
  return { ...press, caretWord: { ...around, context: context.text, choose: () => {
    const word = document.createRange();
    word.setStart(node, around.at);
    word.setEnd(node, around.at + around.text.length);
    const wordPress = pagePress(word, around.text, { text: context.text, at: around.at });
    wordPress.restore();
    return wordPress;
  } } };
}

/** The word a caret at `at` stands in or at the end of, by the language's own word breaks. */
function wordAround(text: string, at: number): { text: string; at: number } | null {
  if (typeof Intl === "undefined" || !("Segmenter" in Intl)) return null;
  for (const segment of new Intl.Segmenter(undefined, { granularity: "word" }).segment(text)) {
    if (!segment.isWordLike) continue;
    const end = segment.index + segment.segment.length;
    if (at >= segment.index && at <= end) return { text: segment.segment, at: segment.index };
  }
  return null;
}

/**
 * Whether the Windows app takes the web view's own menu for this page's
 * presses (desktop/text_menu_windows_press.go): the press goes on to the web
 * view, which tells the app whether the word pressed is misspelt as its red
 * underline has it, and the app keeps the web view's menu from showing.
 * Until it says so, and on a Mac, the press's default is kept from the web
 * view here.
 */
let appTakesMenus = false;

function giveTextMenu(event: MouseEvent): void {
  if (event.defaultPrevented) return;
  if (!appTakesMenus) event.preventDefault();
  // The words it chose draw no text toolbar under the menu, nor after it while they stay chosen.
  rightPressChose();
  // What the press chose is read in the next task, once the press's own
  // work is done, not as the page hears it: a real right press on a word
  // read as it came drew cut, copy and paste with no "검색" lines for the
  // word it chose.
  window.setTimeout(() => openTextMenu(event), 0);
}

/** The menu's own code, fetched ahead once the page has started, so a first right press doesn't wait for it. */
const loadTextMenu = () => import("@/components/desktop/DesktopTextMenu");

function openTextMenu(event: MouseEvent): void {
  const press = readPress(event);
  if (!press) return;
  void loadTextMenu().then(({ showDesktopTextMenu }) => showDesktopTextMenu(press), () => undefined);
}

/** Whether this page draws the right press's menu: the app's window's on a computer. */
function drawsTextMenu(): boolean {
  return servicesInAppWindow() && (hasDesktopMenuBar() || packagedWithoutMenuBar());
}

/** In the app's window on a computer, gives a right press no screen took the page's own short menu. */
export function installDesktopTextMenu(): void {
  if (!drawsTextMenu()) return;
  if (packagedWithoutMenuBar()) followSpellcheck();
  // Last, after every screen's own right press: one that opened its own menu
  // has prevented the press's default.
  window.addEventListener("contextmenu", giveTextMenu);
  fetchAheadInTurn(loadTextMenu);
}

/**
 * A right press a screen keeps from the screens it is drawn in (an image's
 * preview from its block's menu, a card's title from its card's), which still
 * gives the app's short menu: that listens beyond the page, and a press
 * kept from it would show the web view's whole menu instead.
 */
export function keepRightPress(event: ReactMouseEvent<HTMLElement>): void {
  event.stopPropagation();
  if (drawsTextMenu()) giveTextMenu(event.nativeEvent);
}

/**
 * Spelling checked as one types in the Windows and Linux apps' pages, as the
 * menu's "맞춤법 검사 비활성화" leaves it (desktop/text_menu_windows.go, text_menu_linux.go): the red
 * underlines of all its text come and go with it (lib/spellingSwitch.ts), in
 * a page loaded after it too. The page tells the app it draws its own menu as
 * it asks.
 */
function followSpellcheck(): void {
  const apply = (on: boolean) => setSpellingMarked(on);
  onDesktopWindowEvent("leafen:spellcheck", (data) => {
    if (data && typeof data === "object") apply((data as { on?: unknown }).on !== false);
  });
  void import("@wailsio/runtime")
    .then(({ Call }) => Call.ByName("main.TextMenu.Draws"))
    .then((answer) => {
      if (!answer || typeof answer !== "object") return;
      const { takes, checking } = answer as { takes?: unknown; checking?: unknown };
      appTakesMenus = takes === true;
      apply(checking !== false);
    })
    .catch(() => undefined);
}
