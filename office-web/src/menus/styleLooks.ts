// The toolbar's styles drawn as they look: each line in the look of the
// document's style it names — its font, size, weight, slant and colour —, read
// as the list opens from the file as it was last opened or saved
// (fileStyles.ts), so a style changed and saved is drawn changed. A size is
// drawn up to 24 points and no larger (a title of 26 and one of 30 both at 32
// pixels), so a line stays a line.
import type { CSSProperties } from "react";
import { fileStyles } from "./fileStyles";
import type { Doing } from "./types";

/** The largest size the list draws a style in, in points. */
const largest = 24;

/** Each style's look, by the style's id, as the list's lines draw it; none where the file can't be read. */
export async function styleLooks(doing: Doing, ids: string[]): Promise<Record<string, CSSProperties>> {
  const bytes = doing.bytes?.();
  if (!bytes) return {};
  const styles = await fileStyles(bytes);
  return Object.fromEntries(ids.flatMap((id) => {
    const style = styles.get(id);
    if (!style) return [];
    const { font, size, bold, italic, color } = style.chr;
    const look: CSSProperties = {
      fontFamily: font ? `"${font}"` : undefined, fontSize: size ? `${(Math.min(size, largest) * 4) / 3}px` : undefined,
      fontWeight: bold ? 700 : 400, fontStyle: italic ? "italic" : "normal",
      // The file's own colour; one it hasn't ("auto") is its text's on paper.
      color: color && /^[0-9A-Fa-f]{6}$/u.test(color) ? `#${color}` : "var(--style-auto)",
    };
    return [[id, look]];
  }));
}
