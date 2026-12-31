import {
  BracketsCurly as PhosphorBracketsCurly,
  TextB as PhosphorTextB,
  TextStrikethrough as PhosphorTextStrikethrough,
  TextUnderline as PhosphorTextUnderline,
  Columns as PhosphorColumns,
  ListBullets as PhosphorListBullets,
  Minus as PhosphorMinus,
  WarningCircle as PhosphorWarningCircle,
  ImageBroken as PhosphorImageBroken,
} from "@phosphor-icons/react";
import { IconSvg, iconPixels, PhosphorIconSvg, type LeafenIconProps } from "./iconPrimitives";

export * from "./blockTypeIcons";

// A text block's and the selection's marks — the block types, headings,
// lists, quote, code, the selection bar's formatting and equation, divider,
// columns and callout (moved out of index.tsx).

export const BulletedListIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorListBullets} />
);

// A quote's "인용 크기" row in the block menu: a quotation mark with two
// short lines beside it, over two full lines.
export const QuoteSizeIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="quote-size">
    <path d="M13.6 4.8h3.4M13.6 8.2h3.4M3 11.7h14M3 15.2h14" />
    <circle cx="4.7" cy="7.9" r="1.4" fill="currentColor" stroke="none" />
    <circle cx="9.8" cy="7.9" r="1.4" fill="currentColor" stroke="none" />
    <path d="M3.3 7.6c0-1.7.9-2.7 2.3-2.9M8.4 7.6c0-1.7.9-2.7 2.3-2.9" />
  </IconSvg>
);

// Code, a "</>" — the code block's mark in the "/" and "전환" menus and the
// selection bar's code mark — on its 20 box: chevrons at 45 degrees
// 1.95–18.05 across, a slash 3.7–16.25 down.
export const CodeIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="code" strokeWidth="1.25">
    <path d="M5.85 6.1 1.95 10l3.9 3.9M14.15 6.1 18.05 10l-3.9 3.9M11.65 3.7 8.35 16.25" />
  </IconSvg>
);

// A code block's wrap, on its toolbar and in its menu: a "↵", not a table
// column's U-turn wrap, in 1.25 lines with round ends: a short stem down the
// right, a rounded turn and the arrow left. Small, on the
// toolbar, its box as wide as the glyph, 12.06 of a 16 box from 1.56 across,
// the stem 3.8–7.8 down; in a menu row's 20 box the stem 4.75–9.75, its arrow
// on 11.25.
export const CodeWrapIcon = (p: LeafenIconProps) => {
  const pixels = iconPixels(p.size);
  return pixels <= 16 ? (
    <IconSvg {...p} viewBox="1.56 0 12.06 16" width={(pixels * 12.06) / 16} glyph="code-wrap-small" strokeWidth="1.25">
      <path d="M12.995 3.8V7.8A1.2 1.2 0 0 1 11.795 9H2.195M5.715 5.48 2.195 9l3.52 3.52" />
    </IconSvg>
  ) : (
    <IconSvg {...p} viewBox="0 0 20 20" glyph="code-wrap" strokeWidth="1.25">
      <path d="M16.255 4.75v5a1.5 1.5 0 0 1-1.5 1.5h-12M7.155 6.85l-4.4 4.4 4.4 4.4" />
    </IconSvg>
  );
};

// The Enter key, as a list shows what Enter picks — the add-page window's
// picked row, the formula help list, a search row: a "↵", a short line out to
// a rounded turn down the right and an arrow back left under it (a 20 box
// drawn at 14, 1.25 lines, round ends; the turn 3.25 round about 14,8, the
// arrow on 11.25 to 2.75, its arms 4.4 long). Its
// glyph name turns it with a right-to-left screen (styles.css).
export const ReturnKeyIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="arrow-elbow-down-left" strokeWidth="1.25">
    <path d="M12.58 4.75H14a3.25 3.25 0 0 1 0 6.5H2.75M7.15 6.85l-4.4 4.4 4.4 4.4" />
  </IconSvg>
);

// A code block's "언어" row: "{ }".
export const BracesIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorBracketsCurly} />
);

// The selection bar's marks, drawn as 20px glyphs, not letters: bold, italic,
// underline, strikethrough, clearing the formatting and an inline equation.
export const BoldIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg weight="bold" {...p} icon={PhosphorTextB} />
);

// Italic: a slanted stem between two short bars, the top one reaching right
// and the bottom one left (5.75–14.2 across, 4.2–15.75 down on its 20 box).
export const ItalicIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 20 20" glyph="text-italic" strokeWidth="1.25">
    <path d="M9 4.825H13.575M11.2 4.825 8.7 15.125M6.375 15.125H11" />
  </IconSvg>
);

export const UnderlineIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorTextUnderline} />
);

export const StrikethroughIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorTextStrikethrough} />
);

// The selection toolbar's marks: a T with a
// small x at its foot; a root sign over an x; a face open at its lower
// right, where a plus is.
export const ClearFormattingIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="clear-formatting">
    <path d="M5 5.88h7.2M8.6 5.88v8.24" />
    <path d="M11.96 10.04l3.36 3.36M15.32 10.04l-3.36 3.36" />
  </IconSvg>
);

/**
 * A disclosure's caret, one filled triangle with round corners turned to
 * point right: a toggle's, a library row's, a sub-item's and a group's alike.
 */
export const ToggleCaretIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="toggle-caret">
    <path d="M5.25 15.165a.8.8 0 0 0 1.203.69l8.854-5.164a.8.8 0 0 0 0-1.382L6.453 4.144a.8.8 0 0 0-1.203.691z" fill="currentColor" stroke="none" />
  </IconSvg>
);

/**
 * The sidebar's disclosure, a chevron: a 1.5 line with round ends filled as one shape, 7.6 by
 * 4.38 of a 12px box, pointing down; turned a quarter to point right
 * (SidebarChevronRight), as a page row's, a teamspace's and a section's
 * name's are while folded. A phone filter sheet's condition takes it at 14px.
 * Trimmed, its box is its glyph's 10.15 of 16 across, as beside a member's
 * role.
 */
const SIDEBAR_CHEVRON = "M7.47 10.93a.75.75 0 0 0 1.06 0l4.32-4.32a.75.75 0 1 0-1.06-1.06L8 9.34 4.21 5.55a.75.75 0 0 0-1.06 1.06z";
export const SidebarChevronDown = (p: LeafenIconProps) => (
  <IconSvg glyphWidth={10.15} {...p} glyph="sidebar-chevron-down">
    <path d={SIDEBAR_CHEVRON} transform="translate(2 2)" fill="currentColor" stroke="none" />
  </IconSvg>
);
/**
 * A thinner chevron: beside a member's count of teamspaces in settings, trimmed to its glyph's
 * 9.88 of 16 across, 14px tall.
 */
export const CountChevronDown = (p: LeafenIconProps) => (
  <IconSvg glyphWidth={9.88} {...p} glyph="count-chevron-down">
    <path d="m12.76 6.52-4.32 4.32a.62.62 0 0 1-.44.18.62.62 0 0 1-.44-.18L3.24 6.52a.63.63 0 0 1 0-.88c.24-.24.64-.24.88 0L8 9.52l3.88-3.88c.24-.24.64-.24.88 0s.24.64 0 .88"
      transform="translate(2 2)" fill="currentColor" stroke="none" />
  </IconSvg>
);
/**
 * The "⌄" of a blue split button ("새로 만들기 ⌄", the layout builder's
 * "모든 페이지에 적용 ⌄"): its filled chevron (10.04 by 5.72 at 16px) on its
 * 20-unit view, a phone's its thin one (`thin`, 11.11 by 6.26 at 18px) on its
 * 16-unit view; either box 2px down in the button's line, so the
 * mark sits a pixel under the button's middle.
 */
const SPLIT_CHEVRON = "M9.381 13.619a.875.875 0 0 0 1.238 0l5.4-5.4A.875.875 0 1 0 14.78 6.98L10 11.763 5.219 6.98A.875.875 0 1 0 3.98 8.22z";
export const SplitChevronDown = ({ thin = false, style, ...p }: LeafenIconProps & { thin?: boolean }) => thin
  ? <CountChevronDown {...p} style={{ marginBlockStart: 2, ...style }} />
  : <FillChevronDown {...p} style={{ marginBlockStart: 2, ...style }} glyph="split-chevron-down" />;
/**
 * The filled chevron itself on its 20-unit view, at the size its place
 * draws it: a split button's above, and a private page's place in the top
 * bar at 11px.
 */
export const FillChevronDown = ({ glyph = "fill-chevron-down", ...p }: LeafenIconProps & { glyph?: string }) => (
  <IconSvg viewBox="0 0 20 20" {...p} glyph={glyph}>
    <path d={SPLIT_CHEVRON} fill="currentColor" stroke="none" />
  </IconSvg>
);
/**
 * The chevron at a badge's end (beside a sidebar preset's "기본"), its
 * 20-unit one drawn whole in the box: its 16px box as wide as its ink's 12.06
 * of 20 units, 9.65px; the line 1.25
 * units with round ends, 4.6 to 15.4 across and down to 13.
 */
export const BadgeChevronDown = ({ size = "small", pixels, ...p }: LeafenIconProps) => {
  const drawn = pixels ?? iconPixels(size);
  return (
    <IconSvg {...p} size={size} pixels={pixels} glyph="badge-chevron-down" viewBox="3.97 0 12.06 20" width={(drawn * 12.06) / 20}
      strokeWidth={1.25}>
      <path d="M4.6 7.6 10 13l5.4-5.4" />
    </IconSvg>
  );
};

export const SidebarChevronRight = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="sidebar-chevron-right">
    <path d={SIDEBAR_CHEVRON} transform="translate(2 2) rotate(-90 8 8)" fill="currentColor" stroke="none" />
  </IconSvg>
);

export const InlineEquationIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="inline-equation">
    <path d="M3.28 11.6l1.6 2.72L8.72 5.4h8.04" />
    <path d="M10.36 7.96l5.12 6.68M15.52 8l-5.2 6.6" />
  </IconSvg>
);

export const AddReactionIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="add-reaction">
    <path d="M15.29 8.28A5.56 5.56 0 1 0 10.49 15.54" />
    <circle cx="7.84" cy="8.72" r="0.7" fill="currentColor" stroke="none" />
    <circle cx="12.16" cy="8.72" r="0.7" fill="currentColor" stroke="none" />
    <path d="M8.08 11.12Q10 14.24 11.92 11.12" />
    <path d="M14.8 12.84v3.92M12.84 14.8h3.92" />
  </IconSvg>
);

export const DividerIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorMinus} />
);

export const MinusIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorMinus} />
);

export const ColumnsIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorColumns} />
);

// An image that couldn't be loaded: a picture with a mark on it.
export const ImageBrokenIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorImageBroken} />
);

export const CalloutIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorWarningCircle} />
);

/** A warning's mark in a card that asks before something can't be undone. */
export const WarningCircleIcon = CalloutIcon;

/**
 * The thin cross that takes a chosen option out of a field (a select cell's
 * chip, a quick filter's and an advanced filter rule's option chips alike,
 * in the secondary icon colour): on a 20-unit view two 1.25 lines with
 * round ends from 4.75 to 15.25, so 9.4 of 16 across. Drawn here on the
 * 16-unit view, a 1px line at 16.
 */
export const XMarkIcon = (p: LeafenIconProps) => (
  <IconSvg line={1} {...p} glyph="x-mark">
    <path d="M5.8 5.8 14.2 14.2M14.2 5.8 5.8 14.2" />
  </IconSvg>
);

/**
 * The cross a round close draws in its circle (a window's, a settings
 * panel's, a picker's): as thick as the plain ✕ (X), whose box it leaves
 * wider room in — 10 of 16 across, so 8.75 at 14.
 */
export const RoundCloseIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} viewBox="0 0 16 16" glyph="round-close" line={1.3}>
    <path d="M3.65 3.65 12.35 12.35M12.35 3.65 3.65 12.35" />
  </IconSvg>
);

/**
 * The straight arrows a single sort's pill leads with: a 1.49 stem and a 45° head 7.58 across, 9.09 by 11.5 of 16,
 * trimmed to 9.09 across.
 */
export const StraightArrowUp = (p: LeafenIconProps) => (
  <IconSvg glyphWidth={9.09} {...p} glyph="straight-arrow-up" line={1.49}>
    <path d="M10 5v10M6.21 8.79 10 5l3.79 3.79" />
  </IconSvg>
);
export const StraightArrowDown = (p: LeafenIconProps) => (
  <IconSvg glyphWidth={9.09} {...p} glyph="straight-arrow-down" line={1.49}>
    <path d="M10 15V5M6.21 11.21 10 15l3.79-3.79" />
  </IconSvg>
);
