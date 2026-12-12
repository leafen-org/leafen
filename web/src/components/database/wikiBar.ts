import { pageHidesProperty, rowPagePropertyOrder } from "./rowPropertiesModel";

/** More than this many in a wiki's bar scroll sideways, each to 200 (wikiBarWidth). */
export const WIKI_BAR_ROOMY = 3;

/**
 * A wiki page's properties as its bar under the title and its "⋯" share
 * them: in its pages' order (rowPagePropertyOrder), those its "속성 표시 여부"
 * shows — always, or while they hold a value — stand in the bar and the
 * others go under "⋯", moving the moment a value comes or goes; the wiki's
 * nesting (`hidden`) in neither. A version preview reads its version's
 * values so.
 */
export function wikiBarProperties<P extends { id: string; type: string; name: string; config?: unknown }>(
  properties: readonly P[], hidden: readonly string[], empty: (property: P) => boolean,
): { bar: P[]; more: P[] } {
  const bar: P[] = [], more: P[] = [];
  const listed = properties.filter((property) => property.type !== "title" && !hidden.includes(property.id));
  for (const { property } of rowPagePropertyOrder(listed.map((property) => ({ property })))) {
    (pageHidesProperty(property, () => empty(property)) ? more : bar).push(property);
  }
  return { bar, more };
}

// The widest a property of three or fewer grows, by its type; a text
// takes the line's rest.
const ROOMY_WIDTHS: Readonly<Record<string, number>> = {
  person: 350, select: 280, multi_select: 280, verification: 250, date: 200, url: 200, number: 150,
};

/**
 * The widest a property in a wiki's bar or a page's pinned line grows:
 * with more than three, 200 each, the line scrolling sideways; with three
 * or fewer, by its type, a text taking the rest of the line ("line"). A
 * type not measured takes 200.
 */
export function wikiBarWidth(type: string, count: number): number | "line" {
  if (count > WIKI_BAR_ROOMY) return 200;
  return type === "rich_text" ? "line" : ROOMY_WIDTHS[type] ?? 200;
}
