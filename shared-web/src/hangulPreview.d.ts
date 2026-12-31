/**
 * A Hangul file as its engine wrote it, with the preview of what is in it now: `page` gives its first page as the engine
 * draws it, an SVG; without it, or where that can't be drawn, the preview has no picture. `imageOf` makes an image of
 * that drawing, where it isn't one as it is.
 */
export function withPreview(bytes: Uint8Array, page: (() => Promise<string>) | null, imageOf?: (svg: string) => Promise<HTMLImageElement | null>): Promise<Uint8Array>;
/** The same as the file's page is left, when nothing can be waited for: the words of the preview made last, and no picture. Null where one a password keeps shut can't be written so. */
export function withPreviewAtOnce(bytes: Uint8Array, shut: boolean): Promise<Uint8Array | null>;
/** The fonts the engine writes a formula's letters in, which no drawing of a page has in it. */
export const formulaFonts: string[];
