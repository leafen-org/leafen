import type { DatabaseAutomationDefinition } from "@/lib/types";

// A database's automations list last changed first: one saved, or turned on or
// off, is on top the next time the list is read.
const editedAt = (automation: DatabaseAutomationDefinition) =>
  Date.parse(automation.updatedAt ?? automation.createdAt ?? "") || 0;

export const lastEditedFirst = (left: DatabaseAutomationDefinition, right: DatabaseAutomationDefinition) =>
  editedAt(right) - editedAt(left) || left.id.localeCompare(right.id);

/**
 * A list read again while it is open: the ones it shows keep their places,
 * so a card turned on or off here doesn't jump away under the pointer, and
 * any it didn't show yet go on top.
 */
export function keepingShownOrder(shown: readonly DatabaseAutomationDefinition[], read: readonly DatabaseAutomationDefinition[]) {
  const place = new Map(shown.map((automation, index) => [automation.id, index]));
  const fresh = read.filter(({ id }) => !place.has(id)).sort(lastEditedFirst);
  const kept = read.filter(({ id }) => place.has(id)).sort((left, right) => place.get(left.id)! - place.get(right.id)!);
  return [...fresh, ...kept];
}
