import { useEffect, useRef, type RefObject } from "react";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import { escapeClosing } from "@/lib/overlayLayer";
import { SIDE_PEEK } from "@/lib/peekBesideEscape";
import { holdsPlaced } from "@/lib/popoverLayer";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { lineRowId } from "./viewGroupLines";
import { keysReachSurfaceOf } from "../editor/editorScope";

/** Asks a database view, from the page around it, to choose its first or last item; cancelled when it did. */
export const VIEW_CHOICE_IN = "leafen:view-choice-in";
/** Tells the page around a database view that ↑ or ↓ went past its first or last item; cancelled when the page took it. */
export const VIEW_CHOICE_OUT = "leafen:view-choice-out";
/** Hands ⌘A from an inline database's view to the page around it, which chooses all its blocks; cancelled when it did. */
export const VIEW_CHOICE_PAGE_ALL = "leafen:view-choice-page-all";
export type ViewChoiceIn = { edge: "first" | "last" };
/** `shift`: Shift+↑ or ↓ past it, the page joining its next block to the items chosen going down (viewChoiceJoin.ts). */
export type ViewChoiceOut = { down: boolean; shift?: boolean };
/**
 * Asks what a press on a database's view tab lets go, as the press goes
 * down (viewTabChoice.ts): the view inside, then the page's editor around
 * it. One with a choice lets it go and says where it ended (`at`): a row's
 * id, or a block's place.
 */
export const VIEW_TAB_PRESSED = "leafen:view-tab-pressed";
/**
 * Asks the view inside a database, or the page's editor around it, to choose
 * from a view tab's ↑ or ↓: again where a press on a view tab let its choice
 * go (`at`), or the page's first or last block (`edge`); cancelled when it did.
 */
export const VIEW_TAB_CHOOSE = "leafen:view-tab-choose";
export type ViewTabPressed = { at?: string };
export type ViewTabChoose = { at?: string; edge?: "first" | "last" };
/** Marks the element a view's choice events go to and come from; a table's names its view, whose chosen cell another view lets go (chosenCellHeld.ts). */
export const VIEW_CHOICE_ROOT = "data-view-choice";

/** Where a stretched choice began, and its moving end. */
export type ChoiceEnds = { anchor: string; head: string };

/**
 * Where ↑ or ↓ takes a view's chosen items: the item before the first chosen
 * or after the last, or with Shift the choice stretched from where it began
 * to one past its moving end; "out" past the view's first or last item, its
 * moving end there with Shift.
 */
export function choiceStep(all: readonly string[], chosen: ReadonlySet<string>, ends: ChoiceEnds | null, down: boolean, shift: boolean)
  : { ends: ChoiceEnds; ids: string[] } | "out" | null {
  if (shift) {
    // Chosen otherwise than by these keys, it stretches from the first chosen to the last.
    const list = [...chosen], kept = ends && chosen.has(ends.head) && all.includes(ends.anchor) ? ends : null;
    const head = kept?.head ?? list[list.length - 1], at = all.indexOf(head ?? "");
    const next = at < 0 ? undefined : all[at + (down ? 1 : -1)];
    if (!next) return at < 0 ? null : "out";
    const anchor = kept?.anchor ?? list[0]!;
    const from = all.indexOf(anchor), to = all.indexOf(next);
    if (from < 0) return { ends: { anchor: next, head: next }, ids: [next] };
    return { ends: { anchor, head: next }, ids: all.slice(Math.min(from, to), Math.max(from, to) + 1) };
  }
  const at = [...chosen].map((id) => all.indexOf(id)).filter((index) => index >= 0);
  if (!at.length) return null;
  const next = all[down ? Math.max(...at) + 1 : Math.min(...at) - 1];
  return next ? { ends: { anchor: next, head: next }, ids: [next] } : "out";
}

/** The item over the first chosen one, or, that one the view's first, the first left once they are gone: where ↑ and ↓ go on from. */
export function itemOver(all: readonly string[], chosen: ReadonlySet<string>) {
  return all[all.findIndex((id) => chosen.has(id)) - 1] ?? all.find((id) => !chosen.has(id));
}

/**
 * The presses that keep a view's chosen rows or cards, besides its own: a
 * database toolbar's control that opens a window — "필터" (its bar shown or
 * hidden too), "정렬" (the bar's sort window opened with it too), "⚡", the
 * settings, "새로 만들기 ⌄" — and its filter bar's filter pills, the windows they
 * open being menus and dialogs of their own. The bar's sort pill is not one:
 * pressed, it lets them go as it opens its window, while "정렬" opening that
 * same window keeps them; nor is its advanced filter's "규칙 N개" pill, whose
 * press lets a chosen cell, ticked rows and chosen cards go as its window
 * opens (advancedPillPress). So do the view bar's: "N개 더 보기" and the window of
 * views it opens, and the chosen tab opening its menu — a table's chosen
 * cell drawn on under either window, and still chosen with the ring back on
 * the tab once the tab's menu closed, ↓ then choosing the cell under it; a
 * ticked row kept through the tab's menu too. Another tab's press chooses
 * another view, leaving the choice behind (useChosenCellOutlivesRow.ts).
 */
export const VIEW_CHOICE_KEEPING_PRESS = "[data-database-toolbar] [aria-haspopup], "
  + "[data-quick-filter-bar] [data-quick-filter], "
  + "[data-view-tabs] :is([data-view-tab], [data-view-overflow-wrap] button)[aria-haspopup], [data-view-overflow-menu]";

/**
 * The view bar's "+" (새 보기 추가), by the tabs or by a lone view's title, and
 * its window: a press there keeps a view's choice as the presses above do —
 * ticked rows, and a table's chosen cell drawn on while the window is open,
 * still chosen once Escape or a press beside it closed the window, ↓ then
 * choosing the cell under it and a letter going into it (chosenCellHeld.ts)
 * — its window having no field to describe a view, Leafen having no built-in AI. Not
 * one of the controls the chosen items' keys go on from
 * (VIEW_CHOICE_KEEPING_PRESS): it takes no focus as it is pressed.
 */
export const VIEW_ADD_PRESS = "[data-add-view-opener], [data-add-view-menu]";

/**
 * Whether a press keeps a view's choice: one of VIEW_CHOICE_KEEPING_PRESS or
 * VIEW_ADD_PRESS, one in a menu, dialog or list open over the view, a row's
 * "열기" in the middle or beside, or one beside a menu or window open on top — a
 * row's center peek, a template's being edited, the automation window, a
 * toolbar's menu, the view bar's menus — that closes only it
 * (pressBesideWindow), or one on a table's cell of a value its page draws its
 * own way (`data-own-value`), which does nothing (ownValueCellPress). A press beside one of the view's own windows (필터, 정렬,
 * ⚡, 설정, 새로 만들기 ⌄, the chosen tab's menu, "N개 더 보기", "+") closes it and keeps
 * a chosen cell, ticked rows and chosen cards, ↓ and a letter going on to
 * them. The peek a row's "열기" opens, in the middle or beside,
 * sets them aside while it is open and gives them back as it closes
 * (peekSetsChoiceAside.ts). Any press while an item's menu is open closes only
 * the menu: a right press's on a list's row, a gallery's card or a table's
 * row, closed by a press on the page's margin, left the item chosen and
 * focused (chosenItemFocus.ts).
 */
export function keepsViewChoice(target: Element) {
  return Boolean(target.closest(`[role="menu"], [role="dialog"], [role="alertdialog"], [role="listbox"], [data-row-peek-backdrop], [data-table-row-open="center"], [data-table-row-open="side"], [data-own-value], ${VIEW_CHOICE_KEEPING_PRESS}, ${VIEW_ADD_PRESS}`)
    || itemMenuDrawn(target.ownerDocument) || pressBesideWindow(target));
}

// A press beside the menu or window Escape would close now — a menu, dialog or list; not a side peek, beside which the
// page goes on taking presses — that closes only it: on its shade, the page's shield (pageHoverShield.ts) or the page
// itself. A view tab's press still chooses its view, letting the choice go as any other tab's does (viewTabChoice.ts).
function pressBesideWindow(target: Element) {
  if (target.closest("[data-view-tab]")) return false;
  const top = escapeClosing({ target }), window = '[role="menu"], [role="dialog"], [role="alertdialog"], [role="listbox"]';
  // Its box may only hold the window, deeper in: "N개 더 보기" draws its list of views inside a plain box.
  return Boolean(top && (top.matches(window) || top.querySelector(window)) && !holdsPlaced(top, target) && !top.matches(SIDE_PEEK));
}

// An item's menu open now: one closed stays mounted, unseen and drawing no box
// (RowContextMenuSurface keeps it in a hidden Activity), and asked as mounted it
// kept every view's choice from any press.
function itemMenuDrawn(document: Document) {
  for (const menu of document.querySelectorAll("[data-row-menu-variant]")) if (menu.getClientRects().length > 0) return true;
  return false;
}

/**
 * Whether a key pressed on `target` goes on to the chosen items of the view
 * `root` is in though the focus is not on them: the focus on one of that
 * view's own controls that keep its choice (VIEW_CHOICE_KEEPING_PRESS), where
 * Escape gives it back as it closes a filter's window, and the key not one
 * the control takes itself (Enter, Space, Escape).
 */
export function choiceKeyFromControl(target: EventTarget | null, key: string, root: Element | null) {
  if (!(target instanceof Element) || !root || key === "Enter" || key === " " || key === "Escape") return false;
  const control = target.closest(VIEW_CHOICE_KEEPING_PRESS);
  return Boolean(control?.closest("[data-database-view]")?.contains(root));
}

/**
 * The control Enter was pressed on, where Enter is that control's own and
 * also the chosen rows' of the view `root` is in: one of that view's controls
 * that keep its choice (VIEW_CHOICE_KEEPING_PRESS), no key held with it.
 */
export function controlTakingRowsEnter(event: Pick<KeyboardEvent, "key" | "target" | "shiftKey" | "altKey" | "metaKey" | "ctrlKey">, root: Element | null) {
  if (!fieldEnter(event) || event.shiftKey || event.altKey || event.metaKey || event.ctrlKey || !(event.target instanceof Element) || !root) return null;
  const control = event.target.closest<HTMLElement>(VIEW_CHOICE_KEEPING_PRESS);
  return control?.closest("[data-database-view]")?.contains(root) ? control : null;
}

/** Whether a key is ⌘A (Ctrl+A off a Mac) alone. */
export function chooseAllKey(event: Pick<KeyboardEvent, "key" | "code" | "metaKey" | "ctrlKey" | "shiftKey" | "altKey">) {
  return primaryModifier(event) && !event.shiftKey && !event.altKey && chordLetter(event) === "a";
}

/**
 * ⌘A on a view's chosen items, or on a part of one of its items: a database
 * that is its page's chooses every item it shows (`chooseAll`), each line of
 * a grouped view's row. An inline one hands ⌘A to the page around it, which
 * chooses all its blocks as its own ⌘A does, and lets its own go (`letGo`):
 * an inline table and list, a row ticked or an item chosen from its
 * handle's menu, choose the page's blocks, the database's among them, and no
 * row; a row's box keeping the ring with none chosen, the same. Where no
 * page takes it (a view drawn apart from a page's blocks), the view chooses
 * its items.
 */
export function chooseAllInView(root: HTMLElement | null, ownPage: boolean, chooseAll: () => void, letGo: () => void) {
  if (!ownPage && root && !root.dispatchEvent(new CustomEvent(VIEW_CHOICE_PAGE_ALL, { bubbles: true, cancelable: true }))) letGo();
  else chooseAll();
}

/** An item's own parts ⌘A with none chosen goes from as from a chosen one: a row's box or handle, a card or list row, a list row's handle. */
const VIEW_ITEM_PART = "[data-table-row-select], [data-row-menu-handle], [data-card-choice], [data-card-handle-for]";

/** Whether an item of the view's has the focus, or a part of it, none of it being written in: a chosen cell keeps its own arrows. */
function heldByItem(target: HTMLElement, root: HTMLElement | null) {
  return Boolean(root?.contains(target)) && !target.isContentEditable && !target.closest("input:not([type=checkbox]), textarea, select")
    && (Boolean(target.closest(VIEW_ITEM_PART)) || rowHoldsCellFocus(target));
}

/**
 * A link that keeps the focus of the press that opened it elsewhere — a cell's
 * address, a bookmark — as the person comes back: ⌘A there is its view's or
 * its page's, or the browser chose the whole screen, menus and all, and a copy
 * began with "본문으로 건너뛰기".
 */
export const PRESSED_LINK = "a[href]";

/** Tells the page around the view that ↑ or ↓, Shift with them or not, went past its items; whether the page took it. */
export function choiceOut(root: HTMLElement | null, down: boolean, shift = false) {
  return Boolean(root) && !root!.dispatchEvent(new CustomEvent<ViewChoiceOut>(VIEW_CHOICE_OUT, { bubbles: true, cancelable: true, detail: { down, shift } }));
}

/** Asks the view inside an element to choose its first or last item; whether it did. */
export function chooseInView(holder: Element | null, edge: ViewChoiceIn["edge"]) {
  const view = holder?.querySelector(`[${VIEW_CHOICE_ROOT}]`);
  return Boolean(view) && !view!.dispatchEvent(new CustomEvent<ViewChoiceIn>(VIEW_CHOICE_IN, { cancelable: true, detail: { edge } }));
}

/**
 * How ↑ and ↓ start a view's choice with nothing chosen: from the page
 * itself, ↓ chooses the first item and ↑ the last on a database that is its
 * page's, a press on its empty room included; after Escape let a choice go,
 * either chooses again the item it ended on (행 3 let go, ↓ chooses 행 3), and
 * after a key sent the chosen to the trash, the one over them (`itemOver`),
 * the focus still on an item its menu gave it back to as well;
 * and, where `afterBox` says so, ↓ chooses the first item after a box drawn
 * from the view's empty room chose nothing, inline too (a board). An inline
 * view leaves the rest to its page, whose blocks
 * ↑ ↓ walk into and out of it (VIEW_CHOICE_IN, VIEW_CHOICE_OUT): an inline
 * table's empty box hands ↓ to the page, which chooses its first block.
 * `choose` chooses one item and shows it. ⌘A with none chosen goes as
 * chooseAllInView says (`chooseAll` choosing every item): from the page
 * itself on a database that is its page's, or from an item's own part, as a
 * row's box Escape left the focus on or a link in it (PRESSED_LINK).
 */
export function useViewChoiceStart({ root, order, empty, choose, chooseAll, head, ownPage, afterBox = false, enabled = true }: {
  root: RefObject<HTMLElement | null>;
  order: () => string[];
  empty: boolean;
  /** Chooses one item and shows it; from a view tab's key the focus stays on the tab (viewTabChoice.ts). */
  choose: (id: string, fromTab?: boolean) => void;
  chooseAll: () => void;
  /** The item the choice ended on, none chosen none. */
  head: () => string | undefined;
  ownPage: boolean;
  afterBox?: boolean;
  enabled?: boolean;
}) {
  const latest = useRef({ order, choose, chooseAll, head });
  latest.current = { order, choose, chooseAll, head };
  // A box drawn from the view's empty room, or the item Escape let go, since the last press.
  const boxed = useRef(false);
  const escaped = useRef<string | null>(null);
  useEffect(() => {
    const press = () => { boxed.current = false; escaped.current = null; };
    document.addEventListener("pointerdown", press, true);
    return () => document.removeEventListener("pointerdown", press, true);
  }, []);
  useEffect(() => {
    if (!empty || !enabled) return;
    const start = (event: KeyboardEvent) => {
      const down = event.key === "ArrowDown", target = event.target as HTMLElement | null;
      // Only from the page itself, a field's, a menu's or a peek's focus keeping its keys; a
      // database that is its page holds its page's focus from a press on its empty room. A peek
      // over it holding the keys keeps them: its page takes them (startPageChoice).
      const onPage = (!target || target === document.body || target === document.documentElement
        || (ownPage && Boolean(root.current && target.contains(root.current)) && !target.isContentEditable))
        && keysReachSurfaceOf(root.current);
      if (chooseAllKey(event) && !event.defaultPrevented && !imeComposing(event)) {
        // Not text being written: a database drawn in a page's text stands in its editable root.
        const onItem = target instanceof HTMLElement && root.current?.contains(target) && target.closest(`${VIEW_ITEM_PART}, ${PRESSED_LINK}`)
          && !target.isContentEditable && !target.closest("input:not([type=checkbox]), textarea, select");
        if (!(ownPage && onPage) && !onItem) return;
        event.preventDefault();
        event.stopPropagation();
        if (target?.matches(PRESSED_LINK)) target.blur();
        chooseAllInView(root.current, ownPage, () => latest.current.chooseAll(), () => {});
        return;
      }
      if ((!down && event.key !== "ArrowUp") || event.shiftKey || event.altKey || event.metaKey || event.ctrlKey
        || event.defaultPrevented || imeComposing(event)) return;
      const again = escaped.current;
      if (!onPage && !(again && target && heldByItem(target, root.current))) return;
      const all = latest.current.order();
      const next = again && all.includes(again) ? again
        : ownPage || (afterBox && boxed.current && down) ? (down ? all[0] : all[all.length - 1]) : undefined;
      if (!next) return;
      event.preventDefault();
      event.stopPropagation();
      escaped.current = null;
      latest.current.choose(next);
    };
    document.addEventListener("keydown", start, true);
    return () => document.removeEventListener("keydown", start, true);
  }, [afterBox, empty, enabled, ownPage, root]);
  // The page around the view hands it ↑ or ↓, and a view tab what its press let go.
  useEffect(() => {
    const view = root.current;
    if (!view || !enabled) return;
    const into = (event: Event) => {
      const all = latest.current.order(), edge = (event as CustomEvent<ViewChoiceIn>).detail?.edge;
      const next = edge === "last" ? all[all.length - 1] : all[0];
      if (!next) return;
      event.preventDefault();
      latest.current.choose(next);
    };
    // A press on its database's view tab lets the choice go, saying the row it
    // ended on; ↑ or ↓ on a tab chooses that row again in whichever view shows it.
    const pressed = (event: Event) => {
      const at = latest.current.head();
      if (at) (event as CustomEvent<ViewTabPressed>).detail.at = lineRowId(at);
    };
    const again = (event: Event) => {
      const at = (event as CustomEvent<ViewTabChoose>).detail?.at;
      const line = at ? latest.current.order().find((one) => lineRowId(one) === at) : undefined;
      if (!line) return;
      event.preventDefault();
      latest.current.choose(line, true);
    };
    view.addEventListener(VIEW_CHOICE_IN, into);
    view.addEventListener(VIEW_TAB_PRESSED, pressed);
    view.addEventListener(VIEW_TAB_CHOOSE, again);
    return () => {
      view.removeEventListener(VIEW_CHOICE_IN, into);
      view.removeEventListener(VIEW_TAB_PRESSED, pressed);
      view.removeEventListener(VIEW_TAB_CHOOSE, again);
    };
  });
  return {
    /** A box began in the view's empty room. */
    boxed: () => { boxed.current = true; },
    /** Escape let the choice go, ending on this item, or a key sent it to the trash, this one over it. */
    escaped: (head: string | undefined) => { escaped.current = head ?? null; },
  };
}
