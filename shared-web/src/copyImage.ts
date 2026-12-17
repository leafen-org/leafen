import { copyParts } from "./copyParts";

// A picture put on the clipboard, by the one way every screen copies
// (copyParts.ts): the write starts at the press with the picture still to
// come — WebKit (Safari, the Mac app) copies only what a press starts — so the
// picture is brought as PNG, the one kind browsers take, while the clipboard
// waits for it.

/**
 * Writes the picture the promise brings as PNG; whether it was copied. The
 * clipboard's write is called before anything is awaited, so call it from
 * the press itself.
 */
export function copyImage(picture: Promise<Blob>): Promise<boolean> {
  return copyParts({ "image/png": picture });
}
