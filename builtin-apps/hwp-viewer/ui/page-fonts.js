// The fonts a page of a Hangul file is drawn in, which a canvas doesn't wait for: named in its SVG, each with those it
// falls back to, and come from this app's own files as they are first drawn with (style.css).

const LETTERS = "가A";

/** The fonts a page's SVG names. */
export const fontsIn = (markup) =>
  [...new Set([...markup.matchAll(/font-family="([^"]+)"/gu)].map(([, family]) => `16px ${family.replaceAll("&quot;", '"').replaceAll("&apos;", "'")}`))];

/** Whether a canvas draws with them now. */
export const fontsHere = (fonts) => fonts.every((font) => document.fonts.check(font, LETTERS));

/** Done once they are here; one that doesn't come is drawn as what stands in for it. */
export const fontsCome = (fonts) => Promise.all(fonts.map((font) => document.fonts.load(font, LETTERS).catch(() => undefined)));
