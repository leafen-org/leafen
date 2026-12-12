import type { Placement } from "@floating-ui/dom";
import type { PopoverAppear, PopoverOrigin } from "./popoverAppear";

// What a popover's place is asked by and given as (popoverPlacement.ts).
export type PopoverRect = { top: number; bottom: number; left: number; right: number; contextElement?: Element };
export type PopoverSize = { width: number; height: number };
export type PopoverViewport = { width: number; height: number };
export type PopoverSide = "below" | "above" | "right" | "left" | "point";
export type PopoverPlacement = { left: number; top: number; maxHeight?: number; maxWidth?: number; side: PopoverSide; zIndex?: number;
  /** Placed but not yet still since it opened (usePopoverPlacement): it takes no pointer. */
  settling?: true;
  /** The point of itself it grows from as it opens, by the side and edge its opener is on (popoverAppear.ts). */
  origin?: PopoverOrigin };

export type PopoverOptions = { margin?: number; cap?: number; heightStep?: { offset: number; step: number };
  /** Its distance from the window's top and foot, where that differs from its sides' (`margin`). */
  marginY?: number;
  /** Its distance from the window's top alone, where that differs from its foot's (`marginY`). */
  marginTop?: number;
  /** Too tall for the room past its opener, it moves up over the opener to show whole, up to the window,
   * rather than shrinking there — long panels, as the view settings. */
  rise?: boolean;
  /** Shown whole: over its opener when only that side has room for it, and with room on
   * neither, on its own side moved into the window over its opener — a block's add and
   * replace windows (under a tall map, at the window's foot; a select option's editor). */
  whole?: boolean;
  /** With `whole` and room on neither side, on the side with more room, moved into the window —
   * a linked view's source list. */
  roomier?: boolean;
  /** Keeps the side it is on while open, turning over only when what it holds no longer fits
   * there and fits the other side better — a cell's picker (a multi-select's turns over its cell
   * as values grow it past the room under, then stays over it, its foot on the cell, as typing
   * shortens its list). */
  holdSide?: boolean;
  /** Chooses its side as though this tall, though drawn at its own height — a relation
   * cell's picker by its full 336, so it doesn't turn over as its list grows. */
  sideBy?: number;
  /** Chooses its side once by this height and its gap, as a line's menus do: under its
   * opener where the room under it holds that, else over it where the room over it does,
   * else under it, the window's edge margins not counted; it keeps that side, cut to the
   * room there — "/", "@" and ":" (by its 40% cap and 12 gap).
   * By a touch screen's line (over its editing tools) the room is the window's, down to its
   * foot past what shows — under a phone's keyboard where the browser draws the page there —,
   * as a phone's "@" and "[[" (resolvePlacement). */
  lineSide?: number;
  /** How it comes on as it opens, where not as its kind says (popoverAppear.ts). */
  appear?: PopoverAppear;
  /** Slid to fit, moved by whole pixels as far as stands it wholly within its margin — the ":" emoji
   * list —, where other popovers stop short of it (wholeShift). */
  wholeInside?: boolean };
/** `align` "center": its middle on its opener's (a line's window, as the builder's "관계형"). */
export type PlaceAroundOptions = PopoverOptions & { gap?: number; prefer?: "below" | "above"; align?: "start" | "end" | "center"; alignFallback?: boolean; minHeight?: number;
  /** Stays on its side when too tall for it, moved over its opener rather than turned over (a settings row's list). */
  keepSide?: boolean };
/** `prefer` is the side left to right: where the screen reads from the right, a popover beside its opener opens on the other. */
export type PlaceBesideOptions = PopoverOptions & { gap?: number; prefer?: "right" | "left"; offsetTop?: number };
export type PopoverRequest = { anchor: PopoverRect; placement: Placement; options: PopoverOptions; gap: number;
  offsetTop?: number; minHeight?: number; point?: boolean; alignFallback?: boolean; keepSide?: boolean;
  /** Placed by its top left, whichever way the screen reads (placeInWindow). */
  corner?: boolean };
