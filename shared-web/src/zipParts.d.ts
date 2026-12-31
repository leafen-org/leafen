/** A ZIP's entry: where its part's bytes are in it, how many, and whether they are packed (deflate); its sum; and how many they are unpacked. */
export type Entry = { name: string; at: number; length: number; packed: boolean; crc: number; size: number };
/** The bytes' CRC-32, as a ZIP's entries carry it. */
export function crc32(bytes: Uint8Array): number;
/** Where a ZIP's entries keep their data, by its directory; null for what isn't one this reads. */
export function entriesOf(bytes: Uint8Array): Entry[] | null;
/** A part's bytes as the file means them. */
export function partOf(bytes: Uint8Array, entry: Entry): Promise<Uint8Array>;
/** A ZIP of the files in their order; those marked stored aren't packed, as an OpenDocument's type, its first, must be. */
export function zipOf(files: [name: string, bytes: Uint8Array, stored: boolean][]): Promise<Uint8Array>;
/** A ZIP of these entries with the parts `made` names holding those bytes instead, and without the parts it names null: every other part is kept packed as it was. `atOnce`, those bytes aren't packed. */
export function withParts(bytes: Uint8Array, entries: Entry[], made: Map<string, Uint8Array | null>, atOnce?: boolean): Promise<Uint8Array>;
