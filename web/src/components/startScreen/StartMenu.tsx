import { Fragment, useRef } from "react";
import { CheckIcon } from "@/icons/leafen";
import { Backdrop } from "@/lib/overlayLayer";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { placeAround, placeAtPoint, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { PlaceMenuAt } from "./usePlacePress";
import css from "./StartMenu.module.css";

/**
 * A row of a menu of the start screen's; `apart` has a line over it, `danger` is red, one of a choice says whether it is the one
 * chosen, `note` is said after it, quieter, and `waits` in the colour of something newer waiting there, as a dot with no note.
 */
export type StartMenuRow = { key: string; label: string; apart?: boolean; danger?: boolean; checked?: boolean; note?: string; waits?: boolean; run(): void };

/**
 * A menu of the start screen's: a place's, the same by the mouse's right
 * button, a finger held on it and the keys, the server's, by its name at the
 * foot, and the foot's "⋯". It opens at the pointer (`at`), or by what it is of
 * (`anchor`), to which the focus goes back (`opener`). A place's holds only
 * what can be done with that place by the person whose screen it is; the
 * finger that opened it may go on to pull the place, which puts it away.
 */
export function StartMenu({ label, heading, anchor, opener, at = null, align = "start", rows, onClose }: {
  label: string;
  heading?: string;
  anchor: HTMLElement;
  opener: HTMLElement | null;
  at?: PlaceMenuAt;
  /** Which side of what it is of it stands along. */
  align?: "start" | "end";
  rows: readonly StartMenuRow[];
  onClose(): void;
}) {
  const menu = useRef<HTMLDivElement>(null), shade = useRef<HTMLDivElement>(null);
  const position = usePopoverPlacement(menu, (size, viewport) => (at
    ? placeAtPoint(at, size, viewport)
    : placeAround(popoverRectOf(anchor)!, size, viewport, { gap: 8, align })),
  [align, anchor, at], undefined, { kind: "menu", onEscape: onClose, modalOwned: () => [shade.current], returnFocusRef: { current: opener } });
  const picker = useNativeMenu({
    items: rows, open: position !== null, menuRef: menu, label, focusOnOpen: true, quietOnPointer: true,
    keyOf: (row) => row.key, textOf: (row) => row.label,
    onAction: (row) => {
      onClose();
      row.run();
    },
  });
  return (
    <>
      <Backdrop under="menu" ref={shade} className={css.shade} onClick={onClose} />
      <div {...picker.menuProps} ref={menu} className={css.menu} style={popoverPlacementStyle(position)} data-start-menu="">
        {heading ? <div className={css.heading} role="presentation">{heading}</div> : null}
        {rows.map((row) => (
          <Fragment key={row.key}>
            {row.apart ? <div className={css.line} role="separator" /> : null}
            <NativeMenuItem state={picker.state} itemKey={row.key} className={css.row} data-danger={row.danger ? "true" : undefined}
              role={row.checked === undefined ? undefined : "menuitemradio"} aria-checked={row.checked} data-start-menu-row={row.key}>
              {({ labelProps }) => <>
                <span {...labelProps} className={css.words}>{row.label}</span>
                {row.note || row.waits ? <span className={css.note} data-waits={row.waits ? "" : undefined}>{row.note}</span> : null}
                {row.checked ? <CheckIcon size="small" aria-hidden="true" /> : null}
              </>}
            </NativeMenuItem>
          </Fragment>
        ))}
      </div>
    </>
  );
}
