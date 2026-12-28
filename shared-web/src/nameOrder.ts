// How a list by name puts its names, as the server does (leafen-drive/drive/store/names.go): signs, then numbers by
// their value, then letters — case aside —, the reader's own script first where their language reads Latin after it.
let held: { language: string; collator: Intl.Collator } | null = null;

/** Compares two names for a reader of a language. */
export function compareNames(language: string, one: string, other: string): number {
  if (held?.language !== language) held = { language, collator: new Intl.Collator(language, { numeric: true, sensitivity: "accent" }) };
  return held.collator.compare(one, other);
}
