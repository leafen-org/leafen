import { takesWordsAlone } from "../../../../shared-web/src/waitingWords";

/**
 * What takes the text typed on a chosen cell while the cell itself holds the
 * focus, before it goes into the cell's editor (chosenCellComposition.ts): an
 * input method makes letters only in what takes text, and its first key moved
 * into an editor ends what it is making there. A browser with an EditContext
 * (Chrome, Edge) gives the cell its own; the others (Safari, Firefox and the
 * desktop app on a Mac) have an unseen editing place in the cell take it.
 */
export type ChosenCellText = {
  /** What was typed so far, the letters still being composed with it. */
  readonly text: string;
  /** Lets go of what was typed. */
  clear(): void;
  /** What was typed is drawn in `shown`, its letters as `drawn`, the caret at `caret`: the input method's window stands there. */
  drawnAt(shown: HTMLElement, drawn: CSSStyleDeclaration, caret: DOMRect): void;
  /** The cell takes text no more, the focus staying on it where it holds it. */
  end(): void;
};

/** whole: it came written, by no composition — the emoji window's, a voice's, or an input method's that writes each letter over the last. */
export type ChosenCellTyped = { typed(whole: boolean): void; composes(): void; composed(): void };

/** The browser's EditContext, as much of it as a cell uses. */
type CellEditContext = EventTarget & {
  readonly text: string;
  updateText(start: number, end: number, text: string): void;
  updateSelection(start: number, end: number): void;
  updateControlBounds(bounds: DOMRect): void;
  updateSelectionBounds(bounds: DOMRect): void;
};
const EditContextMade = (globalThis as { EditContext?: new () => CellEditContext }).EditContext;
/** Whether the cell itself takes the text, in a context of its own. */
export const CELL_HAS_CONTEXT = Boolean(EditContextMade);

/**
 * Has the focused `cell` take the text typed on it, `on` hearing it; null
 * where it cannot. Marked meanwhile (data-cell-takes-text) for what else hears
 * text come or finds a caret on the page: both are the cell's own
 * (focusThroughWaits.ts, rowsCaret.ts).
 */
export function takeChosenCellText(cell: HTMLElement, on: ChosenCellTyped): ChosenCellText | null {
  if (EditContextMade) return inItsContext(cell, new EditContextMade(), on);
  const place = placeOf(cell);
  return place && inItsPlace(cell, place, on);
}

function inItsContext(cell: HTMLElement, context: CellEditContext, on: ChosenCellTyped): ChosenCellText {
  const host = cell as HTMLElement & { editContext?: CellEditContext | null };
  host.editContext = context;
  cell.setAttribute("virtualkeyboardpolicy", "manual");
  // Given to the cell that holds the focus already, the input method wakes for
  // it only as the page's selection comes into it (Chrome on Linux: the keys
  // after an arrow moved the choice came as plain letters). The cell, taking
  // text now, would draw that selection as a caret blinking at its start (Chrome
  // and the Windows app's Edge, after Enter, Escape or an arrow): it draws none,
  // a chosen cell showing its ring alone, the focus on its page.
  cell.dataset.cellTakesText = "";
  window.getSelection()?.collapse(cell, 0);
  context.addEventListener("textupdate", () => on.typed(false));
  context.addEventListener("compositionstart", on.composes);
  context.addEventListener("compositionend", on.composed);
  return {
    get text() { return context.text; },
    // Its caret with it: left past the end of no text, the next syllable came apart there ("나" as "ㄴ나", after ⌘Z).
    clear() {
      context.updateText(0, context.text.length, "");
      context.updateSelection(0, 0);
    },
    drawnAt(shown, _drawn, caret) {
      context.updateControlBounds(shown.getBoundingClientRect());
      context.updateSelectionBounds(caret);
    },
    end() {
      host.editContext = null;
      delete cell.dataset.cellTakesText;
      cell.removeAttribute("virtualkeyboardpolicy");
    },
  };
}

const places = new WeakMap<HTMLElement, HTMLElement>();

/**
 * The cell's unseen editing place, in its shadow tree: the cell keeps the
 * focus as the place takes the selection, its keys, presses and pastes the
 * cell's own, and its children show through it as before.
 */
function placeOf(cell: HTMLElement): HTMLElement | null {
  const made = places.get(cell);
  if (made) return made;
  // A cell drawing a shadow tree of its own keeps it.
  if (cell.shadowRoot || typeof cell.attachShadow !== "function") return null;
  let root: ShadowRoot;
  try { root = cell.attachShadow({ mode: "closed" }); } catch { return null; }
  root.append(document.createElement("slot"));
  const place = document.createElement("span");
  place.setAttribute("aria-hidden", "true");
  place.tabIndex = -1;
  place.spellcheck = false;
  place.setAttribute("autocorrect", "off");
  place.setAttribute("autocapitalize", "off");
  root.append(place);
  places.set(cell, place);
  return place;
}

// At the cell's start, where the emoji window stands by it; nothing of it shows or takes the pointer.
const UNSEEN = "position:absolute;inset-block-start:0;inset-inline-start:0;inline-size:1px;block-size:100%;box-sizing:border-box;"
  + "overflow:hidden;opacity:0;caret-color:transparent;outline:none;pointer-events:none;white-space:pre-wrap;overflow-wrap:anywhere";

function inItsPlace(cell: HTMLElement, place: HTMLElement, on: ChosenCellTyped): ChosenCellText {
  place.style.cssText = UNSEEN;
  place.contentEditable = "true";
  place.replaceChildren();
  cell.dataset.cellTakesText = "";
  place.focus({ preventScroll: true });
  // The cell given the focus again while it has it takes it out of the place (Firefox): it goes back in.
  const left = () => queueMicrotask(() => {
    if (place.contentEditable === "true" && document.activeElement === cell) place.focus({ preventScroll: true });
  });
  place.addEventListener("blur", left);
  const itsOwn = takesWordsAlone(place);
  const input = (event: Event) => on.typed(!/Composition/u.test((event as InputEvent).inputType));
  place.addEventListener("input", input);
  place.addEventListener("compositionstart", on.composes);
  place.addEventListener("compositionend", on.composed);
  const end = () => {
    itsOwn();
    place.removeEventListener("blur", left);
    place.removeEventListener("input", input);
    place.removeEventListener("compositionstart", on.composes);
    place.removeEventListener("compositionend", on.composed);
    // The focus goes back to the cell itself first, unseen as it came: no focus leaves the cell.
    const kept = document.activeElement === cell;
    if (kept) cell.focus({ preventScroll: true });
    delete cell.dataset.cellTakesText;
    place.contentEditable = "false";
    place.replaceChildren();
    if (kept) window.getSelection()?.removeAllRanges();
  };
  return {
    get text() { return place.textContent ?? ""; },
    clear: () => place.replaceChildren(),
    drawnAt(shown, drawn) {
      // Its letters stand under the drawn ones, in their own box, so what the input method opens at them stands there too.
      const at = shown.getBoundingClientRect(), from = cell.getBoundingClientRect(), own = getComputedStyle(shown);
      Object.assign(place.style, {
        inset: "auto", left: `${at.left - from.left - cell.clientLeft}px`, top: `${at.top - from.top - cell.clientTop}px`,
        width: `${at.width}px`, height: `${at.height}px`, padding: own.padding, font: drawn.font, letterSpacing: drawn.letterSpacing,
        paddingBlockStart: `calc(${own.paddingBlockStart} + ${drawn.paddingBlockStart})`,
        paddingInlineStart: `calc(${own.paddingInlineStart} + ${drawn.paddingInlineStart})`,
      });
    },
    end,
  };
}

let measure: CanvasRenderingContext2D | null | undefined;

/**
 * How wide `text` is drawn in the `style` of what shows it. The font is put
 * together from its parts: its shorthand reads empty where a part of it has no
 * place there, and the text was then measured in the canvas's own 10px.
 */
export function wordsWidth(style: CSSStyleDeclaration, text: string) {
  if (measure === undefined) measure = document.createElement("canvas").getContext("2d");
  if (!measure) return 0;
  measure.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
  return measure.measureText(text).width + (parseFloat(style.letterSpacing) || 0) * text.length;
}
