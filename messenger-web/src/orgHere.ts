// What the reader's organization is called, in their language: the server's own
// name, which the messenger's lines written in English name in English.
import type { Place } from "./sidebar";

let here = { id: "", name: "" };
let places = new Set<string>();

/** Keeps it, and the workspaces of it, as the workspace is read. */
export function keepOrg(id: string, name: string, of: Pick<Place, "id">[]) {
  here = { id, name };
  places = new Set(of.map((one) => one.id));
}

/** The organization a line names (said): the reader's by its name in their language, another server's as the line names it.
 * A line says whose workspaces it is of (org); one from before that is told by the workspace of whoever it is of (team),
 * where it says one. */
export function orgSaid(said: string, line: { org?: string; team?: string }): string {
  const own = line.org ? line.org === here.id : !line.team || places.has(line.team);
  return own && here.name ? here.name : said;
}
