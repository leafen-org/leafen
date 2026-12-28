// When a file from the person's computer was last changed, which it keeps in
// the drive: what a new file says of itself as it goes up.

/** That time for the drive to keep; nothing where the computer has none for it, or one that is still to come. */
export const fileChanged = ({ lastModified }: File): { modifiedTime?: string } =>
  (lastModified > 0 && lastModified < Date.now() ? { modifiedTime: new Date(lastModified).toISOString() } : {});
