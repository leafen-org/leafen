// A double click on a list opens what its first press picked, as the
// original's lists do: picking an item may move the list under the pointer
// before the second press — the trash's notice steps aside as an item is
// picked — and the second then lands on another item, or on none.
import { useRef, type MouseEvent } from "react";
import type { DriveFile } from "../api";

/** The handlers a list's box takes for it: `open` opens an item of those it shows (`files`). */
export function useDoubleClick(files: () => DriveFile[], open: (file: DriveFile) => void) {
  const pressed = useRef<DriveFile | null>(null);
  return {
    onClickCapture: (event: MouseEvent) => {
      if (event.detail !== 1) return;
      const id = (event.target as Element).closest<HTMLElement>("[data-id]")?.dataset.id;
      pressed.current = (id && files().find((file) => file.id === id)) || null;
    },
    onDoubleClick: () => void (pressed.current && open(pressed.current)),
  };
}
