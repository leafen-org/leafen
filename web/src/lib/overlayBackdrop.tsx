import type { HTMLAttributes, MouseEvent, Ref } from "react";

type BackdropProps = Omit<HTMLAttributes<HTMLDivElement>, "role" | "tabIndex" | "aria-label" | "aria-hidden"> & {
  /** What lies on it: a window (a dialog, a peek, a sheet) or a menu, list, picker or popover. */
  under?: "window" | "menu";
  /** A press does nothing while it is set, as on a window busy with its answer. */
  disabled?: boolean;
  ref?: Ref<HTMLDivElement>;
};

/**
 * The layer a window or menu lies on over the page (overlayLayer.ts gives it
 * out). A press on it answers as its `onClick` says (the window's close or
 * no, the menu closed), but it is no control of its own: it has no name and
 * Tab never lands on it, so the window's own ×, 취소 or 확인 are the only ones
 * a screen reader or a script finds — a layer drawn as a button named for
 * them read each name twice. As Notion draws it (seen 2026-12-05 in two
 * tabs): under a window a presentation layer (its version history's
 * underlay, a confirmation's), under a menu a layer hidden from assistive
 * tools that a press still focuses (its page "⋯" and help menus), as the
 * button there before did in Chrome.
 */
export function Backdrop({ under = "window", disabled, onClick, onMouseDown, ref, ...rest }: BackdropProps) {
  const own = under === "menu" ? { "aria-hidden": true, tabIndex: -1 } as const : { role: "presentation" } as const;
  // Held while busy as a disabled button is: the press neither answers nor moves the focus.
  const down = (event: MouseEvent<HTMLDivElement>) => { if (disabled) event.preventDefault(); onMouseDown?.(event); };
  const press = (event: MouseEvent<HTMLDivElement>) => { if (disabled) event.stopPropagation(); else onClick?.(event); };
  return <div ref={ref} {...rest} {...own} data-backdrop="" onMouseDown={down} onClick={press} />;
}

/** Whether a layer's part is its shade (Backdrop), which a press outside the page or beside its menu presses as a person would. */
export function isBackdrop(part: Element | null | undefined): part is HTMLElement {
  return part instanceof HTMLElement && part.hasAttribute("data-backdrop");
}
