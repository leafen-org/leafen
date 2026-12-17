import { softKeyboardShown } from "@/lib/softKeyboard";

// How far over the keyboard's top the form's button stands once brought up,
// and how far under the sheet's top the field may go.
const GAP = 12;

const UNTYPED = new Set(["button", "checkbox", "radio", "range", "color", "file", "submit", "reset", "image", "hidden"]);

function typedField(sheet: HTMLElement): HTMLElement | null {
  const active = document.activeElement;
  if (!(active instanceof HTMLElement) || !sheet.contains(active)) return null;
  const typed = active.isContentEditable || active instanceof HTMLTextAreaElement
    || (active instanceof HTMLInputElement && !UNTYPED.has(active.type));
  return typed ? active : null;
}

// The button that sends the field's form, as Enter would: its first submit button showing.
function sendingButton(field: HTMLElement): HTMLButtonElement | null {
  const form = field.closest("form");
  if (!form) return null;
  for (const button of form.querySelectorAll<HTMLButtonElement>("button")) {
    if (button.type === "submit" && button.getClientRects().length > 0) return button;
  }
  return null;
}

// The foot of what the window holds, counted from the top of its scroll.
function contentFoot(sheet: HTMLElement): number {
  const top = sheet.getBoundingClientRect().top + sheet.clientTop - sheet.scrollTop;
  let foot = 0;
  for (const child of sheet.children) {
    const bottom = child.getBoundingClientRect().bottom + (Number.parseFloat(getComputedStyle(child).marginBlockEnd) || 0);
    foot = Math.max(foot, bottom - top);
  }
  return foot;
}

/**
 * A field typed in a phone's window laid from the screen's foot (a sheet, or
 * one over the whole screen — phoneWindowSheet.ts) comes up over the soft
 * keyboard with the button that sends its form. The browser brings the field
 * alone into sight; where the window's foot lies under a keyboard laid over
 * the window — an iPhone keeps the window's height, in Safari and in the
 * phone apps alike — the button just under the field stayed behind the
 * keyboard's bar, and a code typed on a number pad, which has no return key,
 * had nothing in sight to send it (the account adding window's "코드로
 * 로그인": its "계속" under the bar at 390 wide). So while a field in the
 * window has focus with a keyboard up, the window's own scroll brings its
 * form's submit button up to just over the keyboard, never moving the field
 * above the window's top, and takes room at the window's foot as far as its
 * scroll ends too soon; the room goes with the keyboard. A field whose
 * button already shows, or that sends no form, is left as the browser shows
 * it. Returns what undoes it.
 */
export function keepSheetFormOverKeyboard(sheet: HTMLElement): () => void {
  const viewport = window.visualViewport;
  let room: string | null = null;
  let frame = 0;
  const letRoomGo = () => {
    if (room !== null) sheet.style.paddingBlockEnd = room;
    room = null;
  };
  const bring = () => {
    frame = 0;
    if (!softKeyboardShown()) {
      letRoomGo();
      return;
    }
    const field = typedField(sheet);
    const button = field ? sendingButton(field) : null;
    if (!field || !button || !sheet.contains(button)) return;
    const shownTop = viewport?.offsetTop ?? 0;
    const shownBottom = shownTop + (viewport?.height ?? window.innerHeight);
    const need = Math.ceil(button.getBoundingClientRect().bottom + GAP - shownBottom);
    if (need <= 0) return;
    const top = Math.max(sheet.getBoundingClientRect().top, shownTop);
    const by = Math.min(need, Math.floor(field.getBoundingClientRect().top - GAP - top));
    if (by <= 0) return;
    // Room at the foot adds scroll only past the content's own foot — what
    // the window's height leaves free under its content takes the first of
    // it — so the room laid is what the scroll needs past that foot.
    const want = sheet.clientHeight + sheet.scrollTop + by;
    if (sheet.scrollHeight < want) {
      if (room === null) room = sheet.style.paddingBlockEnd;
      const own = Number.parseFloat(getComputedStyle(sheet).paddingBlockEnd) || 0;
      sheet.style.paddingBlockEnd = `${Math.max(own, Math.ceil(want - contentFoot(sheet)))}px`;
    }
    sheet.scrollTop += by;
  };
  const soon = () => {
    if (!frame) frame = window.requestAnimationFrame(bring);
  };
  sheet.addEventListener("focusin", soon);
  viewport?.addEventListener("resize", soon);
  return () => {
    sheet.removeEventListener("focusin", soon);
    viewport?.removeEventListener("resize", soon);
    if (frame) window.cancelAnimationFrame(frame);
    letRoomGo();
  };
}
