// The letters a person's round picture shows where they have no photo, the
// same in every service's head: the first two of a Korean name (이지수 → 이지),
// as Korean names are said by their first syllables, else the first letter.

/** The letters of a name for its round picture; "?" for no name. */
export function initials(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return "?";
  return [...trimmed].slice(0, /[가-힣]/.test(trimmed) ? 2 : 1).join("").toUpperCase();
}
