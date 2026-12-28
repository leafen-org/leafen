/** What was copied last in a page whose file is kept in it: the name its mark on the clipboard has, and each part by its type. */
export type KeptCopy = { id: string; parts: Record<string, string | Blob> };

declare global {
  /** The page's clipboard, kept in it or not (keptClipboard.js): there once that is imported. */
  var leafenClipboard: {
    keep(now: boolean): void;
    readonly keeps: boolean;
    out(text: string): void;
    hold(theirs: KeptCopy): void;
    told: ((kept: KeptCopy) => void) | null;
  };
}
