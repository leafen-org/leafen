import { AddToPageIcon, CloudUploadIcon, Download, type GlyphFrame } from "@/icons/leafen";
import { outlinedFrame } from "@/icons/leafen/iconPrimitives";

// The marks before a file preview head's words ("다운로드하기", "페이지에
// 추가"): 16px high and as wide as their ink, 6px before the words, so a
// button is its ink and its words between its 7px sides. The download's arrow
// over its tray 10.6 by 11.75, 1.75 down; the add-to-page's square 11 across,
// 2.5 down. Each [x, y, width, height] on a 20 box at 16px, drawn from the
// glyph's own extent on the same box.
const DOWNLOAD_MARK: GlyphFrame = outlinedFrame({ drawn: [2.5, 1.875, 15, 15], target: [0, 2.1875, 13.25, 14.6875] });
const ADD_TO_PAGE_MARK: GlyphFrame = outlinedFrame({ drawn: [2.5, 2.5, 15, 15], target: [0, 3.125, 13.75, 13.75] });

export function PreviewDownloadMark() {
  return <Download size="small" trim frame={DOWNLOAD_MARK} aria-hidden="true" />;
}

export function PreviewAddToPageMark() {
  return <AddToPageIcon size="small" trim frame={ADD_TO_PAGE_MARK} aria-hidden="true" />;
}

/** "Drive에 사본 저장": a cloud with an arrow up, the block menu's mark for it. */
export function PreviewDriveCopyMark() {
  return <CloudUploadIcon size="small" aria-hidden="true" />;
}
