// A file made new — the editors' blank file, from a New menu — is opened in
// its editor with this mark on its address, once: the editor, left with the
// file as it was made, has the drive take it away, as the original's untitled
// files go when nothing is written in them (office-web untouchedNew.ts).
export const MADE_NEW = "new";

/** An editor's address, marked as the first opening of the file just made. */
export const madeNew = (address: string): string => `${address}${address.includes("?") ? "&" : "?"}${MADE_NEW}=1`;
