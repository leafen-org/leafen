/** Whether a Word file is as Google Docs wrote it, whose times are universal ones: by its parts' names and its document's part as text, which is asked for only where the names leave it open. */
export function googleWrote(names: readonly string[], document: () => Promise<string> | string): Promise<boolean>;
