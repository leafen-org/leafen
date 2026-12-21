/** The widths the server makes a photo's preview at (product_file_preview.go). */
const FILE_PREVIEW_WIDTHS = [512, 1024, 2048] as const;
export type FilePreviewWidth = (typeof FILE_PREVIEW_WIDTHS)[number];

/**
 * The preview width for a place shown so many CSS pixels wide: twice as many
 * pixels, so a picture stays sharp on any screen (1640 for an 821px window,
 * 750 for a 375px phone).
 */
export function filePreviewWidth(cssPixels: number): FilePreviewWidth {
  return FILE_PREVIEW_WIDTHS.find((width) => width >= cssPixels * 2) ?? 2048;
}

/** A stored file's address asking for a preview width: only Leafen's own file routes take one. */
export function withPreviewWidth(url: string, width: FilePreviewWidth | undefined) {
  if (!width || !url || !(url.includes("/file-capabilities/") || url.includes("/public-content/"))) return url;
  return `${url}${url.includes("?") ? "&" : "?"}w=${width}`;
}
