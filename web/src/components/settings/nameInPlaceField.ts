import type { FocusEvent, KeyboardEvent } from "react";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";

/**
 * Opens a name field (NameInPlaceField.module.css) with the caret at the
 * name's end. Only as it
 * opens: coming back to the window leaves the caret where it was.
 */
export function caretAtEnd(event: FocusEvent<HTMLInputElement>) {
  const field = event.currentTarget;
  if (field.dataset.caretPlaced) return;
  field.dataset.caretPlaced = "1";
  field.setSelectionRange(field.value.length, field.value.length);
}

/**
 * A name field's keys: Enter keeps the
 * name typed; Escape drops it — the field closes on the name as it was, the
 * window stays open and nothing is saved — unlike the rename boxes over a
 * page, a tab or a library row, which keep what was typed. Keys pressed while
 * a word is still being composed (Korean) are the composer's. Closed by
 * either key, the field leaves the keys on the page, not on the pencil that
 * takes its place: the field is marked data-focus-leaves (overlayLayer.ts), the
 * focus going to the page's body with no ring.
 */
export function nameFieldKeyDown(event: KeyboardEvent<HTMLInputElement>, keys: {
  onEnter(field: HTMLInputElement): void;
  onEscape(): void;
}) {
  if (imeComposing(event)) return;
  if (fieldEnter(event)) {
    event.preventDefault();
    keys.onEnter(event.currentTarget);
  } else if (event.key === "Escape") {
    event.preventDefault();
    event.stopPropagation();
    keys.onEscape();
  }
}
