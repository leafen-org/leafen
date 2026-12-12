export const CARD_PREVIEW_PAGE = "__page_cover";
/** The page's first block: the screen's "페이지 콘텐츠" (cardPreviewLine). */
export const CARD_PREVIEW_PAGE_CONTENT = "__page_content";
/**
 * The first picture in the page's first blocks, else its first lines
 * (cardPreviewOfPage): what the API makes and reads as page_content,
 * which the screen names "페이지 콘텐츠" too and can't choose anew.
 */
export const CARD_PREVIEW_PAGE_CONTENT_IMAGE = "__page_content_image";
export const CARD_PREVIEW_NONE = "__none";

/** How a preview of the page's content reads it: its first block, or its first blocks; none for another preview. */
export function cardPreviewContentRead(coverProperty?: string): "first" | "preview" | null {
  if (coverProperty === CARD_PREVIEW_PAGE_CONTENT) return "first";
  return coverProperty === CARD_PREVIEW_PAGE_CONTENT_IMAGE ? "preview" : null;
}

/**
 * A view's card preview when it names none: a board shows none, as a new
 * board does; a gallery the page's cover.
 */
export function defaultCardPreview(viewType?: string) {
  return viewType === "board" ? CARD_PREVIEW_NONE : CARD_PREVIEW_PAGE;
}

export function cardPreviewMode(coverProperty?: string, viewType?: string) {
  return coverProperty ?? defaultCardPreview(viewType);
}

export function hasCardPreview(coverProperty?: string, viewType?: string) {
  return cardPreviewMode(coverProperty, viewType) !== CARD_PREVIEW_NONE;
}
