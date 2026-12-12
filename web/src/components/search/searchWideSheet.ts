import { keyCameLast } from "@/lib/lastPress";
import { phoneScreen } from "@/lib/screenKind";

import styles from "./SearchDialogWideSheet.module.css";

/** The sheet's classes for the search window's parts on a touch screen wider than a phone's, none elsewhere. */
export function wideSheetClasses(wide: boolean) {
  return wide ? { shade: styles.shade, dialog: styles.dialog, row: styles.row, field: styles.field, close: styles.close }
    : { shade: "", dialog: "", row: "", field: "", close: "" };
}

/**
 * Whether the search's field takes the focus as the window opens on a touch
 * screen: a phone's does, a frame after the press, with the keyboard up
 * (overlayLayer's typesOnPhone; an iPhone's kept up from the press,
 * searchOpen.ts); a wider touch screen's waits for a tap, as its other
 * windows' fields do, unless keys opened it.
 */
export function searchFieldTakesFocus(): boolean {
  return phoneScreen() || keyCameLast();
}
