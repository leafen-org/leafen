/**
 * A length of the window's height for a style a script writes, in the one
 * window unit every vh and dvh length of the style sheets is written in
 * (postcss.config.mjs heightsOfTheWindow): `windowHeight(70)` is 70% of the
 * window, as 70vh in a style sheet.
 */
export function windowHeight(percent: number): string {
  return `calc(var(--window-vh, 1dvh) * ${percent})`;
}
