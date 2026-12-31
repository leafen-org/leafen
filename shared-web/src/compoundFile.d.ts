export type CompoundFile = {
  /** What the folder of this name has in it, or the root for "", by their names. */
  names: (folder?: string) => string[];
  /** What a stream holds, by its name and its folder's; null for none. */
  read: (name: string, folder?: string) => Uint8Array | null;
  /** The file with the root's streams `made` names holding these bytes instead, one it hasn't put in. */
  with: (made: Map<string, Uint8Array>) => Uint8Array;
};
/** A compound file, read; it throws for bytes that aren't one, or not a whole one. */
export function compoundFile(bytes: Uint8Array): CompoundFile;
