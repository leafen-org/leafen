import { appleTouchDevice } from "@/lib/iosViewport";
import { focusedOpener } from "@/lib/lastPress";
import { focusGoesToPage } from "@/lib/overlayLayer";
import { sheetClosedByPress } from "@/lib/sheetPressFocus";

/**
 * Where the focus goes as a phone sheet closes, opened from `opener`, in
 * iPhone Safari. Closed by a press — its "완료" or "✕", its shade,
 * a drag down — it is left on the page, no ring left and Enter opening nothing
 * again. Closed by Escape it goes back to the opener — but an
 * item's control, a drawer row's "⋯", leaves it on the page as its menu does
 * (focusGoesToPage): the row WebKit focused under the press lets it go.
 * Text an opener holds takes it back however the sheet closed.
 *
 * An Android phone's Chrome leaves it on the opener its tap focused when the
 * shade or a drag down closes the sheet — presses that take no focus (the
 * shade's data-press-keeps-focus); a tap inside it on any of its controls — a row chosen, "완료" —
 * takes the focus with it, left on the body however the sheet then closes
 * (`tappedInside`). A table cell's value sheet answers so too, its cell standing for
 * the control in it that opened it, as a tap on a cell focuses the cell
 * itself. A
 * database page property's name, an item's control, keeps it so too. A layer drawn as a sheet, whose own focus
 * would go back to its opener, leaves it the same way (sheetPressLeavesPage).
 */
export function giveSheetFocusBack(opener: HTMLElement | null, tappedInside = false) {
  const byPress = sheetClosedByPress(opener);
  const place = placeOf(opener);
  window.requestAnimationFrame(() => {
    const active = document.activeElement;
    const page = focusGoesToPage(opener), kept = !page || Boolean(opener?.matches(KEEPS_ITS_SHEETS));
    if (byPress && kept && !tappedInside && !appleTouchDevice() && (active === opener || active === place)) {
      if (active !== place && place?.isConnected) place.focus({ preventScroll: true });
      return;
    }
    if (byPress || page) {
      if (active instanceof HTMLElement && opener && (active === place || active.contains(opener))) active.blur();
      return;
    }
    if ((!active || active === document.body || active === opener) && place?.isConnected) place.focus({ preventScroll: true });
  });
}

// Item controls that keep the focus their sheet took from them on Android (giveSheetFocusBack).
const KEEPS_ITS_SHEETS = "[data-row-property-name]";

// What a sheet's opener stands for: a table cell for the control in it.
const CELL = "[data-table-cell]:not([data-table-row-gutter-cell])";
const placeOf = (element: HTMLElement | null) => element?.closest<HTMLElement>(CELL) ?? element;

// What an Android tap focuses, as a sheet's rows (a div role="option" tabindex="-1") take it.
const TAKES_FOCUS = 'button, a[href], input, select, textarea, summary, [tabindex], [contenteditable="true"], [role="option"], [role="menuitem"], [role="menuitemcheckbox"], [role="menuitemradio"], [role="checkbox"], [role="switch"], [role="button"], [role="tab"]';
const SHEET = "[data-phone-sheet], [data-phone-sheet-menu]";

// The sheets open now, the last on top: where each gives the focus back, and whether a tap went inside it.
const followed: Array<{ opener: HTMLElement | null; tappedInside: boolean }> = [];

/**
 * Follows a sheet opening now from the focus as it stands (focusedOpener)
 * until it closes, then gives the focus back (giveSheetFocusBack): a tap
 * on one of its controls while it is on top counts as taking the focus
 * into it, whether or not that control kept the focus where it was (a
 * picker's rows do, PickerRow). Returns what to call as it closes.
 */
export function followSheetFocus(): () => void {
  const entry = { opener: focusedOpener(), tappedInside: false };
  followed.push(entry);
  const tap = (event: MouseEvent) => {
    if (followed.at(-1) !== entry || !(event.target instanceof Element)) return;
    const control = event.target.closest(TAKES_FOCUS);
    const sheet = control?.closest(SHEET);
    if (sheet && sheet !== control) entry.tappedInside = true;
  };
  document.addEventListener("click", tap, true);
  return () => {
    document.removeEventListener("click", tap, true);
    const at = followed.indexOf(entry);
    if (at >= 0) followed.splice(at, 1);
    giveSheetFocusBack(entry.opener, entry.tappedInside);
  };
}

/** Whether the sheet on top was opened from `control` or from the table cell it is in: as it closes, it gives the focus back itself. */
export function sheetGivesFocusBackFor(control: HTMLElement | null) {
  const opener = followed.at(-1)?.opener ?? null;
  return Boolean(control && opener && placeOf(opener) === placeOf(control));
}
