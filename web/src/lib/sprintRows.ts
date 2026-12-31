import type { GraphDataSource, GraphProperty, GraphRowValue } from "@/contentGraph";
import { i18next } from "@/i18n";
import { NEW_SPRINT_NAMES } from "@/lib/newSprintNames.generated";

/** What a new sprint is called until it is named. */
export function newSprintName() {
  return String(i18next.t("databaseView:newSprint"));
}

/** A title still reading as a new sprint's, in whichever language its template was made, which typing replaces. */
export function isNewSprintName(title: string | null | undefined) {
  return Boolean(title && NEW_SPRINT_NAMES.has(title));
}

/**
 * What a row made by hand in a Sprints database starts with ("+ 새
 * 스프린트"): a future sprint. Its name, the runner and its page are its
 * template's (database_sprint_template.go), and a row made from none has none
 * of them. Nothing for another database.
 */
export function newSprintRowStart(source: Pick<GraphDataSource, "sprintStatusPropertyId" | "sprintFutureOptionId"> | undefined, titlePropertyId: string) {
  if (!source?.sprintStatusPropertyId || !source.sprintFutureOptionId) return null;
  const values: Record<string, GraphRowValue> = {
    [titlePropertyId]: { type: "title", value: "" },
    [source.sprintStatusPropertyId]: { type: "status", value: source.sprintFutureOptionId },
  };
  return { values, look: {} };
}

/** The values a new template starts with, as the server gives it them (databaseSprintTemplateValues): a Sprints database's, a future sprint's status. */
export function newTemplateProperties(properties: readonly Pick<GraphProperty, "id" | "sprintManaged">[]): Record<string, unknown> {
  const status = properties.find(({ sprintManaged }) => sprintManaged === "sprintStatus");
  return status ? { [status.id]: "sprint-future" } : {};
}
