// The mark of a canvas or a list, one wherever either is named with its picture:
// in a message, the box, a window it is picked in, the files — a list's in its
// own color (fileCards.css), as beside a to-do.
import * as I from "./icons";

export function GivenFace({ kind, size = 18 }: { kind: "canvas" | "list"; size?: number }) {
  return <span className="m-file-mark" data-kind={kind}>{kind === "list" ? <I.ListTable size={size} /> : <I.Canvas size={size} />}</span>;
}
