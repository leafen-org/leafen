import { publishPageAwareness } from "./pagePresenceController";

const AWAY_AFTER_MS = 20_000;

/** The line a caret is on, or the table or callout it is in: they show one place. */
function presenceBlockOf(node: Node | null | undefined) {
  const element = node instanceof Element ? node : node?.parentElement;
  const block = element?.closest('[data-block-type="table"], [data-block-type="callout"]') ?? element?.closest("[data-block-id]");
  return block?.getAttribute("data-block-id") ?? null;
}

const INLINE_DATABASE = '[data-block-type="inline_database"]';
const CHOSEN_ROW = '[data-table-row-id][data-row-selected="true"]';

/** The first row chosen in one of the page's inline databases, if any. */
function chosenRowOf(within: ParentNode) {
  const row = within.querySelector(`${INLINE_DATABASE} ${CHOSEN_ROW}`);
  return row?.getAttribute("data-table-row-id") ?? null;
}

/**
 * Where the focus in an inline database's table puts the person: beside the
 * first of its chosen rows, else beside the row of the cell they chose; while
 * a cell's value is being written, beside nothing, as in any field.
 */
function tablePlaceOf(active: Element, table: Element) {
  const cell = active.closest("[data-table-cell]");
  if (cell && cell !== active) return null;
  const row = table.querySelector(CHOSEN_ROW) ?? cell?.closest("[data-table-row-id]");
  return row?.getAttribute("data-table-row-id") ?? null;
}

/**
 * Tells the page's room which line this person's caret is on: the line and
 * nothing finer, so typing sends nothing. A
 * block chosen with Escape keeps the line. In an inline database's table a
 * chosen cell or chosen rows put the person beside that row, the first of the
 * chosen ones, so others see which row they are on; writing a cell's value,
 * like a field elsewhere, takes them off the page's lines and rows. So does
 * being away from the window for 20 seconds, until they come back: the
 * window's focus, or a press or key in the page where no focus came (a window
 * another program drives, as the s239 audit's Chrome did, pressed without
 * being brought up).
 */
export function trackPagePresenceCaret(pageId: string, root: HTMLElement) {
  let place: string | null = null;
  let sent: string | null = null;
  let away = false;
  let awayTimer: number | undefined;

  function send() {
    const blockId = away ? null : place;
    if (blockId === sent) return;
    sent = blockId;
    publishPageAwareness({ pageId, mode: blockId ? "editing" : "idle", blockId, selectedBlockIds: [] });
  }

  let onRow = false;

  function look() {
    const active = document.activeElement;
    // Nothing has the focus when Escape chose the block, a press chose rows or landed on nothing:
    // chosen rows are the place, else a line stays where it was and a row let go is left.
    if (!active || active === document.body || active === root) {
      const row = chosenRowOf(root);
      if (row || onRow) {
        place = row;
        onRow = Boolean(row);
        send();
      }
      return;
    }
    const table = root.contains(active) ? active.closest(INLINE_DATABASE) : null;
    if (table) {
      place = tablePlaceOf(active, table);
      onRow = place !== null;
    } else {
      const editing = root.contains(active) && active.classList.contains("ProseMirror");
      place = editing ? presenceBlockOf(document.getSelection()?.anchorNode) ?? (onRow ? null : place) : null;
      onRow = false;
    }
    send();
  }

  function left() {
    window.clearTimeout(awayTimer);
    awayTimer = window.setTimeout(() => {
      awayTimer = undefined;
      away = true;
      send();
    }, AWAY_AFTER_MS);
  }

  function back() {
    window.clearTimeout(awayTimer);
    awayTimer = undefined;
    away = false;
    look();
    send();
  }

  // Only while away or about to be: a key's press otherwise costs nothing.
  function pressed() {
    if (away || awayTimer !== undefined) back();
  }

  function visibility() {
    if (document.visibilityState === "hidden") left();
    else if (document.hasFocus()) back();
  }

  // Rows are chosen and let go by presses and keys that move no focus (a row's box, Escape).
  const choices = new MutationObserver(look);
  choices.observe(root, { subtree: true, attributes: true, attributeFilter: ["data-row-selected"] });
  document.addEventListener("selectionchange", look);
  document.addEventListener("focusin", look);
  document.addEventListener("visibilitychange", visibility);
  root.addEventListener("pointerdown", pressed, true);
  root.addEventListener("keydown", pressed, true);
  window.addEventListener("blur", left);
  window.addEventListener("focus", back);
  return () => {
    choices.disconnect();
    document.removeEventListener("selectionchange", look);
    document.removeEventListener("focusin", look);
    document.removeEventListener("visibilitychange", visibility);
    root.removeEventListener("pointerdown", pressed, true);
    root.removeEventListener("keydown", pressed, true);
    window.removeEventListener("blur", left);
    window.removeEventListener("focus", back);
    window.clearTimeout(awayTimer);
    place = null;
    onRow = false;
    away = false;
    send();
  };
}
