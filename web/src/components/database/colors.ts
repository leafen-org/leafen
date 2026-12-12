// Named color → chip background/text, using the global color tokens.

/** The ten option colors, in the order the server's new-option rule lists them (notionDatabaseRowPageNewOptionColors). */
export const COLOR_NAMES = [
  "default",
  "gray",
  "brown",
  "orange",
  "yellow",
  "green",
  "blue",
  "purple",
  "pink",
  "red",
] as const;

export type ColorName = (typeof COLOR_NAMES)[number];

/** An option's pill: its color's see-through wash and text (app/optionColors.css). */
/**
 * The color ticked among an option's colors: none for a status option whose
 * color is its group's.
 */
export function chosenOptionColor(option: { color?: string; colorFromGroup?: boolean }): string | undefined {
  return option.colorFromGroup ? "" : option.color;
}

/** An option given a color: its own from then on. */
export function recoloredOption<T extends { color: string; colorFromGroup?: boolean }>(option: T, color: string): T {
  return { ...option, color, colorFromGroup: undefined };
}

export function chipStyle(color?: string): React.CSSProperties {
  const name = color && (COLOR_NAMES as readonly string[]).includes(color) ? color : "default";
  return {
    background: `var(--c-chip-bg-${name})`,
    color: `var(--c-chip-text-${name})`,
    // A status's dot is in its color's accent, gray for its default.
    "--chip-accent": `var(--c-accent-${name === "default" ? "gray" : name})`,
  } as React.CSSProperties;
}

/**
 * A new option's color, beside the property's options (taken): one none of
 * them has yet, by chance, and once all ten are taken any of them, "default"
 * among them — the rule the server colors one by (databaseNewOptionColor).
 */
export function newOptionColor(taken: readonly { color?: string }[] = []): ColorName {
  const used = new Set(taken.map((option) => option.color));
  const free = COLOR_NAMES.filter((color) => !used.has(color));
  const from = free.length > 0 ? free : COLOR_NAMES;
  return from[Math.floor(Math.random() * from.length)];
}
