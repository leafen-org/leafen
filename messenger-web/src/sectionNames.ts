// The reader's own sections as the search names them ("in:≡ Projects"): each by
// its ID in the line searched, by its name on the screen. They are the
// reader's alone, so a line with someone else's names none.
import { useSyncExternalStore } from "react";

import type { Section } from "./useSections";
import { words } from "./words";

let kept: Section[] = [];
const listeners = new Set<() => void>();

/** Keeps the reader's sections as they are now. */
export function keepSections(sections: Section[]) {
  kept = sections;
  listeners.forEach((listener) => listener());
}

/** Those a search may keep to: Starred and the reader's own, with something in them. */
export function useSearchedSections(): Section[] {
  const now = useSyncExternalStore((listener) => (listeners.add(listener), () => void listeners.delete(listener)), () => kept);
  return now.filter((one) => (one.type === "standard" || one.type === "stars") && one.ids.length > 0);
}

/** What a section is called: Starred by the screen's word for it. */
export const sectionName = (section: Pick<Section, "type" | "name">) => (section.type === "stars" ? words()("starredSection") : section.name);

/** The name of the section a search's line names. */
export function sectionSearched(id: string): string {
  const found = kept.find((one) => one.id === id || (one.type === id && id === "stars"));
  return found ? sectionName(found) : words()("searchSectionUnknown");
}
