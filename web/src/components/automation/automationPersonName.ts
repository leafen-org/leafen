import { personLabel, unknownPersonLabel } from "@/lib/peopleDirectory";
import type { WorkspacePerson } from "@/lib/workspacePeopleChoices";

/**
 * The name an automation shows for a person it names by ID — a recipient, its maker: theirs among the workspace's
 * people as they loaded, else as the people directory knows them, asked of the server once where it doesn't yet. A
 * guest reading a shared database lists no people, yet may look up by ID the people its pages and automations name,
 * so it reads them by name as a member does. Empty for one no one can find, such as a removed account; whoever draws
 * it redraws as the directory learns more (usePeopleDirectoryRevision).
 */
export function automationPersonName(id: string, people: readonly WorkspacePerson[]): string {
  const listed = people.find((person) => person.id === id)?.name;
  if (listed) return listed;
  const known = personLabel(id, undefined, false);
  return known && known !== unknownPersonLabel() ? known : "";
}
