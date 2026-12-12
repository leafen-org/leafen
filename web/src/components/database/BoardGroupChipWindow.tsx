import type { GraphProperty, GraphRow } from "@/contentGraph";
import type { SelectOption } from "@/lib/types";
import type { BoardViewOperationContext, BoardViewOperations } from "./BoardView";
import { GroupRename } from "./GroupNameField";
import { chipPerson, GroupPersonPicker } from "./GroupPersonPicker";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { rowValuesLocked } from "./rowValuesLocked";
import { personGroupGiven } from "./viewGroupMove";

export { chipPerson };

/**
 * What a board column's or sub-group's name chip opens: an option's name
 * field, renaming it in place (GroupRename), or a person's people, giving
 * the group another person (GroupPersonPicker).
 */
export function BoardGroupChipWindow({ property, optionId, name, returnTo, environment, has, onRename, onGive, onClose }: {
  property: GraphProperty; optionId: string; name: string; returnTo: HTMLElement;
  /** What a person's list reads. */
  environment?: PropertyCellEnvironment;
  /** Whether a person has a group on the board already. */
  has(personId: string): boolean;
  onRename(options: SelectOption[]): void;
  onGive(personId: string): void;
  onClose(): void;
}) {
  const person = chipPerson(property, optionId);
  if (person) return environment ? <GroupPersonPicker environment={environment} personId={person} returnTo={returnTo} has={has} onGive={onGive} onClose={onClose} /> : null;
  return <GroupRename property={property} optionId={optionId} name={name} returnTo={returnTo} onRename={onRename} onClose={onClose} />;
}

/**
 * The cards of a person's column or sub-group given another person
 * (personGroupGiven): their values only, each card in its place, written
 * together as one step of ⌘Z that leaves no card chosen; a card whose page
 * is locked, or that the reader may only view, keeps its own, as a card
 * dragged does.
 */
export function givePersonGroup(operations: Pick<BoardViewOperations, "commitRows" | "setRowProperty">, context: BoardViewOperationContext,
  { property, rows, from, to }: { property: GraphProperty; rows: readonly GraphRow[]; from: string; to: string }) {
  const given = personGroupGiven(property, rows.filter((row) => !rowValuesLocked(row)), from, to);
  if (!given.length) return Promise.resolve();
  return operations.commitRows ? operations.commitRows(given, context)
    : Promise.all(given.map((row) => operations.setRowProperty(row.id, property.id, row.values[property.id]?.value, context))).then(() => undefined);
}
