// The words a person picked in what a file is read in while its editor comes: where they begin and end on the screen, and
// what they are. The editor has them picked too once it has the file, by pressing it there — and only where what it then has
// picked reads as they do: what is typed next takes their place, and Delete takes them out.

/** What of words is compared: a line may break elsewhere in the two, and a space be drawn or not. */
export const squeezed = (words) => String(words ?? "").replace(/[\s\u00AD\u200B\uFFFC]+/gu, "");

/** How far within its first and last letter a pick is told to begin and end: right at the edge of them, the editor may take a press to be beside its words. */
const insideMost = 1.5;

/** What is picked now, to tell a later pick from: words pressed where they were picked before stay so till after the press ends, and are picked no more. */
export function pickNow() {
  const { anchorNode, anchorOffset, focusNode, focusOffset } = getSelection() ?? {};
  const now = [anchorNode, anchorOffset, focusNode, focusOffset];
  return { still: () => pickNow().is(now), is: (other) => now.every((one, n) => one === other[n]) };
}

/** The words picked within `root`, or null where none are. `from` and `to` are in the middle of the line each is on; `first` and `last`, what they are in. */
export function pickedEnds(root) {
  const picked = getSelection();
  if (!picked || picked.isCollapsed || !picked.rangeCount) return null;
  const range = picked.getRangeAt(0), { startContainer: first, endContainer: last } = range;
  if (!root.contains(first) || !root.contains(last)) return null;
  const words = String(picked), lines = [...range.getClientRects()].filter(({ width, height }) => width > 0 && height > 0);
  if (!squeezed(words) || !lines.length) return null;
  const [start, end] = [lines[0], lines.at(-1)], inside = Math.min(insideMost, start.width / 4, end.width / 4);
  return { from: { x: start.left + inside, y: start.top + start.height / 2 }, to: { x: end.right - inside, y: end.top + end.height / 2 }, words, first, last };
}
