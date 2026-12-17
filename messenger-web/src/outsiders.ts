// Who of the people read is of another organization, met in a shared
// channel: known as people are read (the workspace, one met since), so the
// sidebar lists one only with a direct message of theirs, as Slack's lists
// those the reader talked with — never everyone of another organization.
const outside = new Set<string>();

/** Keeps who of some people read is of another organization. */
export function keepOutsiders(people: { id: string; is_external?: boolean }[]) {
  for (const one of people) {
    if (one.is_external) outside.add(one.id);
    else outside.delete(one.id);
  }
}

export function isOutsider(id: string): boolean {
  return outside.has(id);
}
