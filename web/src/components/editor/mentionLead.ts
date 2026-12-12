import { searchLeadOf } from "@/components/search/searchLead";
import type { Page } from "@/lib/types";
import type { MentionItem, RowPageMentionCandidate } from "./blockPickerModel";

/** A page or a database row's page the reader visited, as the "@" menu offers it. */
export type MentionVisit = { page: Page; row?: undefined } | { row: RowPageMentionCandidate; page?: undefined };

/**
 * The page links with their lead first, in the "@" and "[[" menus alike: up
 * to three of the pages and database
 * rows the reader opened lately (useMentionVisits) whose titles answer the
 * words typed — the search window's lead, by its rule, the last word read
 * as still being typed (searchLeadOf), the page on screen among them — then
 * the rest the menu found without them. A
 * row the menu's
 * own search found leads as found there. Before a word is typed every page
 * and row visited leads, newest first, but the page the menu is on
 * (`current`): the pages opened last before the one written in, a database
 * row's page among them, the page itself not among the first.
 */
export function withMentionLead(found: readonly MentionItem[], visited: readonly MentionVisit[], query: string,
  item: (visit: MentionVisit) => MentionItem, current?: string): MentionItem[] {
  const lead = (query.trim() ? searchLeadOf(visited, (visit) => visit.page ? visit.page.title : visit.row.title, query)
    : visited.filter((visit) => !visit.page || visit.page.id !== current)).map(item);
  if (!lead.length) return [...found];
  const leading = new Set(lead.map(({ id }) => id));
  return [...lead, ...found.filter(({ id }) => !leading.has(id))];
}
