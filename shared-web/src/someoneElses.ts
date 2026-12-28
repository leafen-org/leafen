// Whose an item of the drive is, for what its screens and the editors' homes
// do with it: the one judgment, so that they offer the same of the same file.

/**
 * Whether an item is someone else's, shared with the person and in no shared drive. A list that isn't of the folder it is
 * in — Recent, a search, a kind's home — takes it out of the person's own views, whichever way it reached them: its owner
 * alone puts it in the trash, which is the owner's.
 */
export const isSomeoneElses = (item: { ownedByMe?: boolean; driveId?: string }): boolean => item.ownedByMe === false && !item.driveId;
