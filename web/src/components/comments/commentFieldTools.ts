/**
 * When a new comment's field shows its tools (📎, @ and send): while it has
 * the focus or holds a draft — words or files. An empty field left alone
 * shows none, though it had the focus before or a comment was sent from it. The layout builder's preview of that discussion draws
 * such a field, never focused nor typed in, so it shows none either.
 */
export function commentFieldToolsShown(field: { focused: boolean; draftEmpty: boolean; files: number }): boolean {
  return field.focused || !field.draftEmpty || field.files > 0;
}

/** The field a preview draws: not focused, nothing typed, no files. */
export const PREVIEW_COMMENT_FIELD = { focused: false, draftEmpty: true, files: 0 } as const;
