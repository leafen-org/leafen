/**
 * Whether a database item's values take no changes from the reader: its page
 * is locked for them, or its sharing is unlinked from its database's and
 * they may only view it.
 */
export function rowValuesLocked(row: { lockedForMe?: boolean; readOnlyForMe?: boolean } | undefined): boolean {
  return Boolean(row?.lockedForMe || row?.readOnlyForMe);
}

/**
 * Whether a view only shows a database item's values: the view takes no edits
 * from the reader, and the item isn't shared with them to edit on its own
 * (editableForMe) — one that is takes their edits there, the database's
 * other items only shown, its relations staying the database's editors'.
 */
export function rowValuesReadOnly(readOnly: boolean, row: { editableForMe?: boolean } | undefined, type?: string): boolean {
  return readOnly && (!row?.editableForMe || type === "relation");
}
