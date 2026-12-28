/** Reads XML as it comes, a piece at a time, for whether it holds together: `take` answers false once it doesn't, `whole` whether it came to its end. */
export function xmlReader(): { take: (piece: Uint8Array) => boolean; whole: () => boolean };
/** What of a Word, Excel, PowerPoint or Hangul file can't be read, by its parts' names; none for one that is whole, or that can't be told of. */
export function brokenIn(bytes: Uint8Array): Promise<string[]>;
