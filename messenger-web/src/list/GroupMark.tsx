// What a group of a list's items stands under: its choice's chip, a rating's
// emoji so many times, or its name.
import { EmojiFace } from "../EmojiFace";
import { ChoiceChip } from "./Cell";
import type { Group } from "./model";

export function GroupMark({ group }: { group: Group }) {
  if (group.color) return <ChoiceChip choice={{ value: group.key, label: group.label, color: group.color }} />;
  if (group.rating) {
    return <strong aria-label={group.label}>{Array.from({ length: group.rating }, (_, at) => <EmojiFace key={at} name={group.emoji ?? ":star:"} />)}</strong>;
  }
  return <strong>{group.label}</strong>;
}
