import {
  ArrowCircleDown as PhosphorArrowCircleDown,
  ArrowsCounterClockwise as PhosphorArrowsCounterClockwise,
  HandTap as PhosphorHandTap,
  MagnifyingGlassMinus as PhosphorMagnifyingGlassMinus,
  MagnifyingGlassPlus as PhosphorMagnifyingGlassPlus,
  WarningCircle as PhosphorWarningCircle,
} from "@phosphor-icons/react";
import { IconSvg, PhosphorIconSvg, type LeafenIconProps } from "./iconPrimitives";

// An image block's marks in its menu and hover tools, drawn by Leafen:
// replace is a loop, download an arrow in a
// circle, caption a picture over two lines, a link a chain with a plus, alt
// text a box with an A, full screen a magnifier with a plus, and alignment a
// picture between two lines, placed left, centered or right.
export const ImageReplaceIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorArrowsCounterClockwise} />
);

/** A circle with an arrow down: the picture view's download. */
export const DownloadCircleIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorArrowCircleDown} />
);

export const ZoomInIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorMagnifyingGlassPlus} />
);

/** A magnifier with a minus: "축소" in a PDF's preview. */
export const ZoomOutIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorMagnifyingGlassMinus} />
);

/** A finger tapping: "상호 작용" over a document's embed. */
export const HandTapIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorHandTap} />
);

export const CaptionIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="caption">
    <rect x="5" y="3.6" width="10" height="7.2" rx="1.6" />
    <path d="M4 13.6h12" />
    <path d="M4 16.2h8" />
  </IconSvg>
);

// "코드 복사하기": a rounded square open at its lower right — its right side
// stopping a third of the way down, its foot a third of the way across — and
// a "</>" standing over that open corner, half out of the square.
export const CodeCopyIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="code-copy">
    <path d="M8.1 15H6.2a1.2 1.2 0 0 1-1.2-1.2V6.2a1.2 1.2 0 0 1 1.2-1.2h7.6a1.2 1.2 0 0 1 1.2 1.2v1.6" />
    <path d="M10.5 10.6l-1.9 1.9 1.9 1.9" />
    <path d="M15.1 10.6l1.9 1.9-1.9 1.9" />
    <path d="M13.8 9.4l-2 7" />
  </IconSvg>
);

export const LinkPlusIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="link-plus">
    <path d="M8.4 11.6l3.2-3.2" />
    <path d="M10.6 6.4l1-1a2.5 2.5 0 0 1 3.5 3.5l-1 1" />
    <path d="M9.4 13.6l-1 1a2.5 2.5 0 0 1-3.5-3.5l1-1" />
    <path d="M14.6 12.6v4.4M12.4 14.8h4.4" />
  </IconSvg>
);

export const AltTextIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="alt-text">
    <rect x="3.6" y="5" width="12.8" height="10" rx="1.8" />
    <path d="M6.8 12.6l1.9-5 1.9 5M7.4 11h2.6" />
    <path d="M12.6 7.6v5h1.4" />
  </IconSvg>
);

/** "ALT" in strokes, the mark a picture with alt text shows at its foot (ImageAltBadge). */
export const AltBadgeIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="alt-badge">
    <path d="M2.4 13.4l2.3-6.8 2.3 6.8M3.2 11.2h3" />
    <path d="M9.2 6.6v6.8h3" />
    <path d="M13.4 6.6h4.2M15.5 6.6v6.8" />
  </IconSvg>
);

const ALIGN_X = { left: 4, center: 6.5, right: 9 } as const;

export const ImageAlignIcon = ({ align, ...p }: LeafenIconProps & { align: keyof typeof ALIGN_X }) => (
  <IconSvg {...p} glyph={`image-align-${align}`}>
    <path d="M4 4.4h12" />
    <rect x={ALIGN_X[align]} y="7" width="7" height="6" rx="1.3" />
    <path d="M4 15.6h12" />
  </IconSvg>
);

/** A crop's ratio button: a square over a circle's corner. */
export const AspectRatioIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="aspect-ratio">
    <rect x="6.75" y="6.75" width="10.5" height="10.5" rx="1.5" />
    <path d="M6.75 13.6A5.75 5.75 0 1 1 13.6 6.75" />
  </IconSvg>
);

/** A filled circle with "!": the mark on an embed that can't be previewed. */
export const ExclamationCircleFillIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg weight="fill" {...p} icon={PhosphorWarningCircle} />
);

// A phone's picture view's marks: a thin × 11.8 across in its head,
// and in its foot share's three filled nodes 14.1 by 15.6 and download's
// arrow onto a line 13.3 by 15.6.
export const PictureCloseIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="picture-close">
    <path d="M5.3 5.3l9.4 9.4M14.7 5.3l-9.4 9.4" />
  </IconSvg>
);

export const PictureShareIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="picture-share">
    <path d="M13.75 5.62L6.25 10l7.5 4.38" />
    <g fill="currentColor" stroke="none">
      <circle cx="13.75" cy="5.62" r="1.87" />
      <circle cx="6.25" cy="10" r="1.87" />
      <circle cx="13.75" cy="14.38" r="1.87" />
    </g>
  </IconSvg>
);

export const PictureDownloadIcon = (p: LeafenIconProps) => (
  <IconSvg {...p} glyph="picture-download">
    <path d="M10 4.3v9.3M6 9.6l4 4 4-4M5.2 15.7h9.6" />
  </IconSvg>
);
