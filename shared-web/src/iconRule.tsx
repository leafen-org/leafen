// The one rule every icon of Leafen's set for the services' screens is
// drawn by (icons.tsx): its size, weight, lines and colour, and the marks
// Phosphor has no glyph for drawn over one of its own.
import type { Icon as PhosphorGlyph } from "@phosphor-icons/react";
import type { ComponentPropsWithoutRef, ReactNode } from "react";

export type LeafenIconProps = Omit<ComponentPropsWithoutRef<"svg">, "children" | "color"> & {
  /** Its box in px: the place's size in the original service. 20 by default. */
  size?: number;
  /** A chosen or on state's glyph — the chosen row of a sidebar, a starred star: Phosphor's fill. */
  filled?: boolean;
  /** Words for a screen reader, for an icon no labelled control names; without them it is passed over. */
  label?: string;
};

export type LeafenIcon = (props: LeafenIconProps) => ReactNode;

/** Phosphor draws on a 256-unit view, its regular lines 16 units wide. */
const REGULAR_LINE = 16;

/** Below this many px an icon's lines are drawn heavier (smallMarkOutline). */
const SMALL_MARK = 18;

/**
 * The outline, in Phosphor's units, that takes a regular glyph's lines to
 * the small marks' 1.3px at 16 (20.8 of 256 units) below 18px, scaling with
 * the size: drawn round every line of the glyph in its own colour, it widens
 * each by itself. Nothing at 18px and above, and nothing for a filled glyph,
 * which has no lines to widen.
 */
function smallMarkOutline(size: number, filled: boolean): number {
  if (filled || size >= SMALL_MARK) return 0;
  return Math.round(((1.3 / 16) * 256 - REGULAR_LINE) * 100) / 100;
}

/** A Phosphor glyph drawn by the rule above, and any `lines` drawn over it (drawnOver). */
export function draw(
  Glyph: PhosphorGlyph,
  glyph: string,
  { size = 20, filled = false, label, ...rest }: LeafenIconProps,
  lines?: string,
) {
  const outline = smallMarkOutline(size, filled);
  const weight = filled ? "fill" : "regular";
  return (
    <Glyph
      {...rest}
      size={size}
      weight={weight}
      {...(outline
        ? ({ stroke: "currentColor", strokeWidth: outline, strokeLinecap: "round", strokeLinejoin: "round" } as const)
        : {})}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
      data-leafen-icon="true"
      data-leafen-icon-source={lines ? "leafen" : "phosphor"}
      data-leafen-icon-weight={weight}
      data-leafen-icon-size={size}
      data-leafen-icon-glyph={glyph}
    >
      {lines && (
        <path d={lines} fill="none" stroke="currentColor" strokeWidth={REGULAR_LINE + outline} strokeLinecap="round" strokeLinejoin="round" />
      )}
    </Glyph>
  );
}

/**
 * A mark Phosphor has no glyph for: one of its glyphs with lines drawn over
 * it on its 256-unit grid, as wide as its own and with its round ends and
 * corners. Such a mark is an action, never a chosen state, so it has no
 * filled form: it is drawn the same with `filled`.
 */
export const drawnOver = (Glyph: PhosphorGlyph, glyph: string, lines: string, { filled: _filled, ...props }: LeafenIconProps) =>
  draw(Glyph, glyph, props, lines);

/**
 * A mark of lines alone — a check, an ✕, a hash, a letter, a list. Phosphor's
 * fill for it is the mark cut out of a filled square, no chosen state of the
 * mark, so it is drawn the same with `filled`.
 */
export const lineMark = (Glyph: PhosphorGlyph, glyph: string, { filled: _filled, ...props }: LeafenIconProps) => draw(Glyph, glyph, props);
