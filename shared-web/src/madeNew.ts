// A file made new — the editors' blank file, from a New menu — is opened in
// its editor with the version it was made at on its address, once: the
// editor, closed with the file still as it was made, has the drive take it
// away, as the original's untitled files go when nothing is written in them
// (office-web untouchedNew.ts).
export const MADE_NEW = "new";

/** An editor's address, marked as the first opening of the file just made, at that version; as it is where the version isn't known. */
export const madeNew = (address: string, version: string | undefined): string =>
  version ? `${address}${address.includes("?") ? "&" : "?"}${MADE_NEW}=${version}` : address;
