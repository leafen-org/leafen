import { useId } from "react";
import { ICON_SIZES, type LeafenIconProps } from "./iconPrimitives";

/**
 * A page's glyph, Leafen's own drawing, the same in a sidebar row's 18px
 * box, a page link's and a filter chip's: a sheet with its top corner folded
 * down, as tall as its box and 0.77 of it across, centred.
 * Its outline is 0.082 of the box and its corners round 0.14, the fold and a
 * page's lines 0.072, so its lines grow and shrink with the box. A page with
 * anything in it has two lines in its lower half, 0.61 and
 * 0.78 down and 0.43 across; an empty one has none. Its view is the glyph's
 * own bounds, 15.4 by 20 on a 20 grid: in a
 * square box it fills the height, centred; a place that sets the box
 * otherwise (a home card's, HomeView.module.css) gets its own size there.
 * Trimmed (`trim`, a filter pill's — the trash's and the search's "검색
 * 범위") its box is `glyphWidth` of a 16px box across and the size's height,
 * the sheet centred in it at that width.
 */
function PageSheet({ lines, glyph, size = "small", pixels: ownPixels, weight: _weight, frame: _frame, trim = false,
  glyphWidth = 16, artboard = false, arrow = false, ...rest }: LeafenIconProps & { lines: boolean; glyph: string; artboard?: boolean; arrow?: boolean }) {
  const pixels = ownPixels ?? ICON_SIZES[size];
  return (
    <svg
      width={trim ? (pixels * glyphWidth) / 16 : pixels}
      height={pixels}
      viewBox={artboard ? ARTBOARD_VIEW : "2.3 0 15.4 20"}
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      {...rest}
      data-leafen-icon="true"
      data-leafen-icon-source="leafen"
      data-leafen-icon-size={size}
      data-leafen-icon-glyph={glyph}
    >
      <path strokeWidth={1.64} d="M5.1 0.82H10.96L16.88 6.74V17.2A1.98 1.98 0 0 1 14.9 19.18H5.1A1.98 1.98 0 0 1 3.12 17.2V2.8A1.98 1.98 0 0 1 5.1 0.82Z" />
      <path strokeWidth={1.44} d="M10.64 0.82V5.4A1.6 1.6 0 0 0 12.24 7H16.88" />
      {lines ? <path strokeWidth={1.44} d="M6.4 12.29H13.6M6.4 15.57H13.6" /> : null}
      {arrow ? <path strokeWidth={1.44} d="M10 15.97V9.28M6.66 12.56L10 9.28L13.34 12.56" /> : null}
    </svg>
  );
}

// A menu row's page (`artboard`: the "/" menu's "페이지") is the same sheet on
// the 20-unit menu box, 0.7625 of it and centred (11.75 by 15.25 from 4.13,
// 2.38 at 20px, lines 1.25 and 1.1), standing among the other block marks
// rather than filling the row's box.
const ARTBOARD_VIEW = "-3.115 -3.115 26.23 26.23";

/** A page with something in it: the sheet with its lines (PageSheet). */
export const FileText = (p: LeafenIconProps & { artboard?: boolean }) => <PageSheet {...p} lines glyph="page" />;

/** A page with nothing in it yet: the sheet alone (PageSheet). */
export const FileBlank = (p: LeafenIconProps) => <PageSheet {...p} lines={false} glyph="page-empty" />;

/**
 * A page drawn solid, as the library marks its name column — its table's
 * head, its "정렬" and "필터" lists: the sheet (PageSheet) filled, its folded corner set apart from it
 * by the fold's line cut through.
 */
export function FileSolid({ size = "small", pixels: ownPixels, weight: _weight, frame: _frame, trim: _trim, glyphWidth: _glyphWidth,
  ...rest }: LeafenIconProps) {
  const pixels = ownPixels ?? ICON_SIZES[size];
  const fold = `page-solid-fold-${useId().replace(/:/g, "")}`;
  return (
    <svg width={pixels} height={pixels} viewBox="2.3 0 15.4 20" fill="currentColor" stroke="currentColor" strokeLinecap="round"
      strokeLinejoin="round" aria-hidden="true" {...rest} data-leafen-icon="true" data-leafen-icon-source="leafen"
      data-leafen-icon-size={size} data-leafen-icon-glyph="page-solid">
      <mask id={fold} maskUnits="userSpaceOnUse" x="0" y="0" width="20" height="20">
        <rect width="20" height="20" fill="white" stroke="none" />
        <path fill="none" stroke="black" strokeWidth={1.44} d="M10.64 0.82V5.4A1.6 1.6 0 0 0 12.24 7H16.88" />
      </mask>
      <path mask={`url(#${fold})`} strokeWidth={1.64}
        d="M5.1 0.82H10.96L16.88 6.74V17.2A1.98 1.98 0 0 1 14.9 19.18H5.1A1.98 1.98 0 0 1 3.12 17.2V2.8A1.98 1.98 0 0 1 5.1 0.82Z" />
    </svg>
  );
}

// A file row's mark (fileKindIcon) is the sheet on the menu's plate rather
// than filling its box, a document's page and another file's page with an
// arrow up (`arrow`, 0.53 of the sheet across, centred 0.63 down it) alike:
// 12.9 by 16.8 from 4.5, 2.6 in its 22px box (a docx's, a zip's, a text
// file's, a script's), and grown with the box where a touch row draws it larger.
/** A document's file row: the page with its lines. */
export const FileRowPage = (p: LeafenIconProps) => <PageSheet {...p} lines artboard glyph="page" />;
/** A file of no kind's row: the page with an arrow up. */
export const FileRowUpload = (p: LeafenIconProps) => <PageSheet {...p} lines={false} arrow artboard glyph="page-arrow-up" />;
